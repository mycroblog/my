// SPDX-License-Identifier: AGPL-3.0-only

package financetest

import (
	"context"
	"slices"
	"sync"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
)

// FakeRateSource is the fake adapter of the appfinance.ExchangeRateSource port (ADR-0067 §24): an
// in-memory provider whose rates, provider, and failure the test sets. A fetch returns the rates
// set for the currencies asked, as they are, and the rates of AddExtra whatever was asked, so that
// a test can make it break the contract.
type FakeRateSource struct {
	mu       sync.Mutex
	rates    map[string]appfinance.FetchedRate
	extra    []appfinance.FetchedRate
	provider finance.RateProvider
	failure  error
	requests []appfinance.RatesRequest
}

// NewFakeRateSource returns a source of the provider with no rates.
func NewFakeRateSource(provider finance.RateProvider) *FakeRateSource {
	return &FakeRateSource{rates: map[string]appfinance.FetchedRate{}, provider: provider}
}

// SetRate sets the rate of r.Currency that a fetch returns when the currency is asked for.
func (f *FakeRateSource) SetRate(r appfinance.FetchedRate) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rates[r.Currency] = r
}

// AddExtra adds a rate that every fetch returns, after the rates asked for.
func (f *FakeRateSource) AddExtra(r appfinance.FetchedRate) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.extra = append(f.extra, r)
}

// SetProvider sets the provider that a fetch returns.
func (f *FakeRateSource) SetProvider(p finance.RateProvider) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.provider = p
}

// SetFailure makes every fetch fail with err until it is set to nil.
func (f *FakeRateSource) SetFailure(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failure = err
}

// Requests returns the requests of every fetch, failed ones included, in order.
func (f *FakeRateSource) Requests() []appfinance.RatesRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

// FetchRates implements appfinance.ExchangeRateSource.
func (f *FakeRateSource) FetchRates(ctx context.Context, req appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return appfinance.RatesSnapshot{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	req.Currencies = slices.Clone(req.Currencies)
	f.requests = append(f.requests, req)
	if f.failure != nil {
		return appfinance.RatesSnapshot{}, f.failure
	}
	snap := appfinance.RatesSnapshot{Provider: f.provider}
	for _, c := range req.Currencies {
		if r, ok := f.rates[string(c)]; ok {
			snap.Rates = append(snap.Rates, r)
		}
	}
	snap.Rates = append(snap.Rates, f.extra...)
	return snap, nil
}
