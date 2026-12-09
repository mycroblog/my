// SPDX-License-Identifier: AGPL-3.0-only

package finance

import (
	"context"
	"errors"
	"fmt"

	"github.com/mycroblog/my/internal/app/kernel"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
)

// The exchange rates (ADR-0067 §24): a history of rates that convert the totals to the base
// currency, entered by hand (exchange_rates = native) or given by a plugin (plugin). Each rate is
// an event: a new rate is a new row, and the rate in effect on a date is picked on read.

var (
	// ErrRatesFromPlugin reports a rate entered by hand while the rates come from a plugin
	// (exchange_rates = plugin).
	ErrRatesFromPlugin = errors.New("finance: the exchange rates come from a plugin")
	// ErrRateAfterToday reports a rate entered by hand effective after today (UTC): a rate takes
	// effect from today or an earlier date.
	ErrRateAfterToday = errors.New("finance: a rate effective after today")
)

// ExchangeRateRepository is the part of Repository that records the exchange rates
// (exchange_rates).
type ExchangeRateRepository interface {
	// InsertExchangeRate records a rate. A finance.RatePlugin rate of a pair whose plugin rate of
	// the same effective date is recorded already writes nothing, so the first of a day stays
	// whatever runs overlap; native rates are always recorded.
	InsertExchangeRate(ctx context.Context, tx uow.Tx, r finance.ExchangeRate) error
	// AllExchangeRates returns every rate, in the order they were recorded.
	AllExchangeRates(ctx context.Context) ([]finance.ExchangeRate, error)
	// ListExchangeRates returns up to limit rates of pair (in that direction), the last recorded
	// first, before the rate before ("" for the first page).
	ListExchangeRates(ctx context.Context, pair finance.Pair, before string, limit int) ([]finance.ExchangeRate, error)
}

// RateMode returns where the exchange rates come from: finance.RateNative (entered by hand, the
// default) or finance.RatePlugin.
func (s *Service) RateMode() finance.RateSource {
	if s.d.ExchangeRates == finance.RatePlugin {
		return finance.RatePlugin
	}
	return finance.RateNative
}

// Today returns the date of today in UTC, which the rates and the periods of the totals are
// read on (ADR-0067 §8).
func (s *Service) Today() finance.Date { return finance.DateOf(s.d.Clock.Now().UTC()) }

// AddRateInput is a rate that a person enters: one unit of Pair.From is worth Rate (a decimal
// such as "150" or "0.0067") units of Pair.To from EffectiveOn on, or from today (UTC) when it is
// nil.
type AddRateInput struct {
	Pair        finance.Pair
	Rate        string
	EffectiveOn *finance.Date
}

// AddRate records a rate entered by hand and its audit log entry (ADR-0067 §24). byUserID is the
// person, "" for the CLI. It fails with ErrRatesFromPlugin while the rates come from a plugin,
// with ErrRateAfterToday for a date after today, and with the errors of finance.Pair.Validate
// and finance.ParseRate.
func (s *Service) AddRate(ctx context.Context, in AddRateInput, byUserID string) (finance.ExchangeRate, error) {
	if s.RateMode() != finance.RateNative {
		return finance.ExchangeRate{}, ErrRatesFromPlugin
	}
	if err := in.Pair.Validate(); err != nil {
		return finance.ExchangeRate{}, err
	}
	rate, err := finance.ParseRate(in.Rate)
	if err != nil {
		return finance.ExchangeRate{}, err
	}
	now := kernel.Normalize(s.d.Clock.Now())
	today := finance.DateOf(now.UTC())
	effective := today
	if in.EffectiveOn != nil {
		effective = *in.EffectiveOn
	}
	if effective.After(today) {
		return finance.ExchangeRate{}, fmt.Errorf("%w: %s", ErrRateAfterToday, effective)
	}
	r := finance.ExchangeRate{
		ID: s.d.IDs.NewID(), Pair: in.Pair, Rate: rate, EffectiveOn: effective, Source: finance.RateNative,
		RecordedByUserID: byUserID, RecordedAt: now,
	}
	actor, user := appmoderation.AuditActor(byUserID)
	audit := appmoderation.AuditRecorded{Entry: appmoderation.AuditEntry{
		ID: s.d.IDs.NewID(), ActorKind: actor, ActorUserID: user, Action: appmoderation.AuditExchangeRateAdded,
		TargetKind: appmoderation.AuditTargetExchangeRate, TargetID: r.ID, TargetLabel: r.Pair.String(), SourceEventID: r.ID,
		OccurredAt: now,
	}}
	err = s.d.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		if err := s.d.Repository.InsertExchangeRate(ctx, tx, r); err != nil {
			return err
		}
		return tx.Emit(ctx, audit)
	})
	if err != nil {
		return finance.ExchangeRate{}, err
	}
	return r, nil
}

// exchange returns what converts the totals to base with every recorded rate, or nil when base
// is "" or not an ISO 4217 code with minor units (CheckCurrency refuses it), which converts
// nothing.
func (s *Service) exchange(ctx context.Context, base finance.Currency) (*finance.Exchange, error) {
	if base == "" || !base.Valid() {
		return nil, nil
	}
	rates, err := s.d.Repository.AllExchangeRates(ctx)
	if err != nil {
		return nil, fmt.Errorf("finance: read the exchange rates: %w", err)
	}
	return &finance.Exchange{Base: base, Rates: rates}, nil
}

// CurrentRates returns the rate of each recorded pair that is in effect today (UTC), ordered by
// the pair's currencies (finance.CurrentRates).
func (s *Service) CurrentRates(ctx context.Context) ([]finance.ExchangeRate, error) {
	rates, err := s.d.Repository.AllExchangeRates(ctx)
	if err != nil {
		return nil, err
	}
	return finance.CurrentRates(rates, s.Today()), nil
}

// RatesInUse returns the rate that converts each currency into base today (UTC), as it was
// recorded (finance.RatesInUse): the rates that the converted totals use. It returns none when
// base is "" or not a currency with minor units, which converts nothing.
func (s *Service) RatesInUse(ctx context.Context, base finance.Currency) ([]finance.ExchangeRate, error) {
	if base == "" || !base.Valid() {
		return nil, nil
	}
	rates, err := s.d.Repository.AllExchangeRates(ctx)
	if err != nil {
		return nil, fmt.Errorf("finance: read the exchange rates: %w", err)
	}
	return finance.RatesInUse(rates, base, s.Today()), nil
}

// RateHistory returns up to limit rates of pair (in that direction), the last recorded first,
// before the rate before ("" for the first page).
func (s *Service) RateHistory(ctx context.Context, pair finance.Pair, before string, limit int) ([]finance.ExchangeRate, error) {
	return s.d.Repository.ListExchangeRates(ctx, pair, before, limit)
}
