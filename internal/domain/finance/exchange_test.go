// SPDX-License-Identifier: AGPL-3.0-only

package finance_test

import (
	"errors"
	"math/big"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/domain/finance"
)

func rateDate(t *testing.T, s string) finance.Date {
	t.Helper()
	d, err := finance.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// recordedAt is the time of the n-th recording of a test: the later n, the later it was recorded.
func recordedAt(n int) time.Time {
	return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(n) * time.Minute)
}

// nativeRate is a rate entered by hand: one from is worth rate to from effectiveOn on, recorded
// n-th.
func nativeRate(t *testing.T, id, from, to, rate, effectiveOn string, n int) finance.ExchangeRate {
	t.Helper()
	return finance.ExchangeRate{
		ID: id, Pair: finance.Pair{From: finance.Currency(from), To: finance.Currency(to)}, Rate: rate,
		EffectiveOn: rateDate(t, effectiveOn), Source: finance.RateNative, RecordedAt: recordedAt(n),
	}
}

func rat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("bad rational %q", s)
	}
	return r
}

// TestParseRate covers the rates a person or a plugin may give: a plain decimal above zero with at
// most 12 digits before the point and 12 after it, answered in its canonical form.
func TestParseRate(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"150", "150", true},
		{"150.50", "150.5", true},
		{"0.0067", "0.0067", true},
		{"007.10", "7.1", true},
		{"1.000", "1", true},
		{"1", "1", true},
		{"999999999999", "999999999999", true},
		{"999999999999.999999999999", "999999999999.999999999999", true},
		{"0.000000000001", "0.000000000001", true},

		{"0", "", false},
		{"0.000", "", false},
		{"-1", "", false},
		{"-0.5", "", false},
		{"", "", false},
		{".", "", false},
		{"abc", "", false},
		{"1e3", "", false},
		{"1,000", "", false},
		{"1.2.3", "", false},
		{"NaN", "", false},
		{"Inf", "", false},
		{"１５０", "", false},
		{"1000000000000", "", false},    // 13 digits before the point
		{"0.0000000000001", "", false},  // 13 digits after the point
		{"1234567890123.5", "", false},  // 13 digits before the point with a fraction
		{"1.0000000000001", "", false},  // 13 significant digits after the point
		{"0.00000000000001", "", false}, // below 10^-12
		{"150\n", "", false},
	} {
		got, err := finance.ParseRate(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("ParseRate(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
			}
			continue
		}
		if !errors.Is(err, finance.ErrInvalidRate) {
			t.Errorf("ParseRate(%q) = %q, %v; want ErrInvalidRate", tc.in, got, err)
		}
	}
}

func TestPairValidate(t *testing.T) {
	if err := (finance.Pair{From: "USD", To: "JPY"}).Validate(); err != nil {
		t.Errorf("USD:JPY = %v, want valid", err)
	}
	for _, tc := range []struct {
		pair finance.Pair
		want error
	}{
		{finance.Pair{From: "USD", To: "USD"}, finance.ErrSameCurrency},
		{finance.Pair{From: "ABC", To: "JPY"}, finance.ErrInvalidCurrency},
		{finance.Pair{From: "USD", To: "ABC"}, finance.ErrInvalidCurrency},
		{finance.Pair{From: "usd", To: "JPY"}, finance.ErrInvalidCurrency},
		{finance.Pair{From: "", To: "JPY"}, finance.ErrInvalidCurrency},
	} {
		if err := tc.pair.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("Validate(%s) = %v, want %v", tc.pair, err, tc.want)
		}
	}
	p := finance.Pair{From: "USD", To: "JPY"}
	if p.String() != "USD:JPY" || p.Inverse() != (finance.Pair{From: "JPY", To: "USD"}) {
		t.Errorf("String = %q, Inverse = %v", p.String(), p.Inverse())
	}
}

func TestExchangeRateValidate(t *testing.T) {
	valid := nativeRate(t, "r1", "USD", "JPY", "150", "2026-04-01", 1)
	if err := valid.Validate(); err != nil {
		t.Fatalf("native rate = %v, want valid", err)
	}
	plugin := valid
	plugin.Source = finance.RatePlugin
	plugin.Provider = finance.RateProvider{Name: "Example Rates", URL: "https://rates.example/"}
	if err := plugin.Validate(); err != nil {
		t.Errorf("plugin rate with an https URL = %v, want valid", err)
	}
	plugin.Provider.URL = ""
	if err := plugin.Validate(); err != nil {
		t.Errorf("plugin rate without a URL = %v, want valid", err)
	}
	plugin.Provider.Name = strings.Repeat("あ", finance.MaxRateProvider)
	if err := plugin.Validate(); err != nil {
		t.Errorf("plugin rate with a name of %d characters = %v, want valid", finance.MaxRateProvider, err)
	}

	for _, tc := range []struct {
		name   string
		change func(r *finance.ExchangeRate)
		want   error
	}{
		{"a pair of one currency", func(r *finance.ExchangeRate) { r.Pair.To = "USD" }, finance.ErrSameCurrency},
		{"an unknown currency", func(r *finance.ExchangeRate) { r.Pair.From = "ABC" }, finance.ErrInvalidCurrency},
		{"a rate of zero", func(r *finance.ExchangeRate) { r.Rate = "0" }, finance.ErrInvalidRate},
		{"a rate not in its canonical form", func(r *finance.ExchangeRate) { r.Rate = "150.50" }, finance.ErrInvalidRate},
		{"a rate with leading zeros", func(r *finance.ExchangeRate) { r.Rate = "0150" }, finance.ErrInvalidRate},
		{"an unknown source", func(r *finance.ExchangeRate) { r.Source = "ecb" }, finance.ErrInvalidRateSource},
		{"no source", func(r *finance.ExchangeRate) { r.Source = "" }, finance.ErrInvalidRateSource},
		{"a native rate with a provider", func(r *finance.ExchangeRate) {
			r.Provider = finance.RateProvider{Name: "Example Rates"}
		}, finance.ErrInvalidRateSource},
		{"a plugin rate without a provider", func(r *finance.ExchangeRate) { r.Source = finance.RatePlugin }, finance.ErrInvalidRateSource},
		{"a plugin rate with a URL but no name", func(r *finance.ExchangeRate) {
			r.Source, r.Provider = finance.RatePlugin, finance.RateProvider{URL: "https://rates.example/"}
		}, finance.ErrInvalidRateSource},
		{"a plugin rate with a name too long", func(r *finance.ExchangeRate) {
			r.Source, r.Provider = finance.RatePlugin, finance.RateProvider{Name: strings.Repeat("a", finance.MaxRateProvider+1)}
		}, finance.ErrInvalidRateSource},
		{"a plugin rate with an http URL", func(r *finance.ExchangeRate) {
			r.Source, r.Provider = finance.RatePlugin, finance.RateProvider{Name: "Example Rates", URL: "http://rates.example/"}
		}, finance.ErrInvalidRateSource},
		{"a plugin rate with a URL that is not one", func(r *finance.ExchangeRate) {
			r.Source, r.Provider = finance.RatePlugin, finance.RateProvider{Name: "Example Rates", URL: "rates.example"}
		}, finance.ErrInvalidRateSource},
		{"a plugin rate with a URL too long", func(r *finance.ExchangeRate) {
			r.Source = finance.RatePlugin
			r.Provider = finance.RateProvider{Name: "Example Rates", URL: "https://rates.example/" + strings.Repeat("a", finance.MaxRateProviderURL)}
		}, finance.ErrInvalidRateSource},
	} {
		r := valid
		tc.change(&r)
		if err := r.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%s: Validate = %v, want %v", tc.name, err, tc.want)
		}
	}
}

func TestExchangeRateValue(t *testing.T) {
	r := nativeRate(t, "r1", "JPY", "USD", "0.0067", "2026-04-01", 1)
	v, err := r.Value()
	if err != nil || v.Cmp(big.NewRat(67, 10000)) != 0 {
		t.Errorf("Value(0.0067) = %v, %v; want 67/10000", v, err)
	}
	r.Rate = "0"
	if _, err := r.Value(); !errors.Is(err, finance.ErrInvalidRate) {
		t.Errorf("Value(0) = %v, want ErrInvalidRate", err)
	}
}

// TestPickRate covers the rate that converts a currency into the base on a date (ADR-0067 §24):
// the latest effective date not after it, else the first; the inverse pair as its inverse; the
// last recorded of one date, in either direction; no rate for a missing pair, for the base
// itself, or through a third currency.
func TestPickRate(t *testing.T) {
	usdJPYJan := nativeRate(t, "usd-jpy-jan", "USD", "JPY", "150", "2026-01-01", 1)
	usdJPYMar := nativeRate(t, "usd-jpy-mar", "USD", "JPY", "155.5", "2026-03-01", 2)
	eurUSD := nativeRate(t, "eur-usd", "EUR", "USD", "1.08", "2026-01-01", 3)
	// Of 2026-05-01, the rate recorded in the other direction is recorded last.
	usdJPYMay := nativeRate(t, "usd-jpy-may", "USD", "JPY", "160", "2026-05-01", 4)
	jpyUSDMay := nativeRate(t, "jpy-usd-may", "JPY", "USD", "0.0064", "2026-05-01", 5)
	// Of 2026-07-01, two rates of the same direction; the one recorded later comes first in the
	// slice, so that the order of the slice does not decide.
	usdJPYJulLate := nativeRate(t, "usd-jpy-jul-late", "USD", "JPY", "145", "2026-07-01", 7)
	usdJPYJulEarly := nativeRate(t, "usd-jpy-jul-early", "USD", "JPY", "140", "2026-07-01", 6)
	// A revision of the inverse pair only, after the others.
	jpyUSDSep := nativeRate(t, "jpy-usd-sep", "JPY", "USD", "0.008", "2026-09-01", 8)

	revisions := []finance.ExchangeRate{usdJPYJan, usdJPYMar}
	all := []finance.ExchangeRate{usdJPYJan, usdJPYMar, eurUSD, usdJPYMay, jpyUSDMay, usdJPYJulLate, usdJPYJulEarly, jpyUSDSep}

	for _, tc := range []struct {
		name           string
		rates          []finance.ExchangeRate
		currency, base finance.Currency
		on             string
		ok             bool
		wantID         string
		inverted       bool
		value          string
	}{
		{"a date before the first rate takes the first", revisions, "USD", "JPY", "2025-06-30", true, "usd-jpy-jan", false, "150"},
		{"the first effective date", revisions, "USD", "JPY", "2026-01-01", true, "usd-jpy-jan", false, "150"},
		{"a date between two revisions takes the earlier", revisions, "USD", "JPY", "2026-02-28", true, "usd-jpy-jan", false, "150"},
		{"the date of the second revision takes it", revisions, "USD", "JPY", "2026-03-01", true, "usd-jpy-mar", false, "311/2"},
		{"a date after the last revision takes the last", revisions, "USD", "JPY", "2027-01-01", true, "usd-jpy-mar", false, "311/2"},

		{"the inverse pair applies as its inverse", revisions, "JPY", "USD", "2026-02-28", true, "usd-jpy-jan", true, "1/150"},
		{"the inverse pair before its first rate", revisions, "JPY", "USD", "2025-06-30", true, "usd-jpy-jan", true, "1/150"},
		{"the inverse pair after a revision", revisions, "JPY", "USD", "2026-03-02", true, "usd-jpy-mar", true, "2/311"},

		{"one date in either direction: the last recorded", all, "USD", "JPY", "2026-05-01", true, "jpy-usd-may", true, "625/4"},
		{"one date in either direction, the other way round", all, "JPY", "USD", "2026-06-15", true, "jpy-usd-may", false, "0.0064"},
		{"one date in one direction: the last recorded", all, "USD", "JPY", "2026-07-01", true, "usd-jpy-jul-late", false, "145"},
		{"a later revision of the inverse pair only", all, "USD", "JPY", "2026-10-01", true, "jpy-usd-sep", true, "125"},
		{"the other pairs are ignored", all, "EUR", "USD", "2026-10-01", true, "eur-usd", false, "1.08"},

		{"a missing pair", revisions, "EUR", "JPY", "2026-03-01", false, "", false, ""},
		{"no rates at all", nil, "USD", "JPY", "2026-03-01", false, "", false, ""},
		{"no cross rate through a third currency", all, "EUR", "JPY", "2026-10-01", false, "", false, ""},
		{"the base itself needs no rate", all, "JPY", "JPY", "2026-10-01", false, "", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := finance.PickRate(tc.rates, tc.currency, tc.base, rateDate(t, tc.on))
			if ok != tc.ok {
				t.Fatalf("PickRate(%s→%s on %s) ok = %v, want %v (%+v)", tc.currency, tc.base, tc.on, ok, tc.ok, got)
			}
			if !ok {
				return
			}
			if got.Rate.ID != tc.wantID || got.Inverted != tc.inverted {
				t.Errorf("PickRate(%s→%s on %s) = %s inverted %v, want %s inverted %v", tc.currency, tc.base, tc.on,
					got.Rate.ID, got.Inverted, tc.wantID, tc.inverted)
			}
			want := rat(t, tc.value)
			if got.Value == nil || got.Value.Cmp(want) != 0 {
				t.Errorf("PickRate(%s→%s on %s) value = %v, want %v", tc.currency, tc.base, tc.on, got.Value, want)
			}
		})
	}
}

// TestPickRateDoesNotChangeTheRates checks that PickRate reads the rates without reordering them.
func TestPickRateDoesNotChangeTheRates(t *testing.T) {
	rates := []finance.ExchangeRate{
		nativeRate(t, "b", "USD", "JPY", "155", "2026-03-01", 2),
		nativeRate(t, "a", "USD", "JPY", "150", "2026-01-01", 1),
	}
	before := slices.Clone(rates)
	finance.PickRate(rates, "USD", "JPY", rateDate(t, "2026-02-01"))
	finance.CurrentRates(rates, rateDate(t, "2026-02-01"))
	for i := range rates {
		if rates[i].ID != before[i].ID {
			t.Fatalf("rates reordered: %v", rates)
		}
	}
}

func TestRateInEffect(t *testing.T) {
	jan := nativeRate(t, "jan", "USD", "JPY", "150", "2026-01-01", 1)
	mar := nativeRate(t, "mar", "USD", "JPY", "155", "2026-03-01", 2)
	marLater := nativeRate(t, "mar-later", "JPY", "USD", "0.0065", "2026-03-01", 3)
	rates := []finance.ExchangeRate{marLater, mar, jan}
	for on, want := range map[string]string{
		"2025-12-31": "jan",
		"2026-02-28": "jan",
		"2026-03-01": "mar-later",
		"2026-12-31": "mar-later",
	} {
		if got, ok := finance.RateInEffect(rates, rateDate(t, on)); !ok || got.ID != want {
			t.Errorf("RateInEffect(%s) = %s, %v; want %s", on, got.ID, ok, want)
		}
	}
	if got, ok := finance.RateInEffect(nil, rateDate(t, "2026-03-01")); ok {
		t.Errorf("RateInEffect(none) = %+v, true; want false", got)
	}
}

// TestCurrentRates checks that each pair shows the rate in effect on the date, ordered by the
// pair's currencies.
func TestCurrentRates(t *testing.T) {
	rates := []finance.ExchangeRate{
		nativeRate(t, "usd-jpy-jan", "USD", "JPY", "150", "2026-01-01", 1),
		nativeRate(t, "eur-usd", "EUR", "USD", "1.08", "2026-02-01", 2),
		nativeRate(t, "usd-jpy-mar", "USD", "JPY", "155", "2026-03-01", 3),
		nativeRate(t, "usd-jpy-future", "USD", "JPY", "170", "2026-12-01", 4),
		nativeRate(t, "eur-jpy", "EUR", "JPY", "160", "2026-01-15", 5),
		nativeRate(t, "usd-jpy-mar-fix", "USD", "JPY", "156", "2026-03-01", 6),
	}
	got := finance.CurrentRates(rates, rateDate(t, "2026-06-01"))
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ID)
	}
	if want := []string{"eur-jpy", "eur-usd", "usd-jpy-mar-fix"}; !slices.Equal(ids, want) {
		t.Errorf("CurrentRates = %v, want %v", ids, want)
	}
	if got := finance.CurrentRates(nil, rateDate(t, "2026-06-01")); len(got) != 0 {
		t.Errorf("CurrentRates(none) = %+v, want none", got)
	}
}
