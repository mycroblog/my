// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"fmt"

	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/domain/instance"
)

// The exchange rates that the converted totals use (ADR-0067 §24): GET /instance/exchange_rates
// to everyone while the costs or the income are public, and GET /finance/exchange_rates to the
// holders of view_finance. Both answer ExchangeRatesInUse, and a 404 without a base currency.

// ratesInUse returns the rates that convert the totals to the base currency of settings, or false
// when there is no base currency (or no exchange rates use cases), which converts nothing.
func (s *Server) ratesInUse(ctx context.Context, settings instance.Settings) (ExchangeRatesInUse, bool, error) {
	base := finance.Currency(settings.FinanceBaseCurrency())
	if base == "" || !base.Valid() || s.o.ExchangeRates == nil {
		return ExchangeRatesInUse{}, false, nil
	}
	rates, err := s.o.ExchangeRates.RatesInUse(ctx, base)
	if err != nil {
		return ExchangeRatesInUse{}, false, fmt.Errorf("clientapi: exchange rates in use: %w", err)
	}
	out := ExchangeRatesInUse{BaseCurrency: string(base), Rates: make([]ExchangeRateInUse, 0, len(rates))}
	for _, r := range rates {
		in := ExchangeRateInUse{
			From: string(r.Pair.From), To: string(r.Pair.To), Rate: r.Rate, EffectiveOn: r.EffectiveOn.String(),
			Source: ExchangeRateSource(r.Source),
		}
		if name := r.Provider.Name; name != "" {
			in.ProviderName = &name
		}
		if u := r.Provider.URL; u != "" {
			in.ProviderUrl = &u
		}
		out.Rates = append(out.Rates, in)
	}
	return out, true, nil
}

// GetInstanceExchangeRates serves GET /api/v1/instance/exchange_rates: the rates that the public
// totals use, while a base currency is set and finance_visibility or income_visibility publishes
// something (ADR-0067 §8, §17, §24); a 404 otherwise.
func (s *Server) GetInstanceExchangeRates(ctx context.Context, _ GetInstanceExchangeRatesRequestObject) (GetInstanceExchangeRatesResponseObject, error) {
	settings, err := s.instanceSettings(ctx)
	if err != nil {
		return nil, err
	}
	if settings.FinanceVisibility() == instance.FinancePrivate && settings.IncomeVisibility() == instance.IncomePrivate {
		return GetInstanceExchangeRatesdefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	out, ok, err := s.ratesInUse(ctx, settings)
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetInstanceExchangeRatesdefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	cache := publicCache(ctx)
	return GetInstanceExchangeRates200JSONResponse{Body: out, Headers: GetInstanceExchangeRates200ResponseHeaders{CacheControl: &cache}}, nil
}

// GetFinanceExchangeRates serves GET /api/v1/finance/exchange_rates: the rates that the totals
// use, for the holders of view_finance or manage_finance whatever the instance publishes, while a
// base currency is set; a 404 otherwise.
func (s *Server) GetFinanceExchangeRates(ctx context.Context, _ GetFinanceExchangeRatesRequestObject) (GetFinanceExchangeRatesResponseObject, error) {
	if _, p, err := s.requireFinanceViewer(ctx); err != nil || p != nil {
		if err != nil {
			return nil, err
		}
		return GetFinanceExchangeRatesdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	settings, err := s.instanceSettings(ctx)
	if err != nil {
		return nil, err
	}
	out, ok, err := s.ratesInUse(ctx, settings)
	if err != nil {
		return nil, err
	}
	if !ok {
		return GetFinanceExchangeRatesdefaultApplicationProblemPlusJSONResponse(s.notFoundResponse(ctx)), nil
	}
	cache := cachePrivateNoStore
	return GetFinanceExchangeRates200JSONResponse{Body: out, Headers: GetFinanceExchangeRates200ResponseHeaders{CacheControl: &cache}}, nil
}
