// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"iter"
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
	for l := range linksOf(fragment) {
		if !l.marked && !strings.HasPrefix(l.text, "@") && !strings.HasPrefix(l.text, "#") {
			out = append(out, l.href)
		}
	}
	return out
}

// maxTagLinks bounds the links of a revision that tagLinks returns: far more than a text has
// spellings of its hashtags.
const maxTagLinks = 100

// tagLinks returns the links of bodies that are a hashtag of tags, the IDs of the hashtags the post
// declares by their normalized names: those whose text is "#" and such a name, whatever their class
// (Misskey gives none) and address. The Hashtag object's own href does not find them: Mastodon and
// Misskey write it in lowercase, the link of the text as its author typed it, and Akkoma gives none.
// Each address comes once, by tag and then in the order of the text.
func tagLinks(bodies []content.Body, tags map[string]string) []content.TagLink {
	if len(tags) == 0 {
		return nil
	}
	var out []content.TagLink
	seen := map[string]bool{}
	for _, b := range bodies {
		for l := range linksOf(b.ContentHTML) {
			name, ok := strings.CutPrefix(l.text, "#")
			if !ok || l.href == "" || seen[l.href] {
				continue
			}
			id, ok := tags[NormalizeTag(name)]
			if !ok {
				continue
			}
			if len(out) == maxTagLinks {
				break
			}
			seen[l.href] = true
			out = append(out, content.TagLink{TagID: id, URL: l.href})
		}
	}
	slices.SortStableFunc(out, func(a, b content.TagLink) int { return strings.Compare(a.TagID, b.TagID) })
	return out
}

// textLink is a link of an HTML fragment: its href, its text without the space around it, and
// whether a class or rel marks it as a mention or a hashtag.
type textLink struct {
	href, text string
	marked     bool
}

// linksOf returns the links of an HTML fragment, in document order.
func linksOf(fragment string) iter.Seq[textLink] {
	return func(yield func(textLink) bool) {
		z := html.NewTokenizer(strings.NewReader(fragment))
		var link textLink
		var inLink bool
		var text strings.Builder
		// finish yields the open link, if any, and reports whether to go on.
		finish := func() bool {
			if !inLink {
				return true
			}
			inLink = false
			link.text = strings.TrimSpace(text.String())
			text.Reset()
			return yield(link)
		}
		for {
			switch z.Next() {
			case html.ErrorToken:
				finish()
				return
			case html.StartTagToken:
				name, hasAttr := z.TagName()
				if atom.Lookup(name) != atom.A {
					continue
				}
				if !finish() {
					return
				}
				inLink, link = true, textLink{}
				for hasAttr {
					var k, v []byte
					k, v, hasAttr = z.TagAttr()
					link.read(string(k), string(v))
				}
			case html.TextToken:
				if inLink {
					text.Write(z.Text())
				}
			case html.EndTagToken:
				if name, _ := z.TagName(); atom.Lookup(name) == atom.A && !finish() {
					return
				}
			}
		}
	}
}

// read takes an attribute of the link.
func (l *textLink) read(key, value string) {
	switch key {
	case "href":
		l.href = value
	case "class":
		for _, c := range strings.Fields(value) {
			if c == "mention" || c == "hashtag" || c == "u-url" {
				l.marked = true
			}
		}
	case "rel":
		if slices.Contains(strings.Fields(strings.ToLower(value)), "tag") {
			l.marked = true
		}
	}
}
