// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/pkg/testkit"
)

// fakeExchangeRates keeps rates in memory with the documented rules of appfinance.Service.AddRate:
// refused in plugin mode, a valid pair and rate, and a date no later than today (UTC).
type fakeExchangeRates struct {
	mode   finance.RateSource
	rates  []finance.ExchangeRate
	adds   []string
	pages  []string
	nextID uint32
}

func (f *fakeExchangeRates) RateMode() finance.RateSource {
	if f.mode == "" {
		return finance.RateNative
	}
	return f.mode
}

func (f *fakeExchangeRates) AddRate(_ context.Context, in appfinance.AddRateInput, byUserID string) (finance.ExchangeRate, error) {
	if f.RateMode() == finance.RatePlugin {
		return finance.ExchangeRate{}, appfinance.ErrRatesFromPlugin
	}
	if err := in.Pair.Validate(); err != nil {
		return finance.ExchangeRate{}, err
	}
	rate, err := finance.ParseRate(in.Rate)
	if err != nil {
		return finance.ExchangeRate{}, err
	}
	today := finance.DateOf(time.Now().UTC())
	on := today
	effective := "today"
	if in.EffectiveOn != nil {
		on, effective = *in.EffectiveOn, in.EffectiveOn.String()
	}
	if on.After(today) {
		return finance.ExchangeRate{}, appfinance.ErrRateAfterToday
	}
	f.nextID++
	r := finance.ExchangeRate{
		ID: testkit.OrderedID(f.nextID), Pair: in.Pair, Rate: rate, EffectiveOn: on, Source: finance.RateNative,
		RecordedByUserID: byUserID, RecordedAt: time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC),
	}
	f.rates = append(f.rates, r)
	f.adds = append(f.adds, in.Pair.String()+" "+in.Rate+" "+effective+" by "+byUserID)
	return r, nil
}

func (f *fakeExchangeRates) CurrentRates(context.Context) ([]finance.ExchangeRate, error) {
	return finance.CurrentRates(f.rates, finance.DateOf(time.Now().UTC())), nil
}

func (f *fakeExchangeRates) RatesInUse(_ context.Context, base finance.Currency) ([]finance.ExchangeRate, error) {
	return finance.RatesInUse(f.rates, base, finance.DateOf(time.Now().UTC())), nil
}

func (f *fakeExchangeRates) RateHistory(_ context.Context, pair finance.Pair, before string, limit int) ([]finance.ExchangeRate, error) {
	f.pages = append(f.pages, pair.String()+" before "+before)
	var out []finance.ExchangeRate
	for i := len(f.rates) - 1; i >= 0 && len(out) < limit; i-- {
		r := f.rates[i]
		if r.Pair != pair || (before != "" && r.ID >= before) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

// ratesInstance reads the instance settings of a fakeSettings, as *appinstance.Service serves both
// Options.Settings and Options.Instance; it has no texts.
type ratesInstance struct{ *fakeSettings }

func (ratesInstance) Text(context.Context, instance.TextKey) (instance.Text, bool, error) {
	return instance.Text{}, false, nil
}

// newRatesEnv serves the exchange rates: alice holds manage_finance, bob manage_settings only.
func newRatesEnv(t *testing.T, rates *fakeExchangeRates, settings *fakeSettings) *authEnv {
	t.Helper()
	e := newAuthEnv(t, func(o *clientapi.Options) {
		o.Permissions = fakePermissions{
			userOf(aliceAccountID): {identity.PermManageFinance},
			userOf(bobAccountID):   {identity.PermManageSettings},
		}
		o.ExchangeRates = rates
		if settings != nil {
			o.Settings = settings
			o.Instance = ratesInstance{settings}
		}
	})
	e.auth.tokens["admin"] = bearer("admin", aliceAccountID)
	e.auth.tokens["admin-read"] = bearer("admin:read", aliceAccountID)
	e.auth.tokens["bob-admin"] = bearer("admin", bobAccountID)
	return e
}

// rateRequest sends a request to the exchange rates, a JSON body with an Idempotency-Key when it
// has one.
func (e *authEnv) rateRequest(t *testing.T, method, path, token, body string) *http.Response {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, clientapi.BasePath+path, nil)
	} else {
		req = httptest.NewRequest(method, clientapi.BasePath+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", testkit.NamedID(method+path+body))
	}
	req.RemoteAddr = "192.0.2.1:1234"
	req.Header.Set("Authorization", "Bearer "+token)
	return e.spec.Serve(t, e.h, req)
}

// TestAddExchangeRate checks the done-when of #3997 at the API: a holder of manage_finance adds
// USD:JPY = 150 effective from a past date, and the history of the pair lists it.
func TestAddExchangeRate(t *testing.T) {
	rates := &fakeExchangeRates{}
	e := newRatesEnv(t, rates, nil)

	res := e.rateRequest(t, http.MethodPost, "/admin/exchange_rates", "admin", `{"from":"USD","to":"JPY","rate":"150","effective_on":"2026-04-01"}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("POST = %d %+v, want 201", res.StatusCode, decodeProblem(t, res))
	}
	created := decodeJSON[clientapi.ExchangeRate](t, res)
	if created.Id == "" || created.From != "USD" || created.To != "JPY" || created.Rate != "150" || created.EffectiveOn != "2026-04-01" ||
		created.Source != clientapi.ExchangeRateSourceNative || created.ProviderName != nil || created.ProviderUrl != nil ||
		!created.RecordedAt.Equal(time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("created = %+v", created)
	}
	// effective_on defaults to today; the rate is answered in its canonical form.
	res = e.rateRequest(t, http.MethodPost, "/admin/exchange_rates", "admin", `{"from":"USD","to":"JPY","rate":"155.50"}`)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("POST without effective_on = %d %+v, want 201", res.StatusCode, decodeProblem(t, res))
	}
	today := decodeJSON[clientapi.ExchangeRate](t, res)
	if today.Rate != "155.5" || today.EffectiveOn != finance.DateOf(time.Now().UTC()).String() {
		t.Errorf("created today = %+v", today)
	}
	by := " by " + userOf(aliceAccountID)
	if want := []string{"USD:JPY 150 2026-04-01" + by, "USD:JPY 155.50 today" + by}; !slices.Equal(rates.adds, want) {
		t.Errorf("adds = %q, want %q", rates.adds, want)
	}

	res = e.rateRequest(t, http.MethodGet, "/admin/exchange_rates/USD/JPY", "admin-read", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("history = %d", res.StatusCode)
	}
	page := decodeJSON[clientapi.ExchangeRatePage](t, res)
	if len(page.Items) != 2 || page.Items[0].Id != today.Id || page.Items[1].Id != created.Id || page.Items[1].Rate != "150" ||
		page.Items[1].EffectiveOn != "2026-04-01" {
		t.Errorf("history = %+v, want the two rates, the last recorded first", page)
	}
	if res := e.rateRequest(t, http.MethodGet, "/admin/exchange_rates/JPY/USD", "admin-read", ""); res.StatusCode != http.StatusOK ||
		len(decodeJSON[clientapi.ExchangeRatePage](t, res).Items) != 0 {
		t.Errorf("history of the inverse pair is not empty")
	}

	// In pages: the cursor of the first page leads to the second.
	res = e.rateRequest(t, http.MethodGet, "/admin/exchange_rates/USD/JPY?limit=1", "admin-read", "")
	first := decodeJSON[clientapi.ExchangeRatePage](t, res)
	if len(first.Items) != 1 || first.Items[0].Id != today.Id || first.NextCursor == nil {
		t.Fatalf("first page = %+v, want the newest rate and a cursor", first)
	}
	res = e.rateRequest(t, http.MethodGet, "/admin/exchange_rates/USD/JPY?limit=1&cursor="+*first.NextCursor, "admin-read", "")
	second := decodeJSON[clientapi.ExchangeRatePage](t, res)
	if len(second.Items) != 1 || second.Items[0].Id != created.Id {
		t.Errorf("second page = %+v, want the older rate", second)
	}
}

// TestListExchangeRates checks the rates in effect, the base currency of the instance settings,
// and where the rates come from.
func TestListExchangeRates(t *testing.T) {
	rates := &fakeExchangeRates{}
	settings := &fakeSettings{stored: []instance.CurrentSetting{{Key: instance.SettingFinanceBaseCurrency, Value: "JPY"}}}
	e := newRatesEnv(t, rates, settings)
	for _, body := range []string{
		`{"from":"USD","to":"JPY","rate":"150","effective_on":"2026-01-01"}`,
		`{"from":"USD","to":"JPY","rate":"151","effective_on":"2026-04-01"}`,
		`{"from":"EUR","to":"JPY","rate":"160","effective_on":"2026-04-01"}`,
	} {
		if res := e.rateRequest(t, http.MethodPost, "/admin/exchange_rates", "admin", body); res.StatusCode != http.StatusCreated {
			t.Fatalf("POST %s = %d", body, res.StatusCode)
		}
	}
	res := e.rateRequest(t, http.MethodGet, "/admin/exchange_rates", "admin-read", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET = %d", res.StatusCode)
	}
	list := decodeJSON[clientapi.ExchangeRateList](t, res)
	if list.BaseCurrency == nil || *list.BaseCurrency != "JPY" || list.Source != clientapi.ExchangeRateSourceNative {
		t.Errorf("list = %+v, want base JPY and source native", list)
	}
	var got []string
	for _, r := range list.Rates {
		got = append(got, r.From+":"+r.To+"="+r.Rate)
	}
	if want := []string{"EUR:JPY=160", "USD:JPY=151"}; !slices.Equal(got, want) {
		t.Errorf("rates = %v, want %v", got, want)
	}

	// Without a base currency the property is omitted; in plugin mode the source says so.
	e = newRatesEnv(t, &fakeExchangeRates{mode: finance.RatePlugin}, &fakeSettings{})
	list = decodeJSON[clientapi.ExchangeRateList](t, e.rateRequest(t, http.MethodGet, "/admin/exchange_rates", "admin-read", ""))
	if list.BaseCurrency != nil || list.Source != clientapi.ExchangeRateSourcePlugin || len(list.Rates) != 0 {
		t.Errorf("list without a base in plugin mode = %+v", list)
	}
}

// TestAddExchangeRateFromAPlugin checks that a rate entered by hand is refused while the rates come
// from a plugin.
func TestAddExchangeRateFromAPlugin(t *testing.T) {
	rates := &fakeExchangeRates{mode: finance.RatePlugin}
	e := newRatesEnv(t, rates, nil)
	res := e.rateRequest(t, http.MethodPost, "/admin/exchange_rates", "admin", `{"from":"USD","to":"JPY","rate":"150","effective_on":"2026-04-01"}`)
	if p := decodeProblem(t, res); res.StatusCode != http.StatusConflict || p.Type != clientapi.ProblemTypeExchangeRatesFromPlugin {
		t.Errorf("POST in plugin mode = %d %+v, want 409 %s", res.StatusCode, p, clientapi.ProblemTypeExchangeRatesFromPlugin)
	}
	if len(rates.rates) != 0 {
		t.Errorf("rates = %+v, want none", rates.rates)
	}
}

// TestAddExchangeRateProblems checks the 422 naming the property of each value that the server
// refuses, and that none is recorded.
func TestAddExchangeRateProblems(t *testing.T) {
	rates := &fakeExchangeRates{}
	e := newRatesEnv(t, rates, nil)
	for _, tc := range []struct{ name, body, field string }{
		{"unknown from", `{"from":"ABC","to":"JPY","rate":"150"}`, "from"},
		{"unknown to", `{"from":"USD","to":"ABC","rate":"150"}`, "to"},
		{"one currency", `{"from":"USD","to":"USD","rate":"1"}`, "to"},
		{"zero", `{"from":"USD","to":"JPY","rate":"0"}`, "rate"},
		{"zero with a fraction", `{"from":"USD","to":"JPY","rate":"0.000"}`, "rate"},
		{"13 digits before the point", `{"from":"USD","to":"JPY","rate":"1000000000000"}`, "rate"},
		{"13 digits after the point", `{"from":"USD","to":"JPY","rate":"0.0000000000001"}`, "rate"},
		{"after today", `{"from":"USD","to":"JPY","rate":"150","effective_on":"2099-01-01"}`, "effective_on"},
		{"not a date", `{"from":"USD","to":"JPY","rate":"150","effective_on":"2026-02-30"}`, "effective_on"},
	} {
		res := e.rateRequest(t, http.MethodPost, "/admin/exchange_rates", "admin", tc.body)
		p := decodeProblem(t, res)
		if res.StatusCode != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != tc.field {
			t.Errorf("%s: %d %+v, want 422 naming %q", tc.name, res.StatusCode, p, tc.field)
		}
	}
	if len(rates.rates) != 0 {
		t.Errorf("rates = %+v, want none recorded", rates.rates)
	}
	if res := e.rateRequest(t, http.MethodGet, "/admin/exchange_rates/ABC/JPY", "admin-read", ""); res.StatusCode != http.StatusBadRequest {
		t.Errorf("history of an unknown code = %d, want 400", res.StatusCode)
	}
}

// TestExchangeRatesNeedManageFinance checks the permission and the scopes of the three operations.
func TestExchangeRatesNeedManageFinance(t *testing.T) {
	rates := &fakeExchangeRates{}
	e := newRatesEnv(t, rates, nil)
	body := `{"from":"USD","to":"JPY","rate":"150"}`
	for _, op := range []struct{ method, path, body string }{
		{http.MethodGet, "/admin/exchange_rates", ""},
		{http.MethodPost, "/admin/exchange_rates", body},
		{http.MethodGet, "/admin/exchange_rates/USD/JPY", ""},
	} {
		res := e.rateRequest(t, op.method, op.path, "bob-admin", op.body)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeMissingPermission ||
			p.Detail == nil || !strings.Contains(*p.Detail, "manage_finance") {
			t.Errorf("%s %s by bob = %d %+v, want 403 for manage_finance", op.method, op.path, res.StatusCode, p)
		}
	}
	res := e.rateRequest(t, http.MethodPost, "/admin/exchange_rates", "admin-read", body)
	if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeInsufficientScope {
		t.Errorf("POST with admin:read = %d %+v, want 403 insufficient-scope", res.StatusCode, p)
	}
	if len(rates.rates) != 0 {
		t.Errorf("a refused request recorded %+v", rates.rates)
	}
}

// TestBaseCurrencyThroughTheSettings checks that the base currency is an instance setting the API
// sets and clears, and that where the rates come from is not one.
func TestBaseCurrencyThroughTheSettings(t *testing.T) {
	e, f := newSettingsEnv(t)
	for _, value := range []string{"JPY", ""} {
		res := e.sendJSON(t, http.MethodPatch, "/admin/settings", "admin", `{"values":{"finance_base_currency":"`+value+`"}}`)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("PATCH finance_base_currency = %q: %d", value, res.StatusCode)
		}
		if got := settingItem(t, decodeJSON[clientapi.AdminSettingList](t, res), clientapi.InstanceSettingKeyFinanceBaseCurrency); got.Value != value {
			t.Errorf("finance_base_currency = %+v, want %q", got, value)
		}
	}
	res := e.sendJSON(t, http.MethodPatch, "/admin/settings", "admin", `{"values":{"exchange_rates":"plugin"}}`)
	if p := decodeProblem(t, res); res.StatusCode != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != "values.exchange_rates" {
		t.Errorf("PATCH exchange_rates = %d %+v, want 422 naming values.exchange_rates", res.StatusCode, p)
	}
	list := decodeJSON[clientapi.AdminSettingList](t, e.admin(t, http.MethodGet, "/admin/settings", "admin-read", nil))
	for _, s := range list.Items {
		if s.Key == "exchange_rates" {
			t.Errorf("the settings list exchange_rates: %+v", s)
		}
	}
	if len(f.sets) != 2 {
		t.Errorf("sets = %+v, want the two changes of the base currency only", f.sets)
	}
}
