// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"net/http"
	"slices"
	"testing"

	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	domaininstance "github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

// closedSites returns, for each host, a page at / titled by the host with an image at /a.png, and a
// robots.txt that refuses both.
func closedSites(hosts ...string) map[string]webPage {
	png := testkit.FixturePNG(64, 48, false)
	pages := map[string]webPage{}
	for _, h := range hosts {
		pages["https://"+h+"/robots.txt"] = webPage{http.StatusOK, "text/plain", []byte("User-agent: *\nDisallow: /\n")}
		pages["https://"+h+"/"] = htmlPage(cardPage(h, "/a.png"))
		pages["https://"+h+"/a.png"] = webPage{http.StatusOK, "image/png", png}
	}
	return pages
}

// TestLinkCardRuleIgnoresRobots checks ignore_robots_txt with the real rules and stores: it covers
// the domain and its subdomains, a URL refused before gets its card the next time a post needs it,
// another domain is obeyed, and so is the domain again when the rule goes.
func TestLinkCardRuleIgnoresRobots(t *testing.T) {
	t.Parallel()
	e := newLinkCardRulesEnv(t, closedSites("open.example", "www.open.example", "new.open.example", "other.example", "notopen.example"), nil)
	refused := e.post("https://www.open.example/")
	if card := e.read(refused); card != nil {
		t.Fatalf("card that robots.txt refuses = %+v", card)
	}

	e.rule("open.example", domaininstance.LinkCardIgnoreRobotsTxt)
	if card := e.read(e.post("https://www.open.example/")); card == nil || card.Image == nil {
		t.Errorf("card of a URL refused before the rule = %+v, want it with its image", card)
	}
	if n := e.web.count("https://www.open.example/robots.txt"); n != 1 {
		t.Errorf("robots.txt fetched %d times, want only before the rule", n)
	}
	kept := e.post("https://open.example/")
	if card := e.read(kept); card == nil || card.Image == nil || e.web.count("https://open.example/robots.txt") != 0 {
		t.Errorf("card of the domain = %+v after %d reads of its robots.txt", card, e.web.count("https://open.example/robots.txt"))
	}
	for _, host := range []string{"other.example", "notopen.example"} {
		if card := e.read(e.post("https://" + host + "/")); card != nil || e.web.count("https://"+host+"/") != 0 {
			t.Errorf("card of %s, which the rule does not cover = %+v", host, card)
		}
	}

	e.remove("open.example")
	if card := e.read(kept); card == nil {
		t.Error("removing the rule hid a card that is kept")
	}
	if card := e.read(e.post("https://new.open.example/")); card != nil || e.web.count("https://new.open.example/") != 0 {
		t.Errorf("card after the rule = %+v, want robots.txt obeyed", card)
	}
}

// TestLinkCardRuleIgnoresRobotsUnderStricterRules checks ignore_robots_txt beside the rules and the
// domain actions that stop a fetch, on a parent, on a subdomain, and on the domain itself: they win.
func TestLinkCardRuleIgnoresRobotsUnderStricterRules(t *testing.T) {
	t.Parallel()
	e := newLinkCardRulesEnv(t, closedSites(
		"a.stopped.example", "a.imageless.example", "mixed.example", "stop.mixed.example", "images.mixed.example",
		"replaced.example", "suspended.example", "rejected.example",
	), nil)
	ignore := domaininstance.LinkCardIgnoreRobotsTxt
	e.rule("stopped.example", domaininstance.LinkCardNoFetch)
	e.rule("a.stopped.example", ignore)
	e.rule("imageless.example", domaininstance.LinkCardNoImages)
	e.rule("a.imageless.example", ignore)
	e.rule("mixed.example", ignore)
	e.rule("stop.mixed.example", domaininstance.LinkCardNoFetch)
	e.rule("images.mixed.example", domaininstance.LinkCardNoImages)
	e.rule("replaced.example", ignore)
	e.rule("suspended.example", ignore)
	e.rule("rejected.example", ignore)
	for d, kind := range map[string]moderation.DomainActionKind{"suspended.example": moderation.DomainSuspend, "rejected.example": moderation.DomainRejectMedia} {
		if _, err := e.c.app.Moderation.IssueDomainAction(t.Context(), appmoderation.DomainActionInput{Domain: d, Kind: kind}); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		host        string
		card, image bool
	}{
		{"a.stopped.example", false, false},
		{"a.imageless.example", true, false},
		{"mixed.example", true, true},
		{"stop.mixed.example", false, false},
		{"images.mixed.example", true, false},
		{"suspended.example", false, false},
		{"rejected.example", true, false},
	} {
		origin := "https://" + tc.host
		card := e.read(e.post(origin + "/"))
		if (card != nil) != tc.card || (card != nil && card.Image != nil) != tc.image {
			t.Errorf("card of %s = %+v, want a card %v, an image %v", tc.host, card, tc.card, tc.image)
		}
		if page, image := e.web.count(origin+"/") != 0, e.web.count(origin+"/a.png") != 0; page != tc.card || image != tc.image {
			t.Errorf("requests of %s: page %v, image %v; want %v, %v", tc.host, page, image, tc.card, tc.image)
		}
		if n := e.web.count(origin + "/robots.txt"); n != 0 {
			t.Errorf("robots.txt of %s fetched %d times, want never", tc.host, n)
		}
	}

	// A domain has one rule, so no_fetch on it takes the place of the mode.
	e.rule("replaced.example", domaininstance.LinkCardNoFetch)
	if card := e.read(e.post("https://replaced.example/")); card != nil || e.web.count("https://replaced.example/") != 0 {
		t.Errorf("card after no_fetch replaced the mode = %+v", card)
	}
}

// TestLinkCardRuleIgnoresRobotsThroughTheAPI sets, lists, and removes the mode through the admin API
// and reads the entries of the audit log that each change left.
func TestLinkCardRuleIgnoresRobotsThroughTheAPI(t *testing.T) {
	t.Parallel()
	c := newStatusesClient(t, "alice")
	const path = "/admin/link_card_domains/open.example"
	var rule clientapi.LinkCardDomainRule
	if res := c.do("alice", http.MethodPut, path, map[string]any{"mode": "ignore_robots_txt", "note": "Agreed by mail"}, &rule); res.StatusCode != http.StatusOK ||
		rule.Domain != "open.example" || rule.Mode != clientapi.LinkCardDomainModeIgnoreRobotsTxt || rule.Note != "Agreed by mail" {
		t.Fatalf("PUT = %d %+v", res.StatusCode, rule)
	}
	var list clientapi.LinkCardDomainRuleList
	if res := c.do("alice", http.MethodGet, "/admin/link_card_domains", nil, &list); res.StatusCode != http.StatusOK || len(list.Items) != 1 ||
		list.Items[0].Domain != "open.example" || list.Items[0].Mode != clientapi.LinkCardDomainModeIgnoreRobotsTxt || list.Items[0].Note != "Agreed by mail" {
		t.Errorf("GET = %d %+v", res.StatusCode, list)
	}
	if got, err := c.app.Instance.LinkCardCrawl(t.Context(), "www.open.example"); err != nil || got != (domaininstance.LinkCardCrawl{IgnoreRobotsTxt: true}) {
		t.Errorf("LinkCardCrawl of a subdomain = %+v, %v", got, err)
	}
	if res := c.do("alice", http.MethodDelete, path, nil, nil); res.StatusCode != http.StatusNoContent {
		t.Errorf("DELETE = %d", res.StatusCode)
	}
	list = clientapi.LinkCardDomainRuleList{}
	if res := c.do("alice", http.MethodGet, "/admin/link_card_domains", nil, &list); res.StatusCode != http.StatusOK || len(list.Items) != 0 {
		t.Errorf("GET after the removal = %d %+v", res.StatusCode, list)
	}

	var page clientapi.AdminAuditEntryPage
	if res := c.do("alice", http.MethodGet, "/admin/audit_log?target_kind=link_card_domain&target_id=open.example", nil, &page); res.StatusCode != http.StatusOK {
		t.Fatalf("GET audit log = %d", res.StatusCode)
	}
	var actions []string
	for _, entry := range page.Items {
		actions = append(actions, string(entry.Action))
	}
	if want := []string{string(moderation.AuditLinkCardDomainRuleRemoved), string(moderation.AuditLinkCardDomainRobotsIgnored)}; !slices.Equal(actions, want) {
		t.Errorf("audit log, newest first = %v, want %v", actions, want)
	}
	entries, err := c.app.Moderation.AuditLog(t.Context(), appmoderation.AuditQuery{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.TargetKind == moderation.AuditTargetLinkCardDomain && entry.ActorUserID != c.userIDs["alice"] {
			t.Errorf("entry = %+v, want alice as its actor", entry)
		}
	}
}
