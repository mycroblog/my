// SPDX-License-Identifier: AGPL-3.0-only

package account_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/domain/account"
)

// canonicalHost stands in for the federation module's: lower case, the A-label of one name, an IP
// address as itself, and an error for what is no host. The profile updates through the client API
// are tested with the real one.
func canonicalHost(host string) (string, error) {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || strings.ContainsAny(host, " /:@[]") && !strings.Contains(host, "::") {
		return "", errors.New("not a host")
	}
	return strings.ReplaceAll(host, "bücher", "xn--bcher-kva"), nil
}

// TestNormalizeAttributionDomains checks what is kept of the entries that users type (#4123): the
// host, in lower case and as its A-label, once, in the order of the entries.
func TestNormalizeAttributionDomains(t *testing.T) {
	for _, tt := range []struct {
		name          string
		entries, want []string
	}{
		{"none", nil, nil},
		{"plain", []string{"blog.example"}, []string{"blog.example"}},
		{"spaces around", []string{" \tblog.example \n"}, []string{"blog.example"}},
		{"upper case", []string{"Blog.EXAMPLE"}, []string{"blog.example"}},
		{"https URL", []string{"https://blog.example/"}, []string{"blog.example"}},
		{"http URL", []string{"http://blog.example"}, []string{"blog.example"}},
		{"upper-case scheme", []string{"HTTPS://blog.example"}, []string{"blog.example"}},
		{"path, query, and fragment", []string{"https://a.example/posts/1?x=https://b.example#top", "b.example?x", "c.example#top", "d.example/a"},
			[]string{"a.example", "b.example", "c.example", "d.example"}},
		{"port", []string{"blog.example:8443", "https://www.news.example:443/a"}, []string{"blog.example", "www.news.example"}},
		{"wildcard", []string{"*.blog.example", "https://*.news.example/a"}, []string{"blog.example", "news.example"}},
		{"IDN", []string{"https://Bücher.example/"}, []string{"xn--bcher-kva.example"}},
		{"duplicates", []string{"b.example", "a.example", "https://B.example/x", "*.a.example"}, []string{"b.example", "a.example"}},
		{"a domain and its subdomain", []string{"blog.example", "www.blog.example"}, []string{"blog.example", "www.blog.example"}},
	} {
		got, err := account.NormalizeAttributionDomains(tt.entries, canonicalHost)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s: NormalizeAttributionDomains(%q) = %q, %v; want %q", tt.name, tt.entries, got, err, tt.want)
		}
	}
}

// TestNormalizeAttributionDomainsRefusals checks that an entry that is no domain name is refused
// with its place and its text as typed, and that nothing is accepted without a canonicalHost.
func TestNormalizeAttributionDomainsRefusals(t *testing.T) {
	refused := func(name string, canonical func(string) (string, error), entries []string, index int) {
		t.Helper()
		got, err := account.NormalizeAttributionDomains(entries, canonical)
		var pe *account.ProfileError
		if !errors.As(err, &pe) || !errors.Is(err, account.ErrInvalidProfile) {
			t.Errorf("%s: NormalizeAttributionDomains(%q) = %q, %v; want a ProfileError", name, entries, got, err)
			return
		}
		if want := (account.ProfileError{Property: account.PropertyAttributionDomains, Problem: account.ProblemInvalid, Index: index, Value: entries[index]}); *pe != want {
			t.Errorf("%s: ProfileError = %+v, want %+v", name, *pe, want)
		}
	}
	for _, bad := range []string{
		"", "  ", "https://", "*.", "*", "/posts", // no host
		"localhost", " localhost ", "https://intranet/a", "example.", // a single label
		"192.0.2.1", "https://192.0.2.1:8080/", "2001:db8::1", "[2001:db8::1]", "https://[2001:db8::1]:443/a", // an IP address
		"two words.example", "a@b@c.example",
	} {
		refused("invalid", canonicalHost, []string{"blog.example", bad, "localhost"}, 1)
	}
	refused("without a canonicalHost", nil, []string{"blog.example"}, 0)
}

// TestNormalizeAttributionDomainsLimit checks that the limit of 100 counts different domains.
func TestNormalizeAttributionDomainsLimit(t *testing.T) {
	if account.MaxAttributionDomains != 100 {
		t.Errorf("MaxAttributionDomains = %d, want 100, as Mastodon", account.MaxAttributionDomains)
	}
	var entries []string
	for i := range account.MaxAttributionDomains {
		entries = append(entries, fmt.Sprintf("site%d.example", i))
	}
	full := append(slices.Clone(entries), "https://SITE0.example/", "*.site1.example")
	if got, err := account.NormalizeAttributionDomains(full, canonicalHost); err != nil || !slices.Equal(got, entries) {
		t.Errorf("100 domains and two duplicates = %d domains, %v; want the 100", len(got), err)
	}
	_, err := account.NormalizeAttributionDomains(append(entries, "another.example"), canonicalHost)
	var pe *account.ProfileError
	if !errors.As(err, &pe) || *pe != (account.ProfileError{Property: account.PropertyAttributionDomains, Problem: account.ProblemTooMany, Max: 100}) {
		t.Errorf("101 domains = %v, want ProblemTooMany of 100", err)
	}
}
