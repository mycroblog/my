// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestOEmbedRequestURL checks that the links to a video of the issue find an endpoint in the
// bundled registry, and that the video's URL reaches it as one parameter, whatever it holds.
func TestOEmbedRequestURL(t *testing.T) {
	t.Parallel()
	for _, u := range []string{
		"https://youtu.be/BoZ0Zwab6Oc",
		"https://www.youtube.com/watch?v=BoZ0Zwab6Oc",
		"https://www.youtube.com/shorts/BoZ0Zwab6Oc",
		"https://youtu.be/BoZ0Zwab6Oc?t=1&format=xml&url=https://evil.example/",
	} {
		got, ok := OEmbedRequestURL(u)
		if !ok {
			t.Errorf("OEmbedRequestURL(%q) found nothing", u)
			continue
		}
		p, err := url.Parse(got)
		if err != nil {
			t.Errorf("OEmbedRequestURL(%q) = %q: %v", u, got, err)
			continue
		}
		q := p.Query()
		if p.Scheme != "https" || p.Host != "www.youtube.com" || p.Path != "/oembed" ||
			len(q["url"]) != 1 || q.Get("url") != u || len(q["format"]) != 1 || q.Get("format") != "json" {
			t.Errorf("OEmbedRequestURL(%q) = %q", u, got)
		}
	}
}

func TestOEmbedRequestURLTakesTheFirstMatch(t *testing.T) {
	t.Parallel()
	const first, second = "https://youtu.be/one", "https://www.youtube.com/watch?v=two"
	want, _ := OEmbedRequestURL(first)
	if got, ok := OEmbedRequestURL("https://unknown.example/", first, second); !ok || got != want {
		t.Errorf("OEmbedRequestURL = %q, %v; want %q", got, ok, want)
	}
	if got, ok := OEmbedRequestURL(); ok || got != "" {
		t.Errorf("OEmbedRequestURL of nothing = %q, %v", got, ok)
	}
}

// hostileVideoURLs are URLs that look like a video's and are not on its site.
var hostileVideoURLs = []string{
	"https://www.youtube.com.evil.example/watch?v=1",
	"https://youtube.com.evil.example/watch?v=1",
	"https://youtu.be.evil.example/1",
	"https://notyoutube.com/watch?v=1",
	"https://www.notyoutube.com/watch?v=1",
	"https://evil-youtu.be/1",
	"https://a.b.youtube.com/watch?v=1",
	"https://www.youtube.com@evil.example/watch?v=1",
	"https://www.youtube.com:8443/watch?v=1",
	"http://www.youtube.com/watch?v=1",
	"ftp://www.youtube.com/watch?v=1",
	"//www.youtube.com/watch?v=1",
	"https://evil.example/https://www.youtube.com/watch?v=1",
	"https://evil.example/.youtube.com/watch?v=1",
	"https://evil.example?.youtube.com/watch?v=1",
	"https://evil.example#.youtube.com/watch?v=1",
	`https://evil.example\.youtube.com/watch?v=1`,
	"https://evil.example%2f.youtube.com/watch?v=1",
	"https://.youtube.com/watch?v=1",
	"",
}

func TestOEmbedRequestURLRefusesLookAlikes(t *testing.T) {
	t.Parallel()
	for _, u := range hostileVideoURLs {
		if got, ok := OEmbedRequestURL(u); ok {
			t.Errorf("OEmbedRequestURL(%q) = %q, want none", u, got)
		}
	}
}

// TestOEmbedRefusesUserinfoAndPorts checks the host of a video behind credentials or a port, the
// default port included: "a port never does" match.
func TestOEmbedRefusesUserinfoAndPorts(t *testing.T) {
	t.Parallel()
	for _, u := range []string{
		"https://user@www.youtube.com/watch?v=1",
		"https://user:pass@www.youtube.com/watch?v=1",
		"https://www.youtube.com:443/watch?v=1",
	} {
		if MatchOEmbedPattern("https://*.youtube.com/watch*", u) {
			t.Errorf("the pattern of the video matches %q", u)
		}
		if got, ok := OEmbedRequestURL(u); ok {
			t.Errorf("OEmbedRequestURL(%q) = %q, want none", u, got)
		}
	}
}

func TestMatchOEmbedPattern(t *testing.T) {
	t.Parallel()
	const video = "https://*.youtube.com/watch*"
	for _, u := range hostileVideoURLs {
		if MatchOEmbedPattern(video, u) {
			t.Errorf("%q matches %q", video, u)
		}
	}
	cases := []struct {
		pattern, url string
		want         bool
	}{
		{video, "https://www.youtube.com/watch?v=1", true},
		{video, "https://m.youtube.com/watch", true},
		{video, "https://www.youtube.com/embed/1", false},
		{video, "https://youtube.com/watch?v=1", false},
		{"https://video.example/*", "https://video.example/a/b?c=d", true},
		{"https://video.example/*", "https://www.video.example/a", false},
		{"https://video.example/*/v/*", "https://video.example/a/v/1", true},
		{"https://video.example/*/v/*", "https://video.example/a/w/1", false},
		{"https://video.example/v/1", "https://video.example/v/1", true},
		{"https://video.example/v/1", "https://video.example/v/12", false},
		{"https://video.example/a.c", "https://video.example/abc", false},
		{"https://video.example/?v=*", "https://video.example/?v=1", true},
		{"https://video.example/?v=*", "https://video.example/xv=1", false},
		// What ValidOEmbedPattern refuses matches nothing.
		{"http://video.example/*", "http://video.example/a", false},
		{"http://video.example/*", "https://video.example/a", false},
		{"https://*/a", "https://video.example/a", false},
		{"https://*.example/a", "https://video.example/a", false},
		{"https://video*.example.com/a", "https://video1.example.com/a", false},
		{"https://video.example:8443/a", "https://video.example:8443/a", false},
		{"*", "https://video.example/a", false},
		{"", "", false},
	}
	for _, tc := range cases {
		if got := MatchOEmbedPattern(tc.pattern, tc.url); got != tc.want {
			t.Errorf("MatchOEmbedPattern(%q, %q) = %v, want %v", tc.pattern, tc.url, got, tc.want)
		}
	}
}

func TestValidOEmbedPattern(t *testing.T) {
	t.Parallel()
	for pattern, want := range map[string]bool{
		"https://video.example/*":         true,
		"https://*.video.example/v/*":     true,
		"https://video.example/v?id=*":    true,
		"http://video.example/*":          false,
		"video.example/*":                 false,
		"https://*":                       false,
		"https://*/*":                     false,
		"https://*.example/*":             false,
		"https://example/*":               false,
		"https://*video.example/*":        false,
		"https://video*.example/*":        false,
		"https://www.*.example/*":         false,
		"https://video.*/*":               false,
		"https://user@video.example/*":    false,
		"https://video.example:8443/*":    false,
		"https://video..example/*":        false,
		"https://*.video.example:443/v/*": false,
		"":                                false,
	} {
		if got := ValidOEmbedPattern(pattern); got != want {
			t.Errorf("ValidOEmbedPattern(%q) = %v, want %v", pattern, got, want)
		}
	}
}

// TestOEmbedRegistryEntries checks every URL of the generated registry: a pattern that matches
// inside one site, or an endpoint on https with no credentials and no port.
func TestOEmbedRegistryEntries(t *testing.T) {
	t.Parallel()
	f, err := parser.ParseFile(token.NewFileSet(), "oembed_providers.gen.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	patterns, plain := 0, 0
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(s, "*") {
			patterns++
			if !ValidOEmbedPattern(s) {
				t.Errorf("invalid pattern %q", s)
			}
			return true
		}
		plain++
		if u, err := url.Parse(s); err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Port() != "" || u.Fragment != "" {
			t.Errorf("invalid endpoint %q: %v", s, err)
		}
		return true
	})
	if patterns == 0 || plain == 0 {
		t.Errorf("%d patterns and %d plain URLs in the registry", patterns, plain)
	}
}

// TestLinkCardStaleWithoutImage checks that a card without an image is refetched after a day.
func TestLinkCardStaleWithoutImage(t *testing.T) {
	t.Parallel()
	if LinkCardNoImageRefetchAfter != 24*time.Hour || LinkCardRefetchAfter != 14*24*time.Hour {
		t.Errorf("refetch after %v without an image, %v with one", LinkCardNoImageRefetchAfter, LinkCardRefetchAfter)
	}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	bare, full := LinkCard{FetchedAt: at}, LinkCard{FetchedAt: at, ImageMediaID: "image"}
	if bare.Stale(at.Add(LinkCardNoImageRefetchAfter - time.Millisecond)) {
		t.Error("a card without an image is stale before 24 hours")
	}
	if !bare.Stale(at.Add(LinkCardNoImageRefetchAfter)) {
		t.Error("a card without an image is fresh after 24 hours")
	}
	if full.Stale(at.Add(LinkCardNoImageRefetchAfter)) {
		t.Error("a card with an image is stale after 24 hours")
	}
}
