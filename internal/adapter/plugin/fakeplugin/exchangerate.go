// SPDX-License-Identifier: AGPL-3.0-only

package fakeplugin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"connectrpc.com/connect/v2"

	exchangeratev1 "github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/exchange_rate/v1"
	"github.com/mycroblog/my/internal/adapter/plugin/gen/my/plugin/exchange_rate/v1/exchange_ratev1connect"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
)

type exchangeRateServer struct {
	exchange_ratev1connect.UnimplementedExchangeRateServiceHandler

	o Options
}

// GetRates implements exchange_ratev1connect.ExchangeRateServiceHandler.
func (s *exchangeRateServer) GetRates(ctx context.Context, req *exchangeratev1.GetRatesRequest) (*exchangeratev1.GetRatesResponse, error) {
	switch {
	case s.o.ExchangeRates == nil:
		return nil, connect.NewError(connect.CodeUnimplemented, "this fake has no exchange rates")
	case s.o.Block:
		<-ctx.Done()
		return nil, ctx.Err()
	case s.o.Broken:
		return &exchangeratev1.GetRatesResponse{}, nil
	}
	return getRates(ctx, s.o.ExchangeRates, req.GetBaseCurrency(), req.GetCurrencies())
}

// getRates answers a call from a port's source, as a plugin that holds its provider does: a failure of the source is
// unavailable.
func getRates(ctx context.Context, src appfinance.ExchangeRateSource, base string, currencies []string) (*exchangeratev1.GetRatesResponse, error) {
	req := appfinance.RatesRequest{Base: finance.Currency(base)}
	for _, c := range currencies {
		req.Currencies = append(req.Currencies, finance.Currency(c))
	}
	snap, err := src.FetchRates(ctx, req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, connect.NewError(connect.CodeCanceled, "canceled")
		}
		return nil, connect.NewError(connect.CodeUnavailable, "the provider did not answer")
	}
	res := &exchangeratev1.GetRatesResponse{ProviderName: snap.Provider.Name, ProviderUrl: snap.Provider.URL}
	for _, r := range snap.Rates {
		res.Rates = append(res.Rates, &exchangeratev1.Rate{Currency: r.Currency, Rate: r.Rate, AsOf: r.AsOf})
	}
	return res, nil
}

// serveExchangeRateJSON adds the exchange_rate kind of the fake of net/http and encoding/json alone.
func serveExchangeRateJSON(mux *http.ServeMux, o Options) {
	if o.ExchangeRates == nil {
		return
	}
	mux.HandleFunc("POST "+exchange_ratev1connect.ExchangeRateServiceGetRatesProcedure, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
			return
		}
		var req struct {
			BaseCurrency string   `json:"baseCurrency"`
			Currencies   []string `json:"currencies"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad JSON", http.StatusBadRequest)
			return
		}
		if o.Block {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if o.Broken {
			_, _ = w.Write([]byte("{}"))
			return
		}
		res, err := getRates(r.Context(), o.ExchangeRates, req.BaseCurrency, req.Currencies)
		if err != nil {
			http.Error(w, "failed", http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(exchangeRateJSON(res))
	})
}

// exchangeRateJSON writes a response in proto3's JSON mapping: camelCase names, and fields at their zero value left out.
func exchangeRateJSON(res *exchangeratev1.GetRatesResponse) map[string]any {
	out := map[string]any{"extra": "a field the server does not know, which it ignores"}
	if res.GetProviderName() != "" {
		out["providerName"] = res.GetProviderName()
	}
	if res.GetProviderUrl() != "" {
		out["providerUrl"] = res.GetProviderUrl()
	}
	rates := make([]map[string]any, 0, len(res.GetRates()))
	for _, r := range res.GetRates() {
		rate := map[string]any{}
		for k, v := range map[string]string{"currency": r.GetCurrency(), "rate": r.GetRate(), "asOf": r.GetAsOf()} {
			if v != "" {
				rate[k] = v
			}
		}
		rates = append(rates, rate)
	}
	if len(rates) > 0 {
		out["rates"] = rates
	}
	return out
}
