// SPDX-License-Identifier: AGPL-3.0-only

package finance

import (
	"cmp"
	"math/big"
	"slices"
)

// Exchange converts the totals to a base currency (ADR-0067 §24): Base, and the recorded rates of
// every pair, of which PickRate picks the one in effect on each day. Its methods mirror the
// package's totals (Summarize, Totals, ItemizedTotals, IncomeTotals) and also fill their
// converted amounts.
type Exchange struct {
	Base  Currency
	Rates []ExchangeRate
}

// Converted is an amount converted to the base currency (ADR-0067 §24): each day's amount (after
// the spreading of §4) times the rate in effect that day, summed exactly as Exact, in minor units
// of the base currency, and rounded once to Amount, half to even. Unconverted holds the amounts
// of the currencies that have no rate to the base currency, which Amount leaves out, sorted by
// currency code; a currency appears when an amount of it meets the period, even a zero one.
type Converted struct {
	Amount      Money
	Unconverted []Money
	Exact       *big.Rat
}

// Less returns c less o: the exact amounts subtracted and rounded once, and the unconverted
// amounts of each currency that either has (Balance). The balance (§17) and the fee of the
// income totals (gross less net) are converted with it.
func (c Converted) Less(o Converted) Converted {
	exact := new(big.Rat)
	if c.Exact != nil {
		exact.Set(c.Exact)
	}
	if o.Exact != nil {
		exact.Sub(exact, o.Exact)
	}
	return Converted{
		Amount: Money{Minor: roundHalfEven(exact).Int64(), Currency: c.Amount.Currency}, Unconverted: Balance(c.Unconverted, o.Unconverted),
		Exact: exact,
	}
}

// MissingPairs returns the pair of each currency of unconverted and base, the pairs with no rate,
// once each and sorted by currency.
func MissingPairs(base Currency, unconverted ...[]Money) []Pair {
	var out []Pair
	for _, ms := range unconverted {
		for _, m := range ms {
			p := Pair{From: m.Currency, To: base}
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	slices.SortFunc(out, func(a, b Pair) int { return cmp.Compare(a.From, b.From) })
	return out
}

// rateSpan is a range of dates over which one rate converts a currency: Factor units of the base
// currency's minor unit for one minor unit of the currency.
type rateSpan struct {
	Range  DateRange
	Factor *big.Rat
}

// converter converts amounts over the dates of window, keeping the spans of each currency.
type converter struct {
	x      Exchange
	window DateRange
	spans  map[Currency][]rateSpan
	digits int
}

// newConverter returns the converter of x over the dates of periods, or nil when x has no base
// currency with minor units (nothing converts) or there are no periods.
func newConverter(x *Exchange, periods []Period) *converter {
	if x == nil || len(periods) == 0 {
		return nil
	}
	digits, ok := x.Base.MinorUnits()
	if !ok {
		return nil
	}
	return &converter{
		x: *x, window: DateRange{Start: periods[0].Range.Start, End: periods[len(periods)-1].Range.End},
		spans: map[Currency][]rateSpan{}, digits: digits,
	}
}

// spansOf returns the spans that cover the window for currency, nil when it has no rate to the
// base currency; it keeps them for the next call.
func (cv *converter) spansOf(c Currency) []rateSpan {
	s, ok := cv.spans[c]
	if !ok {
		s = cv.newSpans(c)
		cv.spans[c] = s
	}
	return s
}

// newSpans returns the spans of spansOf. The rate in effect (PickRate) changes only on an
// effective date of the pair, so the window is cut at each effective date inside it, and each
// piece takes the rate of its first day.
func (cv *converter) newSpans(c Currency) []rateSpan {
	digits, ok := c.MinorUnits()
	if !ok {
		return nil
	}
	// One minor unit of c is 10^(base digits - c's digits) minor units of the base at a rate of 1.
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(max(cv.digits-digits, digits-cv.digits))), nil))
	if cv.digits < digits {
		scale.Inv(scale)
	}
	if c == cv.x.Base {
		return []rateSpan{{Range: cv.window, Factor: scale}}
	}
	pair := Pair{From: c, To: cv.x.Base}
	var cuts []Date
	for _, r := range cv.x.Rates {
		if (r.Pair == pair || r.Pair == pair.Inverse()) && r.EffectiveOn.After(cv.window.Start) && !r.EffectiveOn.After(cv.window.End) &&
			!slices.Contains(cuts, r.EffectiveOn) {
			cuts = append(cuts, r.EffectiveOn)
		}
	}
	slices.SortFunc(cuts, Date.Compare)
	var out []rateSpan
	start := cv.window.Start
	for i := 0; i <= len(cuts); i++ {
		end := cv.window.End
		if i < len(cuts) {
			end = cuts[i].AddDays(-1)
		}
		applied, ok := PickRate(cv.x.Rates, c, cv.x.Base, start)
		if !ok {
			return nil
		}
		out = append(out, rateSpan{Range: DateRange{Start: start, End: end}, Factor: new(big.Rat).Mul(applied.Value, scale)})
		if i < len(cuts) {
			start = cuts[i]
		}
	}
	return out
}

// runningSum accumulates the converted amount of entries over a period.
type runningSum struct {
	exact *big.Rat
	rest  map[Currency]int64
}

func newRunningSum() *runningSum { return &runningSum{exact: new(big.Rat), rest: map[Currency]int64{}} }

// add adds the part of e that falls on the dates of part, each day at the rate in effect that
// day: the days of one span share a rate, and the part of e over them (Entry.amountIn) is the sum
// of its days' amounts, since Spread rounds cumulatively. A currency with no rate adds to the
// unconverted rest.
func (cv *converter) add(s *runningSum, e Entry, part DateRange) {
	in, ok := e.Range.Intersect(part)
	if !ok {
		return
	}
	spans := cv.spansOf(e.Amount.Currency)
	if spans == nil {
		s.rest[e.Amount.Currency] += e.amountIn(in)
		return
	}
	for _, span := range spans {
		days, ok := span.Range.Intersect(in)
		if !ok {
			continue
		}
		if amount := e.amountIn(days); amount != 0 {
			s.exact.Add(s.exact, new(big.Rat).Mul(new(big.Rat).SetInt64(amount), span.Factor))
		}
	}
}

// result rounds s once to the minor unit of the base currency.
func (cv *converter) result(s *runningSum) *Converted {
	out := &Converted{
		Amount: Money{Minor: roundHalfEven(s.exact).Int64(), Currency: cv.x.Base}, Unconverted: make([]Money, 0, len(s.rest)), Exact: s.exact,
	}
	for c, amount := range s.rest {
		out.Unconverted = append(out.Unconverted, Money{Minor: amount, Currency: c})
	}
	slices.SortFunc(out.Unconverted, func(a, b Money) int { return cmp.Compare(a.Currency, b.Currency) })
	return out
}

// Summarize is the package's Summarize with each period's totals and each breakdown line also
// converted to x.Base (Converted).
func (x Exchange) Summarize(entries []Entry, periods []Period) []PeriodTotal {
	return summarize(entries, periods, newConverter(&x, periods))
}

// Totals is the package's Totals with the amounts also converted to x.Base.
func (x Exchange) Totals(items []CostItem, imported []Entry, basis Basis, periods []Period) []PeriodTotal {
	return totals(items, imported, basis, periods, &x, false)
}

// ItemizedTotals is the package's ItemizedTotals with the amounts, the item lines included, also
// converted to x.Base.
func (x Exchange) ItemizedTotals(items []CostItem, imported []Entry, basis Basis, periods []Period) []PeriodTotal {
	return totals(items, imported, basis, periods, &x, true)
}

// IncomeTotals is the package's IncomeTotals with the net, the gross, the fee, and the net of
// each source also converted to x.Base.
func (x Exchange) IncomeTotals(ms []IncomeMovement, basis Basis, periods []Period) []IncomeTotal {
	return incomeTotals(ms, basis, periods, &x)
}
