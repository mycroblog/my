// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/instance"
)

// The exchange rates (ADR-0067 §24): the admin operations on /admin/exchange_rates
// (manage_finance, ADR-0058 server administration).

// ProblemTypeExchangeRatesFromPlugin is the 409 of a rate entered by hand while the rates come
// from a plugin (exchange_rates = plugin).
const ProblemTypeExchangeRatesFromPlugin = "/api/v1/problems/exchange-rates-from-plugin"

// ExchangeRates lists and records the exchange rates. *appfinance.Service implements it.
type ExchangeRates interface {
	RateMode() finance.RateSource
	AddRate(ctx context.Context, in appfinance.AddRateInput, byUserID string) (finance.ExchangeRate, error)
	CurrentRates(ctx context.Context) ([]finance.ExchangeRate, error)
	RatesInUse(ctx context.Context, base finance.Currency) ([]finance.ExchangeRate, error)
	RateHistory(ctx context.Context, pair finance.Pair, before string, limit int) ([]finance.ExchangeRate, error)
}

// requireExchangeRates checks the manage_finance permission and that the use cases are
// configured; it returns the problem to answer otherwise.
func (s *Server) requireExchangeRates(ctx context.Context) (*problem, error) {
	if p, err := s.requirePermission(ctx, identity.PermManageFinance); err != nil || p != nil {
		return p, err
	}
	if s.o.ExchangeRates == nil {
		p := s.notFoundResponse(ctx)
		return &p, nil
	}
	return nil, nil
}

func newExchangeRate(r finance.ExchangeRate) ExchangeRate {
	out := ExchangeRate{
		Id: r.ID, From: string(r.Pair.From), To: string(r.Pair.To), Rate: r.Rate, EffectiveOn: r.EffectiveOn.String(),
		Source: ExchangeRateSource(r.Source), RecordedAt: r.RecordedAt.UTC(),
	}
	if name := r.Provider.Name; name != "" {
		out.ProviderName = &name
	}
	if u := r.Provider.URL; u != "" {
		out.ProviderUrl = &u
	}
	return out
}

// ListExchangeRates serves GET /api/v1/admin/exchange_rates.
func (s *Server) ListExchangeRates(ctx context.Context, _ ListExchangeRatesRequestObject) (ListExchangeRatesResponseObject, error) {
	if p, err := s.requireExchangeRates(ctx); err != nil || p != nil {
		if err != nil {
			return nil, err
		}
		return ListExchangeRatesdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	var settings instance.Settings
	if s.o.Instance != nil {
		var err error
		if settings, err = s.o.Instance.Settings(ctx); err != nil {
			return nil, fmt.Errorf("clientapi: instance settings: %w", err)
		}
	}
	rates, err := s.o.ExchangeRates.CurrentRates(ctx)
	if err != nil {
		return nil, fmt.Errorf("clientapi: list exchange rates: %w", err)
	}
	out := ExchangeRateList{Source: ExchangeRateSource(s.o.ExchangeRates.RateMode()), Rates: make([]ExchangeRate, 0, len(rates))}
	if base := settings.FinanceBaseCurrency(); base != "" {
		out.BaseCurrency = &base
	}
	for _, r := range rates {
		out.Rates = append(out.Rates, newExchangeRate(r))
	}
	cache := cacheNoStore
	return ListExchangeRates200JSONResponse{Body: out, Headers: ListExchangeRates200ResponseHeaders{CacheControl: &cache}}, nil
}

// exchangeRateField names the property of the request that an error of AddRate rejects, and
// false for an error that is not about the request's values.
func exchangeRateField(err error, pair finance.Pair) (string, bool) {
	switch {
	case errors.Is(err, finance.ErrInvalidCurrency):
		if !pair.From.Valid() {
			return "from", true
		}
		return "to", true
	case errors.Is(err, finance.ErrSameCurrency):
		return "to", true
	case errors.Is(err, finance.ErrInvalidRate):
		return "rate", true
	case errors.Is(err, appfinance.ErrRateAfterToday), errors.Is(err, finance.ErrInvalidDate):
		return "effective_on", true
	}
	return "", false
}

// CreateExchangeRate serves POST /api/v1/admin/exchange_rates.
func (s *Server) CreateExchangeRate(ctx context.Context, req CreateExchangeRateRequestObject) (CreateExchangeRateResponseObject, error) {
	if p, err := s.requireExchangeRates(ctx); err != nil || p != nil {
		if err != nil {
			return nil, err
		}
		return CreateExchangeRatedefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	effective, err := parseCostDate(b.EffectiveOn)
	if err != nil {
		return CreateExchangeRatedefaultApplicationProblemPlusJSONResponse(s.unprocessable(ctx, "effective_on")), nil
	}
	pair := finance.Pair{From: finance.Currency(b.From), To: finance.Currency(b.To)}
	rate, err := s.o.ExchangeRates.AddRate(ctx, appfinance.AddRateInput{Pair: pair, Rate: b.Rate, EffectiveOn: effective}, v.UserID)
	if errors.Is(err, appfinance.ErrRatesFromPlugin) {
		l := s.Localizer(ctx)
		return CreateExchangeRatedefaultApplicationProblemPlusJSONResponse(
			s.problem(ctx, http.StatusConflict, ProblemTypeExchangeRatesFromPlugin, l.ServerErrorsFinanceExchangeRatesFromPlugin(), "")), nil
	}
	if err != nil {
		if name, ok := exchangeRateField(err, pair); ok {
			return CreateExchangeRatedefaultApplicationProblemPlusJSONResponse(s.unprocessable(ctx, name)), nil
		}
		return nil, fmt.Errorf("clientapi: add exchange rate %s: %w", pair, err)
	}
	cache := cacheNoStore
	return CreateExchangeRate201JSONResponse{Body: newExchangeRate(rate), Headers: CreateExchangeRate201ResponseHeaders{CacheControl: &cache}}, nil
}

// ListExchangeRateHistory serves GET /api/v1/admin/exchange_rates/{from}/{to}.
func (s *Server) ListExchangeRateHistory(ctx context.Context, req ListExchangeRateHistoryRequestObject) (ListExchangeRateHistoryResponseObject, error) {
	if p, err := s.requireExchangeRates(ctx); err != nil || p != nil {
		if err != nil {
			return nil, err
		}
		return ListExchangeRateHistorydefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	pair := finance.Pair{From: finance.Currency(req.From), To: finance.Currency(req.To)}
	if !pair.From.Valid() {
		return ListExchangeRateHistorydefaultApplicationProblemPlusJSONResponse(s.invalidParameterResponse(ctx, "from")), nil
	}
	if !pair.To.Valid() {
		return ListExchangeRateHistorydefaultApplicationProblemPlusJSONResponse(s.invalidParameterResponse(ctx, "to")), nil
	}
	q := s.parsePage(ctx, req.Params.Cursor, req.Params.Limit)
	if q.problem != nil {
		return ListExchangeRateHistorydefaultApplicationProblemPlusJSONResponse(*q.problem), nil
	}
	list, err := s.o.ExchangeRates.RateHistory(ctx, pair, q.before, q.limit+1)
	if err != nil {
		return nil, fmt.Errorf("clientapi: list exchange rates of %s: %w", pair, err)
	}
	list, last := trim(list, q.limit)
	page := ExchangeRatePage{Items: make([]ExchangeRate, 0, len(list))}
	for _, r := range list {
		page.Items = append(page.Items, newExchangeRate(r))
	}
	if last >= 0 {
		page.NextCursor = encodeCursor(list[last].ID)
	}
	cache := cacheNoStore
	return ListExchangeRateHistory200JSONResponse{Body: page, Headers: ListExchangeRateHistory200ResponseHeaders{CacheControl: &cache}}, nil
}
