// SPDX-License-Identifier: AGPL-3.0-only

package finance_test

import (
	"testing"
	"time"

	sqlitefinance "github.com/mycroblog/my/internal/adapter/db/sqlite/finance"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/flowtest"
	"github.com/mycroblog/my/pkg/testkit"
)

// TestServiceRatesInUse checks the rates in use of the page of the rates (#4000) on SQLite: each
// currency's rate with the base currency that applies today in UTC, whatever the clock's zone, as
// it was recorded and with its provider; one entry for both directions of a pair, no history, and
// nothing for an empty or unknown base currency.
func TestServiceRatesInUse(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := flowtest.SQLite(t, uow.Options{Retry: uow.RetryPolicy{MaxAttempts: 20}, Projectors: &uow.Projectors{}})
	repo := sqlitefinance.NewRepository(db)
	// 23:30 of October 20 in New York is October 21 in UTC.
	clock := testkit.NewClock(time.Date(2026, 10, 20, 23, 30, 0, 0, time.FixedZone("EDT", -4*60*60)))
	svc := appfinance.NewService(appfinance.Deps{UnitOfWork: db, Repository: repo, Clock: clock, IDs: testkit.NewIDGenerator(clock)})
	provider := finance.RateProvider{Name: "Open Rates", URL: "https://rates.example"}

	n := uint32(0)
	insert := func(from, to, rate, on string, provider finance.RateProvider) finance.ExchangeRate {
		t.Helper()
		d, err := finance.ParseDate(on)
		if err != nil {
			t.Fatal(err)
		}
		n++
		r := finance.ExchangeRate{
			ID: testkit.OrderedID(n), Pair: finance.Pair{From: finance.Currency(from), To: finance.Currency(to)}, Rate: rate, EffectiveOn: d,
			Source: finance.RatePlugin, Provider: provider, RecordedAt: clock.Now().Add(time.Duration(n) * time.Second),
		}
		if err := db.Tx(ctx, func(tx uow.Tx) error { return repo.InsertExchangeRate(ctx, tx, r) }); err != nil {
			t.Fatalf("InsertExchangeRate(%s) = %v", r.Pair, err)
		}
		return r
	}

	if got, err := svc.RatesInUse(ctx, "JPY"); err != nil || len(got) != 0 {
		t.Errorf("RatesInUse(JPY) of no rates = %+v, %v; want none", got, err)
	}

	sep, err := finance.ParseDate("2026-09-01")
	if err != nil {
		t.Fatal(err)
	}
	native, err := svc.AddRate(ctx, appfinance.AddRateInput{Pair: finance.Pair{From: "USD", To: "JPY"}, Rate: "150", EffectiveOn: &sep}, testkit.NamedID("treasurer"))
	if err != nil {
		t.Fatalf("AddRate = %v", err)
	}
	insert("USD", "JPY", "152", "2026-10-20", provider)
	// The inverse pair, effective today in UTC: it replaces the rates of the other direction.
	today := insert("JPY", "USD", "0.0065", "2026-10-21", provider)
	eur := insert("EUR", "JPY", "160", "2026-10-01", finance.RateProvider{Name: "No Link"})
	insert("EUR", "USD", "1.08", "2026-10-01", provider)

	got, err := svc.RatesInUse(ctx, "JPY")
	if err != nil {
		t.Fatalf("RatesInUse(JPY) = %v", err)
	}
	if len(got) != 2 || got[0].ID != eur.ID || got[1].ID != today.ID {
		t.Fatalf("RatesInUse(JPY) = %+v, want EUR:JPY then JPY:USD of 2026-10-21", got)
	}
	if r := got[1]; r.Pair != (finance.Pair{From: "JPY", To: "USD"}) || r.Rate != "0.0065" || r.EffectiveOn.String() != "2026-10-21" ||
		r.Source != finance.RatePlugin || r.Provider != provider {
		t.Errorf("the rate of USD = %+v, want JPY:USD 0.0065 of 2026-10-21 from %+v", r, provider)
	}
	if r := got[0]; r.Provider != (finance.RateProvider{Name: "No Link"}) {
		t.Errorf("the rate of EUR = %+v, want the provider without a URL", r)
	}

	// Of the base USD: the rates of EUR and JPY, the native rate of September no longer in use.
	got, err = svc.RatesInUse(ctx, "USD")
	if err != nil || len(got) != 2 || got[0].Pair != (finance.Pair{From: "EUR", To: "USD"}) || got[1].ID != today.ID {
		t.Errorf("RatesInUse(USD) = %+v, %v; want EUR:USD then JPY:USD", got, err)
	}

	// The next UTC day, a native rate of that day in the other direction applies, without a provider.
	clock.Set(time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC))
	next, err := svc.AddRate(ctx, appfinance.AddRateInput{Pair: native.Pair, Rate: "149"}, testkit.NamedID("treasurer"))
	if err != nil {
		t.Fatalf("AddRate(today) = %v", err)
	}
	got, err = svc.RatesInUse(ctx, "JPY")
	if err != nil || len(got) != 2 || got[1].ID != next.ID || got[1].Source != finance.RateNative || got[1].Provider != (finance.RateProvider{}) {
		t.Errorf("RatesInUse(JPY) the next day = %+v, %v; want the native USD:JPY 149", got, err)
	}

	for _, base := range []finance.Currency{"", "XYZ", "jpy", "JP"} {
		if got, err := svc.RatesInUse(ctx, base); err != nil || got != nil {
			t.Errorf("RatesInUse(%q) = %+v, %v; want nil", base, got, err)
		}
	}
}
