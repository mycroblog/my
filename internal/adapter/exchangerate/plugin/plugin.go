// SPDX-License-Identifier: AGPL-3.0-only

// Package plugin is the finance.ExchangeRateSource that delegates to an operator's plugin of the kind exchange_rate
// (ADR-0146, ADR-0067 §24). It hands on what the plugin returns as it is: the finance module checks each rate, the
// provider's name, and its URL, since the plugin's output is not trusted (ADR-0146 §10).
package plugin

import (
	"context"
	"errors"
	"fmt"

	"github.com/mycroblog/my/internal/adapter/plugin/client"
	exchangeratev1 "github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/exchange_rate/v1"
	"github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/exchange_rate/v1/exchange_ratev1connect"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
)

// Source is the finance.ExchangeRateSource of a plugin.
type Source struct {
	conn   *client.Conn
	client exchange_ratev1connect.ExchangeRateServiceClient
}

// New returns the source that reaches its plugin through conn. It makes no call.
func New(conn *client.Conn) (*Source, error) {
	if conn == nil {
		return nil, errors.New("exchange rate plugin: no connection")
	}
	return &Source{conn: conn, client: exchange_ratev1connect.NewExchangeRateServiceClient(conn.RPC)}, nil
}

// Close closes the idle connections to the plugin.
func (s *Source) Close() error {
	s.conn.Close()
	return nil
}

// FetchRates implements finance.ExchangeRateSource. A failed call is appfinance.ErrRatesUnavailable, or the context's
// error when it ended; the error holds nothing of the plugin's text (ADR-0146 §10).
func (s *Source) FetchRates(ctx context.Context, req appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
	currencies := make([]string, len(req.Currencies))
	for i, c := range req.Currencies {
		currencies[i] = string(c)
	}
	res, err := s.client.GetRates(ctx, &exchangeratev1.GetRatesRequest{BaseCurrency: string(req.Base), Currencies: currencies})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return appfinance.RatesSnapshot{}, fmt.Errorf("exchange rate plugin: %w", ctxErr)
		}
		return appfinance.RatesSnapshot{}, fmt.Errorf("%w: %w", appfinance.ErrRatesUnavailable, err)
	}
	snap := appfinance.RatesSnapshot{
		Provider: finance.RateProvider{Name: res.GetProviderName(), URL: res.GetProviderUrl()},
		Rates:    make([]appfinance.FetchedRate, 0, len(res.GetRates())),
	}
	for _, r := range res.GetRates() {
		snap.Rates = append(snap.Rates, appfinance.FetchedRate{Currency: r.GetCurrency(), Rate: r.GetRate(), AsOf: r.GetAsOf()})
	}
	return snap, nil
}
