// SPDX-License-Identifier: AGPL-3.0-only

package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
)

// The verification of the links of local profiles (FR-006): a field whose value is one https link
// is verified while the page it leads to links back to the profile with rel="me", as Mastodon
// has it.

const (
	// JobVerifyLinks checks the links of one local profile; payload verifyLinksPayload.
	JobVerifyLinks = "account.verify_links"
	// JobRecheckLinks enqueues JobVerifyLinks for the local accounts with a link that was not
	// checked within LinkRecheckAge. Its payload is the cursor of the run.
	JobRecheckLinks = "account.recheck_links"
	// LinkRecheckInterval is the period of JobRecheckLinks.
	LinkRecheckInterval = 24 * time.Hour
	// LinkRecheckAge is how long the outcome of a check stands without another.
	LinkRecheckAge = 7 * 24 * time.Hour
	// LinkVerificationGrace is how long after its last conclusive check a link stays verified
	// while its page cannot be read.
	LinkVerificationGrace = 30 * 24 * time.Hour
	// LinkCheckSpacing is the least time between two checks of a link, so that saving a profile
	// again and again does not turn into requests to someone's website.
	LinkCheckSpacing = time.Minute
	// LinkCheckAttempts is the number of runs of a job whose pages cannot be read for now, and
	// linkCheckRetryDelay the wait between them.
	LinkCheckAttempts   = 3
	linkCheckRetryDelay = 10 * time.Minute
	// linkRecheckSpread is the time over which a run spreads its jobs, so that a website that many
	// profiles link to does not get their requests at once.
	linkRecheckSpread = time.Hour
	// linkRecheckBatch is the number of accounts that one listing returns, and
	// linkRecheckMaxBatches bounds the listings of one job.
	linkRecheckBatch      = 100
	linkRecheckMaxBatches = 50
)

// LinkVerificationRepository is the part of Repository about the verified links of profiles.
type LinkVerificationRepository interface {
	// ListLinkVerifications returns what the checks of the links of accounts found, ordered by
	// account ID and URL. A nil tx reads outside any transaction.
	ListLinkVerifications(ctx context.Context, tx uow.Tx, accountIDs []string) ([]account.LinkVerification, error)
	// UpsertLinkVerification records the outcome of a check, in place of that of the one before.
	UpsertLinkVerification(ctx context.Context, tx uow.Tx, v account.LinkVerification) error
	// DeleteLinkVerificationsExcept deletes those of the links of an account that are not in urls.
	DeleteLinkVerificationsExcept(ctx context.Context, tx uow.Tx, accountID string, urls []string) error
}

// ProfileLinks returns the addresses of the web pages that the HTML of a profile field links to,
// in order: its links without those of mentions and hashtags.
func ProfileLinks(valueHTML string) []string {
	links, _ := parseFieldLinks(valueHTML)
	return links
}

// FieldLink returns the link of a profile field that can be verified: the only thing in its value,
// over https and without credentials, which could pass for another host; "" for any other value.
func FieldLink(valueHTML string) string {
	links, alone := parseFieldLinks(valueHTML)
	if len(links) != 1 || !alone {
		return ""
	}
	u, err := url.Parse(links[0])
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return links[0]
}

// parseFieldLinks returns the web links of valueHTML, and whether there is no text outside them.
func parseFieldLinks(valueHTML string) (links []string, alone bool) {
	alone = true
	inLink := false
	z := html.NewTokenizer(strings.NewReader(valueHTML))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return links, alone
		case html.TextToken:
			if !inLink && strings.TrimSpace(string(z.Text())) != "" {
				alone = false
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "a" {
				inLink = false
			}
		case html.StartTagToken:
			t := z.Token()
			if t.Data != "a" {
				continue
			}
			classes := strings.Fields(attr(t, "class"))
			href := attr(t, "href")
			if slices.Contains(classes, "mention") || slices.Contains(classes, "hashtag") || href == "" {
				continue
			}
			inLink = true
			links = append(links, href)
		}
	}
}

func attr(t html.Token, name string) string {
	for _, a := range t.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// VerifiedLinks returns since when the links of the fields of accounts are verified, by account ID
// and link; a link that is not verified has no entry. A nil tx reads outside any transaction.
func (s *Service) VerifiedLinks(ctx context.Context, tx uow.Tx, accountIDs []string) (map[string]map[string]time.Time, error) {
	out := map[string]map[string]time.Time{}
	if len(accountIDs) == 0 {
		return out, nil
	}
	vs, err := s.d.Repository.ListLinkVerifications(ctx, tx, accountIDs)
	if err != nil {
		return nil, err
	}
	for _, v := range vs {
		if v.VerifiedAt == nil {
			continue
		}
		if out[v.AccountID] == nil {
			out[v.AccountID] = map[string]time.Time{}
		}
		out[v.AccountID][v.URL] = *v.VerifiedAt
	}
	return out, nil
}

// LinkVerifierDeps are the ports and settings a LinkVerifier uses.
type LinkVerifierDeps struct {
	UnitOfWork uow.UnitOfWork
	Repository Repository
	Accounts   *Service
	HTTP       kernel.HTTPClient
	Clock      kernel.Clock
	Logger     *slog.Logger
	Outbox     queue.Outbox
	Jobs       queue.JobQueue
	// ProfileHosts are the hosts, with a port if any, that serve the profile pages.
	ProfileHosts []string
	// LocalHosts are the hosts of this server, lowercase and without a port, whose pages are never
	// checked: a profile page links its own fields with rel="me".
	LocalHosts []string
	// Refused reports whether nothing may be fetched from a host.
	Refused func(ctx context.Context, host string) (bool, error)
}

// LinkVerifier checks the links of local profiles.
type LinkVerifier struct{ d LinkVerifierDeps }

// NewLinkVerifier returns a LinkVerifier on d.
func NewLinkVerifier(d LinkVerifierDeps) *LinkVerifier { return &LinkVerifier{d: d} }

// verifyLinksPayload is the payload of JobVerifyLinks. RevisionID is the profile revision that
// asked for the check, "" for a periodic one.
type verifyLinksPayload struct {
	AccountID  string `json:"account_id"`
	RevisionID string `json:"revision_id,omitempty"`
}

// recheckLinksPayload is the payload of JobRecheckLinks: the cursor of the run.
type recheckLinksPayload struct {
	After string `json:"after,omitempty"`
}

// RegisterProjectors makes a new revision of a local profile forget the links that it no longer has and
// enqueue the check of those it has. Register it after RegisterProjectors, which moves the heads.
func (l *LinkVerifier) RegisterProjectors(r *uow.Projectors) {
	r.Register(EventProfileRevised, func(ctx context.Context, tx uow.Tx, e uow.Event) error {
		rev := e.(ProfileRevised).Revision
		if rev.Remote != nil {
			return nil
		}
		links := l.links(rev)
		if err := l.d.Repository.DeleteLinkVerificationsExcept(ctx, tx, rev.AccountID, links); err != nil || len(links) == 0 {
			return err
		}
		payload, err := json.Marshal(verifyLinksPayload{AccountID: rev.AccountID, RevisionID: rev.ID})
		if err != nil {
			return err
		}
		return l.d.Outbox.EnqueueTx(ctx, tx, queue.NewJob{Type: JobVerifyLinks, Payload: payload, IdempotencyKey: "verify_links:" + rev.ID})
	})
}

// RegisterJobs registers the handlers of the checks and the daily schedule of JobRecheckLinks.
func (l *LinkVerifier) RegisterJobs(reg *queue.JobHandlerRegistry, sched *queue.Scheduler) {
	reg.Register(JobVerifyLinks, func(ctx context.Context, j queue.Job) queue.Result {
		var p verifyLinksPayload
		if err := json.Unmarshal(j.Payload, &p); err != nil || p.AccountID == "" {
			return queue.Fail(fmt.Errorf("account: verify links payload: %q", j.Payload))
		}
		return l.verify(ctx, p, j.Attempt >= LinkCheckAttempts)
	})
	reg.Register(JobRecheckLinks, l.handleRecheck)
	sched.Add(queue.Schedule{Name: JobRecheckLinks, Every: LinkRecheckInterval, Job: queue.NewJob{Type: JobRecheckLinks}})
}

// links returns the links of a profile that are checked, each once.
func (l *LinkVerifier) links(rev account.ProfileRevision) []string {
	var out []string
	for _, f := range rev.Fields {
		link := FieldLink(f.ValueHTML)
		if link == "" || slices.Contains(out, link) {
			continue
		}
		if u, err := url.Parse(link); err != nil || slices.Contains(l.d.LocalHosts, strings.ToLower(u.Hostname())) {
			continue
		}
		out = append(out, link)
	}
	return out
}

// verify checks the links of a profile that are due: those that are not verified, and those whose
// last check is older than LinkRecheckAge. last says that the job does not run again for a page
// that cannot be read for now.
func (l *LinkVerifier) verify(ctx context.Context, p verifyLinksPayload, last bool) queue.Result {
	a, err := l.d.Accounts.FindByID(ctx, p.AccountID)
	if errors.Is(err, ErrNotFound) {
		return queue.Done()
	}
	if err != nil {
		return queue.Retry(0, err)
	}
	if !checksLinks(a) || p.RevisionID != "" && p.RevisionID != a.Profile.ID {
		return queue.Done() // gone, or a newer revision has its own job
	}
	known, err := l.known(ctx, []string{p.AccountID})
	if err != nil {
		return queue.Retry(0, err)
	}
	var wait time.Duration
	var passing error
	for _, link := range l.links(*a.Profile) {
		now := l.d.Clock.Now()
		v, checked := known[p.AccountID][link]
		if checked {
			age := now.Sub(v.CheckedAt)
			if v.VerifiedAt != nil && age < LinkRecheckAge {
				continue
			}
			if age < LinkCheckSpacing {
				wait = max(wait, LinkCheckSpacing-age)
				continue
			}
		}
		linksBack, err := l.linksBack(ctx, link, a)
		if ctx.Err() != nil {
			return queue.Retry(0, ctx.Err())
		}
		var unread *pageUnreadError
		switch {
		case errors.As(err, &unread):
			l.d.Logger.DebugContext(ctx, "profile link cannot be read", slog.String("url", link), slog.Any("error", err))
			keep := v.VerifiedAt != nil && now.Sub(v.CheckedAt) < LinkVerificationGrace
			if !last {
				passing = err
			}
			if !last || keep {
				continue
			}
		case err != nil:
			return queue.Retry(0, err)
		}
		v.AccountID, v.URL = p.AccountID, link
		if err := l.record(ctx, a.Profile.ID, v.Checked(now, linksBack)); err != nil {
			return queue.Retry(0, err)
		}
	}
	switch {
	case passing != nil:
		return queue.RetryRemote(linkCheckRetryDelay, passing)
	case wait > 0:
		return queue.Postpone(wait)
	}
	return queue.Done()
}

// checksLinks reports whether the links of a are checked: it is an active local account.
func checksLinks(a Actor) bool {
	return a.Local != nil && a.Profile != nil && (a.Lifecycle.State == "" || a.Lifecycle.State == account.StateActive)
}

// known returns what the last checks of the links of accounts found, by account ID and link.
func (l *LinkVerifier) known(ctx context.Context, accountIDs []string) (map[string]map[string]account.LinkVerification, error) {
	vs, err := l.d.Repository.ListLinkVerifications(ctx, nil, accountIDs)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]account.LinkVerification{}
	for _, v := range vs {
		if out[v.AccountID] == nil {
			out[v.AccountID] = map[string]account.LinkVerification{}
		}
		out[v.AccountID][v.URL] = v
	}
	return out, nil
}

// record stores the outcome of a check, unless the profile changed since revisionID: the link may be
// gone from it, and its own job checks it.
func (l *LinkVerifier) record(ctx context.Context, revisionID string, v account.LinkVerification) error {
	return l.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		cur, err := l.d.Repository.CurrentProfile(ctx, tx, v.AccountID)
		if errors.Is(err, ErrNotFound) || err == nil && cur.ID != revisionID {
			return nil
		}
		if err != nil {
			return err
		}
		return l.d.Repository.UpsertLinkVerification(ctx, tx, v)
	})
}

// pageUnreadError reports a page that could not be read for a passing reason, which says nothing of
// its links.
type pageUnreadError struct{ err error }

func (e *pageUnreadError) Error() string { return "account: read the page of a link: " + e.err.Error() }
func (e *pageUnreadError) Unwrap() error { return e.err }

// errLeftSite reports a redirect to another website.
var errLeftSite = errors.New("account: the link redirects to another website")

// linksBack fetches the page of link and reports whether it links to the profile of a with
// rel="me". A page that is gone, is no HTML, or lies on another website than the link says, which an
// open redirect could lead to, does not. It fails with a *pageUnreadError for a passing reason; any
// other error is a failure of the stores.
func (l *LinkVerifier) linksBack(ctx context.Context, link string, a Actor) (bool, error) {
	u, err := url.Parse(link)
	if err != nil {
		return false, nil
	}
	if l.d.Refused != nil {
		if refused, err := l.d.Refused(ctx, u.Hostname()); err != nil || refused {
			return false, err
		}
	}
	res, err := l.d.HTTP.Do(ctx, &kernel.HTTPRequest{
		URL: link, Purpose: kernel.HTTPPurposeHTML, Header: http.Header{"Accept": {"text/html, application/xhtml+xml"}},
		CheckRedirect: func(_ context.Context, to string) error {
			if t, err := url.Parse(to); err != nil || siteOf(t) != siteOf(u) {
				return errLeftSite
			}
			return nil
		},
	})
	for _, final := range []error{errLeftSite, kernel.ErrForbiddenDestination, kernel.ErrTooManyRedirects, kernel.ErrResponseTooLarge, kernel.ErrInvalidHTTPRequest} {
		if errors.Is(err, final) {
			return false, nil
		}
	}
	if err != nil {
		return false, &pageUnreadError{err}
	}
	defer func() { _ = res.Body.Close() }()
	switch c := res.StatusCode; {
	case c >= 500, c == http.StatusTooManyRequests, c == http.StatusRequestTimeout:
		return false, &pageUnreadError{fmt.Errorf("status %d", c)}
	case c < 200 || c > 299:
		return false, nil
	}
	contentType := res.Header.Get("Content-Type")
	if t, _, _ := strings.Cut(strings.ToLower(contentType), ";"); strings.TrimSpace(t) != "text/html" && strings.TrimSpace(t) != "application/xhtml+xml" {
		return false, nil
	}
	base, err := url.Parse(res.URL)
	if err != nil {
		return false, nil
	}
	body, err := charset.NewReader(res.Body, contentType)
	if err != nil {
		return false, &pageUnreadError{err}
	}
	found, err := hasMeLink(body, func(href string) bool {
		to, err := base.Parse(strings.TrimSpace(href))
		return err == nil && l.isProfile(to, a)
	})
	if err != nil && !errors.Is(err, kernel.ErrResponseTooLarge) {
		return false, &pageUnreadError{err}
	}
	return found, nil
}

// siteOf names the website of u: its host without a leading "www.".
func siteOf(u *url.URL) string { return strings.TrimPrefix(strings.ToLower(u.Host), "www.") }

// isProfile reports whether u is the profile page of a, with the server's domain after the username or
// without it, or its ActivityPub id.
func (l *LinkVerifier) isProfile(u *url.URL, a Actor) bool {
	if u.Scheme != "https" {
		return false
	}
	if u.String() == a.Account.URI {
		return true
	}
	if !slices.ContainsFunc(l.d.ProfileHosts, func(h string) bool { return strings.EqualFold(h, u.Host) }) {
		return false
	}
	name, domain, qualified := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(u.Path, "/@"), "/"), "@")
	return strings.HasPrefix(u.Path, "/@") && strings.EqualFold(name, a.Local.Username) &&
		(!qualified || slices.Contains(l.d.LocalHosts, strings.ToLower(domain)))
}

// hasMeLink reports whether the HTML of r has an <a> or a <link> with rel="me" whose href matches. It
// fails with the error that ended the page early, when no link was found before.
func hasMeLink(r io.Reader, matches func(href string) bool) (bool, error) {
	z := html.NewTokenizer(r)
	for {
		switch z.Next() {
		case html.ErrorToken:
			if err := z.Err(); !errors.Is(err, io.EOF) {
				return false, err
			}
			return false, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data != "a" && t.Data != "link" {
				continue
			}
			if slices.Contains(strings.Fields(strings.ToLower(attr(t, "rel"))), "me") && matches(attr(t, "href")) {
				return true, nil
			}
		}
	}
}

// handleRecheck walks the local accounts and enqueues the check of those with a link that is due.
func (l *LinkVerifier) handleRecheck(ctx context.Context, j queue.Job) queue.Result {
	var p recheckLinksPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return queue.Fail(fmt.Errorf("account: recheck links payload %s: %w", j.Payload, err))
	}
	for range linkRecheckMaxBatches {
		ids, err := l.d.Repository.ListLocalAccountIDs(ctx, p.After, linkRecheckBatch)
		if err != nil {
			return queue.Retry(0, err)
		}
		if err := l.recheck(ctx, ids); err != nil {
			return queue.Retry(0, err)
		}
		if len(ids) < linkRecheckBatch {
			return queue.Done()
		}
		p.After = ids[len(ids)-1]
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return queue.Fail(err)
	}
	if err := l.d.Jobs.Enqueue(ctx, queue.NewJob{Type: JobRecheckLinks, Payload: payload, IdempotencyKey: "recheck_links_after:" + p.After}); err != nil {
		return queue.Retry(0, err)
	}
	return queue.Done()
}

// recheck enqueues the check of the accounts of ids with a link that was never checked, or not within
// LinkRecheckAge.
func (l *LinkVerifier) recheck(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	actors, err := l.d.Accounts.FindByIDs(ctx, ids)
	if err != nil {
		return err
	}
	known, err := l.known(ctx, ids)
	if err != nil {
		return err
	}
	now := l.d.Clock.Now()
	var jobs []queue.NewJob
	for _, id := range ids {
		a, ok := actors[id]
		if !ok || !checksLinks(a) {
			continue
		}
		due := slices.ContainsFunc(l.links(*a.Profile), func(link string) bool {
			v, checked := known[id][link]
			return !checked || now.Sub(v.CheckedAt) >= LinkRecheckAge
		})
		if !due {
			continue
		}
		payload, err := json.Marshal(verifyLinksPayload{AccountID: id})
		if err != nil {
			return err
		}
		jobs = append(jobs, queue.NewJob{
			Type: JobVerifyLinks, Payload: payload, IdempotencyKey: "recheck_links:" + id, RunAt: now.Add(rand.N(linkRecheckSpread)), //nolint:gosec // spreads load, no secret
		})
	}
	if len(jobs) == 0 {
		return nil
	}
	return l.d.Jobs.Enqueue(ctx, jobs...)
}
