// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/federation"
)

// The fetch rules of ADR-0006 §12.
const (
	// FetchFailureTTL is how long a failed fetch of a URI is remembered, so that the URI is not
	// fetched again in the meantime, except by the retries of the job that failed to fetch it
	// (queue.RunningJobID): they fetch it again, and forget the failure when the fetch succeeds.
	FetchFailureTTL = time.Hour
	// FetchFailureNamespace is the KeyValueStore namespace of that memory, keyed by the SHA-256
	// of the URI.
	FetchFailureNamespace = "federation.fetch_failure"
	// ActivityStreamsAccept is the Accept header of every fetch.
	ActivityStreamsAccept = `application/activity+json, application/ld+json; profile="https://www.w3.org/ns/activitystreams"`
	activityStreamsNS     = "https://www.w3.org/ns/activitystreams"
)

var (
	// ErrFetchGone reports a document whose server answered 410 Gone.
	ErrFetchGone = errors.New("federation: the remote document is gone")
	// ErrFetchNotFound reports a document that does not exist or cannot be used: 404 or another
	// refusal, a response that is not ActivityStreams, a document that cannot be normalized,
	// or one whose id does not have the origin it was served from.
	ErrFetchNotFound = errors.New("federation: the remote document is not usable")
	// ErrFetchFailed reports a fetch that got no usable answer: a network error, a timeout,
	// 429, or a server error.
	ErrFetchFailed = errors.New("federation: the remote document could not be fetched")
	// ErrFetchUnavailable reports a server that is marked unavailable (ADR-0006 §3), so
	// that nothing is fetched from it now.
	ErrFetchUnavailable = errors.New("federation: the remote server is unavailable")
	// ErrFetchRefused reports a URI of this instance or of a server whose federation is
	// suspended (federation.md §1).
	ErrFetchRefused = errors.New("federation: fetching from this server is refused")
)

// FetchError is the error of a fetch that failed: the URI it fetched, and why. Its message is
// that of Err.
type FetchError struct {
	URI federation.IRI
	Err error
}

func (e *FetchError) Error() string { return e.Err.Error() }

// Unwrap returns Err.
func (e *FetchError) Unwrap() error { return e.Err }

// FetcherDeps are the ports and settings a Fetcher uses.
type FetcherDeps struct {
	// Client signs every fetch (ADR-0006 §5).
	Client    *SignedHTTPClient
	KV        kernel.KeyValueStore
	Clock     kernel.Clock
	Domains   DomainPolicy
	Instances InstanceStates
	// Key returns the key that signs fetches: the RSA key of the instance actor.
	Key func(ctx context.Context) (SigningKey, error)
	// Host is this instance's host, whose URIs are never fetched (ADR-0018).
	Host string
	// Modes reads the federation mode (ADR-0006): Fetch takes content in (ingest) and FetchActor
	// fetches actors and their keys (identify). nil federates both ways.
	Modes ModeSettings
}

// Fetcher fetches remote ActivityPub documents (ADR-0006 §12): a GET signed with the
// instance actor's key that accepts only ActivityStreams, keeps a document only when its id has
// the origin it was served from (fetching the id once more when it differs from the requested
// URI), and remembers failures for FetchFailureTTL.
type Fetcher struct {
	d FetcherDeps
}

// NewFetcher returns a Fetcher on d.
func NewFetcher(d FetcherDeps) *Fetcher { return &Fetcher{d: d} }

// Fetched is a fetched and normalized document.
type Fetched struct {
	Document *federation.Document
	// Raw is the document as served.
	Raw []byte
}

// Fetch fetches the document with the IRI uri (its fragment is ignored) to take it in: a post, a
// thread, a collection. It fails with a *FetchError wrapping ErrFetchGone, ErrFetchNotFound,
// ErrFetchFailed, ErrFetchUnavailable, or ErrFetchRefused; other errors come from the stores. A
// fetch that the federation mode does not make (ingest, ADR-0006) fails with ErrFetchRefused and
// ErrFederationRestricted.
func (f *Fetcher) Fetch(ctx context.Context, uri string) (*Fetched, error) {
	return f.fetch(ctx, uri, federation.FlowIngest)
}

// FetchActor is Fetch of an actor or of its key, which verifying signatures and addressing
// deliveries need: the federation mode makes it unless it is off (identify, ADR-0006).
func (f *Fetcher) FetchActor(ctx context.Context, uri string) (*Fetched, error) {
	return f.fetch(ctx, uri, federation.FlowIdentify)
}

// fetch is Fetch of a document of flow.
func (f *Fetcher) fetch(ctx context.Context, uri string, flow federation.Flow) (*Fetched, error) {
	target, err := fetchTarget(uri)
	if err != nil {
		return nil, &FetchError{URI: federation.IRI(uri), Err: fmt.Errorf("%w: %w", ErrFetchNotFound, err)}
	}
	got, err := f.fetchTarget(ctx, target, flow)
	if err != nil && fetchKind(err) {
		return nil, &FetchError{URI: target, Err: err}
	}
	return got, err
}

// fetchKind reports whether err is one of the fetch errors, not an error of the stores.
func fetchKind(err error) bool {
	return errors.Is(err, ErrFetchGone) || errors.Is(err, ErrFetchNotFound) || errors.Is(err, ErrFetchFailed) ||
		errors.Is(err, ErrFetchUnavailable) || errors.Is(err, ErrFetchRefused)
}

// fetchTarget is fetch of the canonical IRI target.
func (f *Fetcher) fetchTarget(ctx context.Context, target federation.IRI, flow federation.Flow) (*Fetched, error) {
	switch ok, err := modeAllows(ctx, f.d.Modes, flow); {
	case err != nil:
		return nil, err
	case !ok:
		return nil, fmt.Errorf("%w: %w: %s (%s)", ErrFetchRefused, ErrFederationRestricted, target, flow)
	}
	if err := f.check(ctx, target); err != nil {
		return nil, err
	}
	memory, job := failureKey(target), queue.RunningJobID(ctx)
	// ownFailure is a failure that this job remembered: its retry fetches again.
	ownFailure := false
	if v, err := f.d.KV.Get(ctx, FetchFailureNamespace, memory); err == nil {
		kind, by := rememberedBy(string(v))
		if job == "" || by != job {
			return nil, fmt.Errorf("%s fetched recently: %w", target, rememberedFailure(kind))
		}
		ownFailure = true
	} else if !errors.Is(err, kernel.ErrKeyNotFound) {
		return nil, fmt.Errorf("read fetch failure memory: %w", err)
	}

	got, err := f.fetchOnce(ctx, target)
	if err == nil && got.Document.ID() != target {
		// The id differs from the URI: fetch the id once and require that it names itself.
		id := got.Document.ID()
		if got, err = f.fetchOnce(ctx, id); err == nil && got.Document.ID() != id {
			err = fmt.Errorf("%w: %s names %s", ErrFetchNotFound, id, got.Document.ID())
		}
	}
	if err != nil {
		if kind := failureKind(err); kind != "" && ctx.Err() == nil {
			if serr := f.d.KV.Set(ctx, FetchFailureNamespace, memory, []byte(remembered(kind, job)), FetchFailureTTL); serr != nil {
				return nil, errors.Join(err, fmt.Errorf("write fetch failure memory: %w", serr))
			}
		}
		return nil, err
	}
	if ownFailure {
		// The other jobs that the failure held back fetch the URI again too.
		if derr := f.d.KV.Delete(ctx, FetchFailureNamespace, memory); derr != nil && !errors.Is(derr, kernel.ErrKeyNotFound) {
			return nil, fmt.Errorf("forget fetch failure memory: %w", derr)
		}
	}
	return got, nil
}

// check refuses URIs of this instance, of a suspended server, and of an unavailable one.
func (f *Fetcher) check(ctx context.Context, target federation.IRI) error {
	host := target.Host()
	if err := f.refuses(ctx, host); err != nil {
		return err
	}
	state, err := f.d.Instances.InstanceState(ctx, host)
	if err != nil {
		return err
	}
	if state == federation.InstanceUnavailable {
		return fmt.Errorf("%w: %s", ErrFetchUnavailable, host)
	}
	return nil
}

// refuses fails with ErrFetchRefused for host when it is this instance or a suspended server
// (a domain block of federation, federation.md §1).
func (f *Fetcher) refuses(ctx context.Context, host string) error {
	if strings.EqualFold(host, f.d.Host) {
		return fmt.Errorf("%w: %s is local", ErrFetchRefused, host)
	}
	suspended, err := f.d.Domains.FederationSuspended(ctx, host)
	if err != nil {
		return err
	}
	if suspended {
		return fmt.Errorf("%w: %s", ErrFetchRefused, host)
	}
	return nil
}

// checkRedirect is the kernel.HTTPRequest.CheckRedirect of the requests to remote servers: a
// redirect hop to this instance or to a suspended server ends the request with ErrFetchRefused.
func (f *Fetcher) checkRedirect(ctx context.Context, u string) error {
	parsed, err := url.Parse(u)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFetchRefused, err)
	}
	host, err := CanonicalHost(parsed.Hostname())
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFetchRefused, err)
	}
	return f.refuses(ctx, host)
}

// redirectPolicy returns f.checkRedirect, or nil for a nil f.
func (f *Fetcher) redirectPolicy() func(context.Context, string) error {
	if f == nil {
		return nil
	}
	return f.checkRedirect
}

// FetchBody fetches the document at uri to repair the follows of local accounts (follow_out,
// ADR-0006) and returns it as served, from uri's own origin: unlike Fetch it neither normalizes
// the document nor remembers a failure. It fails as Fetch does.
func (f *Fetcher) FetchBody(ctx context.Context, uri string) ([]byte, error) {
	return f.fetchBody(ctx, uri, federation.FlowFollowOut)
}

// FetchBlockList is FetchBody of a server's list of its blocks of local accounts (protect,
// FEP-070c).
func (f *Fetcher) FetchBlockList(ctx context.Context, uri string) ([]byte, error) {
	return f.fetchBody(ctx, uri, federation.FlowProtect)
}

// fetchBody is FetchBody of a document of flow.
func (f *Fetcher) fetchBody(ctx context.Context, uri string, flow federation.Flow) ([]byte, error) {
	target, err := fetchTarget(uri)
	if err != nil {
		return nil, &FetchError{URI: federation.IRI(uri), Err: fmt.Errorf("%w: %w", ErrFetchNotFound, err)}
	}
	switch ok, err := modeAllows(ctx, f.d.Modes, flow); {
	case err != nil:
		return nil, err
	case !ok:
		return nil, &FetchError{URI: target, Err: fmt.Errorf("%w: %w: %s", ErrFetchRefused, ErrFederationRestricted, target)}
	}
	body, served, err := f.get(ctx, target)
	if err == nil && !federation.SameOrigin(served, target) {
		err = fmt.Errorf("%w: %s was served from %s", ErrFetchNotFound, target, served)
	}
	if err != nil {
		if fetchKind(err) {
			return nil, &FetchError{URI: target, Err: err}
		}
		return nil, err
	}
	return body, nil
}

func (f *Fetcher) fetchOnce(ctx context.Context, target federation.IRI) (*Fetched, error) {
	body, served, err := f.get(ctx, target)
	if err != nil {
		return nil, err
	}
	doc, err := Normalize(body, f.d.Clock.Now())
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrFetchNotFound, target, err)
	}
	id := doc.ID()
	if id == "" || !federation.SameOrigin(served, id) {
		return nil, fmt.Errorf("%w: %s served a document with id %q", ErrFetchNotFound, served, id)
	}
	return &Fetched{Document: doc, Raw: body}, nil
}

// get sends the signed GET of target and returns the ActivityStreams document as served, and the
// canonical URL it was served from after redirects.
func (f *Fetcher) get(ctx context.Context, target federation.IRI) (body []byte, served federation.IRI, err error) {
	if err := f.check(ctx, target); err != nil {
		return nil, "", err
	}
	key, err := f.d.Key(ctx)
	if err != nil {
		return nil, "", fmt.Errorf("federation: signing key for fetches: %w", err)
	}
	resp, err := f.d.Client.Do(ctx, &kernel.HTTPRequest{
		Method: http.MethodGet, URL: string(target), Header: http.Header{"Accept": {ActivityStreamsAccept}},
		Purpose: kernel.HTTPPurposeJSON, CheckRedirect: f.checkRedirect,
	}, key)
	switch {
	case errors.Is(err, ErrFetchRefused):
		return nil, "", fmt.Errorf("%s: %w", target, err)
	case errors.Is(err, kernel.ErrForbiddenDestination), errors.Is(err, kernel.ErrInvalidHTTPRequest), errors.Is(err, kernel.ErrResponseTooLarge):
		return nil, "", fmt.Errorf("%w: %s: %w", ErrFetchNotFound, target, err)
	case err != nil:
		return nil, "", fmt.Errorf("%w: %s: %w", ErrFetchFailed, target, err)
	}
	if err := statusError(target, resp.StatusCode); err != nil {
		discard(resp.HTTPResponse)
		return nil, "", err
	}
	if !isActivityStreams(resp.Header.Get("Content-Type")) {
		discard(resp.HTTPResponse)
		return nil, "", fmt.Errorf("%w: %s is %q, not ActivityStreams", ErrFetchNotFound, target, resp.Header.Get("Content-Type"))
	}
	body, err = resp.ReadAll()
	switch {
	case errors.Is(err, kernel.ErrResponseTooLarge):
		return nil, "", fmt.Errorf("%w: %s: %w", ErrFetchNotFound, target, err)
	case err != nil:
		return nil, "", fmt.Errorf("%w: %s: %w", ErrFetchFailed, target, err)
	}
	if served, err = CanonicalIRI(resp.URL); err != nil {
		return nil, "", fmt.Errorf("%w: %s: %w", ErrFetchNotFound, target, err)
	}
	return body, served, nil
}

// fetchTarget returns the canonical IRI to fetch for uri: without its fragment, https only.
func fetchTarget(uri string) (federation.IRI, error) {
	iri, err := CanonicalIRI(uri)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(string(iri))
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" {
		return "", fmt.Errorf("%q is not an https URI", uri)
	}
	u.Fragment, u.RawFragment = "", ""
	return federation.IRI(u.String()), nil
}

func statusError(target federation.IRI, status int) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusGone:
		return fmt.Errorf("%w: %s", ErrFetchGone, target)
	case status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500:
		return fmt.Errorf("%w: %s answered %d", ErrFetchFailed, target, status)
	}
	return fmt.Errorf("%w: %s answered %d", ErrFetchNotFound, target, status)
}

// isActivityStreams reports whether a Content-Type is an ActivityStreams document:
// application/activity+json, or application/ld+json with the ActivityStreams profile.
func isActivityStreams(contentType string) bool {
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	switch mt {
	case "application/activity+json":
		return true
	case "application/ld+json":
		for p := range strings.FieldsSeq(params["profile"]) {
			if p == activityStreamsNS {
				return true
			}
		}
	}
	return false
}

func failureKey(target federation.IRI) string {
	sum := sha256.Sum256([]byte(target))
	return hex.EncodeToString(sum[:])
}

// failureKind is the remembered value of a failed fetch, "" for failures that are not
// remembered (refusals that the next fetch checks anyway, and errors of the stores).
func failureKind(err error) string {
	switch {
	case errors.Is(err, ErrFetchGone):
		return "gone"
	case errors.Is(err, ErrFetchNotFound):
		return "not_found"
	case errors.Is(err, ErrFetchFailed):
		return "failed"
	}
	return ""
}

// remembered is the value of the memory of a failure of kind that job ("" outside a job) had.
func remembered(kind, job string) string {
	if job == "" {
		return kind
	}
	return kind + " " + job
}

// rememberedBy returns the kind and the job of a remembered value.
func rememberedBy(v string) (kind, job string) {
	kind, job, _ = strings.Cut(v, " ")
	return kind, job
}

func rememberedFailure(kind string) error {
	switch kind {
	case "gone":
		return ErrFetchGone
	case "not_found":
		return ErrFetchNotFound
	}
	return ErrFetchFailed
}
