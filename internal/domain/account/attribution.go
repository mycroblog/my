// SPDX-License-Identifier: AGPL-3.0-only

package account

import (
	"slices"
	"strings"
)

// MaxAttributionDomains is the most domains a local profile may list as its attribution domains
// (the same limit as Mastodon).
const MaxAttributionDomains = 100

// NormalizeAttributionDomains returns the attribution domains that entries, as their owner typed
// them, name: the websites whose pages may credit the account with fediverse:creator (FEP-2345,
// ADR-0062 §5). An entry may be a URL or a wildcard of a domain: only its host is kept, as
// canonicalHost writes it (A-labels in lower case), and a domain is listed once. It fails with a
// *ProfileError of PropertyAttributionDomains: ProblemInvalid with the Index and the Value of the
// first entry that is not a domain name (an IP address and a single label are none), or
// ProblemTooMany for more than MaxAttributionDomains different domains. A nil canonicalHost accepts
// no entry.
func NormalizeAttributionDomains(entries []string, canonicalHost func(string) (string, error)) ([]string, error) {
	var out []string
	for i, e := range entries {
		d, ok := attributionDomain(e, canonicalHost)
		if !ok {
			return nil, &ProfileError{Property: PropertyAttributionDomains, Problem: ProblemInvalid, Index: i, Value: strings.TrimSpace(e)}
		}
		if slices.Contains(out, d) {
			continue
		}
		if len(out) == MaxAttributionDomains {
			return nil, &ProfileError{Property: PropertyAttributionDomains, Problem: ProblemTooMany, Max: MaxAttributionDomains}
		}
		out = append(out, d)
	}
	return out, nil
}

// attributionDomain returns the domain that a typed entry names, false when it names none.
func attributionDomain(entry string, canonicalHost func(string) (string, error)) (string, bool) {
	if canonicalHost == nil {
		return "", false
	}
	h := strings.TrimSpace(entry)
	for _, scheme := range []string{"http://", "https://"} {
		if len(h) >= len(scheme) && strings.EqualFold(h[:len(scheme)], scheme) {
			h = h[len(scheme):]
			break
		}
	}
	if end := strings.IndexAny(h, "/?#:"); end >= 0 {
		h = h[:end]
	}
	d, err := canonicalHost(strings.TrimPrefix(h, "*."))
	if err != nil {
		return "", false
	}
	dot := strings.LastIndexByte(d, '.')
	if dot < 0 || numericLabel(d[dot+1:]) {
		return "", false
	}
	return d, true
}

// numericLabel reports whether a host that ends in label is an IPv4 address to a browser, also in
// its short and hexadecimal forms (the WHATWG URL Standard's "ends in a number").
func numericLabel(label string) bool {
	digits, set := label, "0123456789"
	if hex, ok := strings.CutPrefix(label, "0x"); ok {
		digits, set = hex, "0123456789abcdef"
	}
	return strings.Trim(digits, set) == ""
}
