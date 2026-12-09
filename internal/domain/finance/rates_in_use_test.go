// SPDX-License-Identifier: AGPL-3.0-only

package finance_test

import (
	"slices"
	"testing"

	"github.com/mycroblog/my/internal/domain/finance"
)

// pluginRate is a rate that a plugin gave, from provider: one from is worth rate to from
// effectiveOn on, recorded n-th.
func pluginRate(t *testing.T, id, from, to, rate, effectiveOn string, n int, provider finance.RateProvider) finance.ExchangeRate {
	t.Helper()
	r := nativeRate(t, id, from, to, rate, effectiveOn, n)
	r.Source, r.Provider = finance.RatePlugin, provider
	return r
}

// TestRatesInUse covers the rates that the page of the rates shows (ADR-0067 §24, #4000): for each
// currency with a rate to or from the base, the one rate PickRate applies on the date, as it was
// recorded; one entry for both directions of a pair; no history; the pairs without the base left
// out; ordered by the currency other than the base.
func TestRatesInUse(t *testing.T) {
	provider := finance.RateProvider{Name: "Open Rates", URL: "https://rates.example"}
	usdJPYJan := nativeRate(t, "usd-jpy-jan", "USD", "JPY", "150", "2026-01-01", 1)
	usdJPYMar := nativeRate(t, "usd-jpy-mar", "USD", "JPY", "155", "2026-03-01", 2)
	// Recorded in the other direction, with a later effective date.
	jpyUSDMay := nativeRate(t, "jpy-usd-may", "JPY", "USD", "0.0064", "2026-05-01", 3)
	// Of one effective date in both directions, the last recorded applies.
	usdJPYJul := nativeRate(t, "usd-jpy-jul", "USD", "JPY", "140", "2026-07-01", 5)
	jpyUSDJul := nativeRate(t, "jpy-usd-jul", "JPY", "USD", "0.007", "2026-07-01", 4)
	// Recorded with the base first: its other currency, EUR, orders before GBP and USD.
	jpyEUR := pluginRate(t, "jpy-eur", "JPY", "EUR", "0.0061", "2026-02-01", 6, provider)
	gbpJPY := pluginRate(t, "gbp-jpy", "GBP", "JPY", "190", "2026-02-01", 7, finance.RateProvider{Name: "No Link"})
	// A pair without the base converts nothing.
	eurUSD := nativeRate(t, "eur-usd", "EUR", "USD", "1.08", "2026-01-01", 8)
	// A rate of a later date than the one asked does not apply yet.
	usdJPYDec := nativeRate(t, "usd-jpy-dec", "USD", "JPY", "170", "2026-12-01", 9)

	all := []finance.ExchangeRate{usdJPYDec, eurUSD, gbpJPY, jpyEUR, usdJPYJul, jpyUSDJul, jpyUSDMay, usdJPYMar, usdJPYJan}

	for _, tc := range []struct {
		name  string
		rates []finance.ExchangeRate
		base  finance.Currency
		on    string
		want  []finance.ExchangeRate
	}{
		{"no rates", nil, "JPY", "2026-06-01", nil},
		{"only pairs without the base", []finance.ExchangeRate{eurUSD}, "JPY", "2026-06-01", nil},
		{"one rate", []finance.ExchangeRate{usdJPYJan}, "JPY", "2026-06-01", []finance.ExchangeRate{usdJPYJan}},
		{"a date before the first rate takes the first", []finance.ExchangeRate{usdJPYMar, usdJPYJan}, "JPY", "2025-12-31",
			[]finance.ExchangeRate{usdJPYJan}},
		{"the latest revision, not the history", []finance.ExchangeRate{usdJPYJan, usdJPYMar}, "JPY", "2026-04-01",
			[]finance.ExchangeRate{usdJPYMar}},
		{"the inverse direction when it applies, as recorded", []finance.ExchangeRate{usdJPYJan, usdJPYMar, jpyUSDMay}, "JPY", "2026-06-01",
			[]finance.ExchangeRate{jpyUSDMay}},
		{"each currency once, ordered by the one other than the base", all, "JPY", "2026-03-15",
			[]finance.ExchangeRate{jpyEUR, gbpJPY, usdJPYMar}},
		{"one date in both directions: the last recorded", all, "JPY", "2026-07-01",
			[]finance.ExchangeRate{jpyEUR, gbpJPY, usdJPYJul}},
		{"a rate of a later date does not apply yet", all, "JPY", "2026-11-30",
			[]finance.ExchangeRate{jpyEUR, gbpJPY, usdJPYJul}},
		{"the rate of the date applies from it", all, "JPY", "2026-12-01",
			[]finance.ExchangeRate{jpyEUR, gbpJPY, usdJPYDec}},
		{"another base: the pairs of USD, ordered by the other currency", all, "USD", "2026-06-01",
			[]finance.ExchangeRate{eurUSD, jpyUSDMay}},
		{"a base with no rate", all, "CHF", "2026-06-01", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.rates)
			got := finance.RatesInUse(tc.rates, tc.base, rateDate(t, tc.on))
			if !slices.EqualFunc(got, tc.want, sameRate) {
				t.Errorf("RatesInUse(%s on %s) = %v, want %v", tc.base, tc.on, rateIDs(got), rateIDs(tc.want))
			}
			// The rates come back whole, as recorded: the direction, the rate, the source, and
			// the provider.
			for i := range min(len(got), len(tc.want)) {
				if got[i] != tc.want[i] {
					t.Errorf("RatesInUse(%s on %s)[%d] = %+v, want %+v", tc.base, tc.on, i, got[i], tc.want[i])
				}
			}
			if !slices.EqualFunc(tc.rates, before, sameRate) {
				t.Errorf("RatesInUse reordered its rates: %v, was %v", rateIDs(tc.rates), rateIDs(before))
			}
		})
	}
}

func sameRate(a, b finance.ExchangeRate) bool { return a.ID == b.ID }

func rateIDs(rates []finance.ExchangeRate) []string {
	ids := make([]string, 0, len(rates))
	for _, r := range rates {
		ids = append(ids, r.ID)
	}
	return ids
}
