// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/mycroblog/my/internal/domain/content"
)

// LinkCardURL returns the URL whose card a revision shows (ADR-0062 §1), or "" for none: its
// FirstExternalLink, unless the revision has attachments or a poll, which show no card.
func LinkCardURL(rev content.Revision, localHosts []string) string {
	if len(rev.Attachments) > 0 || rev.Poll != nil {
		return ""
	}
	return FirstExternalLink(rev, localHosts)
}

// FirstExternalLink returns, normalized (content.NormalizeLinkURL), the first http or https link
// of a revision, the one a remote post attaches (FEP-8967) before those of the text, that is not a mention, a hashtag, or a URL of localHosts, or "" for
// none, whatever the revision's attachments or poll. A post whose current revision has one has a
// link (the timelines' Entry.HasLink). A local revision is read from the text its author typed
// (ParseText); a remote one from its sanitized HTML, where the links that the classes mention,
// hashtag, or u-url or rel="tag" mark, and those whose text starts with @ or #, are mentions and
// hashtags.
func FirstExternalLink(rev content.Revision, localHosts []string) string {
	links := TextLinks(rev)
	if rev.Remote != nil {
		links = append([]string{rev.Remote.AttachedLink}, links...)
	}
	for _, raw := range links {
		u, ok := content.NormalizeLinkURL(raw)
		if ok && !slices.Contains(localHosts, content.LinkHost(u)) {
			return u
		}
	}
	return ""
}

// TextLinks returns the href of each link of the text of a revision that is not a mention or a
// hashtag, in the order of the text, as they are written. A local revision of a post is read from
// the text its author typed (ParseText) when the revision carries it; any other, an article's
// included, from the first of its sanitized HTML bodies, where the images of an article's Markdown
// are no links, and where the links that the classes mention, hashtag, or u-url or rel="tag"
// mark, and those whose text starts with @ or #, are mentions and hashtags.
func TextLinks(rev content.Revision) []string {
	if rev.Source != nil && rev.Article == nil {
		var out []string
		for _, s := range ParseText(rev.Source.Text).Segments {
			if s.Kind == SegmentURL {
				out = append(out, s.Href)
			}
		}
		return out
	}
	// The bodies of a contentMap are translations of one text: the first one decides.
	if len(rev.Bodies) == 0 {
		return nil
	}
	return htmlLinks(rev.Bodies[0].ContentHTML)
}

// htmlLinks returns the href of each link of an HTML fragment that is not a mention or a
// hashtag, in document order.
func htmlLinks(fragment string) []string {
	var out []string
	z := html.NewTokenizer(strings.NewReader(fragment))
	var href string
	var inLink, skip bool
	var text strings.Builder
	finish := func() {
		if inLink && !skip {
			t := strings.TrimSpace(text.String())
			if !strings.HasPrefix(t, "@") && !strings.HasPrefix(t, "#") {
				out = append(out, href)
			}
		}
		inLink, skip = false, false
		text.Reset()
	}
	for {
		switch z.Next() {
		case html.ErrorToken:
			finish()
			return out
		case html.StartTagToken:
			name, hasAttr := z.TagName()
			if atom.Lookup(name) != atom.A {
				continue
			}
			finish()
			inLink, href = true, ""
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				switch string(k) {
				case "href":
					href = string(v)
				case "class":
					for _, c := range strings.Fields(string(v)) {
						if c == "mention" || c == "hashtag" || c == "u-url" {
							skip = true
						}
					}
				case "rel":
					if slices.Contains(strings.Fields(strings.ToLower(string(v))), "tag") {
						skip = true
					}
				}
			}
		case html.TextToken:
			if inLink {
				text.Write(z.Text())
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); atom.Lookup(name) == atom.A {
				finish()
			}
		}
	}
}
