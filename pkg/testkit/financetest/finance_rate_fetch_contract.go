// SPDX-License-Identifier: AGPL-3.0-only

package financetest

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/pkg/testkit"
)

// The rates of an exchange_rate plugin (exchange_rates = plugin, ADR-0067 §24) through the
// RateFetcher of FinanceRepositoryContract: a run records the rate to the base currency of each
// currency that the costs, the imports, and the income use, effective on the UTC date of the run,
// with the source plugin and the provider; another run of the same day, as after a restart, asks
// for nothing and changes nothing; the next UTC date records that day's rates; a failure of the
// plugin, or an answer without a provider's name, records nothing, is logged, and is retried while
// the rates of earlier days stay in effect; a provider URL that is not https is dropped and the
// name kept; a rate that breaks the contract is skipped; and the store keeps the first plugin
// rate of a pair and day, whatever runs overlap, while native rates keep the last recorded.

var financeRateFetchCases = []struct {
	name string
	run  func(t *testing.T, e *financeEnv)
}{
	{"FetchesTheRatesOfTheDayOnce", financeFetchOnceADay},
	{"FetchesTheMissingRatesOnly", financeFetchMissing},
	{"KeepsTheLastRatesWhenTheFetchFails", financeFetchFailure},
	{"KeepsOnlyAnHTTPSProviderURL", financeFetchProviderURL},
	{"SkipsTheRatesThatBreakTheContract", financeFetchSkips},
	{"FetchesNothingWithoutASourceOrABase", financeFetchNothing},
	{"KeepsTheFirstPluginRateOfADay", financeFirstPluginRateOfADay},
	{"KeepsTheFirstRateOfOverlappingFetches", financeOverlappingFetches},
}

var exampleRates = finance.RateProvider{Name: "Example Rates", URL: "https://rates.example/daily"}

// logBuffer collects the records of a logger, safe for concurrent writes.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// logger returns a logger of every level into b, in the text form.
func (b *logBuffer) logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(b, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// useCurrencies records a cost item in JPY and one in USD, an import in CHF, and income in EUR:
// with the base JPY, a fetch asks for CHF, EUR, and USD.
func (e *financeEnv) useCurrencies(t *testing.T) {
	t.Helper()
	e.create(t, "VPS", finance.Recurrence{Schedule: finance.ScheduleMonths, Interval: 1}, "2026-10-01", financeJPY(1200))
	e.create(t, "Domain", finance.Recurrence{Schedule: finance.ScheduleYears, Interval: 1}, "2026-09-01",
		finance.Money{Minor: 1500, Currency: "USD"})
	october, err := finance.ParseYearMonth("2026-10")
	if err != nil {
		t.Fatal(err)
	}
	e.aws.SetMonth(october, FakeBillingMonth{Rows: []FakeBillingRow{
		{Service: fakeS3, ChargeType: finance.ChargeUsage, Amount: "3.40", Currency: "CHF"},
	}})
	e.importNow(t, "run:currencies", "done")
	income := incomeMovement(t, "txn_eur", finance.IncomePayment, "2026-10-05", "12.00", "0.50", "11.50")
	income.Currency = "EUR"
	if err := e.svc.RecordIncome(t.Context(), []appfinance.IncomeMovement{income}); err != nil {
		t.Fatalf("RecordIncome = %v", err)
	}
}

// rateFetcher returns a RateFetcher of the env's store with the base currency base; ids is
// shared by the fetchers of a test, as the rows of every run share one table.
func (e *financeEnv) rateFetcher(src appfinance.ExchangeRateSource, base string, ids *testkit.IDGenerator, logger *slog.Logger) *appfinance.RateFetcher {
	d := appfinance.RateFetcherDeps{
		UnitOfWork: e.h.UnitOfWork, Repository: e.h.Finance, Clock: e.clock, IDs: ids,
		BaseCurrency: func(context.Context) (string, error) { return base, nil }, Logger: logger,
	}
	if src != nil {
		d.Source = src
	}
	return appfinance.NewRateFetcher(d)
}

// wantResult checks that r ends as want: "done", "retry", or "fail".
func wantResult(t *testing.T, what string, r queue.Result, want string) {
	t.Helper()
	got := "done"
	switch {
	case r.IsRetry():
		got = "retry"
	case r.IsFail():
		got = "fail"
	case !r.IsDone():
		got = "other"
	}
	if got != want {
		t.Fatalf("%s = %s (%v), want %s", what, got, r.Err(), want)
	}
}

// pluginRates returns the rates recorded, by "FROM:TO@date".
func (e *financeEnv) pluginRates(t *testing.T) map[string]finance.ExchangeRate {
	t.Helper()
	all, err := e.h.Finance.AllExchangeRates(t.Context())
	if err != nil {
		t.Fatalf("AllExchangeRates = %v", err)
	}
	out := map[string]finance.ExchangeRate{}
	for _, r := range all {
		key := r.Pair.String() + "@" + r.EffectiveOn.String()
		if _, ok := out[key]; ok {
			t.Errorf("two rates of %s", key)
		}
		out[key] = r
	}
	return out
}

// rateValues returns the rate of each key of rates.
func rateValues(rates map[string]finance.ExchangeRate) map[string]string {
	out := map[string]string{}
	for k, r := range rates {
		out[k] = r.Rate
	}
	return out
}

// currentValues returns the rates in effect today, by pair.
func (e *financeEnv) currentValues(t *testing.T) map[string]string {
	t.Helper()
	cur, err := e.svc.CurrentRates(t.Context())
	if err != nil {
		t.Fatalf("CurrentRates = %v", err)
	}
	out := map[string]string{}
	for _, r := range cur {
		out[r.Pair.String()] = r.Rate
	}
	return out
}

func requestOf(base string, currencies ...string) appfinance.RatesRequest {
	req := appfinance.RatesRequest{Base: finance.Currency(base)}
	for _, c := range currencies {
		req.Currencies = append(req.Currencies, finance.Currency(c))
	}
	return req
}

func checkRequests(t *testing.T, what string, got []appfinance.RatesRequest, want ...appfinance.RatesRequest) {
	t.Helper()
	same := len(got) == len(want)
	for i := 0; same && i < len(got); i++ {
		same = got[i].Base == want[i].Base && slices.Equal(got[i].Currencies, want[i].Currencies)
	}
	if !same {
		t.Errorf("%s: requests = %+v, want %+v", what, got, want)
	}
}

func setRates(src *FakeRateSource, asOf string, rates map[string]string) {
	for c, r := range rates {
		src.SetRate(appfinance.FetchedRate{Currency: c, Rate: r, AsOf: asOf})
	}
}

// Done when of #3999: the rates of the day are stored at start, a restart the same day does not
// change them, and after the UTC date changes the next day's rates are stored.
func financeFetchOnceADay(t *testing.T, e *financeEnv) {
	e.useCurrencies(t)
	ids := testkit.NewIDGenerator(e.clock)
	src := NewFakeRateSource(exampleRates)
	// The provider reports the rates as of the day before: they take effect on the date of the run.
	setRates(src, "2026-10-19", map[string]string{"USD": "150.250", "EUR": "160", "CHF": "170.5"})
	at := e.clock.Now()

	wantResult(t, "Fetch", e.rateFetcher(src, "JPY", ids, DiscardLogger()).Fetch(t.Context()), "done")
	checkRequests(t, "the first fetch", src.Requests(), requestOf("JPY", "CHF", "EUR", "USD"))
	first := e.pluginRates(t)
	want := map[string]string{"USD:JPY@2026-10-20": "150.25", "EUR:JPY@2026-10-20": "160", "CHF:JPY@2026-10-20": "170.5"}
	if got := rateValues(first); !mapsEqual(got, want) {
		t.Fatalf("rates = %v, want %v", got, want)
	}
	for k, r := range first {
		if r.ID == "" || r.Source != finance.RatePlugin || r.Provider != exampleRates || r.RecordedByUserID != "" || !r.RecordedAt.Equal(at) {
			t.Errorf("%s = %+v, want a plugin rate of %+v recorded at %s", k, r, exampleRates, at)
		}
	}
	if got, want := e.currentValues(t), map[string]string{"USD:JPY": "150.25", "EUR:JPY": "160", "CHF:JPY": "170.5"}; !mapsEqual(got, want) {
		t.Errorf("CurrentRates = %v, want %v", got, want)
	}

	// A restart later the same UTC day: the provider's rates moved, the recorded ones do not, and
	// nothing is asked for.
	setRates(src, "2026-10-20", map[string]string{"USD": "151", "EUR": "161", "CHF": "171"})
	e.clock.Set(time.Date(2026, 10, 20, 23, 59, 59, 0, time.UTC))
	wantResult(t, "Fetch after a restart", e.rateFetcher(src, "JPY", ids, DiscardLogger()).Fetch(t.Context()), "done")
	checkRequests(t, "the fetch after a restart", src.Requests(), requestOf("JPY", "CHF", "EUR", "USD"))
	again := e.pluginRates(t)
	if len(again) != len(first) {
		t.Errorf("rates after a restart = %v, want %v", rateValues(again), rateValues(first))
	}
	for k, r := range first {
		if !sameRate(again[k], r) {
			t.Errorf("%s after a restart = %+v, want %+v", k, again[k], r)
		}
	}

	// The UTC date changes: the next day's rates are recorded, and the earlier ones kept.
	e.clock.Set(time.Date(2026, 10, 21, 0, 0, 1, 0, time.UTC))
	next := e.rateFetcher(src, "JPY", ids, DiscardLogger())
	wantResult(t, "Fetch the next day", next.Fetch(t.Context()), "done")
	checkRequests(t, "the fetch of the next day", src.Requests(), requestOf("JPY", "CHF", "EUR", "USD"), requestOf("JPY", "CHF", "EUR", "USD"))
	want = map[string]string{
		"USD:JPY@2026-10-20": "150.25", "EUR:JPY@2026-10-20": "160", "CHF:JPY@2026-10-20": "170.5",
		"USD:JPY@2026-10-21": "151", "EUR:JPY@2026-10-21": "161", "CHF:JPY@2026-10-21": "171",
	}
	if got := rateValues(e.pluginRates(t)); !mapsEqual(got, want) {
		t.Errorf("rates of two days = %v, want %v", got, want)
	}
	if got, want := e.currentValues(t), map[string]string{"USD:JPY": "151", "EUR:JPY": "161", "CHF:JPY": "171"}; !mapsEqual(got, want) {
		t.Errorf("CurrentRates the next day = %v, want %v", got, want)
	}
	// A second run of that day asks for nothing either.
	wantResult(t, "Fetch again the next day", next.Fetch(t.Context()), "done")
	if n := len(src.Requests()); n != 2 {
		t.Errorf("%d requests after a second run of the next day, want 2", n)
	}
}

// A currency without a rate fails nothing; the next run of the day asks for it alone.
func financeFetchMissing(t *testing.T, e *financeEnv) {
	e.useCurrencies(t)
	ids := testkit.NewIDGenerator(e.clock)
	src := NewFakeRateSource(exampleRates)
	setRates(src, "2026-10-20", map[string]string{"USD": "150", "EUR": "160"})
	f := e.rateFetcher(src, "JPY", ids, DiscardLogger())
	wantResult(t, "Fetch without CHF", f.Fetch(t.Context()), "done")
	if got, want := rateValues(e.pluginRates(t)), map[string]string{"USD:JPY@2026-10-20": "150", "EUR:JPY@2026-10-20": "160"}; !mapsEqual(got, want) {
		t.Errorf("rates = %v, want %v", got, want)
	}
	setRates(src, "2026-10-20", map[string]string{"CHF": "170", "USD": "999"})
	e.clock.Advance(time.Hour)
	wantResult(t, "Fetch with CHF", f.Fetch(t.Context()), "done")
	checkRequests(t, "two fetches", src.Requests(), requestOf("JPY", "CHF", "EUR", "USD"), requestOf("JPY", "CHF"))
	want := map[string]string{"USD:JPY@2026-10-20": "150", "EUR:JPY@2026-10-20": "160", "CHF:JPY@2026-10-20": "170"}
	if got := rateValues(e.pluginRates(t)); !mapsEqual(got, want) {
		t.Errorf("rates = %v, want %v", got, want)
	}
}

// Done when of #3999: when the plugin fails, the last rates stay in use, the failure is logged,
// and the fetch is retried.
func financeFetchFailure(t *testing.T, e *financeEnv) {
	e.useCurrencies(t)
	ids := testkit.NewIDGenerator(e.clock)
	src := NewFakeRateSource(exampleRates)
	setRates(src, "2026-10-20", map[string]string{"USD": "150", "EUR": "160", "CHF": "170"})
	var logs logBuffer
	f := e.rateFetcher(src, "JPY", ids, logs.logger())

	// The job retries under RateFetchRetry, and runs on the daily schedule.
	handlers := &queue.JobHandlerRegistry{}
	sc := queue.NewScheduler(nil, e.clock, DiscardLogger())
	f.RegisterJobs(handlers, sc)
	handler, policy, ok := handlers.Lookup(appfinance.JobFetchExchangeRates)
	if !ok {
		t.Fatalf("no handler of %s", appfinance.JobFetchExchangeRates)
	}
	if want := (queue.RetryPolicy{MaxAttempts: 20, BaseDelay: 5 * time.Minute, MaxDelay: time.Hour}); !samePolicy(policy, want) || !samePolicy(appfinance.RateFetchRetry, want) {
		t.Errorf("retry policy = %+v, RateFetchRetry = %+v; want %+v", policy, appfinance.RateFetchRetry, want)
	}
	if !slices.ContainsFunc(sc.Schedules(), func(s queue.Schedule) bool {
		return s.Name == appfinance.JobFetchExchangeRates && s.Every == 24*time.Hour && s.Job.Type == appfinance.JobFetchExchangeRates
	}) {
		t.Errorf("schedules = %+v, want %s every 24h", sc.Schedules(), appfinance.JobFetchExchangeRates)
	}
	run := func(_ string) queue.Result {
		t.Helper()
		return handler(t.Context(), queue.Job{ID: ids.NewID(), Type: appfinance.JobFetchExchangeRates, Attempt: 1, RunAt: e.clock.Now()})
	}
	wantResult(t, "the job of the first day", run("first"), "done")
	firstDay := e.pluginRates(t)

	e.clock.Set(time.Date(2026, 10, 21, 0, 5, 0, 0, time.UTC))
	setRates(src, "2026-10-21", map[string]string{"USD": "151", "EUR": "161", "CHF": "171"})
	for _, tc := range []struct {
		name    string
		set     func()
		wantErr error
	}{
		{"unavailable", func() { src.SetFailure(appfinance.ErrRatesUnavailable) }, appfinance.ErrRatesUnavailable},
		{"no provider name", func() {
			src.SetFailure(nil)
			src.SetProvider(finance.RateProvider{Name: " \t ", URL: "https://rates.example/"})
		}, appfinance.ErrInvalidRatesResponse},
		{"a provider name of two lines", func() {
			src.SetProvider(finance.RateProvider{Name: "Example\nRates"})
		}, appfinance.ErrInvalidRatesResponse},
	} {
		before := len(logs.String())
		tc.set()
		r := run(tc.name)
		wantResult(t, tc.name, r, "retry")
		if !errors.Is(r.Err(), tc.wantErr) {
			t.Errorf("%s: err = %v, want %v", tc.name, r.Err(), tc.wantErr)
		}
		if logged := logs.String()[before:]; !strings.Contains(logged, "level=WARN") && !strings.Contains(logged, "level=ERROR") {
			t.Errorf("%s: the failure is not logged as a warning or an error: %q", tc.name, logged)
		}
		got := e.pluginRates(t)
		if len(got) != len(firstDay) {
			t.Errorf("%s: rates = %v, want those of the first day only %v", tc.name, rateValues(got), rateValues(firstDay))
		}
		if cur, want := e.currentValues(t), map[string]string{"USD:JPY": "150", "EUR:JPY": "160", "CHF:JPY": "170"}; !mapsEqual(cur, want) {
			t.Errorf("%s: CurrentRates = %v, want the first day's %v", tc.name, cur, want)
		}
	}

	// The retry after the plugin is back records the day's rates.
	src.SetProvider(exampleRates)
	e.clock.Advance(5 * time.Minute)
	wantResult(t, "the retry", run("retry"), "done")
	if cur, want := e.currentValues(t), map[string]string{"USD:JPY": "151", "EUR:JPY": "161", "CHF:JPY": "171"}; !mapsEqual(cur, want) {
		t.Errorf("CurrentRates after the retry = %v, want %v", cur, want)
	}
	if got := e.pluginRates(t)["USD:JPY@2026-10-21"]; got.EffectiveOn.String() != "2026-10-21" || got.Provider != exampleRates {
		t.Errorf("USD:JPY of the second day = %+v", got)
	}
}

func samePolicy(a, b queue.RetryPolicy) bool {
	return a.MaxAttempts == b.MaxAttempts && a.BaseDelay == b.BaseDelay && a.MaxDelay == b.MaxDelay && len(a.Delays) == 0 && len(b.Delays) == 0
}

// Done when of #3999: a provider URL that is not https is dropped and the name is kept. The name
// is recorded trimmed.
func financeFetchProviderURL(t *testing.T, e *financeEnv) {
	e.create(t, "Domain", finance.Recurrence{Schedule: finance.ScheduleYears, Interval: 1}, "2026-09-01",
		finance.Money{Minor: 1500, Currency: "USD"})
	ids := testkit.NewIDGenerator(e.clock)
	src := NewFakeRateSource(exampleRates)
	setRates(src, "2026-10-20", map[string]string{"USD": "150"})
	day := financeDate(t, "2026-10-20")
	for _, tc := range []struct {
		given, want finance.RateProvider
	}{
		{finance.RateProvider{Name: " Example Rates ", URL: "http://rates.example/daily"}, finance.RateProvider{Name: "Example Rates"}},
		{finance.RateProvider{Name: "Example Rates", URL: "https://rates.example/daily"}, finance.RateProvider{Name: "Example Rates", URL: "https://rates.example/daily"}},
		{finance.RateProvider{Name: "Example Rates", URL: "javascript:alert(1)"}, finance.RateProvider{Name: "Example Rates"}},
		{finance.RateProvider{Name: "Example Rates", URL: "ftp://rates.example/daily"}, finance.RateProvider{Name: "Example Rates"}},
		{finance.RateProvider{Name: "Example Rates", URL: "rates.example/daily"}, finance.RateProvider{Name: "Example Rates"}},
		{finance.RateProvider{Name: "Example Rates", URL: "https://"}, finance.RateProvider{Name: "Example Rates"}},
	} {
		e.clock.Set(day.Time().Add(12 * time.Hour))
		src.SetProvider(tc.given)
		wantResult(t, "Fetch of "+tc.given.URL, e.rateFetcher(src, "JPY", ids, DiscardLogger()).Fetch(t.Context()), "done")
		r, ok := e.pluginRates(t)["USD:JPY@"+day.String()]
		if !ok || r.Provider != tc.want {
			t.Errorf("provider %+v recorded as %+v (found %v), want %+v", tc.given, r.Provider, ok, tc.want)
		}
		day = day.AddDays(1)
	}
}

// A rate of a currency not asked for, a second rate of a currency, a rate that is no decimal or
// not positive, and a rate of a bad date are skipped; the others are recorded.
func financeFetchSkips(t *testing.T, e *financeEnv) {
	e.useCurrencies(t)
	e.create(t, "Mail", finance.Recurrence{Schedule: finance.ScheduleMonths, Interval: 1}, "2026-10-01",
		finance.Money{Minor: 500, Currency: "GBP"})
	e.create(t, "CDN", finance.Recurrence{Schedule: finance.ScheduleMonths, Interval: 1}, "2026-10-01",
		finance.Money{Minor: 500, Currency: "CAD"})
	ids := testkit.NewIDGenerator(e.clock)
	src := NewFakeRateSource(exampleRates)
	src.SetRate(appfinance.FetchedRate{Currency: "USD", Rate: "150", AsOf: "2026-10-20"})
	src.SetRate(appfinance.FetchedRate{Currency: "EUR", Rate: "1.6e2", AsOf: "2026-10-20"})
	src.SetRate(appfinance.FetchedRate{Currency: "CHF", Rate: "170", AsOf: "20 October 2026"})
	src.SetRate(appfinance.FetchedRate{Currency: "GBP", Rate: "0", AsOf: "2026-10-20"})
	src.SetRate(appfinance.FetchedRate{Currency: "CAD", Rate: "-110", AsOf: "2026-10-20"})
	src.AddExtra(appfinance.FetchedRate{Currency: "USD", Rate: "999", AsOf: "2026-10-20"})
	src.AddExtra(appfinance.FetchedRate{Currency: "AUD", Rate: "100", AsOf: "2026-10-20"})
	src.AddExtra(appfinance.FetchedRate{Currency: "JPY", Rate: "1", AsOf: "2026-10-20"})
	var logs logBuffer
	wantResult(t, "Fetch", e.rateFetcher(src, "JPY", ids, logs.logger()).Fetch(t.Context()), "done")
	checkRequests(t, "the fetch", src.Requests(), requestOf("JPY", "CAD", "CHF", "EUR", "GBP", "USD"))
	if got, want := rateValues(e.pluginRates(t)), map[string]string{"USD:JPY@2026-10-20": "150"}; !mapsEqual(got, want) {
		t.Errorf("rates = %v, want %v", got, want)
	}
	if logs.String() == "" {
		t.Error("the skipped rates are not logged")
	}
}

// Nothing happens without a source or without a base currency.
func financeFetchNothing(t *testing.T, e *financeEnv) {
	e.useCurrencies(t)
	ids := testkit.NewIDGenerator(e.clock)
	src := NewFakeRateSource(exampleRates)
	setRates(src, "2026-10-20", map[string]string{"USD": "150", "EUR": "160", "CHF": "170"})
	wantResult(t, "Fetch without a source", e.rateFetcher(nil, "JPY", ids, DiscardLogger()).Fetch(t.Context()), "done")
	wantResult(t, "Fetch without a base currency", e.rateFetcher(src, "", ids, DiscardLogger()).Fetch(t.Context()), "done")
	if n := len(src.Requests()); n != 0 {
		t.Errorf("%d requests without a base currency", n)
	}
	if got := e.pluginRates(t); len(got) != 0 {
		t.Errorf("rates = %v, want none", rateValues(got))
	}
	handlers := &queue.JobHandlerRegistry{}
	sc := queue.NewScheduler(nil, e.clock, DiscardLogger())
	e.rateFetcher(nil, "JPY", ids, DiscardLogger()).RegisterJobs(handlers, sc)
	if _, _, ok := handlers.Lookup(appfinance.JobFetchExchangeRates); !ok {
		t.Errorf("no handler of %s without a source", appfinance.JobFetchExchangeRates)
	}
	if slices.ContainsFunc(sc.Schedules(), func(s queue.Schedule) bool { return s.Job.Type == appfinance.JobFetchExchangeRates }) {
		t.Errorf("schedules without a source = %+v, want none of %s", sc.Schedules(), appfinance.JobFetchExchangeRates)
	}
}

// The store: a second plugin rate of a pair and effective date writes nothing, even when the two
// inserts run at once; a native rate is always recorded, and the last recorded is in effect.
func financeFirstPluginRateOfADay(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	at := e.clock.Now()
	day := financeDate(t, "2026-10-20")
	rate := func(n uint32, pair finance.Pair, value string, on finance.Date, src finance.RateSource) finance.ExchangeRate {
		r := finance.ExchangeRate{
			ID: testkit.OrderedID(n), Pair: pair, Rate: value, EffectiveOn: on, Source: src,
			RecordedAt: at.Add(time.Duration(n) * time.Millisecond),
		}
		if src == finance.RatePlugin {
			r.Provider = exampleRates
		}
		return r
	}
	insert := func(r finance.ExchangeRate) error {
		return e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error { return e.h.Finance.InsertExchangeRate(ctx, tx, r) })
	}
	first := rate(1, usdJPY, "150", day, finance.RatePlugin)
	kept := []finance.ExchangeRate{
		first,
		rate(3, usdJPY, "152", day.AddDays(1), finance.RatePlugin),
		rate(4, usdJPY.Inverse(), "0.0066", day, finance.RatePlugin),
		rate(5, finance.Pair{From: "EUR", To: "JPY"}, "160", day, finance.RateNative),
		rate(6, finance.Pair{From: "EUR", To: "JPY"}, "161", day, finance.RateNative),
	}
	for _, r := range []finance.ExchangeRate{first, rate(2, usdJPY, "151", day, finance.RatePlugin), kept[1], kept[2], kept[3], kept[4]} {
		if err := insert(r); err != nil {
			t.Fatalf("InsertExchangeRate(%s %s %s) = %v", r.Pair, r.EffectiveOn, r.Rate, err)
		}
	}

	// Two inserts of the same pair and day at once: one is recorded, and neither fails.
	gbp := finance.Pair{From: "GBP", To: "JPY"}
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Go(func() {
			errs[i] = insert(rate([]uint32{7, 8}[i], gbp, []string{"190", "191"}[i], day, finance.RatePlugin))
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("the overlapping insert %d = %v", i, err)
		}
	}

	all, err := e.h.Finance.AllExchangeRates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var gbps []finance.ExchangeRate
	rest := all[:0:0]
	for _, r := range all {
		if r.Pair == gbp {
			gbps = append(gbps, r)
		} else {
			rest = append(rest, r)
		}
	}
	if len(rest) != len(kept) {
		t.Fatalf("AllExchangeRates = %+v, want %+v", rest, kept)
	}
	for i := range kept {
		if !sameRate(rest[i], kept[i]) {
			t.Errorf("AllExchangeRates[%d] = %+v, want %+v", i, rest[i], kept[i])
		}
	}
	if len(gbps) != 1 {
		t.Errorf("GBP:JPY of overlapping inserts = %+v, want one", gbps)
	}
	cur, err := e.svc.CurrentRates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range cur {
		if r.Pair.From == "EUR" && r.Rate != "161" {
			t.Errorf("EUR:JPY in effect = %s, want the last native rate recorded, 161", r.Rate)
		}
		if r.Pair == usdJPY && r.Rate != "150" {
			t.Errorf("USD:JPY in effect = %s, want the first plugin rate of the day, 150", r.Rate)
		}
	}
}

// Two fetches that run at once, as a retry next to the scheduled job, record one rate per pair.
func financeOverlappingFetches(t *testing.T, e *financeEnv) {
	e.useCurrencies(t)
	ids := testkit.NewIDGenerator(e.clock)
	sources := []*FakeRateSource{NewFakeRateSource(exampleRates), NewFakeRateSource(exampleRates)}
	setRates(sources[0], "2026-10-20", map[string]string{"USD": "150", "EUR": "160", "CHF": "170"})
	setRates(sources[1], "2026-10-20", map[string]string{"USD": "151", "EUR": "161", "CHF": "171"})
	results := make([]queue.Result, len(sources))
	var wg sync.WaitGroup
	for i, src := range sources {
		f := e.rateFetcher(src, "JPY", ids, DiscardLogger())
		wg.Go(func() { results[i] = f.Fetch(t.Context()) })
	}
	wg.Wait()
	for _, r := range results {
		wantResult(t, "an overlapping fetch", r, "done")
	}
	got := e.pluginRates(t)
	if len(got) != 3 {
		t.Errorf("rates = %v, want one of each of CHF, EUR, and USD", rateValues(got))
	}
	for _, pair := range []string{"USD:JPY", "EUR:JPY", "CHF:JPY"} {
		if _, ok := got[pair+"@2026-10-20"]; !ok {
			t.Errorf("no rate of %s", pair)
		}
	}
}
