// SPDX-License-Identifier: AGPL-3.0-only

package finance

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
)

// The rates of exchange_rates = plugin (ADR-0067 §24, ADR-0146): a job asks the exchange_rate
// plugin at start and after each change of the UTC date, and records each rate it returns as the
// rate of that UTC date.

const (
	// JobFetchExchangeRates asks the ExchangeRateSource for the rates of the day that are not
	// recorded yet. Its schedule, of the same name, runs every RateFetchInterval.
	JobFetchExchangeRates = "finance.fetch_exchange_rates"
	// RateFetchInterval is the period of the schedule of JobFetchExchangeRates. The scheduler cuts
	// periods from the Unix epoch, so each one starts at 00:00 UTC, and its first tick at start
	// enqueues the job too.
	RateFetchInterval = 24 * time.Hour
)

// RateFetchRetry is the retry policy of JobFetchExchangeRates: a failed fetch runs again after 5
// minutes, doubling up to an hour, for about 17 hours; after that the next day's schedule asks
// again. Meanwhile the rates of earlier days stay in effect.
var RateFetchRetry = queue.RetryPolicy{MaxAttempts: 20, BaseDelay: 5 * time.Minute, MaxDelay: time.Hour}

var (
	// ErrRatesUnavailable reports an ExchangeRateSource that did not answer.
	ErrRatesUnavailable = errors.New("finance: the exchange rate source is unavailable")
	// ErrInvalidRatesResponse reports an answer of an ExchangeRateSource that records no rate: one
	// without a valid provider name.
	ErrInvalidRatesResponse = errors.New("finance: invalid exchange rates response")
)

// ExchangeRateSource gives the current exchange rates (the exchange_rate plugin, ADR-0146).
type ExchangeRateSource interface {
	// FetchRates returns the rates of req.Currencies to req.Base as the provider reports them
	// now, as given: the caller checks them. It fails with ErrRatesUnavailable when the source
	// does not answer.
	FetchRates(ctx context.Context, req RatesRequest) (RatesSnapshot, error)
}

// RatesRequest asks for the rates of Currencies to Base: Currencies are in alphabetical order,
// without Base, and at least one.
type RatesRequest struct {
	Base       finance.Currency
	Currencies []finance.Currency
}

// FetchedRate is a rate as an ExchangeRateSource gives it: one unit of Currency is worth Rate
// units of the base currency, as the provider reported on AsOf (YYYY-MM-DD).
type FetchedRate struct {
	Currency string
	Rate     string
	AsOf     string
}

// RatesSnapshot is an answer of an ExchangeRateSource: its rates and their provider.
type RatesSnapshot struct {
	Rates    []FetchedRate
	Provider finance.RateProvider
}

// RateFetcherDeps are the ports of a RateFetcher.
type RateFetcherDeps struct {
	UnitOfWork uow.UnitOfWork
	Repository Repository
	Clock      kernel.Clock
	IDs        kernel.IDGenerator
	// Source gives the rates; nil fetches nothing.
	Source ExchangeRateSource
	// BaseCurrency returns the instance setting finance_base_currency, "" for none.
	BaseCurrency func(ctx context.Context) (string, error)
	// Logger logs the fetches; nil means slog.Default().
	Logger *slog.Logger
}

// RateFetcher records the rates of an ExchangeRateSource (exchange_rates = plugin).
type RateFetcher struct {
	d RateFetcherDeps
}

// NewRateFetcher returns a RateFetcher.
func NewRateFetcher(d RateFetcherDeps) *RateFetcher { return &RateFetcher{d: d} }

// RegisterJobs registers the handler of JobFetchExchangeRates with RateFetchRetry and, when sc is
// not nil and the fetcher has a source, its schedule.
func (f *RateFetcher) RegisterJobs(h *queue.JobHandlerRegistry, sc *queue.Scheduler) {
	h.RegisterWithPolicy(JobFetchExchangeRates, func(ctx context.Context, _ queue.Job) queue.Result {
		return f.Fetch(ctx)
	}, RateFetchRetry)
	if sc == nil || f.d.Source == nil {
		return
	}
	sc.Add(queue.Schedule{Name: JobFetchExchangeRates, Every: RateFetchInterval, Job: queue.NewJob{Type: JobFetchExchangeRates}})
}

func (f *RateFetcher) logger() *slog.Logger {
	if f.d.Logger == nil {
		return slog.Default()
	}
	return f.d.Logger
}

// Fetch records the rates of today (UTC) to the base currency of each currency that the cost
// items, the imported costs, and the income use, that has no rate effective today yet (ADR-0067
// §24): it asks the source for those only, and records each valid rate it returns, effective
// today, with the source plugin and the provider. A rate already recorded for the day is never
// written again, so a second run of the day changes nothing, and of overlapping runs the first
// insert wins (the repository ignores a second plugin rate of a pair and day). It does nothing without a source or a
// base currency.
//
// A failure of the source, or an answer without a valid provider name, is logged and retried
// (RateFetchRetry), and records nothing. A provider URL that is not https is dropped and its name
// kept. A rate of a currency that was not asked for, a second rate of a currency, and a rate whose
// value fails finance.ParseRate or whose date is not YYYY-MM-DD are logged and skipped.
func (f *RateFetcher) Fetch(ctx context.Context) queue.Result {
	if f.d.Source == nil || f.d.BaseCurrency == nil {
		return queue.Done()
	}
	code, err := f.d.BaseCurrency(ctx)
	if err != nil {
		return queue.Retry(0, fmt.Errorf("finance: read the base currency: %w", err))
	}
	if code == "" {
		return queue.Done()
	}
	base, err := finance.ParseCurrency(code)
	if err != nil {
		return queue.Fail(fmt.Errorf("finance: the base currency: %w", err))
	}
	now := kernel.Normalize(f.d.Clock.Now())
	today := finance.DateOf(now.UTC())
	missing, err := f.missingRates(ctx, base, today)
	if err != nil {
		return queue.Retry(0, err)
	}
	if len(missing) == 0 {
		return queue.Done()
	}
	log := f.logger().With(slog.String("base", string(base)), slog.String("effective_on", today.String()))
	snap, err := f.d.Source.FetchRates(ctx, RatesRequest{Base: base, Currencies: missing})
	if err == nil {
		err = checkRateProvider(ctx, &snap.Provider, log)
	}
	if err != nil {
		log.WarnContext(ctx, "exchange rates not fetched: the rates in effect stay, and the fetch is retried", slog.Any("error", err))
		return queue.Retry(0, err)
	}
	rates := f.acceptedRates(ctx, log, snap, base, missing, today, now)
	if len(rates) > 0 {
		err = f.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
			for _, r := range rates {
				if err := f.d.Repository.InsertExchangeRate(ctx, tx, r); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return queue.Retry(0, fmt.Errorf("finance: record the exchange rates: %w", err))
		}
	}
	log.InfoContext(ctx, "exchange rates fetched", slog.Int("asked", len(missing)), slog.Int("recorded", len(rates)),
		slog.String("provider", snap.Provider.Name))
	return queue.Done()
}

// checkRateProvider fails with ErrInvalidRatesResponse for a provider without a valid name, and
// drops a URL that is not a valid https one, keeping the name.
func checkRateProvider(ctx context.Context, p *finance.RateProvider, log *slog.Logger) error {
	p.Name = strings.TrimSpace(p.Name)
	if err := (finance.RateProvider{Name: p.Name}).Validate(); err != nil {
		return fmt.Errorf("%w: the provider's name is empty, longer than %d characters, or not one line", ErrInvalidRatesResponse, finance.MaxRateProvider)
	}
	if p.URL != "" && p.Validate() != nil {
		log.InfoContext(ctx, "exchange rate provider URL dropped: it is not an https URL", slog.String("provider", p.Name))
		p.URL = ""
	}
	return nil
}

// acceptedRates returns the rates of snap that were asked for and are valid, as records of
// today; it logs each one it skips.
func (f *RateFetcher) acceptedRates(ctx context.Context, log *slog.Logger, snap RatesSnapshot, base finance.Currency, asked []finance.Currency,
	today finance.Date, now time.Time,
) []finance.ExchangeRate {
	seen := make(map[finance.Currency]bool, len(asked))
	out := make([]finance.ExchangeRate, 0, len(snap.Rates))
	for _, fr := range snap.Rates {
		skip := func(why string) {
			log.WarnContext(ctx, "exchange rate skipped", slog.String("currency", fr.Currency), slog.String("reason", why))
		}
		c := finance.Currency(fr.Currency)
		switch {
		case !slices.Contains(asked, c):
			skip("a currency that was not asked for")
			continue
		case seen[c]:
			skip("a second rate of the currency")
			continue
		}
		seen[c] = true
		rate, err := finance.ParseRate(fr.Rate)
		if err != nil {
			skip(fmt.Sprintf("not a decimal above zero with at most %d digits before the point and %d after it", finance.MaxRateIntegerDigits, finance.MaxRateFractionDigits))
			continue
		}
		if _, err := finance.ParseDate(fr.AsOf); err != nil {
			skip("the date of the rate is not YYYY-MM-DD")
			continue
		}
		r := finance.ExchangeRate{
			ID: f.d.IDs.NewID(), Pair: finance.Pair{From: c, To: base}, Rate: rate, EffectiveOn: today,
			Source: finance.RatePlugin, Provider: snap.Provider, RecordedAt: now,
		}
		if err := r.Validate(); err != nil {
			skip(err.Error())
			continue
		}
		out = append(out, r)
	}
	for _, c := range asked {
		if !seen[c] {
			log.InfoContext(ctx, "exchange rate not given: the currency is asked again the next UTC day", slog.String("currency", string(c)))
		}
	}
	return out
}

// missingRates returns, in alphabetical order, the currencies other than base that the cost
// items, the imported costs, and the income use, whose last recorded rate to base is not
// effective on today.
func (f *RateFetcher) missingRates(ctx context.Context, base finance.Currency, today finance.Date) ([]finance.Currency, error) {
	used, err := f.usedCurrencies(ctx)
	if err != nil {
		return nil, err
	}
	var missing []finance.Currency
	for _, c := range used {
		if c == base {
			continue
		}
		last, err := f.d.Repository.ListExchangeRates(ctx, finance.Pair{From: c, To: base}, "", 1)
		if err != nil {
			return nil, fmt.Errorf("finance: read the exchange rates: %w", err)
		}
		if len(last) == 0 || last[0].EffectiveOn != today {
			missing = append(missing, c)
		}
	}
	return missing, nil
}

// usedCurrencies returns, in alphabetical order, the currencies of the prices of the cost items,
// of the imported costs, and of the income.
func (f *RateFetcher) usedCurrencies(ctx context.Context) ([]finance.Currency, error) {
	set := map[finance.Currency]bool{}
	items, err := f.d.Repository.AllItems(ctx)
	if err != nil {
		return nil, fmt.Errorf("finance: read the cost items: %w", err)
	}
	for _, item := range items {
		for _, p := range item.Prices {
			set[p.Price.Currency] = true
		}
	}
	heads, err := f.d.Repository.ImportedHeads(ctx, "", nil)
	if err != nil {
		return nil, fmt.Errorf("finance: read the imported costs: %w", err)
	}
	for _, h := range heads {
		set[h.Amount.Currency] = true
	}
	income, err := f.d.Repository.IncomeInWindow(ctx, finance.DateRange{Start: finance.MinDate, End: finance.MaxDate})
	if err != nil {
		return nil, fmt.Errorf("finance: read the income: %w", err)
	}
	for _, m := range income {
		set[m.Net.Currency] = true
	}
	out := make([]finance.Currency, 0, len(set))
	for c := range set {
		if c != "" {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return out, nil
}
