// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/federation"
)

// webFingerAccept is the Accept header of WebFinger requests (RFC 7033 §10.2).
const webFingerAccept = "application/jrd+json, application/json"

// errWebFingerUnanswered reports a WebFinger request that got no usable answer (a network
// error, 429, a server error, or a body that is neither a JRD nor an XRD), as opposed to an
// answer that does not confirm the handle.
var errWebFingerUnanswered = errors.New("federation: WebFinger did not answer")

// jrd is the part of a JSON Resource Descriptor (RFC 7033 §4.4) that handle checks read.
type jrd struct {
	Subject string    `json:"subject"`
	Links   []jrdLink `json:"links"`
}

type jrdLink struct {
	Rel  string `json:"rel"`
	Type string `json:"type"`
	Href string `json:"href"`
}

// xrd is the part of an Extensible Resource Descriptor (XRD 1.0) that handle checks read: the
// XML form of the same subject and links.
type xrd struct {
	XMLName xml.Name `xml:"http://docs.oasis-open.org/ns/xri/xrd-1.0 XRD"`
	Subject string   `xml:"Subject"`
	Links   []struct {
		Rel  string `xml:"rel,attr"`
		Type string `xml:"type,attr"`
		Href string `xml:"href,attr"`
	} `xml:"Link"`
}

// parseDescriptor reads a WebFinger answer, a JRD or an XRD. The request asks for a JRD, but
// Misskey answers an XRD to a client that prefers one, and a shared cache before it that ignores
// Vary: Accept, as the CDN of misskey.io does, then gives that XRD to everyone.
func parseDescriptor(body []byte) (jrd, error) {
	var out jrd
	if !bytes.HasPrefix(bytes.TrimLeft(body, "\ufeff \t\r\n"), []byte("<")) {
		err := json.Unmarshal(body, &out)
		return out, err
	}
	var x xrd
	if err := xml.Unmarshal(body, &x); err != nil {
		return jrd{}, err
	}
	out.Subject = strings.TrimSpace(x.Subject)
	for _, l := range x.Links {
		out.Links = append(out.Links, jrdLink(l))
	}
	return out, nil
}

// self returns the canonical href of the ActivityStreams self link, or "".
func (j jrd) self() federation.IRI {
	for _, l := range j.Links {
		if l.Rel != "self" || (l.Type != "" && !isActivityStreams(l.Type)) {
			continue
		}
		if iri, err := CanonicalIRI(l.Href); err == nil {
			return iri
		}
	}
	return ""
}

// checkHandle checks the handle of an actor with WebFinger (ADR-0006 §1). The handle that
// the actor names in its webfinger (FEP-2c59) is its handle when WebFinger of it on its domain
// names the actor as self; when that answer does not name the actor, or the handle is not one,
// the claim is ignored and the handle is found as Mastodon finds it (preferredHandle). The
// result is a mismatch when an answer does not confirm the handle, and the zero HandleCheck when
// WebFinger did not answer, so that the stored handle stays.
func (r *RemoteActors) checkHandle(ctx context.Context, a *federation.Actor) appaccount.HandleCheck {
	if c, ok := r.claimedHandle(ctx, a); ok {
		return c
	}
	return r.preferredHandle(ctx, a)
}

// claimedHandle checks the handle that a names in its webfinger (FEP-2c59): verified when
// WebFinger of acct:{user}@{domain} on https://{domain} names a as self, and the zero
// HandleCheck when WebFinger did not answer. ok is false when a names no handle, or one that
// WebFinger does not confirm (another self, or a subject with another handle), or one on a
// domain that cannot confirm it (this instance, a suspended server), which the caller then
// ignores.
func (r *RemoteActors) claimedHandle(ctx context.Context, a *federation.Actor) (appaccount.HandleCheck, bool) {
	user, domain, ok := parseAcct("acct:" + a.Webfinger)
	if a.Webfinger == "" || !ok || strings.ContainsAny(user, "@/?#: ") {
		return appaccount.HandleCheck{}, false
	}
	if r.d.Fetcher != nil {
		switch err := r.d.Fetcher.check(ctx, federation.IRI("https://"+domain+"/")); {
		case errors.Is(err, ErrFetchRefused):
			return appaccount.HandleCheck{}, false
		case err != nil:
			return appaccount.HandleCheck{}, true
		}
	}
	answer, err := r.webFinger(ctx, "https://"+domain, "acct:"+user+"@"+domain)
	switch {
	case errors.Is(err, errWebFingerUnanswered):
		return appaccount.HandleCheck{}, true
	case err != nil || answer.self() != a.ID:
		return appaccount.HandleCheck{}, false
	}
	// An answer whose subject is another handle (a server whose handles are on another domain
	// than it says) leaves the handle to the subject's own check.
	if su, sd, ok := parseAcct(answer.Subject); ok && (!strings.EqualFold(su, user) || sd != domain) {
		return appaccount.HandleCheck{}, false
	}
	return appaccount.HandleCheck{Outcome: appaccount.HandleVerified, Username: user, Domain: domain}, true
}

// preferredHandle checks the handle of an actor as Mastodon does: the handle is
// acct:{preferredUsername}@{the actor's host} when WebFinger of it names the actor as self, and
// when its subject has another domain, WebFinger of the subject on that domain names the actor
// too.
func (r *RemoteActors) preferredHandle(ctx context.Context, a *federation.Actor) appaccount.HandleCheck {
	host := a.ID.Host()
	username := a.PreferredUsername
	mismatch := appaccount.HandleCheck{Outcome: appaccount.HandleMismatch, Username: username, Domain: host}
	if username == "" || strings.ContainsAny(username, "@/?#: ") {
		return mismatch
	}
	first, err := r.webFinger(ctx, a.ID.Origin(), "acct:"+username+"@"+host)
	switch {
	case errors.Is(err, errWebFingerUnanswered):
		return appaccount.HandleCheck{}
	case err != nil || first.self() != a.ID:
		return mismatch
	}
	user, domain, ok := parseAcct(first.Subject)
	if !ok {
		user, domain = username, host
	}
	if domain == host {
		return appaccount.HandleCheck{Outcome: appaccount.HandleVerified, Username: user, Domain: domain}
	}
	// The handle names another domain (Mastodon's WEB_DOMAIN and LOCAL_DOMAIN): that domain
	// must name the actor too. The rules of fetching apply to it as to the actor's own server:
	// never this instance or a suspended server, which cannot confirm the handle, and not an
	// unavailable one.
	if r.d.Fetcher != nil {
		switch err := r.d.Fetcher.check(ctx, federation.IRI("https://"+domain+"/")); {
		case errors.Is(err, ErrFetchRefused):
			return appaccount.HandleCheck{Outcome: appaccount.HandleMismatch, Username: user, Domain: domain}
		case err != nil:
			return appaccount.HandleCheck{}
		}
	}
	second, err := r.webFinger(ctx, "https://"+domain, "acct:"+user+"@"+domain)
	switch {
	case errors.Is(err, errWebFingerUnanswered):
		return appaccount.HandleCheck{}
	case err != nil || second.self() != a.ID:
		return appaccount.HandleCheck{Outcome: appaccount.HandleMismatch, Username: user, Domain: domain}
	}
	return appaccount.HandleCheck{Outcome: appaccount.HandleVerified, Username: user, Domain: domain}
}

// parseAcct splits acct:user@domain, with the domain in canonical form.
func parseAcct(subject string) (user, domain string, ok bool) {
	rest, found := strings.CutPrefix(subject, "acct:")
	if !found {
		return "", "", false
	}
	i := strings.LastIndexByte(rest, '@')
	if i <= 0 || i == len(rest)-1 {
		return "", "", false
	}
	domain, err := CanonicalHost(rest[i+1:])
	if err != nil {
		return "", "", false
	}
	return rest[:i], domain, true
}

// webFinger looks resource up at origin's /.well-known/webfinger. It is not signed: WebFinger
// is public (FR-401). A redirect to this instance or to a suspended server fails with
// ErrFetchRefused. A request that gets no usable answer is logged with the host and the
// reason: the handle check that made it then records nothing, so the log is all that says why.
func (r *RemoteActors) webFinger(ctx context.Context, origin, resource string) (jrd, error) {
	out, err := r.askWebFinger(ctx, origin, resource)
	if errors.Is(err, errWebFingerUnanswered) {
		r.d.Logger.InfoContext(ctx, "WebFinger did not answer",
			slog.String("host", strings.TrimPrefix(origin, "https://")), slog.Any("reason", err))
	}
	return out, err
}

// askWebFinger is webFinger without the log.
func (r *RemoteActors) askWebFinger(ctx context.Context, origin, resource string) (jrd, error) {
	if err := r.identifies(ctx); err != nil {
		return jrd{}, fmt.Errorf("%w: %w", errWebFingerUnanswered, err)
	}
	u := origin + "/.well-known/webfinger?resource=" + url.QueryEscape(resource)
	resp, err := r.d.HTTP.Do(ctx, &kernel.HTTPRequest{
		Method: http.MethodGet, URL: u, Header: http.Header{"Accept": {webFingerAccept}}, Purpose: kernel.HTTPPurposeJSON,
		CheckRedirect: r.d.Fetcher.redirectPolicy(),
	})
	switch {
	case errors.Is(err, ErrFetchRefused), errors.Is(err, kernel.ErrForbiddenDestination), errors.Is(err, kernel.ErrInvalidHTTPRequest),
		errors.Is(err, kernel.ErrTooManyRedirects), errors.Is(err, kernel.ErrResponseTooLarge):
		return jrd{}, err
	case err != nil:
		return jrd{}, fmt.Errorf("%w: %w", errWebFingerUnanswered, err)
	}
	body, err := resp.ReadAll()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return jrd{}, fmt.Errorf("%w: %s answered %d", errWebFingerUnanswered, u, resp.StatusCode)
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return jrd{}, fmt.Errorf("federation: %s answered %d", u, resp.StatusCode)
	case errors.Is(err, kernel.ErrResponseTooLarge):
		return jrd{}, err
	case err != nil:
		return jrd{}, fmt.Errorf("%w: %w", errWebFingerUnanswered, err)
	}
	out, err := parseDescriptor(body)
	if err != nil {
		return jrd{}, fmt.Errorf("%w: the answer for %s: %w", errWebFingerUnanswered, resource, err)
	}
	return out, nil
}
