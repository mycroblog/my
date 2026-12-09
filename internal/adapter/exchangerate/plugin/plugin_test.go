// SPDX-License-Identifier: AGPL-3.0-only

package plugin_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	rateplugin "github.com/mycroblog/my/internal/adapter/exchangerate/plugin"
	"github.com/mycroblog/my/internal/adapter/plugin/client"
	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	"github.com/mycroblog/my/internal/adapter/plugin/kind"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/pkg/testkit/financetest"
)

func newSource(t *testing.T, d kind.Destination) *rateplugin.Source {
	t.Helper()
	k, ok := kind.ByName(kind.ExchangeRate)
	if !ok {
		t.Fatal("no exchange_rate kind")
	}
	conn, err := client.New(client.Options{Kind: k, Destination: d})
	if err != nil {
		t.Fatal(err)
	}
	src, err := rateplugin.New(conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src
}

var request = appfinance.RatesRequest{Base: "JPY", Currencies: []finance.Currency{"CHF", "EUR", "USD"}}

var transports = []struct {
	name     string
	protocol string
	fake     func(fakeplugin.Options) (http.Handler, *fakeplugin.Recorder)
}{
	{"http_and_json", kind.ProtocolJSON, fakeplugin.JSON},
	{"connect_json", kind.ProtocolJSON, fakeplugin.Connect},
	{"connect_proto", kind.ProtocolProto, fakeplugin.Connect},
	{"connect_grpc", kind.ProtocolGRPC, fakeplugin.Connect},
}

// The kind of ADR-0146: JSON by default, plain TCP allowed with a warning, 30 seconds a call.
func TestTheKind(t *testing.T) {
	t.Parallel()
	k, ok := kind.ByName(kind.ExchangeRate)
	if !ok {
		t.Fatal("no exchange_rate kind")
	}
	if k.Protocol != kind.ProtocolJSON || !k.PlainTCP || k.Timeout != 30*time.Second || k.Streaming {
		t.Errorf("kind = %+v", k)
	}
	if !slices.ContainsFunc(kind.Delegated(), func(d kind.Kind) bool { return d.Name == kind.ExchangeRate }) {
		t.Error("exchange_rate has no destination in the configuration")
	}
	if got := k.Key(kind.SuffixAddress); got != "plugin_exchange_rate_address" {
		t.Errorf("Key(address) = %q", got)
	}
	plain := kind.Destination{Address: "http://127.0.0.1:8080"}
	if problems := k.Check(plain); len(problems) != 0 {
		t.Errorf("Check(plain TCP) = %v, want allowed", problems)
	}
	if warnings := k.Warnings(plain); len(warnings) == 0 {
		t.Error("no warning about plain TCP")
	}
}

// The adapter hands on the request and the answer of the plugin as they are, over each protocol of both fakes: the
// rates, their dates, and the provider, a URL that is not https and rates that break the contract included, since the
// finance module checks them.
func TestTheAnswerAsGiven(t *testing.T) {
	t.Parallel()
	for _, tc := range transports {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			provider := financetest.NewFakeRateSource(finance.RateProvider{Name: " Example Rates ", URL: "http://rates.example/daily"})
			provider.SetRate(appfinance.FetchedRate{Currency: "USD", Rate: "150.25", AsOf: "2026-10-19"})
			provider.SetRate(appfinance.FetchedRate{Currency: "EUR", Rate: "1.6e2", AsOf: "20 October"})
			provider.AddExtra(appfinance.FetchedRate{Currency: "GBP", Rate: "190", AsOf: "2026-10-20"})
			h, rec := tc.fake(fakeplugin.Options{ExchangeRates: provider})
			src := newSource(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h), Protocol: tc.protocol})
			if rec.Calls() != 0 {
				t.Errorf("%d calls before the fetch", rec.Calls())
			}
			snap, err := src.FetchRates(t.Context(), request)
			if err != nil {
				t.Fatal(err)
			}
			want := []appfinance.FetchedRate{
				{Currency: "USD", Rate: "150.25", AsOf: "2026-10-19"},
				{Currency: "EUR", Rate: "1.6e2", AsOf: "20 October"},
				{Currency: "GBP", Rate: "190", AsOf: "2026-10-20"},
			}
			got := slices.Clone(snap.Rates)
			byCurrency := func(a, b appfinance.FetchedRate) int { return strings.Compare(a.Currency, b.Currency) }
			slices.SortFunc(got, byCurrency)
			slices.SortFunc(want, byCurrency)
			if !slices.Equal(got, want) {
				t.Errorf("rates = %+v, want %+v", snap.Rates, want)
			}
			if snap.Provider != (finance.RateProvider{Name: " Example Rates ", URL: "http://rates.example/daily"}) {
				t.Errorf("provider = %+v", snap.Provider)
			}
			reqs := provider.Requests()
			if len(reqs) != 1 || reqs[0].Base != request.Base || !slices.Equal(reqs[0].Currencies, request.Currencies) {
				t.Errorf("the plugin was asked %+v, want %+v", reqs, request)
			}
		})
	}
}

// A plugin that fails is unavailable, over each protocol of both fakes.
func TestAFailureIsUnavailable(t *testing.T) {
	t.Parallel()
	for _, tc := range transports {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			provider := financetest.NewFakeRateSource(finance.RateProvider{Name: "Example Rates"})
			provider.SetFailure(appfinance.ErrRatesUnavailable)
			h, _ := tc.fake(fakeplugin.Options{ExchangeRates: provider})
			snap, err := newSource(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h), Protocol: tc.protocol}).FetchRates(t.Context(), request)
			if !errors.Is(err, appfinance.ErrRatesUnavailable) || len(snap.Rates) != 0 {
				t.Errorf("FetchRates = %+v, %v; want ErrRatesUnavailable", snap, err)
			}
		})
	}
}

// A plugin that answers without a provider records nothing: the adapter hands on the empty answer, or refuses it.
func TestAnEmptyAnswer(t *testing.T) {
	t.Parallel()
	h, _ := fakeplugin.JSON(fakeplugin.Options{Broken: true, ExchangeRates: financetest.NewFakeRateSource(finance.RateProvider{Name: "Example Rates"})})
	snap, err := newSource(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h)}).FetchRates(t.Context(), request)
	if err == nil && (snap.Provider.Name != "" || len(snap.Rates) != 0) || err != nil && !errors.Is(err, appfinance.ErrInvalidRatesResponse) {
		t.Errorf("FetchRates of {} = %+v, %v; want no provider and no rates, or ErrInvalidRatesResponse", snap, err)
	}
}

// What a plugin writes in an error, or in an answer that is no JSON, reaches no error of the server (ADR-0146 §10).
func TestTheTextOfAPluginStaysOut(t *testing.T) {
	t.Parallel()
	const secret = "the database password is hunter2"
	for _, tc := range []struct {
		name, contentType string
		status            int
		body              string
	}{
		{"a Connect error", "application/json", http.StatusServiceUnavailable, fmt.Sprintf(`{"code":"unavailable","message":%q}`, secret)},
		{"an HTML page", "text/html", http.StatusBadGateway, "<html>" + secret + "</html>"},
		{"not JSON", "application/json", http.StatusOK, secret},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			addr := fakeplugin.ServeUnix(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			_, err := newSource(t, kind.Destination{Address: addr}).FetchRates(t.Context(), request)
			if !errors.Is(err, appfinance.ErrRatesUnavailable) || strings.Contains(err.Error(), "hunter2") {
				t.Errorf("err = %v, want ErrRatesUnavailable without the plugin's text", err)
			}
		})
	}
}

func TestADeadlineIsUnavailable(t *testing.T) {
	t.Parallel()
	h, _ := fakeplugin.JSON(fakeplugin.Options{Block: true, ExchangeRates: financetest.NewFakeRateSource(finance.RateProvider{Name: "Example Rates"})})
	_, err := newSource(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h), Timeout: 50 * time.Millisecond}).FetchRates(t.Context(), request)
	if !errors.Is(err, appfinance.ErrRatesUnavailable) {
		t.Errorf("err = %v, want ErrRatesUnavailable", err)
	}
}

func TestACancelDuringTheCallIsTheContexts(t *testing.T) {
	t.Parallel()
	h, _ := fakeplugin.JSON(fakeplugin.Options{Block: true, ExchangeRates: financetest.NewFakeRateSource(finance.RateProvider{Name: "Example Rates"})})
	src := newSource(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h)})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := src.FetchRates(ctx, request); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want the context's", err)
	}
}

// A plugin that does not serve the kind is unavailable.
func TestAPluginWithoutTheKind(t *testing.T) {
	t.Parallel()
	h, _ := fakeplugin.Connect(fakeplugin.Options{})
	if _, err := newSource(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h)}).FetchRates(t.Context(), request); !errors.Is(err, appfinance.ErrRatesUnavailable) {
		t.Errorf("err = %v, want ErrRatesUnavailable", err)
	}
}

// The adapter passes the contract of the port against both fakes, over each protocol they speak.
func TestContract(t *testing.T) {
	t.Parallel()
	for _, tc := range transports {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			financetest.ExchangeRateSourceContract(t, func(t *testing.T, s financetest.RateScenario) appfinance.ExchangeRateSource {
				t.Helper()
				h, _ := tc.fake(fakeplugin.Options{ExchangeRates: financetest.RateSourceOf(s)})
				return newSource(t, kind.Destination{Address: fakeplugin.ServeUnix(t, h), Protocol: tc.protocol})
			})
		})
	}
}
