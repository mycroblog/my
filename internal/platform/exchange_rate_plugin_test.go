// SPDX-License-Identifier: AGPL-3.0-only

//go:build !no_plugins

package platform_test

import (
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mycroblog/my/internal/adapter/plugin/fakeplugin"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	appinstance "github.com/mycroblog/my/internal/app/instance"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
	"github.com/mycroblog/my/pkg/testkit/financetest"
)

// TestExchangeRatesFromAPlugin runs exchange_rates = plugin with the real adapter against a fake plugin, on SQLite
// with the inline queue (ADR-0067 §24, ADR-0146): the rates of the day are stored at start, a restart the same day
// does not change them, the next UTC day's rates are stored, and while the plugin is down the last rates stay in use,
// the failure is logged, and the job retries.
func TestExchangeRatesFromAPlugin(t *testing.T) {
	t.Parallel()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	clock := testkit.NewClock(today.Add(12 * time.Hour))
	day := func(n int) string { return today.AddDate(0, 0, n).Format(time.DateOnly) }

	provider := financetest.NewFakeRateSource(finance.RateProvider{Name: " Example Rates ", URL: "http://rates.example/daily"})
	provider.SetRate(appfinance.FetchedRate{Currency: "USD", Rate: "150.25", AsOf: day(-1)})
	provider.SetRate(appfinance.FetchedRate{Currency: "EUR", Rate: "160", AsOf: day(-1)})

	var plugin atomic.Pointer[http.Handler]
	healthy, _ := fakeplugin.JSON(fakeplugin.Options{ExchangeRates: provider})
	down := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusServiceUnavailable) })
	use := func(h http.Handler) { plugin.Store(&h) }
	use(healthy)
	address := fakeplugin.ServeUnix(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*plugin.Load()).ServeHTTP(w, r) }))

	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_QUEUE": "inline",
		"MY_EXCHANGE_RATES": "plugin", "MY_PLUGIN_EXCHANGE_RATE_ADDRESS": address,
	})
	var logs syncBuffer
	open := func() *platform.App {
		t.Helper()
		app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.NewTextHandler(&logs, nil)), Clock: clock})
		if err != nil {
			t.Fatalf("NewApp: %v", err)
		}
		return app
	}
	app := open()
	t.Cleanup(func() { _ = app.Close() })
	ctx := t.Context()

	if !slices.ContainsFunc(app.Scheduler.Schedules(), func(s queue.Schedule) bool {
		return s.Name == appfinance.JobFetchExchangeRates && s.Every == 24*time.Hour && s.Job.Type == appfinance.JobFetchExchangeRates
	}) {
		t.Fatalf("schedules = %+v, want %s every day", app.Scheduler.Schedules(), appfinance.JobFetchExchangeRates)
	}
	if _, err := app.Instance.SetSetting(ctx, appinstance.SetSettingInput{Key: instance.SettingFinanceBaseCurrency, Value: "JPY"}); err != nil {
		t.Fatal(err)
	}
	for _, price := range []finance.Money{{Minor: 1500, Currency: "USD"}, {Minor: 900, Currency: "EUR"}, {Minor: 1200, Currency: "JPY"}} {
		if _, err := app.Finance.Create(ctx, appfinance.CreateInput{
			Recurrence: finance.Recurrence{Schedule: finance.ScheduleMonths, Interval: 1}, StartsOn: mustDate(t, day(-30)), Price: price,
			Label: finance.Label{Name: "Server " + string(price.Currency), Provider: "Hetzner", Category: finance.CategoryCompute},
		}, ""); err != nil {
			t.Fatalf("Create(%s) = %v", price.Currency, err)
		}
	}

	rates := func(app *platform.App) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, pair := range []finance.Pair{{From: "USD", To: "JPY"}, {From: "EUR", To: "JPY"}} {
			history, err := app.Finance.RateHistory(ctx, pair, "", 10)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range history {
				out[pair.String()+"@"+r.EffectiveOn.String()] = r.Rate
				if r.Source != finance.RatePlugin || r.Provider != (finance.RateProvider{Name: "Example Rates"}) {
					t.Errorf("%s = %+v, want a plugin rate of Example Rates without the http URL", pair, r)
				}
			}
		}
		return out
	}
	current := func(app *platform.App) map[string]string {
		t.Helper()
		cur, err := app.Finance.CurrentRates(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, r := range cur {
			out[r.Pair.String()] = r.Rate
		}
		return out
	}

	// At start: the scheduler's first tick runs the job.
	app.Scheduler.Tick(ctx)
	first := map[string]string{"USD:JPY@" + day(0): "150.25", "EUR:JPY@" + day(0): "160"}
	if got := rates(app); !maps.Equal(got, first) {
		t.Fatalf("rates at start = %v, want %v", got, first)
	}
	if n := len(provider.Requests()); n != 1 {
		t.Errorf("%d requests at start, want 1", n)
	}

	// A restart the same day changes nothing, whatever the provider says now.
	provider.SetRate(appfinance.FetchedRate{Currency: "USD", Rate: "151", AsOf: day(0)})
	provider.SetRate(appfinance.FetchedRate{Currency: "EUR", Rate: "161", AsOf: day(0)})
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
	clock.Advance(6 * time.Hour)
	app = open()
	app.Scheduler.Tick(ctx)
	if got := rates(app); !maps.Equal(got, first) {
		t.Errorf("rates after a restart = %v, want %v", got, first)
	}

	// The next UTC day's rates are stored.
	clock.Set(today.AddDate(0, 0, 1).Add(time.Minute))
	app.Scheduler.Tick(ctx)
	second := map[string]string{"USD:JPY@" + day(0): "150.25", "EUR:JPY@" + day(0): "160", "USD:JPY@" + day(1): "151", "EUR:JPY@" + day(1): "161"}
	if got := rates(app); !maps.Equal(got, second) {
		t.Fatalf("rates the next day = %v, want %v", got, second)
	}

	// The day after, the plugin is down: the last rates stay in use, the failure is logged, and the job retries.
	clock.Set(today.AddDate(0, 0, 2).Add(time.Minute))
	use(down)
	before := len(logs.String())
	handler, policy, ok := app.Handlers.Lookup(appfinance.JobFetchExchangeRates)
	if !ok {
		t.Fatalf("no handler of %s", appfinance.JobFetchExchangeRates)
	}
	if policy.MaxAttempts != appfinance.RateFetchRetry.MaxAttempts || policy.BaseDelay != appfinance.RateFetchRetry.BaseDelay {
		t.Errorf("retry policy = %+v, want RateFetchRetry", policy)
	}
	if r := handler(ctx, queue.Job{ID: testkit.OrderedID(1), Type: appfinance.JobFetchExchangeRates, Attempt: 1, RunAt: clock.Now()}); !r.IsRetry() {
		t.Errorf("a fetch with the plugin down = %+v, want a retry", r)
	}
	if logged := logs.String()[before:]; !strings.Contains(logged, "level=WARN") && !strings.Contains(logged, "level=ERROR") {
		t.Errorf("the failure is not logged: %q", logged)
	}
	if got := rates(app); !maps.Equal(got, second) {
		t.Errorf("rates with the plugin down = %v, want %v", got, second)
	}
	if got, want := current(app), map[string]string{"USD:JPY": "151", "EUR:JPY": "161"}; !maps.Equal(got, want) {
		t.Errorf("rates in effect with the plugin down = %v, want %v", got, want)
	}

	// Back up, the retry stores the day's rates.
	use(healthy)
	clock.Advance(5 * time.Minute)
	if r := handler(ctx, queue.Job{ID: testkit.OrderedID(2), Type: appfinance.JobFetchExchangeRates, Attempt: 2, RunAt: clock.Now()}); !r.IsDone() {
		t.Errorf("the retry = %+v, want done", r)
	}
	if got := rates(app); got["USD:JPY@"+day(2)] != "151" || got["EUR:JPY@"+day(2)] != "161" {
		t.Errorf("rates after the retry = %v, want those of %s", got, day(2))
	}
}

// A plugin that is down at start does not stop the start (ADR-0146 §15).
func TestExchangeRatePluginDownAtStart(t *testing.T) {
	t.Parallel()
	cfg := loadConfig(t, map[string]string{
		"MY_DATABASE_URL": newDatabase(t, true), "MY_WEB_ORIGIN": webOrigin, "MY_QUEUE": "inline",
		"MY_EXCHANGE_RATES": "plugin", "MY_PLUGIN_EXCHANGE_RATE_ADDRESS": "unix:///nowhere/rates.sock",
	})
	app, err := platform.NewApp(t.Context(), cfg, platform.AppOptions{Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatalf("NewApp with the plugin down: %v", err)
	}
	_ = app.Close()
}

func mustDate(t *testing.T, s string) finance.Date {
	t.Helper()
	d, err := finance.ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
