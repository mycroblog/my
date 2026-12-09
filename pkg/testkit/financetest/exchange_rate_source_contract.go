// SPDX-License-Identifier: AGPL-3.0-only

package financetest

import (
	"context"
	"errors"
	"slices"
	"testing"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
)

// RateScenario is the provider's data that ExchangeRateSourceContract gives a factory: the provider
// it names, the rates it answers with (as it gives them, which the fetch checks, not the source), and
// whether it fails.
type RateScenario struct {
	Provider finance.RateProvider
	Rates    []appfinance.FetchedRate
	// Unavailable makes the provider fail every request.
	Unavailable bool
}

// ExchangeRateSourceFactory returns a source whose provider (a fake plugin, a fake) serves the
// scenario. The factory registers the cleanup of what it creates with t.Cleanup.
type ExchangeRateSourceFactory func(t *testing.T, s RateScenario) appfinance.ExchangeRateSource

// ExchangeRateSourceContract verifies an ExchangeRateSource adapter (ADR-0067 §24): it returns the
// provider and the rates as the provider gives them, leaving their checks to the fetch; it reports a
// provider that fails as ErrRatesUnavailable; and it stops when its context is canceled.
func ExchangeRateSourceContract(t *testing.T, factory ExchangeRateSourceFactory) {
	t.Helper()
	request := appfinance.RatesRequest{Base: "JPY", Currencies: []finance.Currency{"EUR", "USD"}}
	provider := finance.RateProvider{Name: "Example FX", URL: "https://fx.example"}

	t.Run("ReturnsTheRatesAndTheProvider", func(t *testing.T) {
		rates := []appfinance.FetchedRate{
			{Currency: "EUR", Rate: "162.95", AsOf: "2026-12-09"},
			{Currency: "USD", Rate: "152.3", AsOf: "2026-12-09"},
		}
		src := factory(t, RateScenario{Provider: provider, Rates: rates})
		got, err := src.FetchRates(t.Context(), request)
		if err != nil {
			t.Fatalf("FetchRates = %v", err)
		}
		if got.Provider != provider {
			t.Errorf("provider = %+v, want %+v", got.Provider, provider)
		}
		if !sameRates(got.Rates, rates) {
			t.Errorf("rates = %+v, want %+v", got.Rates, rates)
		}
	})

	t.Run("LeavesTheChecksToTheFetch", func(t *testing.T) {
		// A rate the fetch skips (not asked for, not a decimal) and a URL it drops still come back.
		odd := finance.RateProvider{Name: "Example FX", URL: "http://fx.example"}
		rates := []appfinance.FetchedRate{
			{Currency: "GBP", Rate: "191.42", AsOf: "2026-12-09"},
			{Currency: "USD", Rate: "a lot", AsOf: "yesterday"},
		}
		src := factory(t, RateScenario{Provider: odd, Rates: rates})
		got, err := src.FetchRates(t.Context(), request)
		if err != nil {
			t.Fatalf("FetchRates = %v", err)
		}
		if got.Provider != odd || !sameRates(got.Rates, rates) {
			t.Errorf("snapshot = %+v, want the provider %+v and the rates %+v as given", got, odd, rates)
		}
	})

	t.Run("NoRates", func(t *testing.T) {
		src := factory(t, RateScenario{Provider: provider})
		got, err := src.FetchRates(t.Context(), request)
		if err != nil {
			t.Fatalf("FetchRates = %v", err)
		}
		if len(got.Rates) != 0 || got.Provider != provider {
			t.Errorf("snapshot = %+v, want no rates from %+v", got, provider)
		}
	})

	t.Run("ReportsAnUnavailableProvider", func(t *testing.T) {
		src := factory(t, RateScenario{Provider: provider, Unavailable: true})
		if _, err := src.FetchRates(t.Context(), request); !errors.Is(err, appfinance.ErrRatesUnavailable) {
			t.Errorf("FetchRates = %v, want ErrRatesUnavailable", err)
		}
	})

	t.Run("StopsWhenCanceled", func(t *testing.T) {
		src := factory(t, RateScenario{Provider: provider})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := src.FetchRates(ctx, request); err == nil {
			t.Error("FetchRates with a canceled context succeeded")
		}
	})
}

func sameRates(got, want []appfinance.FetchedRate) bool {
	key := func(a, b appfinance.FetchedRate) int {
		if a.Currency != b.Currency {
			if a.Currency < b.Currency {
				return -1
			}
			return 1
		}
		if a.Rate < b.Rate {
			return -1
		}
		if a.Rate > b.Rate {
			return 1
		}
		return 0
	}
	g, w := slices.Clone(got), slices.Clone(want)
	slices.SortFunc(g, key)
	slices.SortFunc(w, key)
	return slices.Equal(g, w)
}

// RateSourceOf returns a FakeRateSource that serves the scenario: its rates as given, whatever is
// asked, and ErrRatesUnavailable when the scenario's provider is unavailable.
func RateSourceOf(s RateScenario) *FakeRateSource {
	f := NewFakeRateSource(s.Provider)
	for _, r := range s.Rates {
		f.AddExtra(r)
	}
	if s.Unavailable {
		f.SetFailure(appfinance.ErrRatesUnavailable)
	}
	return f
}
