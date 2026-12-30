// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"errors"
	"io"
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// The links of the fields of profiles, and those with rel="me" of the pages they lead to, which the
// account module verifies (LinkVerifierDeps): it parses no HTML itself.

// ProfileLinks returns the addresses of the web pages that the HTML of a profile field links to,
// in order: its links without those of mentions and hashtags.
func ProfileLinks(valueHTML string) []string {
	links, _ := parseFieldLinks(valueHTML)
	return links
}

// FieldLink returns the link of a profile field that can be verified: the only thing in its value,
// over https and without credentials, which could pass for another host; "" for any other value.
func FieldLink(valueHTML string) string {
	links, alone := parseFieldLinks(valueHTML)
	if len(links) != 1 || !alone {
		return ""
	}
	u, err := url.Parse(links[0])
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return links[0]
}

// parseFieldLinks returns the web links of valueHTML, and whether there is no text outside them.
func parseFieldLinks(valueHTML string) (links []string, alone bool) {
	alone = true
	inLink := false
	z := html.NewTokenizer(strings.NewReader(valueHTML))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return links, alone
		case html.TextToken:
			if !inLink && strings.TrimSpace(string(z.Text())) != "" {
				alone = false
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "a" {
				inLink = false
			}
		case html.StartTagToken:
			t := z.Token()
			if t.Data != "a" {
				continue
			}
			classes := strings.Fields(tokenAttr(t, "class"))
			href := tokenAttr(t, "href")
			if slices.Contains(classes, "mention") || slices.Contains(classes, "hashtag") || href == "" {
				continue
			}
			inLink = true
			links = append(links, href)
		}
	}
}

func tokenAttr(t html.Token, name string) string {
	for _, a := range t.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

// HasMeLink reports whether the page r, served with contentType, has an <a> or a <link> with rel="me"
// whose href matches. It fails with the error that ended the page early, when no link was found before.
func HasMeLink(r io.Reader, contentType string, matches func(href string) bool) (bool, error) {
	body, err := charset.NewReader(r, contentType)
	if errors.Is(err, io.EOF) {
		return false, nil // an empty page
	}
	if err != nil {
		return false, err
	}
	z := html.NewTokenizer(body)
	for {
		switch z.Next() {
		case html.ErrorToken:
			if err := z.Err(); !errors.Is(err, io.EOF) {
				return false, err
			}
			return false, nil
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			if t.Data != "a" && t.Data != "link" {
				continue
			}
			if slices.Contains(strings.Fields(strings.ToLower(tokenAttr(t, "rel"))), "me") && matches(tokenAttr(t, "href")) {
				return true, nil
			}
		}
	}
}
