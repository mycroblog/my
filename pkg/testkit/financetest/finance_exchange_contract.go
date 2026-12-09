// SPDX-License-Identifier: AGPL-3.0-only

package financetest

import (
	"errors"
	"slices"
	"testing"
	"time"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/pkg/testkit"
)

// The exchange rates of FinanceRepositoryContract (ADR-0067 §24): a rate entered by hand is kept
// as it was given, with its pair, canonical rate, effective date (today by default), source, and
// who recorded it when; the history of a pair lists its rates the last recorded first, in pages,
// without those of the inverse pair; the current rates are the rates in effect today, one per
// pair; an invalid rate, a date after today, and any rate while the rates come from a plugin write
// nothing; and a plugin's rate keeps its provider.

var financeExchangeRateCases = []struct {
	name string
	run  func(t *testing.T, e *financeEnv)
}{
	{"RecordsAndListsExchangeRates", financeRatesRecord},
	{"ListsTheCurrentExchangeRates", financeRatesCurrent},
	{"RefusesInvalidExchangeRates", financeRatesInvalid},
	{"RefusesExchangeRatesByHandFromAPlugin", financeRatesFromPlugin},
	{"KeepsTheProviderOfAPluginRate", financeRatesPluginProvider},
}

var usdJPY = finance.Pair{From: "USD", To: "JPY"}

// addRate records a rate by hand and advances the clock, so that the rates are recorded in order.
func (e *financeEnv) addRate(t *testing.T, pair finance.Pair, rate string, effectiveOn *finance.Date, by string) finance.ExchangeRate {
	t.Helper()
	r, err := e.svc.AddRate(t.Context(), appfinance.AddRateInput{Pair: pair, Rate: rate, EffectiveOn: effectiveOn}, by)
	if err != nil {
		t.Fatalf("AddRate(%s %s) = %v", pair, rate, err)
	}
	e.clock.Advance(time.Second)
	return r
}

func rateIDs(rates []finance.ExchangeRate) []string {
	ids := make([]string, len(rates))
	for i, r := range rates {
		ids[i] = r.ID
	}
	return ids
}

// sameRate reports whether a and b are the same recorded rate, field by field.
func sameRate(a, b finance.ExchangeRate) bool {
	return a.ID == b.ID && a.Pair == b.Pair && a.Rate == b.Rate && a.EffectiveOn == b.EffectiveOn && a.Source == b.Source &&
		a.Provider == b.Provider && a.RecordedByUserID == b.RecordedByUserID && a.RecordedAt.Equal(b.RecordedAt)
}

func financeRatesRecord(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	if e.svc.RateMode() != finance.RateNative {
		t.Errorf("RateMode = %q, want the default native", e.svc.RateMode())
	}
	by := testkit.NamedID("treasurer")
	at := e.clock.Now()
	first := e.addRate(t, usdJPY, "150", financeDatePtr(t, "2026-04-01"), by)
	if first.ID == "" || first.Pair != usdJPY || first.Rate != "150" || first.EffectiveOn.String() != "2026-04-01" ||
		first.Source != finance.RateNative || first.Provider != (finance.RateProvider{}) || first.RecordedByUserID != by ||
		!first.RecordedAt.Equal(at) {
		t.Errorf("AddRate = %+v", first)
	}
	// Today (UTC) by default, the rate in its canonical form, from the CLI.
	second := e.addRate(t, usdJPY, "0155.50", nil, "")
	if second.EffectiveOn != todayOf(e.clock) || second.Rate != "155.5" || second.RecordedByUserID != "" {
		t.Errorf("AddRate(today) = %+v, want effective on %s, rate 155.5", second, todayOf(e.clock))
	}
	// Of the inverse pair: a history of its own.
	inverse := e.addRate(t, usdJPY.Inverse(), "0.0067", financeDatePtr(t, "2026-10-01"), by)
	// An earlier date than the rates before, recorded last.
	third := e.addRate(t, usdJPY, "140", financeDatePtr(t, "2025-01-01"), by)

	history, err := e.svc.RateHistory(ctx, usdJPY, "", 10)
	if err != nil {
		t.Fatalf("RateHistory = %v", err)
	}
	if got, want := rateIDs(history), []string{third.ID, second.ID, first.ID}; !slices.Equal(got, want) {
		t.Fatalf("RateHistory(USD:JPY) = %v, want the last recorded first %v", got, want)
	}
	for i, want := range []finance.ExchangeRate{third, second, first} {
		if !sameRate(history[i], want) {
			t.Errorf("history[%d] = %+v\nwant %+v", i, history[i], want)
		}
	}
	if inv, err := e.svc.RateHistory(ctx, usdJPY.Inverse(), "", 10); err != nil || !slices.Equal(rateIDs(inv), []string{inverse.ID}) {
		t.Errorf("RateHistory(JPY:USD) = %v, %v; want only %s", rateIDs(inv), err, inverse.ID)
	}
	if none, err := e.svc.RateHistory(ctx, finance.Pair{From: "EUR", To: "JPY"}, "", 10); err != nil || len(none) != 0 {
		t.Errorf("RateHistory(EUR:JPY) = %v, %v; want none", rateIDs(none), err)
	}

	// In pages of one.
	var paged []string
	before := ""
	for range 4 {
		page, err := e.svc.RateHistory(ctx, usdJPY, before, 1)
		if err != nil {
			t.Fatalf("RateHistory(before %q) = %v", before, err)
		}
		if len(page) == 0 {
			break
		}
		if len(page) != 1 {
			t.Fatalf("RateHistory(limit 1) = %d rates", len(page))
		}
		paged = append(paged, page[0].ID)
		before = page[0].ID
	}
	if want := []string{third.ID, second.ID, first.ID}; !slices.Equal(paged, want) {
		t.Errorf("pages = %v, want %v", paged, want)
	}

	// Every rate, in the order recorded.
	all, err := e.h.Finance.AllExchangeRates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rateIDs(all), []string{first.ID, second.ID, inverse.ID, third.ID}; !slices.Equal(got, want) {
		t.Errorf("AllExchangeRates = %v, want %v", got, want)
	}
	if i := slices.IndexFunc(all, func(r finance.ExchangeRate) bool { return r.ID == inverse.ID }); i < 0 || !sameRate(all[i], inverse) {
		t.Errorf("AllExchangeRates has %+v, want %+v", all, inverse)
	}
}

// todayOf returns the UTC date of the clock's time: the "today" of the finance services.
func todayOf(c *testkit.Clock) finance.Date { return finance.DateOf(c.Now().UTC()) }

func financeRatesCurrent(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	if cur, err := e.svc.CurrentRates(ctx); err != nil || len(cur) != 0 {
		t.Errorf("CurrentRates(none) = %+v, %v; want none", cur, err)
	}
	// The clock is on 2026-10-20.
	e.addRate(t, usdJPY, "150", financeDatePtr(t, "2026-01-01"), "")
	usdJPYOct := e.addRate(t, usdJPY, "151", financeDatePtr(t, "2026-10-01"), "")
	e.addRate(t, finance.Pair{From: "EUR", To: "USD"}, "1.10", financeDatePtr(t, "2026-09-01"), "")
	eurUSDFix := e.addRate(t, finance.Pair{From: "EUR", To: "USD"}, "1.09", financeDatePtr(t, "2026-09-01"), "")
	eurJPY := e.addRate(t, finance.Pair{From: "EUR", To: "JPY"}, "165", financeDatePtr(t, "2026-10-20"), "")
	// A rate of a date before the one in effect does not replace it.
	e.addRate(t, usdJPY, "149", financeDatePtr(t, "2026-09-30"), "")

	cur, err := e.svc.CurrentRates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rateIDs(cur), []string{eurJPY.ID, eurUSDFix.ID, usdJPYOct.ID}; !slices.Equal(got, want) {
		t.Errorf("CurrentRates = %v, want %v (EUR:JPY, EUR:USD, USD:JPY)", got, want)
	}
	if len(cur) == 3 && (cur[1].Rate != "1.09" || cur[2].Rate != "151") {
		t.Errorf("CurrentRates = %+v", cur)
	}
}

func financeRatesInvalid(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	today := todayOf(e.clock)
	tomorrow := today.AddDays(1)
	for _, tc := range []struct {
		name string
		in   appfinance.AddRateInput
		want error
	}{
		{"a pair of one currency", appfinance.AddRateInput{Pair: finance.Pair{From: "USD", To: "USD"}, Rate: "1"}, finance.ErrSameCurrency},
		{"an unknown currency", appfinance.AddRateInput{Pair: finance.Pair{From: "USD", To: "ABC"}, Rate: "1"}, finance.ErrInvalidCurrency},
		{"a rate of zero", appfinance.AddRateInput{Pair: usdJPY, Rate: "0"}, finance.ErrInvalidRate},
		{"a negative rate", appfinance.AddRateInput{Pair: usdJPY, Rate: "-150"}, finance.ErrInvalidRate},
		{"a malformed rate", appfinance.AddRateInput{Pair: usdJPY, Rate: "1.5e2"}, finance.ErrInvalidRate},
		{"too many digits", appfinance.AddRateInput{Pair: usdJPY, Rate: "0.0000000000001"}, finance.ErrInvalidRate},
		{"a date after today", appfinance.AddRateInput{Pair: usdJPY, Rate: "150", EffectiveOn: &tomorrow}, appfinance.ErrRateAfterToday},
	} {
		if r, err := e.svc.AddRate(ctx, tc.in, ""); !errors.Is(err, tc.want) {
			t.Errorf("%s: AddRate = %+v, %v; want %v", tc.name, r, err, tc.want)
		}
	}
	all, err := e.h.Finance.AllExchangeRates(ctx)
	if err != nil || len(all) != 0 {
		t.Errorf("AllExchangeRates = %+v, %v; want nothing written", all, err)
	}
	// Today itself is accepted.
	if r := e.addRate(t, usdJPY, "150", &today, ""); r.EffectiveOn != today {
		t.Errorf("AddRate(today) = %+v", r)
	}
}

func financeRatesFromPlugin(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	svc := appfinance.NewService(appfinance.Deps{
		UnitOfWork: e.h.UnitOfWork, Repository: e.h.Finance, Clock: e.clock, IDs: testkit.NewIDGenerator(e.clock),
		ExchangeRates: finance.RatePlugin, Logger: DiscardLogger(),
	})
	if svc.RateMode() != finance.RatePlugin {
		t.Errorf("RateMode = %q, want plugin", svc.RateMode())
	}
	for _, by := range []string{testkit.NamedID("treasurer"), ""} {
		r, err := svc.AddRate(ctx, appfinance.AddRateInput{Pair: usdJPY, Rate: "150", EffectiveOn: financeDatePtr(t, "2026-04-01")}, by)
		if !errors.Is(err, appfinance.ErrRatesFromPlugin) {
			t.Errorf("AddRate(by %q) in plugin mode = %+v, %v; want ErrRatesFromPlugin", by, r, err)
		}
	}
	if all, err := e.h.Finance.AllExchangeRates(ctx); err != nil || len(all) != 0 {
		t.Errorf("AllExchangeRates = %+v, %v; want nothing written", all, err)
	}
}

func financeRatesPluginProvider(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	at := e.clock.Now()
	withURL := finance.ExchangeRate{
		ID: testkit.OrderedID(1), Pair: usdJPY, Rate: "150.25", EffectiveOn: financeDate(t, "2026-10-20"),
		Source: finance.RatePlugin, Provider: finance.RateProvider{Name: "Example Rates 為替", URL: "https://rates.example/usd-jpy?d=2026-10-20"},
		RecordedAt: at,
	}
	withoutURL := finance.ExchangeRate{
		ID: testkit.OrderedID(2), Pair: finance.Pair{From: "EUR", To: "JPY"}, Rate: "0.000000000001", EffectiveOn: financeDate(t, "0001-01-01"),
		Source: finance.RatePlugin, Provider: finance.RateProvider{Name: "Other Rates"}, RecordedAt: at.Add(time.Millisecond),
	}
	for _, r := range []finance.ExchangeRate{withURL, withoutURL} {
		if err := r.Validate(); err != nil {
			t.Fatalf("Validate(%+v) = %v", r, err)
		}
		if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return e.h.Finance.InsertExchangeRate(ctx, tx, r) }); err != nil {
			t.Fatalf("InsertExchangeRate = %v", err)
		}
	}
	all, err := e.h.Finance.AllExchangeRates(ctx)
	if err != nil || len(all) != 2 {
		t.Fatalf("AllExchangeRates = %+v, %v", all, err)
	}
	if !sameRate(all[0], withURL) || !sameRate(all[1], withoutURL) {
		t.Errorf("AllExchangeRates =\n%+v\nwant\n%+v\n%+v", all, withURL, withoutURL)
	}
	if page, err := e.h.Finance.ListExchangeRates(ctx, usdJPY, "", 10); err != nil || len(page) != 1 || !sameRate(page[0], withURL) {
		t.Errorf("ListExchangeRates(USD:JPY) = %+v, %v; want %+v", page, err, withURL)
	}
}
