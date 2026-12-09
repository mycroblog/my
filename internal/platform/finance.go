// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"context"
	"fmt"
	"io"

	"github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	domainfinance "github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/platform/config"
)

// billingSourceAdapters builds the BillingSource of each name of billing_sources whose adapter is
// in this build (ADR-0068 §10): the files of the adapters, under their build tags, add theirs.
var billingSourceAdapters = map[string]func(ctx context.Context, cfg *config.Config, meter kernel.Meter, tracer kernel.Tracer) (finance.BillingSource, error){}

// setUpFinance builds the finance module (ADR-0067, ADR-0068): its projectors, the service, the
// sources of billing_sources with the AWS request caps, and the jobs of the billing imports.
func (a *App) setUpFinance(ctx context.Context, cfg *config.Config, repo finance.Repository, opts AppOptions) error {
	var sources []finance.BillingSource
	for _, name := range cfg.BillingSources {
		if src, ok := opts.BillingSources[name]; ok {
			sources = append(sources, src)
			continue
		}
		build, ok := billingSourceAdapters[name]
		if !ok {
			return fmt.Errorf("billing_sources = %s: this build has no adapter of %s", name, name)
		}
		src, err := build(ctx, cfg, a.Meter, a.Tracer)
		if err != nil {
			return fmt.Errorf("billing_sources = %s: %w", name, err)
		}
		if c, ok := src.(io.Closer); ok {
			a.billingClosers = append(a.billingClosers, c)
		}
		sources = append(sources, src)
	}
	outbox := a.Outbox
	if outbox == nil {
		// The inline queue has no transactional enqueue; its jobs are enqueued after the commit.
		outbox = queue.AfterCommit(a.Projectors, a.Jobs, a.Logger)
	}
	finance.RegisterProjectors(a.Projectors, repo)
	a.Finance = finance.NewService(finance.Deps{
		UnitOfWork: a.UnitOfWork, Repository: repo, Clock: a.Clock, IDs: a.IDs,
		Sources:       sources,
		ProviderNames: map[string]string{finance.SourcePlugin: cfg.PluginBillingProvider},
		Caps: map[string]finance.RequestCaps{
			"aws": {PerDay: cfg.BillingAWSMaxRequestsPerDay, PerMonth: cfg.BillingAWSMaxRequestsPerMonth},
		},
		Supporters: supporterDirectory{a},
		// Where the exchange rates come from (ADR-0067 §24).
		ExchangeRates: domainfinance.RateSource(cfg.ExchangeRates),
		Outbox:        outbox, Logger: a.Logger, Meter: a.Meter,
	})
	a.Finance.RegisterJobs(a.Handlers, a.Scheduler)
	return a.setUpExchangeRates(ctx, cfg, repo, opts)
}

// setUpExchangeRates builds the fetch of the rates of exchange_rates = plugin (ADR-0067 §24):
// its source, and the job that records the rates of each UTC day to the instance setting
// finance_base_currency. With exchange_rates = native the job type exists and has no schedule.
func (a *App) setUpExchangeRates(ctx context.Context, cfg *config.Config, repo finance.Repository, opts AppOptions) error {
	var source finance.ExchangeRateSource
	if domainfinance.RateSource(cfg.ExchangeRates) == domainfinance.RatePlugin {
		source = opts.ExchangeRateSource
		if source == nil {
			src, err := newPluginExchangeRateSource(ctx, cfg, a.Meter, a.Tracer)
			if err != nil {
				return fmt.Errorf("exchange_rates = plugin: %w", err)
			}
			if c, ok := src.(io.Closer); ok {
				a.billingClosers = append(a.billingClosers, c)
			}
			source = src
		}
	}
	fetcher := finance.NewRateFetcher(finance.RateFetcherDeps{
		UnitOfWork: a.UnitOfWork, Repository: repo, Clock: a.Clock, IDs: a.IDs, Source: source,
		BaseCurrency: func(ctx context.Context) (string, error) {
			s, err := a.Instance.Settings(ctx)
			if err != nil {
				return "", err
			}
			return s.FinanceBaseCurrency(), nil
		},
		Logger: a.Logger,
	})
	fetcher.RegisterJobs(a.Handlers, a.Scheduler)
	return nil
}
