// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
)

// setAttributionDomains replaces the attribution domains of user and returns the answer: the
// account, or the problem when it is refused.
func (c *statusesClient) setAttributionDomains(user string, domains ...string) (int, clientapi.CredentialAccount, clientapi.Problem) {
	c.t.Helper()
	if domains == nil {
		domains = []string{}
	}
	var me clientapi.CredentialAccount
	var p clientapi.Problem
	res := c.do(user, http.MethodPatch, "/accounts/update_credentials", map[string]any{"attribution_domains": domains}, &me)
	if res.StatusCode >= 300 {
		if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
			c.t.Fatal(err)
		}
	}
	return res.StatusCode, me, p
}

// TestAttributionDomainsThroughTheAPI sets, reads, and removes the attribution domains of a user
// on the assembled server (FEP-2345), with the hosts that the federation module accepts, and checks
// that the actor document follows them.
func TestAttributionDomainsThroughTheAPI(t *testing.T) {
	t.Parallel()
	c := newStatusesClient(t, "alice")
	check := func(when string, want []string) {
		t.Helper()
		var me clientapi.CredentialAccount
		if res := c.do("alice", http.MethodGet, "/accounts/verify_credentials", nil, &me); res.StatusCode != http.StatusOK ||
			me.AttributionDomains == nil || !slices.Equal(me.AttributionDomains, want) {
			t.Errorf("%s: verify_credentials = %d with %#v, want %q", when, res.StatusCode, me.AttributionDomains, want)
		}
		req := httptest.NewRequest(http.MethodGet, "https://example.test/ap/actors/"+c.ids["alice"], nil)
		req.Header.Set("Accept", "application/activity+json")
		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, req)
		var actor struct {
			AttributionDomains []string `json:"attributionDomains"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &actor); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: GET actor = %d %s (%v)", when, rec.Code, rec.Body, err)
		}
		if !slices.Equal(actor.AttributionDomains, want) {
			t.Errorf("%s: attributionDomains of the actor = %q, want %q", when, actor.AttributionDomains, want)
		}
	}
	check("at first", nil)

	want := []string{"blog.example", "xn--bcher-kva.example", "xn--r8jz45g.example", "news.example"}
	code, me, p := c.setAttributionDomains("alice",
		" https://Blog.Example:8443/posts?a=b#c ", "Bücher.example", "http://例え.example/", "*.news.example", "BLOG.example", "xn--bcher-kva.example")
	if code != http.StatusOK || !slices.Equal(me.AttributionDomains, want) {
		t.Fatalf("set = %d with %q (%+v), want %q", code, me.AttributionDomains, p, want)
	}
	check("after setting", want)
	if res := c.do("alice", http.MethodPatch, "/accounts/update_credentials", map[string]any{"display_name": "Alice A."}, nil); res.StatusCode != http.StatusOK {
		t.Fatalf("rename = %d", res.StatusCode)
	}
	check("after another change", want)

	for _, bad := range []string{
		"", "   ", "https://", "localhost", "192.0.2.1", "https://192.0.2.1:8080/", "[2001:db8::1]", "2001:db8::1", "not a domain.example",
	} {
		code, _, p := c.setAttributionDomains("alice", "other.example", bad)
		if code != http.StatusUnprocessableEntity || deref(p.Field) != "attribution_domains[1]" || !strings.Contains(deref(p.Detail), strings.TrimSpace(bad)) {
			t.Errorf("entry %q = %d, field %q, detail %q; want 422 that names the entry", bad, code, deref(p.Field), deref(p.Detail))
		}
	}
	many := make([]string, 101)
	for i := range many {
		many[i] = fmt.Sprintf("site%d.example", i)
	}
	if code, _, p := c.setAttributionDomains("alice", many...); code != http.StatusUnprocessableEntity || deref(p.Field) != "attribution_domains" {
		t.Errorf("101 domains = %d, field %q; want 422 on attribution_domains", code, deref(p.Field))
	}
	check("after refusals", want)

	if code, me, _ := c.setAttributionDomains("alice"); code != http.StatusOK || me.AttributionDomains == nil || len(me.AttributionDomains) != 0 {
		t.Errorf("clear = %d with %#v, want []", code, me.AttributionDomains)
	}
	check("after clearing", nil)
}

// creatorPage is a page that names creator as its fediverse:creator.
func creatorPage(creator string) webPage {
	return htmlPage([]byte(`<html><head><meta property="og:title" content="A post">
<meta name="fediverse:creator" content="` + creator + `"></head></html>`))
}

// cardAuthor posts link as alice, fetches its card, and returns the ID of the card's author, ""
// when it has none.
func (c *statusesClient) cardAuthor(link string) string {
	c.t.Helper()
	st := c.post("alice", map[string]any{"text": link, "visibility": "public"})
	fetchLinkCard(c.t, c.app, st.Id)
	var got clientapi.Status
	if res := c.do("alice", http.MethodGet, "/statuses/"+st.Id, nil, &got); res.StatusCode != http.StatusOK || got.Card == nil {
		c.t.Fatalf("status linking %s = %d, card %+v", link, res.StatusCode, got.Card)
	}
	if got.Card.Author == nil {
		return ""
	}
	return got.Card.Author.Id
}

// TestLinkCardCreatorOfALocalAccount checks that a page that names a local account as its
// fediverse:creator shows it as the card's author on a domain that the account lists or a subdomain
// of it and nowhere else (ADR-0062 §5), and that the server sends itself no request for it.
func TestLinkCardCreatorOfALocalAccount(t *testing.T) {
	t.Parallel()
	const alice, bob, nobody = "@alice@example.test", "@bob@example.test", "@nobody@example.test"
	tests := []struct {
		link, creator, author string
	}{
		{"https://blog.example/post", alice, "alice"},
		{"https://www.blog.example/post", alice, "alice"},
		{"https://a.b.blog.example/post", alice, "alice"},
		{"https://notblog.example/post", alice, ""}, // only looks like it
		{"https://blog.example.evil.test/post", alice, ""},
		{"https://other.example/post", alice, ""},
		{"https://blog.example/bob", bob, ""}, // lists no domain
		{"https://blog.example/nobody", nobody, ""},
	}
	web := &pageWeb{hits: map[string]int{}, pages: map[string]webPage{}}
	for _, tt := range tests {
		web.pages[tt.link] = creatorPage(tt.creator)
	}
	c := newStatusesClientWith(t, nil, platform.AppOptions{HTTPClient: web}, "alice", "bob")
	if code, _, p := c.setAttributionDomains("alice", "blog.example"); code != http.StatusOK {
		t.Fatalf("set = %d %+v", code, p)
	}
	for _, tt := range tests {
		if got := c.cardAuthor(tt.link); got != c.ids[tt.author] {
			t.Errorf("author of the card of %s, which names %s = %q, want %q (%s)", tt.link, tt.creator, got, c.ids[tt.author], tt.author)
		}
	}
	web.mu.Lock()
	defer web.mu.Unlock()
	for u := range web.hits {
		if strings.HasPrefix(u, "https://example.test/") {
			t.Errorf("the server requested %s from itself", u)
		}
	}
}

// TestLinkCardCreatorOnTheAccountDomain checks that a server whose account domain is not its host
// verifies the handles of its accounts on both.
func TestLinkCardCreatorOnTheAccountDomain(t *testing.T) {
	t.Parallel()
	creators := map[string]string{
		"https://blog.example/domain": "@alice@accounts.test", "https://blog.example/host": "@alice@example.test", "https://blog.example/case": "@Alice@Accounts.Test",
	}
	web := &pageWeb{hits: map[string]int{}, pages: map[string]webPage{}}
	for link, creator := range creators {
		web.pages[link] = creatorPage(creator)
	}
	c := newStatusesClientWith(t, map[string]string{"MY_ACCOUNT_DOMAIN": "accounts.test"}, platform.AppOptions{HTTPClient: web}, "alice")
	if got := c.app.Config.AccountDomain; got != "accounts.test" {
		t.Fatalf("account domain = %q", got)
	}
	if code, _, p := c.setAttributionDomains("alice", "blog.example"); code != http.StatusOK {
		t.Fatalf("set = %d %+v", code, p)
	}
	for link, creator := range creators {
		if got := c.cardAuthor(link); got != c.ids["alice"] {
			t.Errorf("author of the card of a page by %s = %q, want alice", creator, got)
		}
	}
}
