// SPDX-License-Identifier: AGPL-3.0-only

package finance

import (
	"math/big"
	"slices"
	"testing"
)

func usd(n int64) Money { return Money{Minor: n, Currency: "USD"} }

func eur(n int64) Money { return Money{Minor: n, Currency: "EUR"} }

func rateOf(t *testing.T, from, to Currency, value, on string) ExchangeRate {
	t.Helper()
	return ExchangeRate{Pair: Pair{From: from, To: to}, Rate: value, EffectiveOn: date(t, on), Source: RateNative}
}

func monthsOf(t *testing.T, from, to string) []Period {
	t.Helper()
	periods, err := GranularityMonth.Periods(date(t, from), date(t, to))
	if err != nil {
		t.Fatal(err)
	}
	return periods
}

// onceItem is a cost item paid once on a date: the same under both bases.
func onceItem(t *testing.T, seq int, name, on string, price Money) CostItem {
	t.Helper()
	return CostItem{
		ID: testID(seq), Recurrence: Recurrence{ScheduleOnce, 1}, StartsOn: date(t, on), ProviderNormalized: name,
		Label:  Label{Name: name, Provider: name, Category: CategoryCompute},
		Prices: []PriceRevision{{EffectiveOn: date(t, on), Price: price}},
	}
}

// wantConverted fails unless c is the converted amount of base minor units amount, exactly
// exact, with unconverted left out.
func wantConverted(t *testing.T, what string, c *Converted, amount Money, exact *big.Rat, unconverted []Money) {
	t.Helper()
	if c == nil {
		t.Errorf("%s: no converted amount, want %v", what, amount)
		return
	}
	if c.Amount != amount {
		t.Errorf("%s: converted = %v, want %v", what, c.Amount, amount)
	}
	if exact != nil && (c.Exact == nil || c.Exact.Cmp(exact) != 0) {
		t.Errorf("%s: exact = %v, want %v", what, c.Exact, exact)
	}
	if !slices.Equal(c.Unconverted, unconverted) && (len(c.Unconverted) != 0 || len(unconverted) != 0) {
		t.Errorf("%s: unconverted = %v, want %v", what, c.Unconverted, unconverted)
	}
}

// ¥12,300 and $45.67 in a month at USD:JPY = 150 convert to ¥19,150: 12,300 + 6,850.5 summed
// exactly and rounded once, half to even; the amounts of each currency stay as they are, under
// both bases (ADR-0067 §24).
func TestExchangeTotalsConvertAMonth(t *testing.T) {
	items := []CostItem{
		onceItem(t, 1, "sakura", "2026-03-10", jpy(12300)),
		onceItem(t, 2, "vultr", "2026-03-20", usd(4567)),
	}
	x := Exchange{Base: "JPY", Rates: []ExchangeRate{rateOf(t, "USD", "JPY", "150", "2026-01-01")}}
	periods := monthsOf(t, "2026-03-01", "2026-03-31")
	for _, basis := range []Basis{BasisAmortized, BasisCash} {
		t.Run(string(basis), func(t *testing.T) {
			got := x.Totals(items, nil, basis, periods)
			if len(got) != 1 {
				t.Fatalf("%d periods, want 1", len(got))
			}
			march := got[0]
			if !slices.Equal(march.Totals, []Money{jpy(12300), usd(4567)}) {
				t.Errorf("totals = %v, want both original amounts", march.Totals)
			}
			wantConverted(t, "March", march.Converted, jpy(19150), big.NewRat(38301, 2), nil)
			if len(march.Breakdown) != 2 {
				t.Fatalf("breakdown = %+v, want a line of each item", march.Breakdown)
			}
			for _, l := range march.Breakdown {
				switch l.Key.Currency {
				case "JPY":
					wantConverted(t, "the yen line", l.Converted, jpy(12300), big.NewRat(12300, 1), nil)
				case "USD":
					// 6,850.5 rounds half to even.
					wantConverted(t, "the dollar line", l.Converted, jpy(6850), big.NewRat(13701, 2), nil)
				}
			}

			// The plain totals are the same, without the converted amounts.
			plain := Totals(items, nil, basis, periods)
			if !slices.Equal(plain[0].Totals, march.Totals) || plain[0].Converted != nil {
				t.Errorf("Totals = %+v, want the same totals and nothing converted", plain[0])
			}
		})
	}
}

// The item lines carry their own converted amounts.
func TestExchangeItemizedTotals(t *testing.T) {
	items := []CostItem{
		onceItem(t, 1, "sakura", "2026-03-10", jpy(12300)),
		onceItem(t, 2, "vultr", "2026-03-20", usd(4567)),
	}
	x := Exchange{Base: "JPY", Rates: []ExchangeRate{rateOf(t, "USD", "JPY", "150", "2026-01-01")}}
	for _, basis := range []Basis{BasisAmortized, BasisCash} {
		got := x.ItemizedTotals(items, nil, basis, monthsOf(t, "2026-03-01", "2026-03-31"))
		if len(got) != 1 || len(got[0].Items) != 2 {
			t.Fatalf("%s: itemized = %+v, want 2 item lines", basis, got)
		}
		wantConverted(t, string(basis)+" March", got[0].Converted, jpy(19150), big.NewRat(38301, 2), nil)
		for _, l := range got[0].Items {
			switch l.Amount.Currency {
			case "JPY":
				wantConverted(t, string(basis)+" the yen item", l.Converted, jpy(12300), nil, nil)
			case "USD":
				wantConverted(t, string(basis)+" the dollar item", l.Converted, jpy(6850), big.NewRat(13701, 2), nil)
			}
		}
	}
}

// A rate recorded later, effective from a later day, leaves a past month as it was.
func TestExchangeNewRateKeepsThePast(t *testing.T) {
	items := []CostItem{
		onceItem(t, 1, "sakura", "2026-03-10", jpy(12300)),
		onceItem(t, 2, "vultr", "2026-03-20", usd(4567)),
		onceItem(t, 3, "vultr", "2026-04-20", usd(1000)),
	}
	periods := monthsOf(t, "2026-03-01", "2026-04-30")
	first := rateOf(t, "USD", "JPY", "150", "2026-01-01")
	before := Exchange{Base: "JPY", Rates: []ExchangeRate{first}}
	after := Exchange{Base: "JPY", Rates: []ExchangeRate{first, rateOf(t, "USD", "JPY", "160", "2026-04-15")}}
	for _, basis := range []Basis{BasisAmortized, BasisCash} {
		was, is := before.Totals(items, nil, basis, periods), after.Totals(items, nil, basis, periods)
		wantConverted(t, string(basis)+" March before the new rate", was[0].Converted, jpy(19150), big.NewRat(38301, 2), nil)
		wantConverted(t, string(basis)+" March after the new rate", is[0].Converted, jpy(19150), big.NewRat(38301, 2), nil)
		wantConverted(t, string(basis)+" April before the new rate", was[1].Converted, jpy(1500), nil, nil)
		wantConverted(t, string(basis)+" April after the new rate", is[1].Converted, jpy(1600), nil, nil)
	}

	// A day before the first effective date takes the first rate.
	late := Exchange{Base: "JPY", Rates: []ExchangeRate{rateOf(t, "USD", "JPY", "150", "2026-12-01")}}
	got := late.Totals(items[:2], nil, BasisCash, monthsOf(t, "2026-03-01", "2026-03-31"))
	wantConverted(t, "March before the first rate", got[0].Converted, jpy(19150), nil, nil)
}

// A rate that changes in the middle of a month converts each day at the rate of that day: an
// imported cost of $31.00 over March (one dollar a day) and a yearly payment of $365.00 amortized
// (one dollar a day), at 100 to the 15th and 200 from the 16th.
func TestExchangeRateChangeInAMonth(t *testing.T) {
	x := Exchange{Base: "JPY", Rates: []ExchangeRate{
		rateOf(t, "USD", "JPY", "100", "2026-01-01"),
		rateOf(t, "USD", "JPY", "200", "2026-03-16"),
	}}
	march := monthsOf(t, "2026-03-01", "2026-03-31")
	imported := []Entry{{
		Range: DateRange{Start: date(t, "2026-03-01"), End: date(t, "2026-03-31")}, Amount: usd(3100),
		Provider: "google cloud", Category: CategoryStorage, Item: ItemRef{Key: "import:gcp:Cloud Storage", Name: "Cloud Storage"},
	}}
	// 15 days at 100 and 16 at 200.
	const split = 15*100 + 16*200
	for _, basis := range []Basis{BasisAmortized, BasisCash} {
		got := x.Totals(nil, imported, basis, march)
		wantConverted(t, string(basis)+" an imported cost", got[0].Converted, jpy(split), big.NewRat(split, 1), nil)
	}
	got := x.Summarize(imported, march)
	wantConverted(t, "Summarize", got[0].Converted, jpy(split), big.NewRat(split, 1), nil)

	yearly := CostItem{
		ID: testID(1), Recurrence: Recurrence{ScheduleYears, 1}, StartsOn: date(t, "2026-01-01"), ProviderNormalized: "registrar",
		Label:  Label{Name: "example.com", Provider: "Registrar", Category: CategoryDomain},
		Prices: []PriceRevision{{EffectiveOn: date(t, "2026-01-01"), Price: usd(36500)}},
	}
	amortized := x.Totals([]CostItem{yearly}, nil, BasisAmortized, march)
	if !slices.Equal(amortized[0].Totals, []Money{usd(3100)}) {
		t.Fatalf("March amortized = %v, want $31.00", amortized[0].Totals)
	}
	wantConverted(t, "a yearly payment amortized", amortized[0].Converted, jpy(split), nil, nil)
	// In cash the year is paid on January 1st, at the rate of that day.
	cash := x.Totals([]CostItem{yearly}, nil, BasisCash, monthsOf(t, "2026-01-01", "2026-01-31"))
	wantConverted(t, "a yearly payment in cash", cash[0].Converted, jpy(36500), nil, nil)
}

// A rate of the inverse pair converts with its reciprocal: 1 JPY = 0.005 USD makes 1 USD = 200 JPY.
func TestExchangeInversePair(t *testing.T) {
	items := []CostItem{
		onceItem(t, 1, "sakura", "2026-03-10", jpy(12300)),
		onceItem(t, 2, "vultr", "2026-03-20", usd(4567)),
	}
	x := Exchange{Base: "JPY", Rates: []ExchangeRate{rateOf(t, "JPY", "USD", "0.005", "2026-01-01")}}
	for _, basis := range []Basis{BasisAmortized, BasisCash} {
		got := x.Totals(items, nil, basis, monthsOf(t, "2026-03-01", "2026-03-31"))
		wantConverted(t, string(basis), got[0].Converted, jpy(12300+9134), big.NewRat(12300+9134, 1), nil)
	}
	// The base in dollars converts the yen the other way: ¥12,300 × 0.005 = $61.50.
	toUSD := Exchange{Base: "USD", Rates: x.Rates}
	got := toUSD.Totals(items, nil, BasisCash, monthsOf(t, "2026-03-01", "2026-03-31"))
	wantConverted(t, "in dollars", got[0].Converted, usd(4567+6150), nil, nil)
}

// A currency with no rate to the base stays unconverted beside the converted sum, even with a
// zero amount, and MissingPairs names its pair.
func TestExchangeMissingRate(t *testing.T) {
	items := []CostItem{
		onceItem(t, 1, "sakura", "2026-03-10", jpy(1000)),
		onceItem(t, 2, "vultr", "2026-03-20", usd(100)),
		onceItem(t, 3, "hetzner", "2026-03-21", eur(1200)),
	}
	x := Exchange{Base: "JPY", Rates: []ExchangeRate{rateOf(t, "USD", "JPY", "150", "2026-01-01")}}
	for _, basis := range []Basis{BasisAmortized, BasisCash} {
		got := x.Totals(items, nil, basis, monthsOf(t, "2026-03-01", "2026-03-31"))
		wantConverted(t, string(basis), got[0].Converted, jpy(1150), big.NewRat(1150, 1), []Money{eur(1200)})
		if pairs := MissingPairs("JPY", got[0].Converted.Unconverted); !slices.Equal(pairs, []Pair{{From: "EUR", To: "JPY"}}) {
			t.Errorf("%s: MissingPairs = %v, want EUR:JPY", basis, pairs)
		}
	}

	// A refund that cancels the euros leaves a zero amount, still unconverted.
	cancelled := []Entry{
		{Range: DateRange{Start: date(t, "2026-03-01"), End: date(t, "2026-03-31")}, Amount: eur(3100), Provider: "hetzner", Category: CategoryCompute},
		{Range: DateRange{Start: date(t, "2026-03-01"), End: date(t, "2026-03-31")}, Amount: eur(-3100), Provider: "hetzner", Category: CategoryCompute},
	}
	got := x.Totals(items[:2], cancelled, BasisAmortized, monthsOf(t, "2026-03-01", "2026-03-31"))
	wantConverted(t, "a zero amount of euros", got[0].Converted, jpy(1150), nil, []Money{eur(0)})

	if pairs := MissingPairs("JPY", []Money{eur(1)}, []Money{eur(2), {Minor: 3, Currency: "GBP"}}); !slices.Equal(pairs, []Pair{
		{From: "EUR", To: "JPY"}, {From: "GBP", To: "JPY"},
	}) {
		t.Errorf("MissingPairs of two lists = %v, want EUR:JPY and GBP:JPY once each", pairs)
	}
	if pairs := MissingPairs("JPY"); len(pairs) != 0 {
		t.Errorf("MissingPairs of nothing = %v", pairs)
	}
}

// The income totals convert the net, the gross, and the fee, and the net of each source.
func TestExchangeIncomeTotals(t *testing.T) {
	ms := []IncomeMovement{
		{Kind: IncomePayment, Source: SourceSubscription, OccurredOn: date(t, "2026-03-10"), Gross: jpy(12300), Fee: jpy(0), Net: jpy(12300)},
		{Kind: IncomePayment, Source: SourceOneTime, OccurredOn: date(t, "2026-03-20"), Gross: usd(5000), Fee: usd(433), Net: usd(4567)},
		{Kind: IncomePayment, Source: SourceOneTime, OccurredOn: date(t, "2026-03-21"), Gross: eur(1000), Fee: eur(0), Net: eur(1000)},
	}
	x := Exchange{Base: "JPY", Rates: []ExchangeRate{rateOf(t, "USD", "JPY", "150", "2026-01-01")}}
	for _, basis := range []Basis{BasisAmortized, BasisCash} {
		got := x.IncomeTotals(ms, basis, monthsOf(t, "2026-03-01", "2026-03-31"))
		if len(got) != 1 {
			t.Fatalf("%s: %d periods, want 1", basis, len(got))
		}
		march := got[0]
		if !slices.Equal(march.Net, []Money{eur(1000), jpy(12300), usd(4567)}) {
			t.Errorf("%s: net = %v, want the original amounts", basis, march.Net)
		}
		wantConverted(t, string(basis)+" net", march.NetConverted, jpy(19150), big.NewRat(38301, 2), []Money{eur(1000)})
		wantConverted(t, string(basis)+" gross", march.GrossConverted, jpy(19800), big.NewRat(19800, 1), []Money{eur(1000)})
		// 649.5 rounds half to even.
		wantConverted(t, string(basis)+" fee", march.FeeConverted, jpy(650), big.NewRat(1299, 2), []Money{eur(0)})
		for _, s := range march.NetBySource {
			switch s.Source {
			case SourceSubscription:
				wantConverted(t, string(basis)+" the subscriptions", s.NetConverted, jpy(12300), nil, nil)
			case SourceOneTime:
				wantConverted(t, string(basis)+" the tips", s.NetConverted, jpy(6850), big.NewRat(13701, 2), []Money{eur(1000)})
			default:
				t.Errorf("%s: a source %q", basis, s.Source)
			}
		}
		if plain := IncomeTotals(ms, basis, monthsOf(t, "2026-03-01", "2026-03-31")); plain[0].NetConverted != nil {
			t.Errorf("%s: IncomeTotals converts %+v", basis, plain[0].NetConverted)
		}
	}
}

// Less subtracts the exact amounts and rounds once, and takes the balance of the unconverted.
func TestConvertedLess(t *testing.T) {
	income := Converted{Amount: jpy(19150), Exact: big.NewRat(38301, 2), Unconverted: []Money{eur(1200)}}
	costs := Converted{Amount: jpy(10000), Exact: big.NewRat(10000, 1), Unconverted: []Money{eur(500), {Minor: 300, Currency: "GBP"}}}
	got := income.Less(costs)
	// 9,150.5 rounds half to even; the rounded amounts would give 9,150 too, so check the exact one.
	wantConverted(t, "income less costs", &got, jpy(9150), big.NewRat(18301, 2), Balance(income.Unconverted, costs.Unconverted))

	odd := Converted{Amount: jpy(19152), Exact: big.NewRat(38303, 2)}
	got = odd.Less(Converted{Amount: jpy(1), Exact: big.NewRat(1, 1)})
	// 19,150.5 to even is 19,150, where the rounded amounts less 1 would be 19,151.
	wantConverted(t, "rounded once", &got, jpy(19150), big.NewRat(38301, 2), nil)
}
