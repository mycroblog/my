// SPDX-License-Identifier: AGPL-3.0-only

package contract

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	exchangerateplugin "github.com/mycroblog/my/internal/adapter/exchangerate/plugin"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
)

// exchangeRateCases check an exchange_rate plugin. The calls only read rates, so every case runs against a real plugin.
var exchangeRateCases = []Case{
	{Name: "get_rates", Run: exchangeRateGet, Note: "check that the rates are the provider's, which no case can"},
	{Name: "get_rates_unknown_currency", Run: exchangeRateUnknown},
}

// exchangeRateGet asks for the rates of two currencies that every provider has, and checks the answer as the server's
// fetch does.
func exchangeRateGet(ctx context.Context, env Env) error {
	asked := []finance.Currency{"EUR", "JPY"}
	snap, err := fetchRates(ctx, env, "USD", asked)
	if err != nil {
		return err
	}
	if len(snap.Rates) == 0 {
		return errors.New("base USD: no rate of EUR or JPY")
	}
	return checkRates(snap, asked)
}

// exchangeRateUnknown asks also for XTS, the ISO 4217 code reserved for testing, which no provider has a rate of: the
// call must succeed without one.
func exchangeRateUnknown(ctx context.Context, env Env) error {
	asked := []finance.Currency{"EUR", "XTS"}
	snap, err := fetchRates(ctx, env, "USD", asked)
	if err != nil {
		return fmt.Errorf("a currency without a rate must get none, not fail the call: %w", err)
	}
	for _, r := range snap.Rates {
		if r.Currency == "XTS" {
			return errors.New("a rate of XTS, the code reserved for testing")
		}
	}
	return checkRates(snap, asked)
}

func fetchRates(ctx context.Context, env Env, base finance.Currency, asked []finance.Currency) (appfinance.RatesSnapshot, error) {
	source, err := exchangerateplugin.New(env.Conn)
	if err != nil {
		return appfinance.RatesSnapshot{}, err
	}
	snap, err := source.FetchRates(ctx, appfinance.RatesRequest{Base: base, Currencies: asked})
	if errors.Is(err, appfinance.ErrRatesUnavailable) {
		return snap, describeCallError(env, err)
	}
	return snap, err
}

// checkRates fails for what the server's fetch would refuse or drop: a provider without a valid name, a URL it does not
// keep, and a rate it skips.
func checkRates(snap appfinance.RatesSnapshot, asked []finance.Currency) error {
	if err := (finance.RateProvider{Name: strings.TrimSpace(snap.Provider.Name)}).Validate(); err != nil {
		return fmt.Errorf("the provider's name is empty, longer than %d characters, or not one line: the server records no rate", finance.MaxRateProvider)
	}
	if err := snap.Provider.Validate(); err != nil {
		return fmt.Errorf("the provider's URL %q is not an https URL: the server drops it", snap.Provider.URL)
	}
	seen := map[string]bool{}
	for i, r := range snap.Rates {
		switch {
		case !slices.Contains(asked, finance.Currency(r.Currency)):
			return fmt.Errorf("rate %d: %q, a currency that was not asked for", i, r.Currency)
		case seen[r.Currency]:
			return fmt.Errorf("rate %d: a second rate of %s", i, r.Currency)
		}
		seen[r.Currency] = true
		if _, err := finance.ParseRate(r.Rate); err != nil {
			return fmt.Errorf("rate %d: %q is not a decimal above zero with at most %d digits before the point and %d after it",
				i, r.Rate, finance.MaxRateIntegerDigits, finance.MaxRateFractionDigits)
		}
		if _, err := finance.ParseDate(r.AsOf); err != nil {
			return fmt.Errorf("rate %d: the date %q is not YYYY-MM-DD", i, r.AsOf)
		}
	}
	return nil
}
