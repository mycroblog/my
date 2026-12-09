// SPDX-License-Identifier: AGPL-3.0-only

package contract_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/plugin/client"
	"github.com/mycroblog/my/internal/adapter/plugin/contract"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
)

var exchangeRateCaseNames = []string{"get_rates", "get_rates_unknown_currency"}

// rateService is a provider of rates as a function.
type rateService func(appfinance.RatesRequest) (appfinance.RatesSnapshot, error)

func (f rateService) FetchRates(_ context.Context, req appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
	return f(req)
}

// knownRates is a provider that knows every ISO 4217 currency: it gives each one asked for, other than the base, a
// rate as of today, and nothing for a code it does not know.
func knownRates(provider finance.RateProvider) rateService {
	return func(req appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
		snap := appfinance.RatesSnapshot{Provider: provider}
		for _, c := range req.Currencies {
			if _, err := finance.ParseCurrency(string(c)); err != nil || c == req.Base {
				continue
			}
			snap.Rates = append(snap.Rates, appfinance.FetchedRate{Currency: string(c), Rate: "1.5", AsOf: time.Now().UTC().Format(time.DateOnly)})
		}
		return snap, nil
	}
}

func runExchangeRate(t *testing.T, h http.Handler, protocol string) map[string]contract.Result {
	t.Helper()
	k, _ := kind.ByName(kind.ExchangeRate)
	conn, err := client.New(client.Options{Kind: k, Destination: kind.Destination{Address: fakeplugin.ServeUnix(t, h), Protocol: protocol}, KeepDetail: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	if protocol == "" {
		protocol = k.Protocol
	}
	out := map[string]contract.Result{}
	contract.Run(t.Context(), k, contract.Env{Conn: conn, Protocol: protocol}, func(r contract.Result) { out[r.Case] = r })
	return out
}

// A plugin that answers the rates it knows, under a provider's name, passes every case over each protocol of both
// fakes.
func TestExchangeRateCases(t *testing.T) {
	service := knownRates(finance.RateProvider{Name: "Example Rates", URL: "https://rates.example/"})
	connectFake, _ := fakeplugin.Connect(fakeplugin.Options{ExchangeRates: service})
	jsonFake, _ := fakeplugin.JSON(fakeplugin.Options{ExchangeRates: service})
	for _, tc := range []struct {
		name     string
		h        http.Handler
		protocol string
	}{
		{"connect json", connectFake, kind.ProtocolJSON},
		{"connect proto", connectFake, kind.ProtocolProto},
		{"connect grpc", connectFake, kind.ProtocolGRPC},
		{"net/http and JSON", jsonFake, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			results := runExchangeRate(t, tc.h, tc.protocol)
			for _, name := range append([]string{"reachable"}, exchangeRateCaseNames...) {
				if r := results[name]; r.Outcome != contract.Pass {
					t.Errorf("%s: %+v", name, r)
				}
			}
		})
	}
}

// A plugin's mistake fails the cases that see it.
func TestExchangeRateCasesCatchABrokenPlugin(t *testing.T) {
	good := knownRates(finance.RateProvider{Name: "Example Rates"})
	for _, tc := range []struct {
		name    string
		options fakeplugin.Options
		failing []string
	}{
		{"an empty answer", fakeplugin.Options{Broken: true, ExchangeRates: good}, exchangeRateCaseNames},
		{"no provider name", fakeplugin.Options{ExchangeRates: knownRates(finance.RateProvider{URL: "https://rates.example/"})}, []string{"get_rates"}},
		{"a failure", fakeplugin.Options{ExchangeRates: rateService(func(appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
			return appfinance.RatesSnapshot{}, appfinance.ErrRatesUnavailable
		})}, exchangeRateCaseNames},
		{"no rate at all", fakeplugin.Options{ExchangeRates: rateService(func(appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
			return appfinance.RatesSnapshot{Provider: finance.RateProvider{Name: "Example Rates"}}, nil
		})}, []string{"get_rates"}},
		{"a rate that is no decimal", fakeplugin.Options{ExchangeRates: rateService(func(req appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
			snap, err := good(req)
			for i := range snap.Rates {
				snap.Rates[i].Rate = "1.5e0"
			}
			return snap, err
		})}, []string{"get_rates"}},
		{"a rate of a currency not asked for", fakeplugin.Options{ExchangeRates: rateService(func(req appfinance.RatesRequest) (appfinance.RatesSnapshot, error) {
			snap, err := good(req)
			snap.Rates = append(snap.Rates, appfinance.FetchedRate{Currency: "XAU", Rate: "1", AsOf: time.Now().UTC().Format(time.DateOnly)})
			return snap, err
		})}, []string{"get_rates"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := fakeplugin.JSON(tc.options)
			results := runExchangeRate(t, h, "")
			for _, name := range tc.failing {
				if r := results[name]; r.Outcome != contract.Fail || r.Detail == "" {
					t.Errorf("%s: %+v", name, r)
				}
			}
		})
	}

	// A plugin without the RPC gets the hint about the protocol.
	h, _ := fakeplugin.JSON(fakeplugin.Options{})
	results := runExchangeRate(t, h, "")
	for _, name := range exchangeRateCaseNames {
		if r := results[name]; r.Outcome != contract.Fail {
			t.Errorf("%s of a plugin without the kind: %+v", name, r)
		}
	}
}
