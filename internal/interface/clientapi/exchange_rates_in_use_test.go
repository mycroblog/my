// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

const (
	instanceRatesPath = "/instance/exchange_rates"
	financeRatesPath  = "/finance/exchange_rates"
)

// ratesInUse are the recorded rates of the tests of the rates in use, all of past dates: two
// revisions of USD:JPY entered by hand, JPY:EUR from a plugin whose provider has a URL, GBP:JPY from
// a plugin whose provider has none, and EUR:USD, a pair without the base currency JPY.
func ratesInUse(t *testing.T) []finance.ExchangeRate {
	t.Helper()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rate := func(id, from, to, value, on string, n int, source finance.RateSource, provider finance.RateProvider) finance.ExchangeRate {
		d, err := finance.ParseDate(on)
		if err != nil {
			t.Fatal(err)
		}
		return finance.ExchangeRate{
			ID: id, Pair: finance.Pair{From: finance.Currency(from), To: finance.Currency(to)}, Rate: value, EffectiveOn: d,
			Source: source, Provider: provider, RecordedAt: at.Add(time.Duration(n) * time.Minute),
		}
	}
	return []finance.ExchangeRate{
		rate("usd-jpy-jan", "USD", "JPY", "150", "2026-01-01", 1, finance.RateNative, finance.RateProvider{}),
		rate("usd-jpy-mar", "USD", "JPY", "155", "2026-03-01", 2, finance.RateNative, finance.RateProvider{}),
		rate("jpy-eur", "JPY", "EUR", "0.0061", "2026-02-01", 3, finance.RatePlugin, finance.RateProvider{Name: "Open Rates", URL: "https://rates.example/eur"}),
		rate("gbp-jpy", "GBP", "JPY", "190", "2026-02-02", 4, finance.RatePlugin, finance.RateProvider{Name: "No Link Rates"}),
		rate("eur-usd", "EUR", "USD", "1.08", "2026-01-01", 5, finance.RateNative, finance.RateProvider{}),
	}
}

// newRatesInUseEnv serves the rates in use with settings: carol holds view_finance, bob
// manage_finance, dave nothing.
func newRatesInUseEnv(t *testing.T, settings ...instance.CurrentSetting) *authEnv {
	t.Helper()
	s := settingsInstance{&fakeSettings{stored: settings}}
	e := newAuthEnv(t, func(o *clientapi.Options) {
		o.Permissions = fakePermissions{
			userOf(bobAccountID):   {identity.PermManageFinance},
			userOf(carolAccountID): {identity.PermViewFinance},
		}
		o.ExchangeRates = &fakeExchangeRates{rates: ratesInUse(t)}
		o.Settings, o.Instance = s.fakeSettings, s
		// The finance API answers 404 without the costs, as an instance without them would.
		o.Costs = &fakeCosts{}
	})
	e.auth.tokens["bob-read"] = bearer("read", bobAccountID)
	e.auth.tokens["carol-read"] = bearer("read", carolAccountID)
	e.auth.tokens["carol-finance"] = bearer("read:finance", carolAccountID)
	e.auth.tokens["carol-admin"] = bearer("admin", carolAccountID)
	e.auth.tokens["dave-read"] = bearer("read", daveAccountID)
	return e
}

func setting(key instance.SettingKey, value string) instance.CurrentSetting {
	return instance.CurrentSetting{Key: key, Value: value}
}

// readRatesInUse reads path as token ("" for anonymous), wants a 200 with cacheControl, and
// returns the answer and each rate as raw JSON.
func readRatesInUse(t *testing.T, e *authEnv, path, token, cacheControl string) (clientapi.ExchangeRatesInUse, []map[string]any) {
	t.Helper()
	res := e.send(t, http.MethodGet, path, token, "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s as %q = %d %+v, want 200", path, token, res.StatusCode, decodeProblem(t, res))
	}
	if got := res.Header.Get("Cache-Control"); got != cacheControl {
		t.Errorf("GET %s as %q: Cache-Control %q, want %q", path, token, got, cacheControl)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var out clientapi.ExchangeRatesInUse
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Rates []map[string]any `json:"rates"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		t.Fatal(err)
	}
	return out, raw.Rates
}

// wantRatesInUse checks the answer of the rates of ratesInUse to the base JPY: one entry for
// each currency with a rate with JPY, ordered by it, as recorded, the current revision only; the
// plugin's provider on its rates and nothing of a provider on the rate entered by hand.
func wantRatesInUse(t *testing.T, what string, out clientapi.ExchangeRatesInUse, raw []map[string]any) {
	t.Helper()
	if out.BaseCurrency != "JPY" {
		t.Errorf("%s: base_currency = %q, want JPY", what, out.BaseCurrency)
	}
	var got []string
	for _, r := range out.Rates {
		got = append(got, r.From+":"+r.To+"="+r.Rate+" from "+r.EffectiveOn+" "+string(r.Source))
	}
	want := []string{
		"JPY:EUR=0.0061 from 2026-02-01 plugin",
		"GBP:JPY=190 from 2026-02-02 plugin",
		"USD:JPY=155 from 2026-03-01 native",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s: rates = %q, want %q", what, got, want)
	}
	eur, gbp, usd := out.Rates[0], out.Rates[1], out.Rates[2]
	if eur.ProviderName == nil || *eur.ProviderName != "Open Rates" || eur.ProviderUrl == nil || *eur.ProviderUrl != "https://rates.example/eur" {
		t.Errorf("%s: the plugin's rate = %+v, want the provider Open Rates and its URL", what, eur)
	}
	if gbp.ProviderName == nil || *gbp.ProviderName != "No Link Rates" || gbp.ProviderUrl != nil {
		t.Errorf("%s: the plugin's rate without a URL = %+v, want the provider's name and no URL", what, gbp)
	}
	for _, key := range []string{"provider_name", "provider_url"} {
		if _, ok := raw[2][key]; ok {
			t.Errorf("%s: the rate entered by hand has %s: %v", what, key, raw[2])
		}
	}
	if usd.ProviderName != nil || usd.ProviderUrl != nil {
		t.Errorf("%s: the rate entered by hand = %+v, want no provider", what, usd)
	}
}

// TestInstanceExchangeRatesPublic checks the done-when of #4000 at the API: with a base currency
// and public costs or income, a signed-out visitor reads the current rate of each pair with the
// base currency, its date and its source, the provider's name and URL of a plugin's rate and none
// of a rate entered by hand, cached publicly; with a token the answer is cached privately.
func TestInstanceExchangeRatesPublic(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings []instance.CurrentSetting
	}{
		{"public costs (totals)", []instance.CurrentSetting{setting(instance.SettingFinanceVisibility, "totals")}},
		{"public costs (breakdown)", []instance.CurrentSetting{setting(instance.SettingFinanceVisibility, "breakdown")}},
		{"public income only", []instance.CurrentSetting{
			setting(instance.SettingFinanceVisibility, "private"), setting(instance.SettingIncomeVisibility, "totals"),
		}},
		{"public income with plans", []instance.CurrentSetting{setting(instance.SettingIncomeVisibility, "plans")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newRatesInUseEnv(t, append(tc.settings, setting(instance.SettingFinanceBaseCurrency, "JPY"))...)
			out, raw := readRatesInUse(t, e, instanceRatesPath, "", "public, max-age=60")
			wantRatesInUse(t, "anonymous", out, raw)
			out, raw = readRatesInUse(t, e, instanceRatesPath, "dave-read", "private, max-age=60")
			wantRatesInUse(t, "with a token", out, raw)
		})
	}
}

// TestInstanceExchangeRatesPrivate checks the done-when of #4000 at the API: with private costs and
// income, the public rates are a 404 to a signed-out visitor, while view_finance and
// manage_finance read them from the finance API, never cached; a user without either is a 403.
func TestInstanceExchangeRatesPrivate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings []instance.CurrentSetting
	}{
		{"by default", nil},
		{"set private", []instance.CurrentSetting{
			setting(instance.SettingFinanceVisibility, "private"), setting(instance.SettingIncomeVisibility, "private"),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newRatesInUseEnv(t, append(tc.settings, setting(instance.SettingFinanceBaseCurrency, "JPY"))...)
			res := e.send(t, http.MethodGet, instanceRatesPath, "", "")
			if res.StatusCode != http.StatusNotFound || res.Header.Get("Content-Type") != "application/problem+json" {
				t.Errorf("GET %s anonymously = %d %q, want a 404 problem", instanceRatesPath, res.StatusCode, res.Header.Get("Content-Type"))
			}
			for _, token := range []string{"carol-read", "carol-finance", "bob-read"} {
				out, raw := readRatesInUse(t, e, financeRatesPath, token, "private, no-store")
				wantRatesInUse(t, token, out, raw)
			}
			res = e.send(t, http.MethodGet, financeRatesPath, "dave-read", "")
			if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeMissingPermission {
				t.Errorf("GET %s without view_finance = %d %+v, want 403 missing-permission", financeRatesPath, res.StatusCode, p)
			}
			if res := e.send(t, http.MethodGet, financeRatesPath, "carol-admin", ""); res.StatusCode != http.StatusForbidden {
				t.Errorf("GET %s with an admin scope only = %d, want 403", financeRatesPath, res.StatusCode)
			}
			if res := e.send(t, http.MethodGet, financeRatesPath, "", ""); res.StatusCode != http.StatusUnauthorized {
				t.Errorf("GET %s anonymously = %d, want 401", financeRatesPath, res.StatusCode)
			}
		})
	}
}

// TestExchangeRatesInUseWithoutBaseCurrency checks that without a base currency both APIs are a
// 404, however public the costs and the income are and whoever asks.
func TestExchangeRatesInUseWithoutBaseCurrency(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings []instance.CurrentSetting
	}{
		{"never set", []instance.CurrentSetting{
			setting(instance.SettingFinanceVisibility, "breakdown"), setting(instance.SettingIncomeVisibility, "plans"),
		}},
		{"cleared", []instance.CurrentSetting{
			setting(instance.SettingFinanceVisibility, "breakdown"), setting(instance.SettingIncomeVisibility, "plans"),
			setting(instance.SettingFinanceBaseCurrency, ""),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newRatesInUseEnv(t, tc.settings...)
			for _, req := range []struct{ path, token string }{
				{instanceRatesPath, ""}, {instanceRatesPath, "carol-read"},
				{financeRatesPath, "carol-read"}, {financeRatesPath, "bob-read"},
			} {
				res := e.send(t, http.MethodGet, req.path, req.token, "")
				if res.StatusCode != http.StatusNotFound || res.Header.Get("Content-Type") != "application/problem+json" {
					t.Errorf("GET %s as %q without a base currency = %d %q, want a 404 problem", req.path, req.token, res.StatusCode,
						res.Header.Get("Content-Type"))
				}
			}
		})
	}
}
