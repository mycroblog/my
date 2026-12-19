// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/content"
)

// This file fills a link card from the oEmbed answer about its page (ADR-0062 §2, https://oembed.com/).
// Only the title, the author, the provider, the thumbnail, and the text that the html quotes are read;
// nothing of the html is embedded.

const (
	// oembedType is the media type of a link to a JSON oEmbed answer.
	oembedType = "application/json+oembed"
	// maxOEmbedURLSize is the longest URL of an oEmbed answer that a page may name, in bytes.
	maxOEmbedURLSize = 4096
)

// oembedAnswer is what a card takes from an oEmbed answer, as plain text within the limits of a card.
type oembedAnswer struct {
	title, author, provider string
	// quote is the text that the html quotes (quotedText), "" for none.
	quote string
	// thumbnail is the absolute http or https URL of the image, "" for none.
	thumbnail string
}

// parseOEmbed reads the JSON oEmbed answer body, served from finalURL. A member of another type than
// a string counts as missing.
func parseOEmbed(body []byte, finalURL string) (oembedAnswer, error) {
	base, err := url.Parse(finalURL)
	if err != nil {
		return oembedAnswer{}, err
	}
	var doc struct {
		Title        any `json:"title"`
		AuthorName   any `json:"author_name"`
		ProviderName any `json:"provider_name"`
		ThumbnailURL any `json:"thumbnail_url"`
		HTML         any `json:"html"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return oembedAnswer{}, err
	}
	out := oembedAnswer{
		title:    clip(plainText(jsonString(doc.Title)), content.MaxLinkCardTitle),
		author:   clip(plainText(jsonString(doc.AuthorName)), content.MaxLinkCardAuthorName),
		provider: clip(plainText(jsonString(doc.ProviderName)), content.MaxLinkCardSiteName),
		quote:    clip(quotedText(jsonString(doc.HTML)), content.MaxLinkCardTitle),
	}
	if u := resolveLink(base, jsonString(doc.ThumbnailURL)); u != nil && len(u.String()) <= content.MaxLinkCardImageURLSize {
		out.thumbnail = u.String()
	}
	return out, nil
}

// quotedText returns the plain text of the first <blockquote> of fragment, the html of an oEmbed answer
// that shows a post by quoting it: of its paragraphs when it has some, which leaves out the line that
// names the author, and without the links whose text is only an address.
func quotedText(fragment string) string {
	var all, paragraphs, link strings.Builder
	var inQuote, inParagraph, inLink, skip bool
	write := func(s string) {
		all.WriteString(s)
		if inParagraph {
			paragraphs.WriteString(s)
		}
	}
	endLink := func() {
		if s := link.String(); inLink && !isAddress(strings.TrimSpace(s)) {
			write(s)
		}
		link.Reset()
		inLink = false
	}
	z := html.NewTokenizer(strings.NewReader(fragment))
	for done := false; !done; {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			done = true
		case html.TextToken:
			switch {
			case !inQuote || skip:
			case inLink:
				link.Write(z.Text())
			default:
				write(string(z.Text()))
			}
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			name, _ := z.TagName()
			start := tt != html.EndTagToken
			switch atom.Lookup(name) {
			case atom.Blockquote:
				done = inQuote && !start
				inQuote = inQuote || start
			case atom.P:
				endLink()
				write(" ")
				inParagraph = inQuote && start
			case atom.A:
				endLink()
				inLink = inQuote && start
			case atom.Br, atom.Div, atom.Li:
				if inLink {
					link.WriteByte(' ')
				} else {
					write(" ")
				}
			case atom.Script, atom.Style:
				skip = start
			}
		}
	}
	endLink()
	if s := collapse(paragraphs.String()); s != "" {
		return s
	}
	return collapse(all.String())
}

// isAddress reports whether the text of a link is only an address, with or without its scheme.
func isAddress(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t\r\n") {
		return false
	}
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		return true
	}
	host, _, path := strings.Cut(s, "/")
	return path && strings.Contains(host, ".")
}

// namesOnlySite reports whether title says no more than the name of the site of page, or nothing.
func (p *linkCardPending) namesOnlySite(title, provider string) bool {
	for _, name := range []string{"", p.Card.SiteName, provider, content.LinkHost(p.FinalURL)} {
		if strings.EqualFold(title, name) {
			return true
		}
	}
	return false
}

// fillFromOEmbed asks for page.OEmbed and fills what the page lacks: a title that is not only that of
// the <title> element, the author, the site's name, and the image. When neither gives a title that says
// more than the name of the site, the text that the answer quotes is the title, else the author. A page that cannot have the answer
// stays as it is. The errors are a *LinkCardPostponed, the end of ctx, a failure of the stores, and,
// for a page without any title, the errRobotsAssumed of the endpoint.
func (l *LinkCards) fillFromOEmbed(ctx context.Context, page *linkCardPending) error {
	answer, err := l.fetchOEmbed(ctx, page.OEmbed)
	if err != nil && (!errors.Is(err, errRobotsAssumed) || page.Card.Title == "") {
		return err
	}
	page.OEmbed = ""
	if page.WeakTitle && answer.title != "" {
		page.Card.Title = answer.title
	}
	if page.WeakTitle && page.namesOnlySite(page.Card.Title, answer.provider) {
		quote := answer.quote
		if page.NoSnippet {
			quote = ""
		}
		page.Card.Title = cmp.Or(quote, page.Card.AuthorName, answer.author, page.Card.Title)
	}
	if page.Card.AuthorName == "" {
		page.Card.AuthorName = answer.author
	}
	if page.WeakSiteName && answer.provider != "" {
		page.Card.SiteName = answer.provider
	}
	if page.ImageURL == "" && !page.NoImage {
		page.ImageURL, page.ImageAlt = answer.thumbnail, ""
	}
	return nil
}

// fetchOEmbed requests the oEmbed answer at u as one fetch of its hosts, under the rules of a page:
// the refusals of its host, robots.txt, and the limits of the host, at every redirect. An answer that
// one of the first two refuses or that cannot be used is empty. The errors are a *LinkCardPostponed,
// errRobotsAssumed, the end of ctx, and a failure of the stores.
func (l *LinkCards) fetchOEmbed(ctx context.Context, u string) (oembedAnswer, error) {
	none := func(why string, err error) (oembedAnswer, error) {
		if ctx.Err() != nil {
			return oembedAnswer{}, ctx.Err()
		}
		l.d.Logger.DebugContext(ctx, "link card oEmbed answer not used", slog.String("url", u), slog.String("why", why), slog.Any("error", err))
		return oembedAnswer{}, nil
	}
	refused := func(err error) bool {
		return errors.Is(err, errLinkCardRefused) || errors.Is(err, errRobotsDisallowed) || errors.Is(err, errRobotsForbidden)
	}
	hold := l.newHostHold()
	defer hold.leave(ctx)
	// The check of a redirect's hop is also that of the first URL.
	check := l.checkRedirect(hold, l.fetchRefused)
	if err := check(ctx, u); refused(err) {
		return none("refused", err)
	} else if err != nil {
		return oembedAnswer{}, err
	}
	var stopped error
	resp, err := l.d.HTTP.Do(ctx, &kernel.HTTPRequest{
		URL: u, Purpose: kernel.HTTPPurposeOEmbed, Agent: kernel.HTTPAgentLinkCard, Header: l.fetchHeader(ctx, "application/json"),
		CheckRedirect: recordStop(&stopped, check),
	})
	if stopped != nil && !refused(stopped) {
		return oembedAnswer{}, stopped
	}
	if err != nil {
		return none("fetch", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if err := hold.throttled(ctx, u, resp); err != nil {
		return oembedAnswer{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return none(fmt.Sprintf("status %d", resp.StatusCode), nil)
	}
	body, err := resp.ReadAll()
	if err != nil {
		return none("read", err)
	}
	answer, err := parseOEmbed(body, resp.URL)
	if err != nil {
		return none("format", err)
	}
	// The directives of the answer are those of its own thumbnail and text.
	noSnippet, noImage := parseRobotsDirectives(resp.Header.Values("X-Robots-Tag"))
	if noImage {
		answer.thumbnail = ""
	}
	if noSnippet {
		answer.quote = ""
	}
	return answer, nil
}

// isOEmbedLink reports whether a link of these rel and type attributes is one to a JSON oEmbed answer.
func isOEmbedLink(rel, mediaType string) bool {
	mt, _, err := mime.ParseMediaType(mediaType)
	return err == nil && mt == oembedType && slices.Contains(strings.Fields(strings.ToLower(rel)), "alternate")
}

// oembedLink returns the URL of the oEmbed answer that href names on a page at base, "" when it is not
// an https URL that a card can ask for.
func oembedLink(base *url.URL, href string) string {
	u := resolveLink(base, href)
	if u == nil || u.Scheme != "https" {
		return ""
	}
	u.Fragment, u.RawFragment = "", ""
	if s := u.String(); len(s) <= maxOEmbedURLSize {
		return s
	}
	return ""
}

// oembedFromLinkHeader returns the URL of the first oEmbed answer that values, the Link headers of the
// response at finalURL (RFC 8288), name, "" for none.
func oembedFromLinkHeader(values []string, finalURL string) string {
	base, err := url.Parse(finalURL)
	if err != nil {
		return ""
	}
	for _, value := range values {
		for _, link := range splitQuoted(value, ',') {
			parts := splitQuoted(link, ';')
			href, ok := strings.CutPrefix(strings.TrimSpace(parts[0]), "<")
			if !ok || !strings.HasSuffix(href, ">") {
				continue
			}
			var rel, mediaType string
			for _, param := range parts[1:] {
				name, v, _ := strings.Cut(param, "=")
				v = strings.Trim(strings.TrimSpace(v), `"`)
				switch strings.ToLower(strings.TrimSpace(name)) {
				case "rel":
					rel = v
				case "type":
					mediaType = v
				}
			}
			if isOEmbedLink(rel, mediaType) {
				if u := oembedLink(base, strings.TrimSuffix(href, ">")); u != "" {
					return u
				}
			}
		}
	}
	return ""
}

// splitQuoted splits a header's value at sep outside "<...>" and quoted strings.
func splitQuoted(s string, sep byte) []string {
	var out []string
	start, quoted, inURL := 0, false, false
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quoted && c == '\\':
			i++
		case c == '"' && !inURL:
			quoted = !quoted
		case quoted:
		case c == '<':
			inURL = true
		case c == '>':
			inURL = false
		case c == sep && !inURL:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}
