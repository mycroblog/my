// SPDX-License-Identifier: AGPL-3.0-only

package finance

import (
	"cmp"
	"errors"
	"fmt"
	"math/big"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The exchange rates (ADR-0067 §24): a rate says that one unit of a currency is worth r units of
// another, from an effective date on. Rates are events: a new rate is a new row, and a new rate
// never changes a past one.

var (
	// ErrInvalidRate reports a rate that is not a plain decimal above zero with at most
	// MaxRateIntegerDigits digits before the point and MaxRateFractionDigits after it.
	ErrInvalidRate = errors.New("finance: invalid exchange rate")
	// ErrSameCurrency reports a pair of a currency with itself.
	ErrSameCurrency = errors.New("finance: a pair of one currency")
	// ErrInvalidRateSource reports an unknown source of a rate, or a provider that does not fit
	// its source: a native rate has none, a plugin's rate names one (at most MaxRateProvider
	// characters) and gives an https URL or none.
	ErrInvalidRateSource = errors.New("finance: invalid exchange rate source")
)

// Limits of a rate.
const (
	// MaxRateIntegerDigits and MaxRateFractionDigits bound the digits of a rate before and after
	// its decimal point: 1 KWD is about 500,000 VND, and a rate below 10^-12 is written the other
	// way round.
	MaxRateIntegerDigits  = 12
	MaxRateFractionDigits = 12
	// MaxRateProvider is the number of characters of a provider's name, and MaxRateProviderURL
	// the bytes of its URL.
	MaxRateProvider    = 100
	MaxRateProviderURL = 2048
)

// Pair is a pair of currencies: the rate of a pair converts From into To.
type Pair struct {
	From, To Currency
}

// String returns the pair as FROM:TO, such as USD:JPY.
func (p Pair) String() string { return string(p.From) + ":" + string(p.To) }

// Inverse returns the pair the other way round.
func (p Pair) Inverse() Pair { return Pair{From: p.To, To: p.From} }

// Validate fails with ErrInvalidCurrency for a currency that is not in the table and with
// ErrSameCurrency for a pair of one currency.
func (p Pair) Validate() error {
	if _, err := ParseCurrency(string(p.From)); err != nil {
		return err
	}
	if _, err := ParseCurrency(string(p.To)); err != nil {
		return err
	}
	if p.From == p.To {
		return fmt.Errorf("%w: %s", ErrSameCurrency, p)
	}
	return nil
}

// ParseRate parses a rate that a person or a plugin gives: a plain decimal above zero, such as
// "150" or "0.0067", with at most MaxRateIntegerDigits digits before the point and
// MaxRateFractionDigits after it. It returns the rate in its canonical form (no sign, no leading
// zeros before the point, no trailing zeros after it: "150.50" is "150.5") and fails with
// ErrInvalidRate otherwise.
func ParseRate(s string) (string, error) {
	whole, frac, dot := strings.Cut(s, ".")
	if whole == "" || !allDigits(whole) || !allDigits(frac) || (dot && frac == "") {
		return "", fmt.Errorf("%w: %q", ErrInvalidRate, s)
	}
	whole = strings.TrimLeft(whole, "0")
	frac = strings.TrimRight(frac, "0")
	if len(whole) > MaxRateIntegerDigits || len(frac) > MaxRateFractionDigits || (whole == "" && frac == "") {
		return "", fmt.Errorf("%w: %q", ErrInvalidRate, s)
	}
	if whole == "" {
		whole = "0"
	}
	if frac == "" {
		return whole, nil
	}
	return whole + "." + frac, nil
}

// RateSource is where a rate comes from (exchange_rates in the configuration, ADR-0067 §24).
type RateSource string

// Rate sources.
const (
	// RateNative is a rate that a holder of manage_finance entered.
	RateNative RateSource = "native"
	// RatePlugin is a rate that the exchange_rate plugin gave (ADR-0146).
	RatePlugin RateSource = "plugin"
)

// RateSources returns every source, in a fixed order.
func RateSources() []RateSource { return []RateSource{RateNative, RatePlugin} }

// Valid reports whether s is a known source.
func (s RateSource) Valid() bool { return slices.Contains(RateSources(), s) }

// RateProvider is the provider that a plugin names for its rates: a name, and an https URL or "".
type RateProvider struct {
	Name, URL string
}

// ExchangeRate is one recorded rate (exchange_rates): one unit of Pair.From is worth Rate units
// of Pair.To from EffectiveOn on, until a rate of a later date.
type ExchangeRate struct {
	ID   string
	Pair Pair
	// Rate is the canonical decimal of ParseRate.
	Rate        string
	EffectiveOn Date
	Source      RateSource
	// Provider is the plugin's provider of a RatePlugin rate, and the zero value for a
	// RateNative one.
	Provider RateProvider
	// RecordedByUserID is the person who entered a native rate; "" for the CLI and the plugin.
	RecordedByUserID string
	RecordedAt       time.Time
}

// Validate fails with the errors of Pair.Validate and ParseRate, with ErrInvalidRate for a rate
// that is not in its canonical form, and with ErrInvalidRateSource for a source or a provider
// that does not fit.
func (r ExchangeRate) Validate() error {
	if err := r.Pair.Validate(); err != nil {
		return err
	}
	canonical, err := ParseRate(r.Rate)
	if err != nil {
		return err
	}
	if canonical != r.Rate {
		return fmt.Errorf("%w: %q is not canonical", ErrInvalidRate, r.Rate)
	}
	switch r.Source {
	case RateNative:
		if r.Provider != (RateProvider{}) {
			return fmt.Errorf("%w: a native rate names a provider", ErrInvalidRateSource)
		}
	case RatePlugin:
		return r.Provider.Validate()
	default:
		return fmt.Errorf("%w: %q", ErrInvalidRateSource, r.Source)
	}
	return nil
}

// Validate fails with ErrInvalidRateSource for the provider of a plugin's rate whose name is
// empty, longer than MaxRateProvider characters, or not one line, or whose URL is neither "" nor
// an https URL of at most MaxRateProviderURL bytes.
func (p RateProvider) Validate() error {
	if n := utf8.RuneCountInString(p.Name); n == 0 || n > MaxRateProvider || !utf8.ValidString(p.Name) || hasControl(p.Name) {
		return fmt.Errorf("%w: provider name %q", ErrInvalidRateSource, p.Name)
	}
	if p.URL == "" {
		return nil
	}
	u, err := url.Parse(p.URL)
	if err != nil || len(p.URL) > MaxRateProviderURL || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return fmt.Errorf("%w: provider URL %q", ErrInvalidRateSource, p.URL)
	}
	return nil
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// Value returns the rate as an exact fraction; it fails with ErrInvalidRate for one that ParseRate
// refuses.
func (r ExchangeRate) Value() (*big.Rat, error) {
	canonical, err := ParseRate(r.Rate)
	if err != nil {
		return nil, err
	}
	v, ok := new(big.Rat).SetString(canonical)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrInvalidRate, r.Rate)
	}
	return v, nil
}

// laterRecorded orders rates of one effective date by when they were recorded: the larger ID
// (a UUIDv7, made in the order of recording) is the later one.
func laterRecorded(a, b ExchangeRate) int {
	return cmp.Or(a.RecordedAt.Compare(b.RecordedAt), strings.Compare(a.ID, b.ID))
}

// RateInEffect returns the rate of rates that is in effect on date, whatever their pairs: the one
// of the latest effective date not after on, else (on is before every effective date) the one of
// the first effective date. Of the rates of one effective date the last recorded applies. It
// returns false for no rates.
func RateInEffect(rates []ExchangeRate, on Date) (ExchangeRate, bool) {
	var best, first ExchangeRate
	var found, seen bool
	for _, r := range rates {
		if !seen || r.EffectiveOn.Before(first.EffectiveOn) || (r.EffectiveOn == first.EffectiveOn && laterRecorded(r, first) > 0) {
			first, seen = r, true
		}
		if r.EffectiveOn.After(on) {
			continue
		}
		if !found || r.EffectiveOn.After(best.EffectiveOn) || (r.EffectiveOn == best.EffectiveOn && laterRecorded(r, best) > 0) {
			best, found = r, true
		}
	}
	if found {
		return best, true
	}
	return first, seen
}

// AppliedRate is the rate that converts a currency into the base currency on a date: Value units
// of the base for one unit of the currency, and the recorded Rate it comes from, which is of the
// inverse pair when Inverted (Value is then 1 / Rate).
type AppliedRate struct {
	Rate     ExchangeRate
	Inverted bool
	Value    *big.Rat
}

// PickRate picks the rate that converts currency into base on the date on (ADR-0067 §24). It
// reads the rates of the pair currency:base and of the inverse pair base:currency as one history
// of the two currencies, and takes the one that RateInEffect returns: the latest effective date
// not after on, else the first; of one effective date, the last recorded, in either direction. A
// rate of the inverse pair applies as its inverse. It never goes through a third currency: the
// rates of other pairs are ignored. It returns false when the two currencies have no rate (a
// missing pair) and when currency is base, which needs no rate.
func PickRate(rates []ExchangeRate, currency, base Currency, on Date) (AppliedRate, bool) {
	if currency == base {
		return AppliedRate{}, false
	}
	direct := Pair{From: currency, To: base}
	var history []ExchangeRate
	for _, r := range rates {
		if r.Pair == direct || r.Pair == direct.Inverse() {
			history = append(history, r)
		}
	}
	r, ok := RateInEffect(history, on)
	if !ok {
		return AppliedRate{}, false
	}
	v, err := r.Value()
	if err != nil {
		return AppliedRate{}, false
	}
	if r.Pair == direct {
		return AppliedRate{Rate: r, Value: v}, true
	}
	return AppliedRate{Rate: r, Inverted: true, Value: v.Inv(v)}, true
}

// CurrentRates returns the rate in effect on the date on (RateInEffect) of each pair of rates,
// ordered by the pair's currencies.
func CurrentRates(rates []ExchangeRate, on Date) []ExchangeRate {
	byPair := map[Pair][]ExchangeRate{}
	for _, r := range rates {
		byPair[r.Pair] = append(byPair[r.Pair], r)
	}
	out := make([]ExchangeRate, 0, len(byPair))
	for _, history := range byPair {
		r, _ := RateInEffect(history, on)
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b ExchangeRate) int {
		return cmp.Or(strings.Compare(string(a.Pair.From), string(b.Pair.From)), strings.Compare(string(a.Pair.To), string(b.Pair.To)))
	})
	return out
}

// RatesInUse returns the rate that converts each currency into base on the date on (PickRate),
// one for each currency that has a rate with base, as it was recorded: of the pair currency:base
// or of its inverse, whichever applies. The rates of pairs without base convert nothing and are
// left out. They are ordered by the currency other than base.
func RatesInUse(rates []ExchangeRate, base Currency, on Date) []ExchangeRate {
	var currencies []Currency
	for _, r := range rates {
		switch base {
		case r.Pair.To:
			currencies = append(currencies, r.Pair.From)
		case r.Pair.From:
			currencies = append(currencies, r.Pair.To)
		}
	}
	slices.Sort(currencies)
	currencies = slices.Compact(currencies)
	out := make([]ExchangeRate, 0, len(currencies))
	for _, c := range currencies {
		if applied, ok := PickRate(rates, c, base, on); ok {
			out = append(out, applied.Rate)
		}
	}
	return out
}
