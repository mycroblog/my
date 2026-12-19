// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

const linkCardURL = "https://news.example/a?b=1&c=2"

// fakeLinkCards knows the card of linkCardURL and records the refetches.
type fakeLinkCards struct {
	record    appcontent.LinkCardRecord
	disabled  bool
	requested []string
}

func (f *fakeLinkCards) LinkCardOf(_ context.Context, u string) (appcontent.LinkCardRecord, error) {
	if u != linkCardURL {
		return appcontent.LinkCardRecord{}, appcontent.ErrNotFound
	}
	return f.record, nil
}

func (f *fakeLinkCards) Refetch(ctx context.Context, u, byUserID string) (appcontent.LinkCardRecord, error) {
	if f.disabled {
		return appcontent.LinkCardRecord{}, appcontent.ErrLinkCardsDisabled
	}
	rec, err := f.LinkCardOf(ctx, u)
	if err == nil {
		f.requested = append(f.requested, u+" by "+byUserID)
		rec.Refetch = &appcontent.LinkCardRefetch{State: appcontent.LinkCardRefetchWaiting, RequestedAt: adminNow}
	}
	return rec, err
}

// newLinkCardsEnv has alice hold manage_domains alone, and bob every permission but it.
func newLinkCardsEnv(t *testing.T) (*authEnv, *fakeLinkCards) {
	t.Helper()
	f := &fakeLinkCards{record: appcontent.LinkCardRecord{URL: linkCardURL}}
	e := newAuthEnv(t, func(o *clientapi.Options) {
		o.Permissions = fakePermissions{
			userOf(aliceAccountID): {identity.PermManageDomains},
			userOf(bobAccountID):   allPermissionsBut(identity.PermManageDomains),
		}
		o.LinkCards = f
	})
	e.auth.tokens["admin"] = bearer("admin", aliceAccountID)
	e.auth.tokens["admin-read"] = bearer("admin:read", aliceAccountID)
	e.auth.tokens["admin-write"] = bearer("admin:write", aliceAccountID)
	e.auth.tokens["bob-admin"] = bearer("admin", bobAccountID)
	return e, f
}

func linkCardPath(u string) string { return "/admin/link_cards?url=" + url.QueryEscape(u) }

const (
	refetchLinkCardPath = "/admin/link_cards/refetch"
	refetchLinkCardBody = `{"url":"` + linkCardURL + `"}`
)

// TestLinkCardOperationsNeedPermissionAndScope checks who may read a card and have it fetched again.
func TestLinkCardOperationsNeedPermissionAndScope(t *testing.T) {
	e, f := newLinkCardsEnv(t)
	for _, tc := range []struct {
		token, method string
		status        int
		problem       string
	}{
		{"admin", http.MethodGet, http.StatusOK, ""},
		{"admin-read", http.MethodGet, http.StatusOK, ""},
		{"admin-write", http.MethodGet, http.StatusForbidden, clientapi.ProblemTypeInsufficientScope},
		{"bob-admin", http.MethodGet, http.StatusForbidden, clientapi.ProblemTypeMissingPermission},
		{"admin", http.MethodPost, http.StatusAccepted, ""},
		{"admin-write", http.MethodPost, http.StatusAccepted, ""},
		{"admin-read", http.MethodPost, http.StatusForbidden, clientapi.ProblemTypeInsufficientScope},
		{"bob-admin", http.MethodPost, http.StatusForbidden, clientapi.ProblemTypeMissingPermission},
	} {
		f.requested = nil
		path, body := linkCardPath(linkCardURL), ""
		if tc.method == http.MethodPost {
			path, body = refetchLinkCardPath, refetchLinkCardBody
		}
		var res *http.Response
		if body == "" {
			res = e.admin(t, tc.method, path, tc.token, nil)
		} else {
			res = e.sendJSON(t, tc.method, path, tc.token, body)
		}
		if res.StatusCode != tc.status {
			t.Errorf("%s with %s = %d, want %d", tc.method, tc.token, res.StatusCode, tc.status)
			continue
		}
		if tc.problem != "" {
			p := decodeProblem(t, res)
			if p.Type != tc.problem {
				t.Errorf("%s with %s = %+v, want %s", tc.method, tc.token, p, tc.problem)
			}
			if tc.problem == clientapi.ProblemTypeMissingPermission && (p.Detail == nil || !strings.Contains(*p.Detail, "manage_domains")) {
				t.Errorf("%s with %s = %+v, want it to name manage_domains", tc.method, tc.token, p)
			}
		}
		var want []string
		if tc.status == http.StatusAccepted {
			want = []string{linkCardURL + " by " + userOf(aliceAccountID)}
		}
		if !slices.Equal(f.requested, want) {
			t.Errorf("%s with %s asked for %v, want %v", tc.method, tc.token, f.requested, want)
		}
	}
}

// TestLinkCardOperationsRefuse checks the answers to a URL of no post, to invalid requests, while
// link cards are off, and on a server without the service.
func TestLinkCardOperationsRefuse(t *testing.T) {
	e, f := newLinkCardsEnv(t)
	for _, u := range []string{"https://news.example/a?c=2&b=1", "https://other.example/"} {
		if res := e.admin(t, http.MethodGet, linkCardPath(u), "admin", nil); res.StatusCode != http.StatusNotFound {
			t.Errorf("GET of %s = %d, want 404", u, res.StatusCode)
		}
		if res := e.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", `{"url":"`+u+`"}`); res.StatusCode != http.StatusNotFound {
			t.Errorf("POST of %s = %d, want 404", u, res.StatusCode)
		}
	}
	long := "https://news.example/" + strings.Repeat("a", 2048)
	for name, res := range map[string]*http.Response{
		"GET without a URL":       e.admin(t, http.MethodGet, "/admin/link_cards", "admin", nil),
		"GET of a long URL":       e.admin(t, http.MethodGet, linkCardPath(long), "admin", nil),
		"POST without a URL":      e.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", `{"x":"invalid-on-purpose"}`),
		"POST of an empty URL":    e.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", `{"x":"invalid-on-purpose","url":""}`),
		"POST of a long URL":      e.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", `{"x":"invalid-on-purpose","url":"`+long+`"}`),
		"POST of a URL of a type": e.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", `{"x":"invalid-on-purpose","url":1}`),
	} {
		if res.StatusCode < 400 || res.StatusCode >= 500 {
			t.Errorf("%s = %d, want a 4xx", name, res.StatusCode)
		}
	}
	f.disabled = true
	res := e.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", refetchLinkCardBody)
	if p := decodeProblem(t, res); res.StatusCode != http.StatusUnprocessableEntity || p.Detail == nil || *p.Detail == "" {
		t.Errorf("POST with link cards off = %d %+v, want a 422 that says why", res.StatusCode, p)
	}
	if len(f.requested) != 0 {
		t.Errorf("asked for %v", f.requested)
	}

	without := newAuthEnv(t, func(o *clientapi.Options) {
		o.Permissions = fakePermissions{userOf(aliceAccountID): identity.AllPermissions()}
	})
	without.auth.tokens["admin"] = bearer("admin", aliceAccountID)
	if res := without.admin(t, http.MethodGet, linkCardPath(linkCardURL), "admin", nil); res.StatusCode != http.StatusNotFound {
		t.Errorf("GET without the service = %d, want 404", res.StatusCode)
	}
	if res := without.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", refetchLinkCardBody); res.StatusCode != http.StatusNotFound {
		t.Errorf("POST without the service = %d, want 404", res.StatusCode)
	}
}

// TestLinkCardOfAURL checks how a record reads over HTTP: what is missing is omitted, and each state
// and failure of a refetch has its fields.
func TestLinkCardOfAURL(t *testing.T) {
	e, f := newLinkCardsEnv(t)
	get := func() clientapi.AdminLinkCard {
		t.Helper()
		res := e.admin(t, http.MethodGet, linkCardPath(linkCardURL), "admin", nil)
		got := decodeJSON[clientapi.AdminLinkCard](t, res)
		if res.StatusCode != http.StatusOK || got.Url != linkCardURL || res.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("GET = %d %+v (%s)", res.StatusCode, got, res.Header.Get("Cache-Control"))
		}
		return got
	}
	if got := get(); got.Card != nil || got.FetchedAt != nil || got.Refetch != nil {
		t.Errorf("a URL without a card = %+v, want the URL alone", got)
	}

	res := e.sendJSON(t, http.MethodPost, refetchLinkCardPath, "admin", refetchLinkCardBody)
	queued := decodeJSON[clientapi.AdminLinkCard](t, res)
	if r := queued.Refetch; res.StatusCode != http.StatusAccepted || queued.Url != linkCardURL || r == nil || r.State != "waiting" || !r.RequestedAt.Equal(adminNow) ||
		r.FinishedAt != nil || r.RetryAt != nil || r.Failure != nil || r.HttpStatus != nil || res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("POST = %d %+v (%s)", res.StatusCode, queued, res.Header.Get("Cache-Control"))
	}

	fetched, later := adminNow.Add(-time.Hour), adminNow.Add(time.Minute)
	f.record.Card = &appcontent.LinkCardView{Card: content.LinkCard{URL: linkCardURL, CardURL: linkCardURL, Title: "News", SiteName: "news.example", FetchedAt: fetched}}
	f.record.Refetch = &appcontent.LinkCardRefetch{State: appcontent.LinkCardRefetchWaiting, RequestedAt: adminNow, RetryAt: &later}
	if got := get(); got.Card == nil || got.Card.Title != "News" || got.Card.LinkUrl != linkCardURL || got.FetchedAt == nil || !got.FetchedAt.Equal(fetched) ||
		got.Refetch == nil || got.Refetch.RetryAt == nil || !got.Refetch.RetryAt.Equal(later) {
		t.Errorf("a card whose refetch is held back = %+v", got)
	}
	f.record.Refetch = &appcontent.LinkCardRefetch{State: appcontent.LinkCardRefetchSucceeded, RequestedAt: adminNow, FinishedAt: &later}
	if r := get().Refetch; r == nil || r.State != "succeeded" || r.FinishedAt == nil || !r.FinishedAt.Equal(later) || r.Failure != nil {
		t.Errorf("a refetch that succeeded = %+v", r)
	}
	for _, failure := range []appcontent.LinkCardRefetchFailure{
		appcontent.LinkCardRefetchUnreachable, appcontent.LinkCardRefetchHTTPStatus, appcontent.LinkCardRefetchUnreadable, appcontent.LinkCardRefetchNoTitle,
		appcontent.LinkCardRefetchRobotsTxt, appcontent.LinkCardRefetchRobotsTxtUnreadable, appcontent.LinkCardRefetchDomainRule,
		appcontent.LinkCardRefetchDomainSuspended, appcontent.LinkCardRefetchHeldBack, appcontent.LinkCardRefetchInternal,
	} {
		status := 0
		if failure == appcontent.LinkCardRefetchHTTPStatus {
			status = http.StatusNotFound
		}
		f.record.Refetch = &appcontent.LinkCardRefetch{State: appcontent.LinkCardRefetchFailed, RequestedAt: adminNow, FinishedAt: &later, Failure: failure, HTTPStatus: status}
		r := get().Refetch
		if r == nil || r.State != "failed" || r.Failure == nil || string(*r.Failure) != string(failure) || (r.HttpStatus != nil) != (status != 0) ||
			(r.HttpStatus != nil && int(*r.HttpStatus) != status) {
			t.Errorf("a refetch that failed for %s = %+v", failure, r)
		}
	}
}
