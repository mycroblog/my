// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	domain "github.com/mycroblog/my/internal/domain/content"
)

// ignoring makes the rules ignore the robots.txt of exactly these hosts.
func (e *robotsCardsEnv) ignoring(hosts ...string) {
	e.domain.ignored = map[string]bool{}
	for _, h := range hosts {
		e.domain.ignored[h] = true
	}
}

// image makes u a small image.
func (e *robotsCardsEnv) image(u string) {
	e.t.Helper()
	e.web.pages[u] = robotsResponse{status: http.StatusOK, contentType: "image/png", body: robotsPNG(e.t)}
}

// remember replaces what the failure memory of the only URL that failed says.
func (e *robotsCardsEnv) remember(value string) {
	e.t.Helper()
	e.kv.mu.Lock()
	defer e.kv.mu.Unlock()
	n := 0
	for name, entry := range e.kv.entries {
		if strings.HasPrefix(name, content.LinkCardFailureNamespace+"/") {
			entry.value = []byte(value)
			e.kv.entries[name] = entry
			n++
		}
	}
	if n != 1 {
		e.t.Fatalf("%d failures remembered, want 1", n)
	}
}

// TestLinkCardRobotsIgnoredByDomain checks that the page and its image are fetched from a host with
// the mode without its robots.txt, neither from the web nor from what is kept, as the same crawler
// and within the limits of the host, and that another host is still obeyed.
func TestLinkCardRobotsIgnoredByDomain(t *testing.T) {
	t.Parallel()
	const image = robotsOrigin + "/a.png"
	e := newRobotsCardsEnv(t)
	e.page(robotsPage, "Page", image)
	e.image(image)
	e.robots(robotsOrigin, robotsDisallowAll)
	e.page(hostAFirst, "A", "")
	e.robots(hostA, robotsDisallowAll)
	e.ignoring("site.example")

	// What is kept of the file is not read either: a store that cannot answer it changes nothing.
	e.kv.setGetErr(content.LinkCardRobotsNamespace, errors.New("read the kept rules"))
	e.fetch(robotsPage)
	if c, ok := e.repo.card(robotsPage); !ok || c.Title != "Page" || c.ImageMediaID == "" {
		t.Errorf("card = %+v, %v; want one with its image", c, ok)
	}
	if n := e.web.count(robotsFile); n != 0 {
		t.Errorf("robots.txt fetched %d times, want never", n)
	}
	for _, u := range []string{robotsPage, image} {
		if req := e.web.request(u); req == nil || req.Agent != kernel.HTTPAgentLinkCard {
			t.Errorf("request of %s = %+v, want the crawler's", u, req)
		}
	}
	e.page(robotsOrigin+"/b", "B", "")
	e.wantPostponed(robotsOrigin+"/b", "site.example", content.LinkCardHostInterval)

	e.kv.setGetErr(content.LinkCardRobotsNamespace, nil)
	e.fetch(hostAFirst)
	if _, ok := e.repo.card(hostAFirst); ok || e.web.count(hostAFirst) != 0 || e.web.count(hostA+"/robots.txt") != 1 {
		t.Errorf("a host without the mode: card %v, requests %v", ok, e.web.hits())
	}
}

// TestLinkCardRobotsIgnoredByDomainRedirects checks a page behind two redirects whose three hosts
// all refuse the crawler: the fetch goes as far as the mode covers, each step by its own host.
func TestLinkCardRobotsIgnoredByDomainRedirects(t *testing.T) {
	t.Parallel()
	const first, middle, last = "https://first.example", "https://middle.example", "https://last.example"
	for _, tc := range []struct {
		name    string
		ignored []string
		refused string // the host whose file stops the fetch, "" for a card
	}{
		{"none", nil, "first.example"},
		{"all but the first", []string{"middle.example", "last.example"}, "first.example"},
		{"only the first", []string{"first.example"}, "middle.example"},
		{"all but the middle", []string{"first.example", "last.example"}, "middle.example"},
		{"all but the last", []string{"first.example", "middle.example"}, "last.example"},
		{"all", []string{"first.example", "middle.example", "last.example"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newRobotsCardsEnv(t)
			e.page(last+"/p", "Last", "")
			e.web.redirects[first+"/p"] = middle + "/p"
			e.web.redirects[middle+"/p"] = last + "/p"
			for _, origin := range []string{first, middle, last} {
				e.robots(origin, robotsDisallowAll)
			}
			e.ignoring(tc.ignored...)
			e.fetch(first + "/p")

			if _, ok := e.repo.card(first + "/p"); ok != (tc.refused == "") {
				t.Errorf("card = %v, refused by %q", ok, tc.refused)
			}
			want := ""
			if tc.refused != "" {
				want = "robots:" + tc.refused
			}
			if got := e.kv.value(content.LinkCardFailureNamespace, ""); got != want {
				t.Errorf("failure memory = %q, want %q", got, want)
			}
			reached := true
			for _, origin := range []string{first, middle, last} {
				host := strings.TrimPrefix(origin, "https://")
				stops := host == tc.refused
				files := 0
				if stops {
					files = 1
				}
				if got := e.web.count(origin + "/robots.txt"); got != files {
					t.Errorf("robots.txt of %s fetched %d times, want %d", host, got, files)
				}
				reached = reached && !stops
				if got := e.web.count(origin+"/p") != 0; got != reached {
					t.Errorf("requested %s = %v, want %v", host, got, reached)
				}
			}
		})
	}
}

// TestLinkCardRobotsIgnoredByDomainImage checks that the image, and each redirect of it, is judged
// by its own host, not by that of the page.
func TestLinkCardRobotsIgnoredByDomainImage(t *testing.T) {
	t.Parallel()
	const link, final = "https://images.example/a.png", "https://cdn.example/a.png"
	for _, tc := range []struct {
		name    string
		ignored []string
		card    bool
		image   bool
	}{
		{"only the page's host", []string{"site.example"}, true, false},
		{"only the image's hosts", []string{"images.example", "cdn.example"}, false, false},
		{"all but the image's redirect", []string{"site.example", "images.example"}, true, false},
		{"all but the image's URL", []string{"site.example", "cdn.example"}, true, false},
		{"all", []string{"site.example", "images.example", "cdn.example"}, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newRobotsCardsEnv(t)
			e.page(robotsPage, "Page", link)
			e.web.redirects[link] = final
			e.image(final)
			for _, origin := range []string{robotsOrigin, "https://images.example", "https://cdn.example"} {
				e.robots(origin, robotsDisallowAll)
			}
			e.ignoring(tc.ignored...)
			e.fetch(robotsPage)
			c, ok := e.repo.card(robotsPage)
			if ok != tc.card || (c.ImageMediaID != "") != tc.image {
				t.Errorf("card = %+v, %v; want a card %v, an image %v", c, ok, tc.card, tc.image)
			}
			if got := e.web.count(final) != 0; got != tc.image {
				t.Errorf("requested the image = %v, want %v", got, tc.image)
			}
			for _, host := range tc.ignored {
				if n := e.web.count("https://" + host + "/robots.txt"); n != 0 {
					t.Errorf("robots.txt of %s fetched %d times, want never", host, n)
				}
			}
		})
	}
}

// TestLinkCardRobotsIgnoredByDomainKeepsTheOtherRefusals checks that the mode lifts neither a rule
// that stops the fetch, on the host or on a redirect's, nor the directives of the page.
func TestLinkCardRobotsIgnoredByDomainKeepsTheOtherRefusals(t *testing.T) {
	t.Parallel()
	e := newRobotsCardsEnv(t)
	e.ignoring("site.example", "stopped.example")
	e.domain.refused["stopped.example"] = true
	e.page("https://stopped.example/a", "Stopped", "")
	e.web.redirects[robotsPage] = "https://stopped.example/a"
	e.fetch("https://stopped.example/a")
	e.fetch(robotsPage)
	if n := e.web.count("https://stopped.example/a"); n != 0 || len(e.repo.cards) != 0 {
		t.Errorf("%d requests of a stopped host, cards %+v", n, e.repo.cards)
	}
	e.wantNoFailureMemory()

	const quiet = robotsOrigin + "/quiet"
	e.image(robotsOrigin + "/a.png")
	e.web.pages[quiet] = robotsResponse{
		status: http.StatusOK, contentType: "text/html", header: http.Header{"X-Robots-Tag": {"nosnippet"}},
		body: `<head><title>T</title><meta name="description" content="words"><meta property="og:image" content="/a.png"><meta name="robots" content="noimageindex"></head>`,
	}
	e.fetch(quiet)
	if c, ok := e.repo.card(quiet); !ok || c.Title != "T" || c.Description != "" || c.ImageMediaID != "" || e.web.count(robotsOrigin+"/a.png") != 0 {
		t.Errorf("card of a page with directives = %+v, %v", c, ok)
	}
}

// TestLinkCardRobotsIgnoredByDomainFailureMemory checks which remembered failures hold once the mode
// applies: not the refusal by the robots.txt of a host that it covers, but every other.
func TestLinkCardRobotsIgnoredByDomainFailureMemory(t *testing.T) {
	t.Parallel()
	const short, final = "https://short.example/x", "https://final.example/page"
	for _, tc := range []struct {
		name string
		// remembered is what the memory says, "" for what the refusal left.
		remembered, ignored string
		released            bool
	}{
		{"the host that refused", "", "final.example", true},
		{"the URL's host, when a redirect refused", "", "short.example", false},
		{"another host", "", "other.example", false},
		{"its own host that refused", "robots:short.example", "short.example", true},
		{"an older refusal and the URL's host", "robots", "short.example", true},
		{"an older refusal and the redirect's host", "robots", "final.example", false},
		{"another failure and the URL's host", "1", "short.example", false},
		{"another failure and the redirect's host", "1", "final.example", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newRobotsCardsEnv(t)
			e.page(final, "Moved", "")
			e.web.redirects[short] = final
			e.robots("https://final.example", robotsDisallowAll)
			e.fetch(short)
			if got := e.kv.value(content.LinkCardFailureNamespace, ""); got != "robots:final.example" {
				t.Fatalf("failure memory of the refusal = %q", got)
			}
			if tc.remembered != "" {
				e.remember(tc.remembered)
			}
			e.clock.Advance(content.LinkCardHostInterval)
			e.ignoring(tc.ignored)
			before := e.web.count(short)
			e.fetch(short)
			if got := e.web.count(short) > before; got != tc.released {
				t.Errorf("requested again = %v, want %v", got, tc.released)
			}
			// Released, the final URL is still judged by its own host.
			if _, ok := e.repo.card(short); ok != (tc.released && tc.ignored == "final.example") {
				t.Errorf("card = %v", ok)
			}
		})
	}

	t.Run("a page that answered 404", func(t *testing.T) {
		t.Parallel()
		e := newRobotsCardsEnv(t)
		e.fetch(robotsPage)
		e.ignoring("site.example")
		e.page(robotsPage, "Back", "")
		e.fetch(robotsPage)
		if got := e.web.count(robotsPage); got != 1 {
			t.Errorf("the failed page was requested %d times, want once", got)
		}
		if got := e.kv.value(content.LinkCardFailureNamespace, ""); got != "1" {
			t.Errorf("failure memory = %q, want 1", got)
		}
	})
}

// TestLinkCardRobotsObeyedAfterTheRule checks a URL that robots.txt refused, through the mode and
// its removal: it gets its card at once, and the next fetches obey the file again.
func TestLinkCardRobotsObeyedAfterTheRule(t *testing.T) {
	t.Parallel()
	const other = robotsOrigin + "/b"
	e := newRobotsCardsEnv(t)
	e.page(robotsPage, "Page", "")
	e.page(other, "Other", "")
	e.robots(robotsOrigin, robotsDisallowAll)
	e.fetch(robotsPage)
	if _, ok := e.repo.card(robotsPage); ok {
		t.Fatal("a card that robots.txt refuses")
	}

	e.ignoring("site.example")
	e.fetch(robotsPage)
	if _, ok := e.repo.card(robotsPage); !ok || e.web.count(robotsFile) != 1 {
		t.Errorf("card with the mode = %v after %d reads of the file, want it with no further one", ok, e.web.count(robotsFile))
	}

	e.ignoring()
	e.fetch(other)
	if _, ok := e.repo.card(other); ok || e.web.count(other) != 0 {
		t.Error("the next fetch did not obey the file")
	}
	e.fetch(robotsPage)
	if _, ok := e.repo.card(robotsPage); !ok {
		t.Error("removing the rule removed a fresh card")
	}
	e.clock.Advance(domain.LinkCardRefetchAfter)
	e.fetch(robotsPage)
	if _, ok := e.repo.card(robotsPage); ok || e.web.count(robotsFile) != 2 {
		t.Errorf("card after the refetch = %v, %d reads of the file; want it gone after the second", ok, e.web.count(robotsFile))
	}
}
