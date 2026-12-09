// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

var updateFinanceGolden = flag.Bool("update-finance-golden", false, "rewrite the golden answers of the finance endpoints")

// financeMarch records the costs and the income of March 2026 that the converted totals read:
// ¥12,300 and $45.67 of costs, paid once, and as much of net income ($50.00 less a fee of
// $4.33), with the costs and the income both public.
func financeMarch(t *testing.T, e *accountsEnv, admin testUser) {
	t.Helper()
	for _, item := range []map[string]any{
		{
			"schedule": "once", "interval": 1, "starts_on": "2026-03-10", "name": "vps", "provider": "Sakura",
			"category": "compute", "price": map[string]string{"amount": "12300", "currency": "JPY"},
		},
		{
			"schedule": "once", "interval": 1, "starts_on": "2026-03-20", "name": "storage", "provider": "Vultr",
			"category": "storage", "price": map[string]string{"amount": "45.67", "currency": "USD"},
		},
	} {
		e.want(e.do(http.MethodPost, "/admin/cost_items", admin.token, item, nil), http.StatusCreated, "POST /admin/cost_items")
	}
	recordIncome(t, e,
		appfinance.IncomeMovement{ProviderID: "txn_jpy", OccurredOn: "2026-03-10", Gross: "12300", Fee: "0", Net: "12300", Currency: "JPY"},
		appfinance.IncomeMovement{ProviderID: "txn_usd", OccurredOn: "2026-03-20", Gross: "50.00", Fee: "4.33", Net: "45.67", Currency: "USD"},
	)
	setSettings(e, admin, map[string]string{"finance_visibility": "breakdown", "income_visibility": "totals"})
}

// recordIncome records payments of the fake provider, each at noon of its date.
func recordIncome(t *testing.T, e *accountsEnv, ms ...appfinance.IncomeMovement) {
	t.Helper()
	for i := range ms {
		on, err := time.Parse(time.DateOnly, ms[i].OccurredOn)
		if err != nil {
			t.Fatal(err)
		}
		ms[i].Provider, ms[i].Kind, ms[i].Source, ms[i].OccurredAt = "fake", "payment", "unknown", on.Add(12*time.Hour)
	}
	if err := e.app.Finance.RecordIncome(t.Context(), ms); err != nil {
		t.Fatal(err)
	}
}

func setSettings(e *accountsEnv, admin testUser, values map[string]string) {
	e.t.Helper()
	e.want(e.do(http.MethodPatch, "/admin/settings", admin.token, map[string]any{"values": values}, nil), http.StatusOK, "PATCH /admin/settings")
}

func addRate(e *accountsEnv, admin testUser, body map[string]string) {
	e.t.Helper()
	e.want(e.do(http.MethodPost, "/admin/exchange_rates", admin.token, body, nil), http.StatusCreated, "POST /admin/exchange_rates")
}

// read returns the body of a 200 to GET path as token ("" for anonymous), decoded into out too.
func (e *accountsEnv) read(path, token string, out any) []byte {
	e.t.Helper()
	res := e.do(http.MethodGet, path, token, nil, nil)
	e.want(res, http.StatusOK, "GET "+path)
	body, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			e.t.Fatal(err)
		}
	}
	return body
}

const marchQuery = "?granularity=month&from=2026-03-01&to=2026-03-31"

// The answers of every finance endpoint read without a base currency, by golden file name.
var unconvertedEndpoints = []struct{ name, path string }{
	{"admin_cost_totals_amortized", "/admin/cost_totals" + marchQuery},
	{"admin_cost_totals_cash", "/admin/cost_totals" + marchQuery + "&basis=cash"},
	{"finance_cost_totals", "/finance/cost_totals" + marchQuery},
	{"instance_cost_totals", "/instance/cost_totals" + marchQuery},
	{"admin_income_totals_amortized", "/admin/income_totals" + marchQuery},
	{"admin_income_totals_cash", "/admin/income_totals" + marchQuery + "&basis=cash"},
	{"finance_income_totals", "/finance/income_totals" + marchQuery},
	{"instance_income_totals", "/instance/income_totals" + marchQuery},
}

// readUnconverted compares the answer of every finance endpoint with its golden file, recorded
// before the base currency existed.
func readUnconverted(t *testing.T, e *accountsEnv, admin testUser) {
	t.Helper()
	for _, ep := range unconvertedEndpoints {
		token := admin.token
		if strings.HasPrefix(ep.path, "/instance/") {
			token = ""
		}
		body := e.read(ep.path, token, nil)
		for _, field := range []string{"converted", "missing_rates"} {
			if strings.Contains(string(body), `"`+field) || strings.Contains(string(body), `_`+field+`"`) {
				t.Errorf("GET %s without a base currency has %s: %s", ep.path, field, body)
			}
		}
		testkit.CompareGolden(t, filepath.Join("testdata", "finance_unconverted", ep.name+".json"), body, *updateFinanceGolden)
	}
}

// TestFinanceWithoutBaseCurrency reads every finance endpoint without a base currency: the
// answers are the ones of before the base currency, byte for byte (ADR-0067 §24).
func TestFinanceWithoutBaseCurrency(t *testing.T) {
	t.Parallel()
	e := newAccountsEnv(t)
	admin := e.user("alice")
	financeMarch(t, e, admin)
	readUnconverted(t, e, admin)
}

// TestFinanceRatesWithoutBaseCurrency records rates but no base currency: nothing converts and
// the answers stay the same.
func TestFinanceRatesWithoutBaseCurrency(t *testing.T) {
	t.Parallel()
	e := newAccountsEnv(t)
	admin := e.user("alice")
	financeMarch(t, e, admin)
	addRate(e, admin, map[string]string{"from": "USD", "to": "JPY", "rate": "150", "effective_on": "2026-01-01"})
	readUnconverted(t, e, admin)

	// A base currency set and cleared again leaves no trace either.
	setSettings(e, admin, map[string]string{"finance_base_currency": "JPY"})
	setSettings(e, admin, map[string]string{"finance_base_currency": ""})
	readUnconverted(t, e, admin)
}

func wantConvertedMoney(t *testing.T, what string, c *clientapi.ConvertedMoney, amount string, unconverted ...clientapi.Money) {
	t.Helper()
	if c == nil {
		t.Errorf("%s: no converted amount, want %s JPY", what, amount)
		return
	}
	if c.Amount != (clientapi.Money{Amount: amount, Currency: "JPY"}) || !slices.Equal(c.Unconverted, unconverted) && (len(c.Unconverted) != 0 || len(unconverted) != 0) {
		t.Errorf("%s: converted = %+v, want %s JPY and unconverted %+v", what, *c, amount, unconverted)
	}
}

// TestFinanceConvertedTotals drives the converted totals on SQLite (ADR-0067 §24): ¥12,300 and
// $45.67 at USD:JPY = 150 are ¥19,150 (19,150.5 to even) beside both original amounts, in the
// admin, view_finance, and public answers under both bases; a rate added today leaves March as it
// was; euros with no rate stay unconverted, and the admin answers name EUR:JPY as missing.
func TestFinanceConvertedTotals(t *testing.T) {
	t.Parallel()
	e := newAccountsEnv(t)
	admin := e.user("alice")
	financeMarch(t, e, admin)
	addRate(e, admin, map[string]string{"from": "USD", "to": "JPY", "rate": "150", "effective_on": "2026-01-01"})
	setSettings(e, admin, map[string]string{"finance_base_currency": "JPY"})
	originals := []clientapi.Money{{Amount: "12300", Currency: "JPY"}, {Amount: "45.67", Currency: "USD"}}

	costs := func(eur ...clientapi.Money) {
		t.Helper()
		for _, basis := range []string{"amortized", "cash"} {
			var admins clientapi.CostTotals
			e.read("/admin/cost_totals"+marchQuery+"&basis="+basis, admin.token, &admins)
			if len(admins.Periods) != 1 {
				t.Fatalf("admin %s periods = %+v", basis, admins.Periods)
			}
			march := admins.Periods[0]
			if !slices.Equal(march.Totals, append(slices.Clone(eur), originals...)) {
				t.Errorf("admin %s totals = %+v, want the original amounts", basis, march.Totals)
			}
			wantConvertedMoney(t, "admin "+basis, march.Converted, "19150", eur...)
			for _, l := range march.Breakdown {
				switch l.Amount.Currency {
				case "JPY":
					wantConvertedMoney(t, "admin "+basis+" the yen line", l.Converted, "12300")
				case "USD":
					wantConvertedMoney(t, "admin "+basis+" the dollar line", l.Converted, "6850")
				}
			}
			var missing []clientapi.ExchangeRatePair
			if admins.MissingRates != nil {
				missing = *admins.MissingRates
			} else {
				t.Errorf("admin %s: no missing_rates while a base currency is set", basis)
			}
			if len(eur) != 0 && !slices.Equal(missing, []clientapi.ExchangeRatePair{{From: "EUR", To: "JPY"}}) ||
				len(eur) == 0 && len(missing) != 0 {
				t.Errorf("admin %s missing_rates = %+v", basis, missing)
			}

			var viewers clientapi.FinanceCostTotals
			e.read("/finance/cost_totals"+marchQuery+"&basis="+basis, admin.token, &viewers)
			wantConvertedMoney(t, "view_finance "+basis, viewers.Periods[0].Converted, "19150", eur...)
			for _, l := range viewers.Periods[0].Items {
				if l.Amount.Currency == "USD" {
					wantConvertedMoney(t, "view_finance "+basis+" the dollar item", l.Converted, "6850")
				}
			}

			var public clientapi.CostTotals
			e.read("/instance/cost_totals"+marchQuery+"&basis="+basis, "", &public)
			wantConvertedMoney(t, "public "+basis, public.Periods[0].Converted, "19150", eur...)
			if public.MissingRates != nil {
				t.Errorf("public %s missing_rates = %+v, want none outside the admin API", basis, *public.MissingRates)
			}
		}
	}
	income := func(net string, balance string, eur ...clientapi.Money) {
		t.Helper()
		for _, basis := range []string{"amortized", "cash"} {
			var admins clientapi.AdminIncomeTotals
			e.read("/admin/income_totals"+marchQuery+"&basis="+basis, admin.token, &admins)
			march := admins.Periods[0]
			wantConvertedMoney(t, "admin income "+basis+" net", march.NetConverted, net, eur...)
			for _, s := range march.NetBySource {
				wantConvertedMoney(t, "admin income "+basis+" net of "+string(s.Source), s.NetConverted, net, eur...)
			}
			wantConvertedMoney(t, "admin income "+basis+" balance", march.BalanceConverted, balance, balanceOf(eur)...)
			if march.GrossConverted == nil || march.FeeConverted == nil {
				t.Errorf("admin income %s: gross %+v, fee %+v converted", basis, march.GrossConverted, march.FeeConverted)
			} else if march.GrossConverted.Amount.Amount != "19800" || march.FeeConverted.Amount.Amount != "650" {
				// $50.00 × 150 = ¥7,500; the fee is 649.5, to even.
				t.Errorf("admin income %s: gross %+v, fee %+v, want ¥19,800 and ¥650", basis, *march.GrossConverted, *march.FeeConverted)
			}
			var missing []clientapi.ExchangeRatePair
			if admins.MissingRates != nil {
				missing = *admins.MissingRates
			} else {
				t.Errorf("admin income %s: no missing_rates while a base currency is set", basis)
			}
			if len(eur) != 0 && !slices.Equal(missing, []clientapi.ExchangeRatePair{{From: "EUR", To: "JPY"}}) ||
				len(eur) == 0 && len(missing) != 0 {
				t.Errorf("admin income %s missing_rates = %+v", basis, missing)
			}

			for _, path := range []string{"/finance/income_totals", "/instance/income_totals"} {
				token := admin.token
				if path == "/instance/income_totals" {
					token = ""
				}
				var totals clientapi.IncomeTotals
				e.read(path+marchQuery+"&basis="+basis, token, &totals)
				wantConvertedMoney(t, path+" "+basis+" net", totals.Periods[0].NetConverted, net, eur...)
				wantConvertedMoney(t, path+" "+basis+" balance", totals.Periods[0].BalanceConverted, balance, balanceOf(eur)...)
			}
		}
	}

	costs()
	// The income and the costs are the same 19,150.5: the balance subtracts the exact amounts.
	income("19150", "0")

	// A rate of today does not move March.
	addRate(e, admin, map[string]string{"from": "USD", "to": "JPY", "rate": "160"})
	costs()
	income("19150", "0")

	// Euros with no rate: ¥19,150 + €12.00 of costs, ¥19,150 + €5.00 of income.
	e.want(e.do(http.MethodPost, "/admin/cost_items", admin.token, map[string]any{
		"schedule": "once", "interval": 1, "starts_on": "2026-03-25", "name": "backup", "provider": "Hetzner",
		"category": "storage", "price": map[string]string{"amount": "12.00", "currency": "EUR"},
	}, nil), http.StatusCreated, "POST /admin/cost_items in euros")
	costs(clientapi.Money{Amount: "12.00", Currency: "EUR"})
	recordIncome(t, e, appfinance.IncomeMovement{ProviderID: "txn_eur", OccurredOn: "2026-03-25", Gross: "5.00", Fee: "0", Net: "5.00", Currency: "EUR"})
	var admins clientapi.AdminIncomeTotals
	e.read("/admin/income_totals"+marchQuery, admin.token, &admins)
	if admins.MissingRates == nil || !slices.Equal(*admins.MissingRates, []clientapi.ExchangeRatePair{{From: "EUR", To: "JPY"}}) {
		t.Errorf("admin income missing_rates = %+v, want EUR:JPY", admins.MissingRates)
	}
	wantConvertedMoney(t, "admin income net with euros", admins.Periods[0].NetConverted, "19150", clientapi.Money{Amount: "5.00", Currency: "EUR"})
	// The balance of the euros is the income less the costs, unconverted.
	wantConvertedMoney(t, "admin income balance with euros", admins.Periods[0].BalanceConverted, "0", clientapi.Money{Amount: "-7.00", Currency: "EUR"})
}

// balanceOf is the unconverted balance of an income and costs in euros that are the same.
func balanceOf(eur []clientapi.Money) []clientapi.Money {
	if len(eur) == 0 {
		return nil
	}
	return []clientapi.Money{{Amount: "0.00", Currency: "EUR"}}
}

// TestFundingMeterInBaseCurrency drives the funding meter with a base currency (ADR-0067 §22,
// §24): costs in yen, dollars, and euros have no default target without one; with yen as the base
// the target is this month's costs converted, without the euros that have no rate, and the income
// of every currency with a rate counts, converted.
func TestFundingMeterInBaseCurrency(t *testing.T) {
	t.Parallel()
	e := newAccountsEnv(t)
	admin := e.user("alice")
	for _, price := range []map[string]string{
		{"amount": "12300", "currency": "JPY"}, {"amount": "45.67", "currency": "USD"}, {"amount": "10.00", "currency": "EUR"},
	} {
		e.want(e.do(http.MethodPost, "/admin/cost_items", admin.token, map[string]any{
			"schedule": "months", "interval": 1, "starts_on": "2025-01-01", "name": "vm " + price["currency"], "provider": "Cloud",
			"category": "compute", "price": price,
		}, nil), http.StatusCreated, "POST /admin/cost_items")
	}
	addRate(e, admin, map[string]string{"from": "USD", "to": "JPY", "rate": "150", "effective_on": "2025-01-01"})
	today := time.Now().UTC().Format(time.DateOnly)
	// ¥1,000 + $10.00 = ¥2,500 converted; the euros have no rate and do not count.
	recordIncome(t, e,
		appfinance.IncomeMovement{ProviderID: "txn_jpy", OccurredOn: today, Gross: "1000", Fee: "0", Net: "1000", Currency: "JPY"},
		appfinance.IncomeMovement{ProviderID: "txn_usd", OccurredOn: today, Gross: "10.00", Fee: "0", Net: "10.00", Currency: "USD"},
		appfinance.IncomeMovement{ProviderID: "txn_eur", OccurredOn: today, Gross: "50.00", Fee: "0", Net: "50.00", Currency: "EUR"},
	)
	setSettings(e, admin, map[string]string{"finance_visibility": "totals", "income_visibility": "totals", "funding_meter_visibility": "amounts"})
	meter := func() *clientapi.FundingMeter {
		t.Helper()
		var info clientapi.Instance
		e.read("/instance", "", &info)
		return info.FundingMeter
	}

	if m := meter(); m != nil {
		t.Errorf("the meter of costs in three currencies without a base currency = %+v, want none", m)
	}

	setSettings(e, admin, map[string]string{"finance_base_currency": "JPY"})
	m := meter()
	// 2,500 / 19,150 = 13.05%.
	if m == nil || m.Percent != 13 || m.Covered || m.Income == nil || *m.Income != (clientapi.Money{Amount: "2500", Currency: "JPY"}) ||
		m.Target == nil || *m.Target != (clientapi.Money{Amount: "19150", Currency: "JPY"}) || m.TargetIsCosts == nil || !*m.TargetIsCosts {
		t.Errorf("the meter against the converted costs = %+v, want ¥2,500 of ¥19,150, 13%%", describeMeter(m))
	}

	// A target of its own is in the base currency, whatever the target's currency says.
	setSettings(e, admin, map[string]string{"funding_meter_target_amount": "2000", "funding_meter_target_currency": "USD"})
	m = meter()
	if m == nil || m.Percent != 125 || !m.Covered || m.Target == nil || *m.Target != (clientapi.Money{Amount: "2000", Currency: "JPY"}) ||
		m.TargetIsCosts == nil || *m.TargetIsCosts {
		t.Errorf("the meter against ¥2,000 = %+v, want 125%% and covered", describeMeter(m))
	}

	// An amount with more digits than the base currency has gives no meter.
	res := e.do(http.MethodPatch, "/admin/settings", admin.token, map[string]any{"values": map[string]string{"funding_meter_target_amount": "2000.5"}}, nil)
	switch res.StatusCode {
	case http.StatusOK:
		if m := meter(); m != nil {
			t.Errorf("the meter against ¥2,000.5 = %+v, want none", describeMeter(m))
		}
	case http.StatusUnprocessableEntity:
	default:
		t.Errorf("PATCH a target of ¥2,000.5 = %d", res.StatusCode)
	}
}

func describeMeter(m *clientapi.FundingMeter) string {
	if m == nil {
		return "none"
	}
	b, _ := json.Marshal(m)
	return string(b)
}
