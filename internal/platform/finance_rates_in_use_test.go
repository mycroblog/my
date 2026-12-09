// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/app/identity"
	domainidentity "github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

// TestExchangeRatesInUse drives the rates of /about/costs/rates on SQLite (#4000, ADR-0067 §24):
// a 404 to everyone without a base currency; with one and private costs and income, a 404 to a
// signed-out visitor while view_finance reads them; with public costs, a signed-out visitor reads
// the one current rate of each pair with the base currency, in the direction it was recorded, with
// its date and its source, and no history.
func TestExchangeRatesInUse(t *testing.T) {
	t.Parallel()
	e := newAccountsEnv(t)
	ctx := t.Context()
	admin := e.user("alice")
	if _, err := e.app.Identity.CreateRole(ctx, identity.CreateRoleInput{
		Key: "finance-viewer", Position: 10, Permissions: []domainidentity.Permission{domainidentity.PermViewFinance},
	}); err != nil {
		t.Fatal(err)
	}
	pw := "correct horse battery staple"
	bob, err := e.app.Identity.RegisterLocalUser(ctx, identity.RegisterInput{Username: "bob", Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.app.Identity.GrantRole(ctx, identity.RoleChangeInput{UserID: bob.User.ID, RoleKey: "finance-viewer"}); err != nil {
		t.Fatal(err)
	}
	viewer := issueTokens(t, e.app, bob.User.ID, "").AccessToken
	carol, err := e.app.Identity.RegisterLocalUser(ctx, identity.RegisterInput{Username: "carol", Password: pw})
	if err != nil {
		t.Fatal(err)
	}
	member := issueTokens(t, e.app, carol.User.ID, "").AccessToken

	// Two revisions of USD:JPY, a later rate of the inverse pair, and a pair without the base.
	for _, body := range []map[string]string{
		{"from": "USD", "to": "JPY", "rate": "150", "effective_on": "2026-01-01"},
		{"from": "USD", "to": "JPY", "rate": "155", "effective_on": "2026-03-01"},
		{"from": "JPY", "to": "USD", "rate": "0.0064", "effective_on": "2026-05-01"},
		{"from": "EUR", "to": "USD", "rate": "1.08", "effective_on": "2026-01-01"},
		{"from": "EUR", "to": "JPY", "rate": "160.5", "effective_on": "2026-02-01"},
	} {
		addRate(e, admin, body)
	}

	notFound := func(path, token string) {
		t.Helper()
		res := e.do(http.MethodGet, path, token, nil, nil)
		if res.StatusCode != http.StatusNotFound || res.Header.Get("Content-Type") != "application/problem+json" {
			t.Errorf("GET %s as %q = %d %q, want a 404 problem", path, token, res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
	read := func(path, token, cacheControl string) {
		t.Helper()
		res := e.do(http.MethodGet, path, token, nil, nil)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s as %q = %d, want 200", path, token, res.StatusCode)
		}
		if got := res.Header.Get("Cache-Control"); got != cacheControl {
			t.Errorf("GET %s as %q: Cache-Control %q, want %q", path, token, got, cacheControl)
		}
		var out clientapi.ExchangeRatesInUse
		body := e.read(path, token, &out)
		var got []string
		for _, r := range out.Rates {
			got = append(got, r.From+":"+r.To+"="+r.Rate+" from "+r.EffectiveOn+" "+string(r.Source))
			if r.ProviderName != nil || r.ProviderUrl != nil {
				t.Errorf("GET %s: the rate entered by hand %+v names a provider", path, r)
			}
		}
		want := []string{"EUR:JPY=160.5 from 2026-02-01 native", "JPY:USD=0.0064 from 2026-05-01 native"}
		if out.BaseCurrency != "JPY" || !slices.Equal(got, want) {
			t.Errorf("GET %s as %q = base %q, rates %q; want JPY and %q", path, token, out.BaseCurrency, got, want)
		}
		for _, old := range []string{`"150"`, `"155"`, `"1.08"`, "2026-01-01", "2026-03-01"} {
			if strings.Contains(string(body), old) {
				t.Errorf("GET %s shows %s, a rate not in use: %s", path, old, body)
			}
		}
	}

	// No base currency: nothing to show, even with the costs and the income public.
	setSettings(e, admin, map[string]string{"finance_visibility": "breakdown", "income_visibility": "plans"})
	for _, token := range []string{"", viewer} {
		notFound("/instance/exchange_rates", token)
	}
	notFound("/finance/exchange_rates", viewer)
	notFound("/finance/exchange_rates", admin.token)

	// A base currency with private costs and income: only the finance viewers read the rates.
	setSettings(e, admin, map[string]string{"finance_base_currency": "JPY", "finance_visibility": "private", "income_visibility": "private"})
	notFound("/instance/exchange_rates", "")
	read("/finance/exchange_rates", viewer, "private, no-store")
	read("/finance/exchange_rates", admin.token, "private, no-store")
	res := e.do(http.MethodGet, "/finance/exchange_rates", member, nil, nil)
	if p := e.want(res, http.StatusForbidden, "GET /finance/exchange_rates without view_finance"); p != clientapi.ProblemTypeMissingPermission {
		t.Errorf("problem = %q, want missing-permission", p)
	}

	// Public costs: a signed-out visitor reads them.
	setSettings(e, admin, map[string]string{"finance_visibility": "totals"})
	read("/instance/exchange_rates", "", "public, max-age=60")
	read("/instance/exchange_rates", member, "private, max-age=60")

	// Public income alone is enough.
	setSettings(e, admin, map[string]string{"finance_visibility": "private", "income_visibility": "totals"})
	read("/instance/exchange_rates", "", "public, max-age=60")

	// Clearing the base currency hides them again.
	setSettings(e, admin, map[string]string{"finance_base_currency": ""})
	notFound("/instance/exchange_rates", "")
	notFound("/finance/exchange_rates", viewer)
}
