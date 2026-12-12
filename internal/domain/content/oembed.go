// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"net/url"
	"slices"
	"strings"
)

// This file finds the oEmbed endpoint of a URL in the bundled registry (ADR-0062 §2). The registry,
// oembed_providers.gen.go, is data made by scripts/oembed-providers; nothing here knows a service.

// oembedProvider is an endpoint of the registry with the patterns of the URLs that it answers about.
type oembedProvider struct {
	endpoint string
	patterns []string
}

// OEmbedRequestURL returns the URL that asks the bundled registry's endpoint about the first of urls
// that a pattern of the registry matches. It reports false when none does.
func OEmbedRequestURL(urls ...string) (string, bool) {
	for _, raw := range urls {
		u, ok := NormalizeLinkURL(raw)
		if !ok {
			continue
		}
		for _, p := range oembedProviders {
			if !slices.ContainsFunc(p.patterns, func(pattern string) bool { return MatchOEmbedPattern(pattern, raw) }) {
				continue
			}
			endpoint, err := url.Parse(p.endpoint)
			if err != nil {
				continue
			}
			q := endpoint.Query()
			q.Set("url", u)
			q.Set("format", "json")
			endpoint.RawQuery = q.Encode()
			return endpoint.String(), true
		}
	}
	return "", false
}

// MatchOEmbedPattern reports whether raw is a URL that pattern, a URL scheme of the oEmbed
// registry, covers. Only https matches, and a URL with credentials or a port, 443 too, never does. In the host, a label "*" stands for
// exactly one label, so that no pattern reaches the host of another site; after the host, "*" stands
// for any characters, of the path and the query. A pattern that ValidOEmbedPattern refuses matches
// nothing.
func MatchOEmbedPattern(pattern, raw string) bool {
	if !ValidOEmbedPattern(pattern) {
		return false
	}
	// NormalizeLinkURL drops the credentials and the default port, so they are refused before it.
	if written, err := url.Parse(raw); err != nil || written.User != nil || written.Port() != "" {
		return false
	}
	u, ok := NormalizeLinkURL(raw)
	if !ok {
		return false
	}
	u, ok = strings.CutPrefix(u, "https://")
	if !ok {
		return false
	}
	wantHost, want := splitOEmbedPattern(pattern)
	host, rest, _ := strings.Cut(u, "/")
	wantLabels, labels := strings.Split(wantHost, "."), strings.Split(host, ".")
	if len(wantLabels) != len(labels) {
		return false
	}
	for i, label := range labels {
		if wantLabels[i] != label && (wantLabels[i] != "*" || !isHostLabel(label)) {
			return false
		}
	}
	return globMatch(want, "/"+rest)
}

// ValidOEmbedPattern reports whether pattern is one that MatchOEmbedPattern can match: an https URL
// whose host names at least two labels, with "*" only as whole labels before them, so that it
// covers the hosts of one site and not every host.
func ValidOEmbedPattern(pattern string) bool {
	if !strings.HasPrefix(pattern, "https://") {
		return false
	}
	host, _ := splitOEmbedPattern(pattern)
	for strings.HasPrefix(host, "*.") {
		host = host[len("*."):]
	}
	labels := strings.Split(host, ".")
	return len(labels) >= 2 && !slices.ContainsFunc(labels, func(l string) bool { return !isHostLabel(l) })
}

// splitOEmbedPattern returns the host of an https pattern, lowercase, and what follows it, "/" when
// nothing does.
func splitOEmbedPattern(pattern string) (host, rest string) {
	s := strings.TrimPrefix(pattern, "https://")
	i := strings.IndexAny(s, "/?#")
	if i < 0 {
		return strings.ToLower(s), "/"
	}
	host, rest = strings.ToLower(s[:i]), s[i:]
	if rest[0] != '/' {
		rest = "/" + rest
	}
	return host, rest
}

// isHostLabel reports whether s is a label of a host name, in lowercase ASCII.
func isHostLabel(s string) bool {
	return s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-_") == ""
}

// globMatch reports whether s is pattern with each "*" replaced by any characters, or none. It takes
// at most len(pattern) * len(s) steps.
func globMatch(pattern, s string) bool {
	p, i, star, mark := 0, 0, -1, 0
	for i < len(s) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			star, mark = p, i
			p++
		case p < len(pattern) && pattern[p] == s[i]:
			p++
			i++
		case star >= 0:
			mark++
			p, i = star+1, mark
		default:
			return false
		}
	}
	return strings.Trim(pattern[p:], "*") == ""
}
