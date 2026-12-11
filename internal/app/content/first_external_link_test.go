// SPDX-License-Identifier: AGPL-3.0-only

package content_test

import (
	"testing"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/domain/content"
)

// externalLinkHosts are the hosts of this instance in these tests.
var externalLinkHosts = []string{"my.example"}

// localRevision is a revision of a local post whose author typed text.
func localRevision(text string) content.Revision {
	return content.Revision{
		Language: "en",
		Bodies:   []content.Body{{Language: "en", ContentHTML: "<p>" + text + "</p>"}},
		Source:   &content.Source{Text: text, Format: content.SourceTextPlain},
	}
}

// remoteRevision is a revision of a remote post whose sanitized HTML is html.
func remoteRevision(html string) content.Revision {
	return content.Revision{
		Language: "en",
		Bodies:   []content.Body{{Language: "en", ContentHTML: html}},
		Remote:   &content.RemoteRevisionSource{ActivityURI: "https://remote.example/activities/1", HTMLPolicyVersion: 1},
	}
}

func withMedia(rev content.Revision) content.Revision {
	rev.Attachments = []content.Attachment{{Position: 0, MediaID: "01890a5d-ac96-774b-bcce-b302099a8001"}}
	return rev
}

func withPoll(rev content.Revision) content.Revision {
	rev.Poll = &content.Poll{
		ID:      "01890a5d-ac96-774b-bcce-b302099a8002",
		Options: []content.PollOption{{Position: 0, Title: "yes"}, {Position: 1, Title: "no"}},
	}
	return rev
}

func TestFirstExternalLink(t *testing.T) {
	const (
		mention = `<a href="https://remote.example/@bob" class="u-url mention">@<span>bob</span></a>`
		hashtag = `<a href="https://remote.example/tags/cats" class="mention hashtag" rel="tag">#<span>cats</span></a>`
	)
	for _, tc := range []struct {
		name string
		rev  content.Revision
		want string
	}{
		{"local text without a link", localRevision("just words"), ""},
		{"local link", localRevision("read https://example.com/post please"), "https://example.com/post"},
		{"the first of two links", localRevision("https://example.com/a and https://example.org/b"), "https://example.com/a"},
		{"a normalized link", localRevision("see HTTPS://Example.COM:443/a?q=1#part"), "https://example.com/a?q=1"},
		{"local mentions and hashtags", localRevision("@bob@remote.example @carol #cats hi"), ""},
		{"a link of this instance", localRevision("see https://my.example/@alice/statuses/1"), ""},
		{"a link after one of this instance", localRevision("https://my.example/about then https://example.org/b"), "https://example.org/b"},
		{"not http", localRevision("ftp://example.com/file and mailto:alice@example.com"), ""},
		{"local link with media", withMedia(localRevision("https://example.com/post")), "https://example.com/post"},
		{"local link with a poll", withPoll(localRevision("https://example.com/post")), "https://example.com/post"},
		{"remote link", remoteRevision(`<p>read <a href="https://example.net/article">example.net/article</a></p>`), "https://example.net/article"},
		{
			"remote link after a mention and a hashtag",
			remoteRevision(`<p>` + mention + ` ` + hashtag + ` <a href="https://example.net/article">example.net/article</a></p>`),
			"https://example.net/article",
		},
		{"remote mention and hashtag only", remoteRevision(`<p>` + mention + ` ` + hashtag + ` hello</p>`), ""},
		{
			"remote links whose text starts with @ or #",
			remoteRevision(`<p><a href="https://remote.example/users/bob">@bob</a> <a href="https://remote.example/tagged/cats">#cats</a></p>`),
			"",
		},
		{"remote rel=tag", remoteRevision(`<p><a href="https://remote.example/t/cats" rel="tag">cats</a></p>`), ""},
		{"remote link of this instance", remoteRevision(`<p><a href="https://my.example/@alice">my.example/@alice</a></p>`), ""},
		{"remote link with media", withMedia(remoteRevision(`<p><a href="https://example.net/a">example.net/a</a></p>`)), "https://example.net/a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := appcontent.FirstExternalLink(tc.rev, externalLinkHosts); got != tc.want {
				t.Errorf("FirstExternalLink = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestLinkCardURLLeavesOutMediaAndPolls checks that a card is the first external link of a
// revision without attachments or a poll, while FirstExternalLink stays the same with them.
func TestLinkCardURLLeavesOutMediaAndPolls(t *testing.T) {
	plain := localRevision("read https://example.com/post")
	if got := appcontent.LinkCardURL(plain, externalLinkHosts); got != "https://example.com/post" {
		t.Errorf("LinkCardURL(plain) = %q, want the link", got)
	}
	for name, rev := range map[string]content.Revision{"media": withMedia(plain), "poll": withPoll(plain)} {
		if got := appcontent.LinkCardURL(rev, externalLinkHosts); got != "" {
			t.Errorf("LinkCardURL(%s) = %q, want none", name, got)
		}
		if got := appcontent.FirstExternalLink(rev, externalLinkHosts); got != "https://example.com/post" {
			t.Errorf("FirstExternalLink(%s) = %q, want the link", name, got)
		}
	}
	if got := appcontent.LinkCardURL(localRevision("see https://my.example/about"), externalLinkHosts); got != "" {
		t.Errorf("LinkCardURL(a link of this instance) = %q, want none", got)
	}
}

// localArticle is a revision of a local article whose author wrote markdown, shown as html.
func localArticle(markdown, html string) content.Revision {
	return content.Revision{
		Language: "en",
		Bodies:   []content.Body{{Language: "en", ContentHTML: html}},
		Source:   &content.Source{Text: markdown, Format: content.SourceTextPlain},
		Article:  &content.ArticleRevision{Title: "A title"},
	}
}

func TestFirstExternalLinkOfAnArticleReadsItsHTML(t *testing.T) {
	image := localArticle("The shop: ![the shop on a map](https://maps.example/flour.png)",
		`<p>The shop: <img src="https://maps.example/flour.png" alt="the shop on a map"></p>`)
	if got := appcontent.FirstExternalLink(image, externalLinkHosts); got != "" {
		t.Errorf("an article that only shows an image: FirstExternalLink = %q, want none", got)
	}
	link := localArticle("Read [the recipe](https://example.com/recipe).",
		`<p>Read <a href="https://example.com/recipe">the recipe</a>.</p>`)
	if got := appcontent.FirstExternalLink(link, externalLinkHosts); got != "https://example.com/recipe" {
		t.Errorf("an article with a link: FirstExternalLink = %q, want https://example.com/recipe", got)
	}
}
