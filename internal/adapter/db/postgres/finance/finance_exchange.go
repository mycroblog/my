// SPDX-License-Identifier: AGPL-3.0-only

package finance

import (
	"context"
	"math"

	"github.com/mycroblog/my/internal/adapter/db/postgres"
	"github.com/mycroblog/my/internal/adapter/db/postgres/financegen"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
)

// The exchange rates (ADR-0067 §24).

// InsertExchangeRate implements appfinance.Repository. A plugin's rate of a pair and effective
// date that is recorded already writes nothing (exchange_rates_plugin_day): the first stays.
func (r *Repository) InsertExchangeRate(ctx context.Context, tx uow.Tx, rate finance.ExchangeRate) error {
	q, err := r.db.queries(tx)
	if err != nil {
		return err
	}
	params := financegen.InsertExchangeRateParams{
		ID: rate.ID, FromCurrency: string(rate.Pair.From), ToCurrency: string(rate.Pair.To), Rate: rate.Rate,
		EffectiveOn: toDate(rate.EffectiveOn), Source: string(rate.Source), ProviderName: rate.Provider.Name, ProviderUrl: rate.Provider.URL,
		RecordedByUserID: postgres.ToNullString(rate.RecordedByUserID), RecordedAt: rate.RecordedAt,
	}
	if rate.Source == finance.RatePlugin {
		return postgres.Wrap(q.InsertPluginExchangeRate(ctx, financegen.InsertPluginExchangeRateParams(params)), "insert plugin exchange rate")
	}
	return postgres.Wrap(q.InsertExchangeRate(ctx, params), "insert exchange rate")
}

// AllExchangeRates implements appfinance.Repository.
func (r *Repository) AllExchangeRates(ctx context.Context) ([]finance.ExchangeRate, error) {
	rows, err := r.db.reader().ListAllExchangeRates(ctx)
	if err != nil {
		return nil, postgres.Wrap(err, "list exchange rates")
	}
	return fromExchangeRates(rows)
}

// ListExchangeRates implements appfinance.Repository.
func (r *Repository) ListExchangeRates(ctx context.Context, pair finance.Pair, before string, limit int) ([]finance.ExchangeRate, error) {
	if limit <= 0 {
		return []finance.ExchangeRate{}, nil
	}
	rows, err := r.db.reader().ListExchangeRatesOfPair(ctx, financegen.ListExchangeRatesOfPairParams{
		FromCurrency: string(pair.From), ToCurrency: string(pair.To), Before: postgres.ToNullString(before),
		Lim: int32(min(limit, math.MaxInt32)),
	})
	if err != nil {
		return nil, postgres.Wrap(err, "list exchange rates of a pair")
	}
	return fromExchangeRates(rows)
}

func fromExchangeRates(rows []financegen.ExchangeRate) ([]finance.ExchangeRate, error) {
	out := make([]finance.ExchangeRate, len(rows))
	for i, row := range rows {
		on, err := fromDate(row.EffectiveOn)
		if err != nil {
			return nil, err
		}
		out[i] = finance.ExchangeRate{
			ID: row.ID, Pair: finance.Pair{From: finance.Currency(row.FromCurrency), To: finance.Currency(row.ToCurrency)},
			Rate: row.Rate, EffectiveOn: on, Source: finance.RateSource(row.Source),
			Provider:         finance.RateProvider{Name: row.ProviderName, URL: row.ProviderUrl},
			RecordedByUserID: postgres.FromNullString(row.RecordedByUserID), RecordedAt: row.RecordedAt,
		}
	}
	return out, nil
}
