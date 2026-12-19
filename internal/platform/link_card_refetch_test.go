// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/instance"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	domainidentity "github.com/mycroblog/my/internal/domain/identity"
	domaininstance "github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// cardRefetchEnv is a real App whose jobs run when the test says so, by a clock that it moves.
type cardRefetchEnv struct {
	*statusesClient
	web   *pageWeb
	clock *testkit.Clock
}

// newCardRefetchEnv serves pages to the App, or lets it use its real HTTPClient when pages is nil.
func newCardRefetchEnv(t *testing.T, pages map[string]webPage, logger *slog.Logger, users ...string) *cardRefetchEnv {
	t.Helper()
	e := &cardRefetchEnv{clock: testkit.NewClock(time.Now())}
	opts := platform.AppOptions{Clock: e.clock, Logger: logger}
	if pages != nil {
		e.web = &pageWeb{hits: map[string]int{}, pages: pages}
		opts.HTTPClient = e.web
	}
	e.statusesClient = newStatusesClientWith(t, nil, opts, users...)
	return e
}

func (e *cardRefetchEnv) set(u string, p webPage) {
	e.web.mu.Lock()
	defer e.web.mu.Unlock()
	e.web.pages[u] = p
}

// settle runs the jobs of the posts, moving the clock past the limits of their hosts.
func (e *cardRefetchEnv) settle() {
	e.t.Helper()
	for range 6 {
		if _, err := e.app.Runner.Drain(e.t.Context()); err != nil {
			e.t.Fatal(err)
		}
		e.clock.Advance(2 * time.Second)
	}
}

// card reads the card of u as user, which must answer status.
func (e *cardRefetchEnv) card(user, u string, status int) clientapi.AdminLinkCard {
	e.t.Helper()
	var got clientapi.AdminLinkCard
	if res := e.do(user, http.MethodGet, "/admin/link_cards?url="+url.QueryEscape(u), nil, &got); res.StatusCode != status {
		e.t.Errorf("GET of %s as %s = %d, want %d", u, user, res.StatusCode, status)
	}
	return got
}

// refetch asks for the refetch of u as user, which must answer status.
func (e *cardRefetchEnv) refetch(user, u string, status int) clientapi.AdminLinkCard {
	e.t.Helper()
	var got clientapi.AdminLinkCard
	res := e.do(user, http.MethodPost, "/admin/link_cards/refetch", map[string]any{"url": u}, &got)
	if res.StatusCode != status {
		e.t.Errorf("POST of %s as %s = %d, want %d", u, user, res.StatusCode, status)
	}
	if status == http.StatusAccepted && (got.Url != u || got.Refetch == nil || got.Refetch.State != "waiting") {
		e.t.Errorf("POST of %s = %+v, want it waiting", u, got)
	}
	return got
}

// ended runs the jobs until the refetch of u ends, and returns the card then.
func (e *cardRefetchEnv) ended(u string) clientapi.AdminLinkCard {
	e.t.Helper()
	for range 50 {
		if _, err := e.app.Runner.Drain(e.t.Context()); err != nil {
			e.t.Fatal(err)
		}
		got := e.card("alice", u, http.StatusOK)
		if got.Refetch == nil || got.Refetch.State != "waiting" {
			return got
		}
		wait := time.Second
		if got.Refetch.RetryAt != nil {
			wait = max(wait, got.Refetch.RetryAt.Sub(e.clock.Now()))
		}
		e.clock.Advance(wait)
	}
	e.t.Fatalf("the refetch of %s does not end", u)
	return clientapi.AdminLinkCard{}
}

// audit returns the entries of refetches, newest first.
func (e *cardRefetchEnv) audit() []clientapi.AdminAuditEntry {
	e.t.Helper()
	var page clientapi.AdminAuditEntryPage
	if res := e.do("alice", http.MethodGet, "/admin/audit_log?action=link_card_refetch_queued", nil, &page); res.StatusCode != http.StatusOK {
		e.t.Fatalf("GET /admin/audit_log = %d", res.StatusCode)
	}
	return page.Items
}

// titleOf returns the title of the card that a status shows, "" for none.
func (e *cardRefetchEnv) titleOf(statusID string) string {
	e.t.Helper()
	var st clientapi.Status
	if res := e.do("alice", http.MethodGet, "/statuses/"+statusID, nil, &st); res.StatusCode != http.StatusOK {
		e.t.Fatalf("GET status = %d", res.StatusCode)
	}
	if st.Card == nil {
		return ""
	}
	return st.Card.Title
}

// TestLinkCardRefetchThroughTheAPI repairs a card from the request to the posts: the old card, the
// refetch that waits, the new card on every post that links the URL, one audit entry per refetch,
// and a failure that keeps the card.
func TestLinkCardRefetchThroughTheAPI(t *testing.T) {
	t.Parallel()
	const link = "https://news.example/a?b=1&c=2"
	e := newCardRefetchEnv(t, map[string]webPage{link: htmlPage(cardPage("Wrong", ""))}, nil, "alice", "bob")
	first := e.post("alice", map[string]any{"text": "read " + link, "visibility": "public"})
	second := e.post("alice", map[string]any{"text": "again " + link, "visibility": "private"})
	e.settle()
	if got := e.card("alice", link, http.StatusOK); got.Card == nil || got.Card.Title != "Wrong" || got.FetchedAt == nil || got.Refetch != nil {
		t.Fatalf("card before = %+v", got)
	}

	e.set(link, htmlPage(cardPage("Right", "")))
	if got := e.refetch("alice", link, http.StatusAccepted); got.Card == nil || got.Card.Title != "Wrong" {
		t.Errorf("card while it waits = %+v", got.Card)
	}
	e.refetch("bob", link, http.StatusAccepted) // the same refetch, not another
	if n := e.web.count(link); n != 1 {
		t.Errorf("%d requests before the job, want the first fetch alone", n)
	}
	got := e.ended(link)
	if got.Refetch == nil || got.Refetch.State != "succeeded" || got.Refetch.FinishedAt == nil || got.Card == nil || got.Card.Title != "Right" {
		t.Errorf("card after = %+v, refetch %+v", got.Card, got.Refetch)
	}
	for _, id := range []string{first.Id, second.Id} {
		if title := e.titleOf(id); title != "Right" {
			t.Errorf("a post shows the card %q, want the new one", title)
		}
	}
	entries := e.audit()
	if len(entries) != 1 {
		t.Fatalf("audit entries = %+v, want one", entries)
	}
	if a := entries[0]; a.ActorKind != "user" || a.ActorAccountId == nil || *a.ActorAccountId != e.ids["alice"] ||
		a.TargetKind != "link_card" || a.TargetId != link || a.TargetLabel != link || !a.TargetExists {
		t.Errorf("audit entry = %+v", a)
	}

	e.set(link, webPage{status: http.StatusGone, contentType: "text/html"})
	e.refetch("bob", link, http.StatusAccepted)
	got = e.ended(link)
	if r := got.Refetch; r == nil || r.State != "failed" || r.Failure == nil || *r.Failure != "http_status" || r.HttpStatus == nil || *r.HttpStatus != http.StatusGone {
		t.Errorf("refetch of a page that is gone = %+v", r)
	}
	if title := e.titleOf(first.Id); got.Card == nil || got.Card.Title != "Right" || title != "Right" {
		t.Errorf("card after the failure = %+v, on the post %q", got.Card, title)
	}
	if entries := e.audit(); len(entries) != 2 || entries[0].ActorAccountId == nil || *entries[0].ActorAccountId != e.ids["bob"] {
		t.Errorf("audit entries = %+v, want another by bob", entries)
	}
}

// TestLinkCardRefetchTakesTheLinksOfPosts checks which URLs are accepted: the link of a post of any
// visibility, and neither that of a deleted post alone, nor another URL, which are not requested.
func TestLinkCardRefetchTakesTheLinksOfPosts(t *testing.T) {
	t.Parallel()
	pages := map[string]webPage{}
	visibilities := []string{"public", "unlisted", "local", "private", "direct"}
	link := func(name string) string { return "https://" + name + ".example/a" }
	for _, name := range append(slices.Clone(visibilities), "deleted", "shared", "unlinked") {
		pages[link(name)] = htmlPage(cardPage("Old", ""))
	}
	e := newCardRefetchEnv(t, pages, nil, "alice")
	posted := map[string]string{}
	for _, v := range visibilities {
		posted[v] = e.post("alice", map[string]any{"text": link(v), "visibility": v}).Id
	}
	deleted := e.post("alice", map[string]any{"text": link("deleted"), "visibility": "public"})
	gone := e.post("alice", map[string]any{"text": link("shared"), "visibility": "public"})
	e.post("alice", map[string]any{"text": link("shared"), "visibility": "public"})
	e.settle()
	for _, id := range []string{deleted.Id, gone.Id} {
		if res := e.do("alice", http.MethodDelete, "/statuses/"+id, nil, nil); res.StatusCode >= 300 {
			t.Fatalf("DELETE status = %d", res.StatusCode)
		}
	}

	hits := map[string]int{}
	refused := []string{link("deleted"), link("unlinked"), link("public") + "?b=1", link("public") + "/"}
	for _, u := range refused {
		hits[u] = e.web.count(u)
		e.card("alice", u, http.StatusNotFound)
		e.refetch("alice", u, http.StatusNotFound)
	}
	e.settle()
	for _, u := range refused {
		if n := e.web.count(u); n != hits[u] {
			t.Errorf("%s was requested %d more times", u, n-hits[u])
		}
	}
	if entries := e.audit(); len(entries) != 0 {
		t.Errorf("audit entries of refused refetches = %+v", entries)
	}

	for _, name := range append(slices.Clone(visibilities), "shared") {
		e.set(link(name), htmlPage(cardPage("New", "")))
		e.refetch("alice", link(name), http.StatusAccepted)
		if got := e.ended(link(name)); got.Card == nil || got.Card.Title != "New" {
			t.Errorf("card of the link of a %s post = %+v", name, got.Card)
		}
		if id, ok := posted[name]; ok && e.titleOf(id) != "New" {
			t.Errorf("the %s post shows the card %q", name, e.titleOf(id))
		}
	}
}

// TestLinkCardRefetchNeedsManageDomains checks the permission and the scopes with real roles and
// tokens, and the setting.
func TestLinkCardRefetchNeedsManageDomains(t *testing.T) {
	t.Parallel()
	const link = "https://news.example/a"
	e := newCardRefetchEnv(t, map[string]webPage{link: htmlPage(cardPage("News", ""))}, nil, "alice", "domains", "settings")
	ctx := t.Context()
	for name, perm := range map[string]domainidentity.Permission{"domains": domainidentity.PermManageDomains, "settings": domainidentity.PermManageSettings} {
		if _, err := e.app.Identity.CreateRole(ctx, identity.CreateRoleInput{Key: name, Position: 50, Permissions: []domainidentity.Permission{perm}}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Identity.GrantRole(ctx, identity.RoleChangeInput{UserID: e.userIDs[name], RoleKey: name}); err != nil {
			t.Fatal(err)
		}
		if _, err := e.app.Identity.RevokeRole(ctx, identity.RoleChangeInput{UserID: e.userIDs[name], RoleKey: domainidentity.RoleAdmin}); err != nil {
			t.Fatal(err)
		}
	}
	e.post("alice", map[string]any{"text": link, "visibility": "public"})
	e.settle()

	const read, write = "admin:read", "admin:write" // alice, with a token of the scope alone
	for _, scope := range []string{read, write} {
		e.tokens[scope] = issueTokens(t, e.app, e.userIDs["alice"], scope).AccessToken
	}
	e.card("settings", link, http.StatusForbidden)
	e.refetch("settings", link, http.StatusForbidden)
	e.card("", link, http.StatusUnauthorized)
	e.refetch("", link, http.StatusUnauthorized)
	e.refetch(read, link, http.StatusForbidden)
	e.card(write, link, http.StatusForbidden)
	if entries := e.audit(); len(entries) != 0 {
		t.Errorf("audit entries of refused refetches = %+v", entries)
	}

	e.card("domains", link, http.StatusOK)
	e.refetch("domains", link, http.StatusAccepted)
	e.ended(link)
	e.card(read, link, http.StatusOK)
	e.refetch(write, link, http.StatusAccepted)
	e.ended(link)

	if _, err := e.app.Instance.SetSetting(ctx, instance.SetSettingInput{Key: domaininstance.SettingLinkCards, Value: "false"}); err != nil {
		t.Fatal(err)
	}
	before := e.web.count(link)
	e.refetch("domains", link, http.StatusUnprocessableEntity)
	e.settle()
	if n := e.web.count(link); n != before || len(e.audit()) != 2 {
		t.Errorf("with link cards off: %d requests, audit entries %+v", n-before, e.audit())
	}
}

// TestLinkCardRefetchRefusesInternalAddresses checks that the SSRF guard holds for a refetch: a link
// to a server on the loopback address is not requested, and counts as unreachable.
func TestLinkCardRefetchRefusesInternalAddresses(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(srv.Close)
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	e := newCardRefetchEnv(t, nil, nil, "alice")
	for _, link := range []string{srv.URL + "/admin", "http://127.0.0.1" + port + "/admin"} {
		e.post("alice", map[string]any{"text": "see " + link, "visibility": "public"})
		e.refetch("alice", link, http.StatusAccepted)
		if r := e.ended(link).Refetch; r == nil || r.State != "failed" || r.Failure == nil || *r.Failure != "unreachable" {
			t.Errorf("refetch of %s = %+v, want it unreachable", link, r)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Errorf("the internal server got %d requests", n)
	}
}

// TestLinkCardRefetchOfALongURL checks a URL longer than the label of an audit entry.
func TestLinkCardRefetchOfALongURL(t *testing.T) {
	t.Parallel()
	link := "https://news.example/" + strings.Repeat("a", 1000)
	e := newCardRefetchEnv(t, map[string]webPage{link: htmlPage(cardPage("Long", ""))}, nil, "alice")
	api := &timelineAPI{app: e.app, h: e.h, spec: e.spec}
	setMax := instance.SetSettingInput{Key: domaininstance.SettingMaxStatusLength, Value: "5000"}
	if _, err := e.app.Instance.SetSetting(t.Context(), setMax); err != nil {
		t.Fatal(err)
	}
	api.post(t, timelineUser{accountID: e.ids["alice"]}, link, domcontent.VisibilityPublic, "en")
	e.refetch("alice", link, http.StatusAccepted)
	if got := e.ended(link); got.Card == nil || got.Card.Title != "Long" {
		t.Errorf("card = %+v", got.Card)
	}
	if entries := e.audit(); len(entries) != 1 || entries[0].TargetId != link || !strings.HasPrefix(link, strings.TrimRight(entries[0].TargetLabel, "…")) {
		t.Errorf("audit entries = %+v, want the URL", entries)
	}
}

// TestLinkCardRefetchReachesTheStreams checks that the streams send the posts that link the URL
// again, with the new card, to the viewers who may see them.
func TestLinkCardRefetchReachesTheStreams(t *testing.T) {
	t.Parallel()
	const link = "https://news.example/a"
	e := newCardRefetchEnv(t, map[string]webPage{link: htmlPage(cardPage("Old", ""))}, nil, "alice", "bob", "carol")
	api := &timelineAPI{app: e.app, h: e.h, spec: e.spec}
	user := func(name string) timelineUser {
		return timelineUser{userID: e.userIDs[name], accountID: e.ids[name], token: e.tokens[name]}
	}
	alice, bob, carol := user("alice"), user("bob"), user("carol")
	api.follow(t, bob, alice)
	public := api.post(t, alice, "read "+link, domcontent.VisibilityPublic, "en")
	private := api.post(t, alice, "for my followers "+link, domcontent.VisibilityPrivate, "en")
	last := api.post(t, alice, "the last", domcontent.VisibilityPublic, "en")
	e.settle()

	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	ctx, disconnect := context.WithCancel(t.Context())
	defer disconnect()
	streams := map[string]<-chan sseEvent{
		"bob":   openTimelineStream(ctx, t, api, srv, bob, "/streaming"),
		"carol": openTimelineStream(ctx, t, api, srv, carol, "/streaming"),
	}
	api.subscribe(t, len(streams))
	e.set(link, htmlPage(cardPage("New", "")))
	e.refetch("alice", link, http.StatusAccepted)
	e.ended(link)
	if _, err := e.app.Interactions.Favourite(ctx, bob.accountID, last); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{"bob": {public, private}, "carol": {public}} {
		got, statuses := statusUpdates(t, api, name, streams[name], last)
		got = got[:len(got)-1]
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s stream sent status_update of %v, want of %v", name, got, want)
		}
		for _, id := range want {
			if st := statuses[id]; st.Card == nil || st.Card.Title != "New" {
				t.Errorf("%s: status_update of %s has card %+v, want the new one", name, id, st.Card)
			}
		}
	}
}

// TestLinkCardRefetchURLStaysOutOfTheServerLog checks the log of the whole server, the access log
// included, for the query of a URL that is read and fetched again with success.
func TestLinkCardRefetchURLStaysOutOfTheServerLog(t *testing.T) {
	t.Parallel()
	const link = "https://news.example/a?token=s3cret"
	logs := &syncBuffer{}
	e := newCardRefetchEnv(t, map[string]webPage{link: htmlPage(cardPage("News", ""))}, platform.NewLogger(logs, slog.LevelInfo), "alice")
	e.post("alice", map[string]any{"text": link, "visibility": "public"})
	e.settle()
	e.refetch("alice", link, http.StatusAccepted)
	if got := e.ended(link); got.Refetch == nil || got.Refetch.State != "succeeded" {
		t.Errorf("refetch = %+v", got.Refetch)
	}
	if !strings.Contains(logs.String(), "/admin/link_cards") {
		t.Error("the log has no line of the requests, so this test shows nothing")
	}
	for line := range strings.Lines(logs.String()) {
		if strings.Contains(line, "s3cret") {
			t.Errorf("the log has the query of the URL: %s", line)
		}
	}
}
