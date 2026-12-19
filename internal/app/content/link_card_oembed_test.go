// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	stdiotest "testing/iotest"
	"time"

	"github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/media"
	domain "github.com/mycroblog/my/internal/domain/content"
)

const (
	videoPage  = "https://www.youtube.com/watch?v=BoZ0Zwab6Oc"
	videoShort = "https://youtu.be/BoZ0Zwab6Oc"
	videoThumb = "https://i.ytimg.com/vi/BoZ0Zwab6Oc/hqdefault.jpg"
	// reducedPage is the page that the affected server of the issue gets.
	reducedPage = `<html><head><title> - YouTube</title></head><body></body></html>`

	namedEndpoint = "https://oembed.example/api?url=a"
	namedThumb    = "https://thumbs.example/a.png"
	namedLink     = `<link rel="alternate" type="application/json+oembed" href="` + namedEndpoint + `">`
)

// oembedJSON returns the answer of an endpoint, with an html that no card may use.
func oembedJSON(t *testing.T, title, author, thumb string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"version": "1.0", "type": "video", "title": title, "author_name": author, "provider_name": "Provider",
		"thumbnail_url": thumb, "thumbnail_width": 480, "thumbnail_height": 360,
		"html": `<iframe src="https://player.example/embed"></iframe>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *robotsCardsEnv) html(u, body string) {
	e.web.pages[u] = robotsResponse{status: http.StatusOK, contentType: "text/html; charset=utf-8", body: body}
}

func (e *robotsCardsEnv) json(u, body string) {
	e.web.pages[u] = robotsResponse{status: http.StatusOK, contentType: "application/json", body: body}
}

func (e *robotsCardsEnv) png(u string) {
	e.web.pages[u] = robotsResponse{status: http.StatusOK, contentType: "image/png", body: robotsPNG(e.t)}
}

// registryEndpoint returns the request that the registry makes of u.
func registryEndpoint(t *testing.T, u string) string {
	t.Helper()
	got, ok := domain.OEmbedRequestURL(u)
	if !ok {
		t.Fatalf("the registry does not cover %s", u)
	}
	return got
}

// newVideoEnv returns a web on which the video's answers of the registry's endpoint and the
// thumbnail exist, and no page does.
func newVideoEnv(t *testing.T) *robotsCardsEnv {
	e := newRobotsCardsEnv(t)
	for _, u := range []string{videoPage, videoShort, "https://www.youtube.com/shorts/BoZ0Zwab6Oc"} {
		e.json(registryEndpoint(t, u), oembedJSON(t, "The video", "The channel", videoThumb))
	}
	e.png(videoThumb)
	return e
}

// newNamedEnv returns a web whose robotsPage has head and names an endpoint, which answers with a
// title, an author, and a thumbnail.
func newNamedEnv(t *testing.T, head string) *robotsCardsEnv {
	e := newRobotsCardsEnv(t)
	e.html(robotsPage, `<html><head>`+head+namedLink+`</head></html>`)
	e.json(namedEndpoint, oembedJSON(t, "oEmbed title", "oEmbed author", namedThumb))
	e.png(namedThumb)
	return e
}

// oembedRequests counts the requests that asked an oEmbed endpoint.
func (e *robotsCardsEnv) oembedRequests() int {
	e.web.mu.Lock()
	defer e.web.mu.Unlock()
	n := 0
	for u, r := range e.web.requests {
		if r.Purpose == kernel.HTTPPurposeOEmbed {
			n += e.web.counts[u]
		}
	}
	return n
}

// wantCard checks the title, the author, and whether the card has an image.
func (e *robotsCardsEnv) wantCard(u, title, author string, image bool) {
	e.t.Helper()
	c, ok := e.repo.card(u)
	if !ok || c.Title != title || c.AuthorName != author || (c.ImageMediaID != "") != image {
		e.t.Errorf("card = %+v, %v; want title %q, author %q, image %v", c, ok, title, author, image)
	}
}

// TestLinkCardOEmbedVideo is the case of the issue: a page without Open Graph tags and with an
// empty title gets its title, author, and thumbnail from the endpoint of the registry.
func TestLinkCardOEmbedVideo(t *testing.T) {
	t.Parallel()
	for _, u := range []string{videoShort, videoPage, "https://www.youtube.com/shorts/BoZ0Zwab6Oc"} {
		t.Run(u, func(t *testing.T) {
			t.Parallel()
			e := newVideoEnv(t)
			e.html(u, reducedPage)
			e.fetch(u)
			e.wantCard(u, "The video", "The channel", true)
			if _, ok := e.repo.media[videoThumb]; !ok || e.web.count(u) != 1 {
				t.Errorf("media %v, requests %v", e.repo.media, e.web.hits())
			}
			endpoint := registryEndpoint(t, u)
			req := e.web.request(endpoint)
			if req == nil || req.Purpose != kernel.HTTPPurposeOEmbed || req.Agent != kernel.HTTPAgentLinkCard || req.CheckRedirect == nil {
				t.Fatalf("request of the endpoint = %+v", req)
			}
			if req.Header.Get("Cookie") != "" || req.Header.Get("Referer") != "" {
				t.Errorf("headers = %v", req.Header)
			}
			if got := e.web.count(endpoint); got != 1 {
				t.Errorf("asked the endpoint %d times", got)
			}
		})
	}
	t.Run("a redirect to the video", func(t *testing.T) {
		t.Parallel()
		e := newVideoEnv(t)
		const u = "https://short.example/x"
		e.web.redirects[u] = videoPage
		e.html(videoPage, reducedPage)
		e.fetch(u)
		e.wantCard(u, "The video", "The channel", true)
	})
	t.Run("a card stored without its thumbnail", func(t *testing.T) {
		t.Parallel()
		e := newVideoEnv(t)
		e.html(videoShort, reducedPage)
		e.repo.cards[videoShort] = domain.LinkCard{URL: videoShort, CardURL: videoShort, Title: "- YouTube", FetchedAt: e.clock.Now()}
		e.clock.Advance(domain.LinkCardNoImageRefetchAfter - time.Millisecond)
		e.fetch(videoShort)
		if len(e.web.hits()) != 0 {
			t.Errorf("fetched again before a day: %v", e.web.hits())
		}
		e.clock.Advance(time.Millisecond)
		e.fetch(videoShort)
		e.wantCard(videoShort, "The video", "The channel", true)
	})
}

// TestLinkCardRefetchWithAnImage checks that a card with an image keeps its 14 days.
func TestLinkCardRefetchWithAnImage(t *testing.T) {
	t.Parallel()
	e := newRobotsCardsEnv(t)
	e.page(robotsPage, "New", "")
	e.repo.cards[robotsPage] = domain.LinkCard{URL: robotsPage, CardURL: robotsPage, Title: "Kept", ImageMediaID: "known", FetchedAt: e.clock.Now()}
	e.clock.Advance(domain.LinkCardRefetchAfter - time.Millisecond)
	e.fetch(robotsPage)
	if len(e.web.hits()) != 0 {
		t.Errorf("fetched again before 14 days: %v", e.web.hits())
	}
	e.clock.Advance(time.Millisecond)
	e.fetch(robotsPage)
	e.wantCard(robotsPage, "New", "", false)
}

// TestLinkCardOEmbedPrecedence checks which source each value comes from, and when the endpoint
// is asked at all.
func TestLinkCardOEmbedPrecedence(t *testing.T) {
	t.Parallel()
	const ogTitle, ogImage = `<meta property="og:title" content="Page title">`, `<meta property="og:image" content="/own.png">`
	cases := []struct {
		name, head, title, author, site, image string
		asked                                  bool
	}{
		{"nothing but a title element", `<title>Bare</title>`, "oEmbed title", "oEmbed author", "Provider", namedThumb, true},
		{"no title at all", ``, "oEmbed title", "oEmbed author", "Provider", namedThumb, true},
		{"og:title alone", `<title>Bare</title>` + ogTitle, "Page title", "oEmbed author", "Provider", namedThumb, true},
		{"twitter:title alone", `<meta name="twitter:title" content="X title">`, "X title", "oEmbed author", "Provider", namedThumb, true},
		{"JSON-LD alone", `<script type="application/ld+json">{"@type":"Article","headline":"Headline","author":{"name":"LD author"}}</script>`, "Headline", "LD author", "Provider", namedThumb, true},
		{"og:image alone", `<title>Bare</title>` + ogImage, "oEmbed title", "oEmbed author", "Provider", robotsOrigin + "/own.png", true},
		{"author and site name of the page", ogTitle + `<meta name="author" content="Ann"><meta property="og:site_name" content="Site">`, "Page title", "Ann", "Site", namedThumb, true},
		{"title and image of the page", ogTitle + ogImage, "Page title", "", "site.example", robotsOrigin + "/own.png", false},
		{"title and image of the X card", `<meta name="twitter:title" content="X title"><meta name="twitter:image" content="/own.png">`, "X title", "", "site.example", robotsOrigin + "/own.png", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newNamedEnv(t, tc.head)
			e.png(robotsOrigin + "/own.png")
			e.fetch(robotsPage)
			e.wantCard(robotsPage, tc.title, tc.author, true)
			if c, _ := e.repo.card(robotsPage); c.SiteName != tc.site || c.CardURL != robotsPage {
				t.Errorf("card = %+v, want site %q", c, tc.site)
			}
			if _, ok := e.repo.media[tc.image]; !ok || len(e.repo.media) != 1 {
				t.Errorf("media = %v, want %s alone", e.repo.media, tc.image)
			}
			if got := e.oembedRequests() == 1; got != tc.asked {
				t.Errorf("%d oEmbed requests, want asked = %v", e.oembedRequests(), tc.asked)
			}
		})
	}
}

// TestLinkCardOEmbedValues checks that the values are plain text within the card's limits, and
// that nothing of an html without a quotation is used.
func TestLinkCardOEmbedValues(t *testing.T) {
	t.Parallel()
	e := newNamedEnv(t, `<title>Bare</title>`)
	e.json(namedEndpoint, oembedJSON(t, " A   <b>bold</b> &amp; title ", "<i>Ann</i>", namedThumb))
	e.fetch(robotsPage)
	e.wantCard(robotsPage, "A bold & title", "Ann", true)
	if c, _ := e.repo.card(robotsPage); strings.Contains(fmt.Sprintf("%+v", c), "player.example") {
		t.Errorf("card = %+v, with something of html", c)
	}
	for u := range e.web.hits() {
		if strings.Contains(u, "player.example") {
			t.Errorf("requested %s", u)
		}
	}

	e = newNamedEnv(t, `<title>Bare</title>`)
	e.json(namedEndpoint, oembedJSON(t, strings.Repeat("t", domain.MaxLinkCardTitle+50), "", namedThumb))
	e.fetch(robotsPage)
	e.wantCard(robotsPage, strings.Repeat("t", domain.MaxLinkCardTitle), "", true)

	e = newNamedEnv(t, `<title>Bare</title>`)
	e.json(namedEndpoint, `{"version":"1.0","type":"rich","html":"<h1>From html</h1><img src='https://thumbs.example/a.png'>"}`)
	e.fetch(robotsPage)
	e.wantCard(robotsPage, "Bare", "", false)
}

// TestLinkCardOEmbedQuotedTitle checks the title of a card whose page and endpoint give none that says
// more than the name of the site: the text that the html quotes, else the author.
func TestLinkCardOEmbedQuotedTitle(t *testing.T) {
	t.Parallel()
	// The answer about a post on X, shortened.
	const post = `<blockquote class="twitter-tweet"><p lang="ja" dir="ltr">新ジャンル名が提唱され話題沸騰。<br>『A &amp; B』 &lt;3 <a href="https://x.com/hashtag/game">#game</a>` +
		`<a href="https://t.co/k1F5">https://t.co/k1F5</a> <a href="https://t.co/3Q1K">pic.twitter.com/3Q1K</a></p>&mdash; Ann (@ann) <a href="https://x.com/ann/status/1">December 17, 2026</a></blockquote>` +
		"\n" + `<script async src="https://platform.x.com/widgets.js"></script>`
	const postText = "新ジャンル名が提唱され話題沸騰。 『A & B』 <3 #game"
	cases := []struct {
		name, head, title, author, html, robots, want string
	}{
		{name: "a post on X", head: `<title>X</title>`, author: "Ann", html: post, want: postText},
		{name: "a page without a title", author: "Ann", html: post, want: postText},
		{name: "a title that is the host", head: `<title>Site.Example</title>`, author: "Ann", html: post, want: postText},
		{name: "an oEmbed title that is the provider", head: `<title>Home</title>`, title: "x", author: "Ann", html: post, want: postText},
		{name: "a title that is og:site_name", head: `<title>Blog</title><meta property="og:site_name" content="Blog">`, author: "Ann", html: post, want: postText},
		{name: "a title element that says more", head: `<title>A page</title>`, author: "Ann", html: post, want: "A page"},
		{name: "an oEmbed title that says more", head: `<title>X</title>`, title: "A title", author: "Ann", html: post, want: "A title"},
		{name: "an og:title that is the site", head: `<meta property="og:title" content="X">`, author: "Ann", html: post, want: "X"},
		{name: "a quotation without a paragraph", head: `<title>X</title>`, author: "Ann", html: `<blockquote><a href="https://a.example/1">The   article</a></blockquote><p>after</p>`, want: "The article"},
		{name: "two paragraphs", head: `<title>X</title>`, author: "Ann", html: `<blockquote><p>One.</p><p>Two.</p>Ann</blockquote>`, want: "One. Two."},
		{name: "a script in the quotation", head: `<title>X</title>`, author: "Ann", html: `<blockquote><script>alert(1)</script><style>p{}</style>Text</blockquote>`, want: "Text"},
		{name: "an unfinished quotation", head: `<title>X</title>`, author: "Ann", html: `<blockquote><p>Cut <a href="https://a.example/">sho`, want: "Cut sho"},
		{name: "a long text", head: `<title>X</title>`, author: "Ann", html: `<blockquote><p>` + strings.Repeat("長", domain.MaxLinkCardTitle+80) + `</p></blockquote>`, want: strings.Repeat("長", domain.MaxLinkCardTitle)},
		{name: "only addresses", head: `<title>X</title>`, author: "Ann", html: `<blockquote><p><a href="https://t.co/1">https://t.co/1</a></p></blockquote>`, want: "Ann"},
		{name: "no quotation", head: `<title>X</title>`, author: "Ann", html: `<iframe src="https://player.example/embed"></iframe><p>Player</p>`, want: "Ann"},
		{name: "no quotation and no author", head: `<title>X</title>`, want: "X"},
		{name: "nosnippet on the page", head: `<title>X</title><meta name="robots" content="nosnippet">`, author: "Ann", html: post, want: "Ann"},
		{name: "nosnippet on the answer", head: `<title>X</title>`, author: "Ann", html: post, robots: "max-snippet:0", want: "Ann"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newNamedEnv(t, tc.head)
			body, err := json.Marshal(map[string]any{
				"version": "1.0", "type": "rich", "title": tc.title, "author_name": tc.author, "provider_name": "X", "html": tc.html,
			})
			if err != nil {
				t.Fatal(err)
			}
			r := robotsResponse{status: http.StatusOK, contentType: "application/json", body: string(body)}
			if tc.robots != "" {
				r.header = http.Header{"X-Robots-Tag": {tc.robots}}
			}
			e.web.pages[namedEndpoint] = r
			e.fetch(robotsPage)
			e.wantCard(robotsPage, tc.want, tc.author, false)
		})
	}
}

// TestLinkCardOEmbedDiscovery checks where the endpoint comes from: the page or its Link header
// before the registry.
func TestLinkCardOEmbedDiscovery(t *testing.T) {
	t.Parallel()
	const atVideo = "https://named.example/oembed?v=1"
	link := func(href string) string {
		return `<head><title> - YouTube</title><link rel="alternate" type="application/json+oembed" href="` + href + `"></head>`
	}
	cases := []struct {
		name, body, header, endpoint string
	}{
		{"the link element", link(atVideo), "", atVideo},
		{"the Link header", reducedPage, `<` + atVideo + `>; rel="alternate"; type="application/json+oembed"`, atVideo},
		{"the Link header among others", reducedPage, `<https://www.youtube.com/a,b;c>; rel="preload", <` + atVideo + `>; rel=alternate; type="application/json+oembed"; title="a, b; c"`, atVideo},
		{"a relative link", link("/named-oembed?v=1"), "", "https://www.youtube.com/named-oembed?v=1"},
		{"a link of XML", `<head><title> - YouTube</title><link rel="alternate" type="text/xml+oembed" href="` + atVideo + `"></head>`, "", ""},
		{"a link in the body", `<head><title> - YouTube</title></head><body><link rel="alternate" type="application/json+oembed" href="` + atVideo + `"></body>`, "", ""},
		{"a link that is not http", link("javascript:alert(1)"), "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newVideoEnv(t)
			p := robotsResponse{status: http.StatusOK, contentType: "text/html", body: tc.body}
			if tc.header != "" {
				p.header = http.Header{"Link": {tc.header}}
			}
			e.web.pages[videoPage] = p
			e.json(atVideo, oembedJSON(t, "Named", "Namer", videoThumb))
			e.json("https://www.youtube.com/named-oembed?v=1", oembedJSON(t, "Named", "Namer", videoThumb))
			e.fetch(videoPage)
			if tc.endpoint == "" {
				e.wantCard(videoPage, "The video", "The channel", true)
				return
			}
			e.wantCard(videoPage, "Named", "Namer", true)
			if e.web.count(tc.endpoint) != 1 || e.web.count(registryEndpoint(t, videoPage)) != 0 {
				t.Errorf("requests = %v", e.web.hits())
			}
		})
	}
}

// TestLinkCardOEmbedWithoutAPage checks a page that cannot be read: the registry's endpoint makes
// the card, and when it cannot either, the URL is remembered as failed as before.
func TestLinkCardOEmbedWithoutAPage(t *testing.T) {
	t.Parallel()
	for name, page := range map[string]robotsResponse{
		"404":             {status: http.StatusNotFound, contentType: "text/html"},
		"403":             {status: http.StatusForbidden, contentType: "text/html"},
		"500":             {status: http.StatusInternalServerError, contentType: "text/html"},
		"a network error": {err: errors.New("connection reset")},
		"a timeout":       {err: context.DeadlineExceeded},
		"not HTML":        {status: http.StatusOK, contentType: "application/pdf", body: "%PDF"},
		"no title":        {status: http.StatusOK, contentType: "text/html", body: `<head></head>`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newVideoEnv(t)
			e.web.pages[videoShort] = page
			e.fetch(videoShort)
			e.wantCard(videoShort, "The video", "The channel", true)
			e.wantNoFailureMemory()

			e = newVideoEnv(t)
			e.web.pages[videoShort] = page
			e.web.pages[registryEndpoint(t, videoShort)] = robotsResponse{status: http.StatusBadRequest, contentType: "text/plain", body: "Bad Request"}
			e.fetch(videoShort)
			if c, ok := e.repo.card(videoShort); ok {
				t.Errorf("card = %+v, want none", c)
			}
			if got := e.kv.ttl(content.LinkCardFailureNamespace, ""); got != content.LinkCardFailureTTL {
				t.Errorf("failure memory for %v", got)
			}
		})
	}
}

// TestLinkCardOEmbedBadAnswers checks that an answer that cannot be used leaves the card that the
// page alone makes.
func TestLinkCardOEmbedBadAnswers(t *testing.T) {
	t.Parallel()
	good := oembedJSON(t, "oEmbed title", "oEmbed author", namedThumb)
	answer := func(status int, contentType, body string) robotsResponse {
		return robotsResponse{status: status, contentType: contentType, body: body}
	}
	tooLarge := stdiotest.ErrReader(fmt.Errorf("body: %w", kernel.ErrResponseTooLarge))
	for name, r := range map[string]robotsResponse{
		"404":                  answer(http.StatusNotFound, "application/json", good),
		"400":                  answer(http.StatusBadRequest, "application/json", good),
		"500":                  answer(http.StatusInternalServerError, "application/json", good),
		"HTML":                 answer(http.StatusOK, "text/html", `<html><head><title>Sign in</title></head></html>`),
		"broken JSON":          answer(http.StatusOK, "application/json", `{"title":"oEmbed title","thumbnail_url":`),
		"a JSON array":         answer(http.StatusOK, "application/json", `[`+good+`]`),
		"a JSON null":          answer(http.StatusOK, "application/json", `null`),
		"numbers for text":     answer(http.StatusOK, "application/json", `{"title":1,"thumbnail_url":2}`),
		"empty":                answer(http.StatusOK, "application/json", ``),
		"nothing of use":       answer(http.StatusOK, "application/json", `{"version":"1.0","type":"link"}`),
		"a script thumbnail":   answer(http.StatusOK, "application/json", `{"thumbnail_url":"javascript:alert(1)"}`),
		"a data thumbnail":     answer(http.StatusOK, "application/json", `{"thumbnail_url":"data:image/png;base64,AA"}`),
		"over the limit":       {status: http.StatusOK, contentType: "application/json", reader: io.MultiReader(strings.NewReader(good), tooLarge)},
		"refused by its size":  {err: fmt.Errorf("length: %w", kernel.ErrResponseTooLarge)},
		"a network error":      {err: errors.New("connection reset")},
		"a timeout":            {err: context.DeadlineExceeded},
		"a forbidden endpoint": {err: fmt.Errorf("dial: %w", kernel.ErrForbiddenDestination)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newNamedEnv(t, `<title>Bare</title><meta name="author" content="Ann">`)
			e.web.pages[namedEndpoint] = r
			e.fetch(robotsPage)
			e.wantCard(robotsPage, "Bare", "Ann", false)
			e.wantNoFailureMemory()
			if e.web.count(namedEndpoint) != 1 || e.web.count(namedThumb) != 0 {
				t.Errorf("requests = %v", e.web.hits())
			}
		})
	}
}

// hostSet returns a set of one host.
func hostSet(host string) map[string]bool { return map[string]bool{host: true} }

// TestLinkCardOEmbedStoppedPage checks that a page that a refusal stopped is not asked about, at
// the URL or at a redirect, though the endpoint's own host is open.
func TestLinkCardOEmbedStoppedPage(t *testing.T) {
	t.Parallel()
	// The host stopped is never the endpoint's: youtu.be, or a host that youtu.be redirects to.
	const elsewhere = "https://elsewhere.example/page"
	for _, at := range []struct{ name, host, page string }{
		{"the URL", "youtu.be", videoShort},
		{"a redirect", "elsewhere.example", elsewhere},
	} {
		for name, stop := range map[string]func(e *robotsCardsEnv){
			"robots.txt":         func(e *robotsCardsEnv) { e.robots("https://"+at.host, robotsDisallowAll) },
			"a rule of the host": func(e *robotsCardsEnv) { e.domain.refused = hostSet(at.host) },
			"a suspended host":   func(e *robotsCardsEnv) { e.domain.suspended = hostSet(at.host) },
			"a forbidden address": func(e *robotsCardsEnv) {
				e.web.pages[at.page] = robotsResponse{err: fmt.Errorf("dial: %w", kernel.ErrForbiddenDestination)}
			},
			"an unreadable robots.txt": func(e *robotsCardsEnv) {
				e.web.pages["https://"+at.host+"/robots.txt"] = robotsResponse{status: http.StatusInternalServerError}
			},
		} {
			t.Run(name+" at "+at.name, func(t *testing.T) {
				t.Parallel()
				e := newVideoEnv(t)
				if at.page == elsewhere {
					e.web.redirects[videoShort] = elsewhere
				}
				e.html(at.page, reducedPage)
				stop(e)
				e.fetch(videoShort)
				if c, ok := e.repo.card(videoShort); ok {
					t.Errorf("card = %+v, want none", c)
				}
				if e.oembedRequests() != 0 || e.web.count(videoThumb) != 0 {
					t.Errorf("requests = %v", e.web.hits())
				}
			})
		}
	}
	t.Run("a path that the endpoint's host disallows", func(t *testing.T) {
		t.Parallel()
		e := newVideoEnv(t)
		e.html(videoPage, reducedPage)
		e.robots("https://www.youtube.com", "User-agent: *\nDisallow: /watch\n")
		e.fetch(videoPage)
		if _, ok := e.repo.card(videoPage); ok || e.oembedRequests() != 0 {
			t.Errorf("card %v, requests %v", ok, e.web.hits())
		}
	})
}

// TestLinkCardOEmbedEndpointRefused checks that the endpoint is judged by its own host, at its URL
// and at a redirect, before it is requested.
func TestLinkCardOEmbedEndpointRefused(t *testing.T) {
	t.Parallel()
	const moved = "https://moved.example/api"
	for _, at := range []struct{ host, url string }{{"oembed.example", namedEndpoint}, {"moved.example", moved}} {
		for name, stop := range map[string]func(e *robotsCardsEnv){
			"robots.txt": func(e *robotsCardsEnv) { e.robots("https://"+at.host, robotsDisallowAll) },
			"an unreadable robots.txt": func(e *robotsCardsEnv) {
				e.web.pages["https://"+at.host+"/robots.txt"] = robotsResponse{status: http.StatusInternalServerError}
			},
			"a rule":     func(e *robotsCardsEnv) { e.domain.refused = hostSet(at.host) },
			"suspension": func(e *robotsCardsEnv) { e.domain.suspended = hostSet(at.host) },
		} {
			t.Run(name+" at "+at.host, func(t *testing.T) {
				t.Parallel()
				e := newNamedEnv(t, `<title>Bare</title>`)
				if at.url == moved {
					e.web.redirects[namedEndpoint] = moved
					e.json(moved, oembedJSON(t, "oEmbed title", "oEmbed author", namedThumb))
				}
				stop(e)
				e.fetch(robotsPage)
				e.wantCard(robotsPage, "Bare", "", false)
				if e.web.count(at.url) != 0 || e.web.count(namedThumb) != 0 {
					t.Errorf("requests = %v", e.web.hits())
				}
			})
		}
	}
	t.Run("an open redirect", func(t *testing.T) {
		t.Parallel()
		e := newNamedEnv(t, `<title>Bare</title>`)
		e.web.redirects[namedEndpoint] = moved
		e.json(moved, oembedJSON(t, "oEmbed title", "oEmbed author", namedThumb))
		e.fetch(robotsPage)
		e.wantCard(robotsPage, "oEmbed title", "oEmbed author", true)
	})
}

// TestLinkCardOEmbedThumbnailRefused checks that the thumbnail is judged by its own host, as the
// image of a page is, and that the text of the answer stays.
func TestLinkCardOEmbedThumbnailRefused(t *testing.T) {
	t.Parallel()
	const moved = "https://cdn.example/a.png"
	for _, at := range []struct{ host, url string }{{"thumbs.example", namedThumb}, {"cdn.example", moved}} {
		for name, stop := range map[string]func(e *robotsCardsEnv){
			"robots.txt":       func(e *robotsCardsEnv) { e.robots("https://"+at.host, robotsDisallowAll) },
			"a rule":           func(e *robotsCardsEnv) { e.domain.refused = hostSet(at.host) },
			"a rule on images": func(e *robotsCardsEnv) { e.domain.noImages = hostSet(at.host) },
			"rejected media":   func(e *robotsCardsEnv) { e.domain.noMedia = hostSet(at.host) },
		} {
			t.Run(name+" at "+at.host, func(t *testing.T) {
				t.Parallel()
				e := newNamedEnv(t, `<title>Bare</title>`)
				if at.url == moved {
					e.web.redirects[namedThumb] = moved
					e.png(moved)
				}
				stop(e)
				e.fetch(robotsPage)
				e.wantCard(robotsPage, "oEmbed title", "oEmbed author", false)
				if e.web.count(at.url) != 0 {
					t.Errorf("requests = %v", e.web.hits())
				}
			})
		}
	}
	t.Run("a forbidden address", func(t *testing.T) {
		t.Parallel()
		e := newNamedEnv(t, `<title>Bare</title>`)
		e.web.pages[namedThumb] = robotsResponse{err: fmt.Errorf("dial: %w", kernel.ErrForbiddenDestination)}
		e.fetch(robotsPage)
		e.wantCard(robotsPage, "oEmbed title", "oEmbed author", false)
	})
	t.Run("images stopped on the page's host", func(t *testing.T) {
		t.Parallel()
		e := newNamedEnv(t, `<title>Bare</title>`)
		e.domain.noImages = hostSet("site.example")
		e.fetch(robotsPage)
		e.wantCard(robotsPage, "oEmbed title", "oEmbed author", false)
		if e.web.count(namedThumb) != 0 {
			t.Error("requested the thumbnail")
		}
	})
}

// TestLinkCardOEmbedDirectives checks that the robots directives of the page and of the answer
// both bear on the thumbnail, and leave the text.
func TestLinkCardOEmbedDirectives(t *testing.T) {
	t.Parallel()
	const bare = `<head><title> - YouTube</title></head>`
	cases := []struct {
		name           string
		page           robotsResponse
		answer         []string
		thumbnailTaken bool
	}{
		{"none", robotsResponse{status: 200, body: bare}, nil, true},
		{"the page's header", robotsResponse{status: 200, body: bare, header: http.Header{"X-Robots-Tag": {"noimageindex"}}}, nil, false},
		{"the page's head", robotsResponse{status: 200, body: `<head><title>x</title><meta name="robots" content="max-image-preview:none"></head>`}, nil, false},
		{"the head of a page without a title", robotsResponse{status: 200, body: `<head><meta name="my-linkcard" content="noimageindex"></head>`}, nil, false},
		{"the header of a page that failed", robotsResponse{status: 403, header: http.Header{"X-Robots-Tag": {"noimageindex"}}}, nil, false},
		{"the answer's header", robotsResponse{status: 200, body: bare}, []string{"noimageindex"}, false},
		{"the answer's header to this crawler", robotsResponse{status: 200, body: bare}, []string{"my-linkcard: max-image-preview:none"}, false},
		{"the answer's header to another bot", robotsResponse{status: 200, body: bare}, []string{"otherbot: noimageindex"}, true},
		{"the answer's noindex", robotsResponse{status: 200, body: bare}, []string{"noindex"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newVideoEnv(t)
			tc.page.contentType = "text/html"
			e.web.pages[videoShort] = tc.page
			endpoint := registryEndpoint(t, videoShort)
			a := e.web.pages[endpoint]
			a.header = http.Header{"X-Robots-Tag": tc.answer}
			e.web.pages[endpoint] = a
			e.fetch(videoShort)
			e.wantCard(videoShort, "The video", "The channel", tc.thumbnailTaken)
			if got := e.web.count(videoThumb) == 1; got != tc.thumbnailTaken {
				t.Errorf("requested the thumbnail = %v, want %v", got, tc.thumbnailTaken)
			}
		})
	}
}

// TestLinkCardOEmbedHostLimits checks that the endpoint waits for its host as a page does, and that
// the page is not requested again for it.
func TestLinkCardOEmbedHostLimits(t *testing.T) {
	t.Parallel()
	t.Run("the interval on one host", func(t *testing.T) {
		t.Parallel()
		e := newVideoEnv(t)
		var times []time.Time
		for u, body := range map[string]string{videoPage: reducedPage, registryEndpoint(t, videoPage): oembedJSON(t, "The video", "The channel", videoThumb)} {
			contentType := "text/html"
			if u != videoPage {
				contentType = "application/json"
			}
			e.web.pages[u] = robotsResponse{status: 200, contentType: contentType, body: body, before: func() { times = append(times, e.clock.Now()) }}
		}
		e.wantPostponed(videoPage, "www.youtube.com", content.LinkCardHostInterval)
		e.fetch(videoPage)
		e.wantCard(videoPage, "The video", "The channel", true)
		if len(times) != 2 || times[1].Sub(times[0]) < content.LinkCardHostInterval {
			t.Errorf("requests at %v", times)
		}
	})
	t.Run("the endpoint answers 429", func(t *testing.T) {
		t.Parallel()
		e := newNamedEnv(t, `<title>Bare</title>`)
		good := e.web.pages[namedEndpoint]
		e.throttle(namedEndpoint, http.StatusTooManyRequests, "45")
		e.wantPostponed(robotsPage, "oembed.example", 45*time.Second)
		if got := e.kv.ttl(content.LinkCardHostNotBeforeNamespace, "oembed.example"); got != 45*time.Second {
			t.Errorf("pause of the endpoint's host = %v", got)
		}
		e.wantNoFailureMemory()
		e.web.pages[namedEndpoint] = good
		e.clock.Advance(45 * time.Second)
		e.fetch(robotsPage)
		e.wantCard(robotsPage, "oEmbed title", "oEmbed author", true)
		if got := e.web.count(robotsPage); got != 1 {
			t.Errorf("the page was requested %d times", got)
		}
	})
	t.Run("the endpoint always answers 503", func(t *testing.T) {
		t.Parallel()
		e := newNamedEnv(t, `<title>Bare</title>`)
		e.throttle(namedEndpoint, http.StatusServiceUnavailable, "10")
		src := e.runBurst([]string{robotsPage})
		if len(src.dead) != 0 || src.done != 1 {
			t.Errorf("dead %d, done %d", len(src.dead), src.done)
		}
		e.wantCard(robotsPage, "Bare", "", false)
	})
}

// passingImageFailures are the answers of an image that a later request may not get.
func passingImageFailures() map[string]robotsResponse {
	return map[string]robotsResponse{
		"500":             {status: http.StatusInternalServerError},
		"502":             {status: http.StatusBadGateway},
		"504":             {status: http.StatusGatewayTimeout},
		"a network error": {err: &url.Error{Op: "Get", URL: hostBImage, Err: errors.New("connection reset")}},
		"a timeout":       {err: &url.Error{Op: "Get", URL: hostBImage, Err: context.DeadlineExceeded}},
	}
}

// TestLinkCardImageRetryPublishesTheCard checks the first run of a job whose image fails for a
// passing reason: the card is there without it, and the job asks to come back.
func TestLinkCardImageRetryPublishesTheCard(t *testing.T) {
	t.Parallel()
	for name, r := range passingImageFailures() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRobotsCardsEnv(t)
			e.page(hostAFirst, "A", hostBImage)
			e.web.pages[hostBImage] = r
			e.repo.setLink("s", hostAFirst)
			_, err := e.cards.Fetch(t.Context(), "s")
			var retry *content.LinkCardImageRetry
			if !errors.As(err, &retry) || retry.After != content.LinkCardImageRetryDelays[0] || retry.Err == nil {
				t.Fatalf("Fetch = %v, want a retry of the image after %v", err, content.LinkCardImageRetryDelays[0])
			}
			if r.err != nil && !errors.Is(err, r.err) {
				t.Errorf("Fetch = %v, without its cause", err)
			}
			e.wantCard(hostAFirst, "A", "", false)
			e.wantNoFailureMemory()

			// The next run fetches the image alone.
			e.png(hostBImage)
			e.clock.Advance(retry.After)
			if _, err := e.cards.Fetch(t.Context(), "s"); err != nil {
				t.Fatalf("Fetch again = %v", err)
			}
			e.wantCard(hostAFirst, "A", "", true)
			if e.web.count(hostAFirst) != 1 || e.web.count(hostBImage) != 2 {
				t.Errorf("requests = %v", e.web.hits())
			}
		})
	}
}

// TestLinkCardImageRetryEnds checks the job of an image that always fails, through a runner: the
// retries of LinkCardImageRetryDelays, then a job that is done and not dead.
func TestLinkCardImageRetryEnds(t *testing.T) {
	t.Parallel()
	want := []time.Duration{time.Minute, 10 * time.Minute, time.Hour}
	for name, r := range passingImageFailures() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newRobotsCardsEnv(t)
			e.page(hostAFirst, "A", hostBImage)
			var times []time.Time
			r.before = func() {
				times = append(times, e.clock.Now())
				if _, ok := e.repo.card(hostAFirst); ok != (len(times) > 1) {
					t.Errorf("request %d of the image: card %v", len(times), ok)
				}
			}
			e.web.pages[hostBImage] = r
			src := e.runBurst([]string{hostAFirst})
			if len(src.dead) != 0 || src.done != 1 {
				t.Errorf("dead %d, done %d", len(src.dead), src.done)
			}
			if len(times) != len(want)+1 {
				t.Fatalf("%d requests of the image, want %d", len(times), len(want)+1)
			}
			for i, d := range want {
				if got := times[i+1].Sub(times[i]); got != d {
					t.Errorf("retry %d after %v, want %v", i+1, got, d)
				}
			}
			if got := e.web.count(hostAFirst); got != 1 {
				t.Errorf("the page was requested %d times", got)
			}
			e.wantCard(hostAFirst, "A", "", false)
			e.wantNoFailureMemory()
		})
	}
}

// TestLinkCardImageRetryOfAThumbnail checks that the thumbnail of an oEmbed answer is retried
// without asking the endpoint again.
func TestLinkCardImageRetryOfAThumbnail(t *testing.T) {
	t.Parallel()
	e := newVideoEnv(t)
	e.html(videoShort, reducedPage)
	good := e.web.pages[videoThumb]
	e.web.pages[videoThumb] = robotsResponse{status: http.StatusBadGateway, before: func() {
		e.wantNoFailureMemory()
		e.web.mu.Lock()
		defer e.web.mu.Unlock()
		e.web.pages[videoThumb] = good
	}}
	src := e.runBurst([]string{videoShort})
	if len(src.dead) != 0 || src.done != 1 {
		t.Errorf("dead %d, done %d", len(src.dead), src.done)
	}
	e.wantCard(videoShort, "The video", "The channel", true)
	if e.web.count(videoShort) != 1 || e.oembedRequests() != 1 || e.web.count(videoThumb) != 2 {
		t.Errorf("requests = %v", e.web.hits())
	}
}

// TestLinkCardImagePermanentFailure checks that a failure that waiting does not change ends the
// job at its first run, with the card.
func TestLinkCardImagePermanentFailure(t *testing.T) {
	t.Parallel()
	image := robotsResponse{status: http.StatusOK, contentType: "image/png", body: robotsPNG(t)}
	for _, tc := range []struct {
		name      string
		response  robotsResponse
		processor error
	}{
		{"404", robotsResponse{status: http.StatusNotFound}, nil},
		{"403", robotsResponse{status: http.StatusForbidden}, nil},
		{"410", robotsResponse{status: http.StatusGone}, nil},
		{"a forbidden address", robotsResponse{err: fmt.Errorf("dial: %w", kernel.ErrForbiddenDestination)}, nil},
		{"too many redirects", robotsResponse{err: fmt.Errorf("redirect: %w", kernel.ErrTooManyRedirects)}, nil},
		{"too large", robotsResponse{status: http.StatusOK, contentType: "image/png", reader: readThenTooLarge(image.body)}, nil},
		{"an unsupported format", image, media.ErrUnsupportedFormat},
		{"dimensions over the limit", image, media.ErrDimensions},
		{"a corrupt image", image, media.ErrCorrupt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			e := newRobotsCardsEnv(t)
			e.page(hostAFirst, "A", hostBImage)
			e.web.pages[hostBImage] = tc.response
			e.images.err = tc.processor
			src := e.runBurst([]string{hostAFirst})
			if len(src.dead) != 0 || src.done != 1 || src.runs != 1 {
				t.Errorf("dead %d, done %d, runs %d; want one run", len(src.dead), src.done, src.runs)
			}
			e.wantCard(hostAFirst, "A", "", false)
			if got := e.web.count(hostBImage); got != 1 {
				t.Errorf("the image was requested %d times", got)
			}
		})
	}
}
