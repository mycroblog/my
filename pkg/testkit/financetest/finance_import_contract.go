// SPDX-License-Identifier: AGPL-3.0-only

package financetest

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	appfinance "github.com/mycroblog/my/internal/app/finance"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/pkg/testkit"
)

// The billing imports of FinanceRepositoryContract (ADR-0068): FinanceHarness's service imports
// from e.aws, a FakeBillingSource in UTC, from 2026-10-20 12:00 UTC on.

// DiscardLogger returns a logger that writes nothing.
func DiscardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

const (
	fakeEC2 = "Amazon Elastic Compute Cloud - Compute"
	fakeS3  = "Amazon Simple Storage Service"
)

func usd(service string, amount string) FakeBillingRow {
	return FakeBillingRow{Service: service, ChargeType: finance.ChargeUsage, Amount: amount, Currency: "USD"}
}

// importNow runs an attempt of the job runKey and checks that it ends as want: "done" or "retry".
func (e *financeEnv) importNow(t *testing.T, runKey, want string) {
	t.Helper()
	r := e.svc.Import(t.Context(), "aws", runKey)
	got := "done"
	switch {
	case r.IsRetry():
		got = "retry"
	case r.IsFail():
		got = "fail"
	}
	if got != want {
		t.Fatalf("Import(%s) = %s (%v), want %s", runKey, got, r.Err(), want)
	}
}

func (e *financeEnv) monthTotals(t *testing.T, from, to string) (map[string]int64, map[string]bool) {
	t.Helper()
	got, err := e.svc.Totals(t.Context(), appfinance.TotalsQuery{
		Granularity: finance.GranularityMonth, From: financeDate(t, from), To: financeDate(t, to), Basis: finance.BasisAmortized,
	})
	if err != nil {
		t.Fatalf("Totals = %v", err)
	}
	amounts, estimated := map[string]int64{}, map[string]bool{}
	for _, p := range got {
		for _, m := range p.Totals {
			if m.Currency == "USD" {
				amounts[p.Period.Label] = m.Minor
			}
		}
		if p.Estimated {
			estimated[p.Period.Label] = true
		}
	}
	return amounts, estimated
}

// heads returns the newest revision of each key as "month service charge: amount kind".
func (e *financeEnv) heads(t *testing.T) map[string]string {
	t.Helper()
	list, err := e.h.Finance.ImportedHeads(t.Context(), "aws", nil)
	if err != nil {
		t.Fatalf("ImportedHeads = %v", err)
	}
	out := map[string]string{}
	for _, h := range list {
		out[h.Key.Month.String()+" "+h.Key.Service+" "+string(h.Key.ChargeType)] = fmt.Sprintf("%d %s", h.Amount.Minor, h.Kind)
	}
	return out
}

func (e *financeEnv) status(t *testing.T) appfinance.ImportStatus {
	t.Helper()
	list, err := e.svc.ImportStatuses(t.Context())
	if err != nil || len(list) != 1 {
		t.Fatalf("ImportStatuses = %+v, %v; want one source", list, err)
	}
	return list[0]
}

// Importing the same billing periods again and again, in retries of a job and in later jobs,
// counts every cost once.
func financeImportIdempotent(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	e.aws.SetMonth(billingMonth(t, "2026-09"), FakeBillingMonth{Final: true, Rows: []FakeBillingRow{usd(fakeEC2, "60.00")}})
	e.aws.SetMonth(billingMonth(t, "2026-10"), FakeBillingMonth{
		Through: financeDate(t, "2026-10-19"), Rows: []FakeBillingRow{usd(fakeEC2, "30.004"), usd(fakeS3, "1.235")},
	})
	e.importNow(t, "schedule:finance.import_billing.aws:1", "done")
	e.importNow(t, "schedule:finance.import_billing.aws:1", "done") // the job again: it calls nothing
	if n := e.aws.Calls(); n != 1 {
		t.Errorf("the source was called %d times by one job, want 1", n)
	}
	e.clock.Advance(time.Hour)
	e.importNow(t, "schedule:finance.import_billing.aws:2", "done")
	e.importNow(t, appfinance.ManualRunKey("aws", e.clock.Now()), "done")

	amounts, estimated := e.monthTotals(t, "2026-08-01", "2026-10-31")
	checkTotals(t, "monthly totals", amounts, map[string]int64{"2026-09": 6000, "2026-10": 3000 + 124})
	if !reflect.DeepEqual(estimated, map[string]bool{"2026-10": true}) {
		t.Errorf("estimated months = %v, want 2026-10 only", estimated)
	}
	if got, want := e.heads(t), map[string]string{
		"2026-09 " + fakeEC2 + " usage": "6000 final",
		"2026-10 " + fakeEC2 + " usage": "3000 estimate",
		"2026-10 " + fakeS3 + " usage":  "124 estimate",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("heads = %v, want %v", got, want)
	}
	// The estimate of October spreads over the days with data: nothing falls after the 19th.
	weeks, err := e.svc.Totals(ctx, appfinance.TotalsQuery{
		Granularity: finance.GranularityWeek, From: financeDate(t, "2026-10-19"), To: financeDate(t, "2026-10-31"), Basis: finance.BasisCash,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range weeks {
		for _, m := range w.Totals {
			if w.Period.Range.Start.After(financeDate(t, "2026-10-19")) && m.Minor != 0 {
				t.Errorf("%s carries %d of an estimate through 2026-10-19", w.Period.Label, m.Minor)
			}
		}
	}

	st := e.status(t)
	if st.Source != "aws" || st.Provider != "AWS" || st.LastRun == nil || !st.LastRun.Succeeded() || st.LastSuccess == nil ||
		st.RequestsToday != 3 || st.RequestsThisMonth != 3 || st.Caps != nil {
		t.Errorf("status = %+v, want 3 successful requests today", st)
	}
	if len(st.Months) != 2 || st.Months[0].Month.String() != "2026-10" || st.Months[0].Kind != finance.KindEstimate ||
		st.Months[1].Kind != finance.KindFinal || !slices.Equal(st.Months[0].Totals, []finance.Money{{Minor: 3124, Currency: "USD"}}) {
		t.Errorf("months = %+v, want 2026-10 estimated at 31.24 USD and 2026-09 final", st.Months)
	}

	before := e.heads(t)
	if err := appfinance.RebuildProjections(ctx, e.h.UnitOfWork, e.h.Finance); err != nil {
		t.Fatalf("RebuildProjections = %v", err)
	}
	if after := e.heads(t); !reflect.DeepEqual(after, before) {
		t.Errorf("heads after the rebuild = %v, want %v", after, before)
	}
}

// An estimate becomes final when the month closes, a later change is a correction, and a key that
// the source no longer reports gets a revision of 0; the totals follow the newest revision.
func financeImportRevisions(t *testing.T, e *financeEnv) {
	october, november := billingMonth(t, "2026-10"), billingMonth(t, "2026-11")
	e.aws.SetMonth(october, FakeBillingMonth{Through: financeDate(t, "2026-10-19"), Rows: []FakeBillingRow{usd(fakeEC2, "10.00"), usd(fakeS3, "2.00")}})
	e.importNow(t, "run:1", "done")
	if req := e.aws.Requests(); len(req) != 1 || !slices.Equal(req[0].Months, []finance.YearMonth{billingMonth(t, "2026-09"), october}) {
		t.Errorf("the first import asked for %+v, want 2026-09 and 2026-10", req)
	}

	e.clock.Set(time.Date(2026, 11, 3, 1, 0, 0, 0, time.UTC))
	e.aws.SetMonth(october, FakeBillingMonth{Final: true, Rows: []FakeBillingRow{usd(fakeEC2, "12.00"), usd(fakeS3, "2.00")}})
	e.aws.SetMonth(november, FakeBillingMonth{Through: financeDate(t, "2026-11-02"), Rows: []FakeBillingRow{usd(fakeEC2, "1.00")}})
	e.importNow(t, "run:2", "done")
	amounts, estimated := e.monthTotals(t, "2026-10-01", "2026-11-30")
	checkTotals(t, "totals after October closed", amounts, map[string]int64{"2026-10": 1400, "2026-11": 100})
	if !reflect.DeepEqual(estimated, map[string]bool{"2026-11": true}) {
		t.Errorf("estimated months = %v, want 2026-11 only", estimated)
	}

	e.clock.Set(time.Date(2026, 11, 10, 1, 0, 0, 0, time.UTC))
	e.aws.SetMonth(october, FakeBillingMonth{Final: true, Rows: []FakeBillingRow{
		usd(fakeEC2, "12.00"), {Service: fakeEC2, ChargeType: finance.ChargeUsage, Amount: "-0.50", Currency: "USD"},
	}})
	e.importNow(t, "run:3", "done")
	if got, want := e.heads(t), map[string]string{
		"2026-10 " + fakeEC2 + " usage": "1150 correction",
		"2026-10 " + fakeS3 + " usage":  "0 correction",
		"2026-11 " + fakeEC2 + " usage": "100 estimate",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("heads after the correction = %v, want %v", got, want)
	}
	amounts, _ = e.monthTotals(t, "2026-10-01", "2026-11-30")
	checkTotals(t, "totals after the correction", amounts, map[string]int64{"2026-10": 1150, "2026-11": 100})
	if st := e.status(t); len(st.Months) != 2 || st.Months[1].Kind != finance.KindCorrection {
		t.Errorf("months = %+v, want October corrected", st.Months)
	}

	// After the 15th, October is final and no longer fetched: what the source says of it is not
	// read any more.
	e.clock.Set(time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC))
	e.aws.SetMonth(october, FakeBillingMonth{Final: true, Rows: []FakeBillingRow{usd(fakeEC2, "99.00")}})
	e.importNow(t, "run:4", "done")
	req := e.aws.Requests()
	if last := req[len(req)-1]; !slices.Equal(last.Months, []finance.YearMonth{november}) {
		t.Errorf("the import of 2026-11-16 asked for %v, want 2026-11 only", last.Months)
	}
	amounts, _ = e.monthTotals(t, "2026-10-01", "2026-11-30")
	checkTotals(t, "totals after the 15th", amounts, map[string]int64{"2026-10": 1150, "2026-11": 100})
}

// The caps count every attempt's requests by UTC day and month: an attempt with none left calls
// nothing, is recorded as request_cap, and is not retried; one that reaches the cap within its
// pages records the failure and nothing else.
func financeImportCaps(t *testing.T, e *financeEnv) {
	october := billingMonth(t, "2026-10")
	e.aws.SetMonth(october, FakeBillingMonth{Through: financeDate(t, "2026-10-19"), Rows: []FakeBillingRow{usd(fakeS3, "1.00")}})
	e.caps["aws"] = appfinance.RequestCaps{PerDay: 2, PerMonth: 3}
	e.importNow(t, "run:1", "done")
	e.importNow(t, "run:2", "done")
	e.importNow(t, "run:3", "done")
	if n := e.aws.Calls(); n != 2 {
		t.Errorf("the source was called %d times, want 2 under the daily cap", n)
	}
	st := e.status(t)
	if st.LastRun == nil || st.LastRun.ErrorKind != appfinance.ImportErrorRequestCap || st.LastRun.Requests != 0 ||
		st.RequestsToday != 2 || st.Caps == nil || st.Caps.PerDay != 2 {
		t.Errorf("status at the daily cap = %+v, last run %+v", st, st.LastRun)
	}
	e.clock.Set(time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)) // the next UTC day
	e.importNow(t, "run:4", "done")
	e.importNow(t, "run:5", "done")
	if n := e.aws.Calls(); n != 3 {
		t.Errorf("the source was called %d times, want 3 under the monthly cap", n)
	}
	if st := e.status(t); st.LastRun.ErrorKind != appfinance.ImportErrorRequestCap || st.RequestsThisMonth != 3 || st.RequestsToday != 1 {
		t.Errorf("status at the monthly cap = %+v", st)
	}
	e.clock.Set(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) // the next UTC month
	e.importNow(t, "run:6", "done")
	if n := e.aws.Calls(); n != 4 {
		t.Errorf("the source was called %d times in a new month, want 4", n)
	}

	// Three pages with one request left: the attempt stops at the cap and records nothing but
	// its failure.
	e.caps["aws"] = appfinance.RequestCaps{PerDay: 2, PerMonth: 120}
	e.aws.SetPages(3)
	before := e.heads(t)
	e.aws.SetMonth(october, FakeBillingMonth{Final: true, Rows: []FakeBillingRow{usd(fakeS3, "5.00")}})
	e.importNow(t, "run:7", "done")
	if got := e.heads(t); !reflect.DeepEqual(got, before) {
		t.Errorf("heads after an attempt cut at the cap = %v, want %v", got, before)
	}
	st = e.status(t)
	if st.LastRun.ErrorKind != appfinance.ImportErrorRequestCap || st.LastRun.Requests != 1 || st.RequestsToday != 2 {
		t.Errorf("status after an attempt cut at the cap = %+v, last run %+v", st, st.LastRun)
	}
}

// An attempt reserves its requests before it calls the source: while the reservation of an
// attempt that is not recorded yet holds, the other attempts of the source wait and call nothing,
// and the reservation counts toward the caps, also after ReservationHold; attempts at the same
// time never call the source beyond the caps.
func financeImportReservations(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	e.aws.SetMonth(billingMonth(t, "2026-10"), FakeBillingMonth{Rows: []FakeBillingRow{usd(fakeS3, "1.00")}})
	e.caps["aws"] = appfinance.RequestCaps{PerDay: 3, PerMonth: 120}
	// An attempt that reserved a request and stopped before it recorded anything.
	if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		return e.h.Finance.InsertReservation(ctx, tx, appfinance.Reservation{
			ID: "01900000-0000-7000-8000-00000000f1a5", Source: "aws", RunKey: "run:stopped", Requests: 1, ReservedAt: e.clock.Now(),
		})
	}); err != nil {
		t.Fatal(err)
	}
	if r := e.svc.Import(ctx, "aws", "run:1"); !r.IsRetry() || !errors.Is(r.Err(), appfinance.ErrImportRunning) {
		t.Fatalf("Import while another attempt runs = %+v (%v), want a retry with ErrImportRunning", r, r.Err())
	}
	if n := e.aws.Calls(); n != 0 {
		t.Fatalf("the source was called %d times while another attempt ran, want 0", n)
	}
	if st := e.status(t); st.RequestsToday != 1 {
		t.Errorf("requests today with a reservation = %d, want 1", st.RequestsToday)
	}
	e.clock.Advance(appfinance.ReservationHold + time.Second)
	e.importNow(t, "run:1", "done")
	if req := e.aws.Requests(); len(req) != 1 || req[0].MaxRequests != 2 {
		t.Fatalf("requests to the source = %+v, want one with 2 left under the cap", req)
	}

	// Attempts at the same time: one request is left today.
	const n = 6
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { e.svc.Import(ctx, "aws", fmt.Sprintf("run:concurrent:%d", i)) })
	}
	wg.Wait()
	if got := e.aws.Calls(); got != 2 {
		t.Errorf("the source was called %d times in all, want 2 under the daily cap", got)
	}
	if st := e.status(t); st.RequestsToday != 3 {
		t.Errorf("requests today = %d, want 3", st.RequestsToday)
	}
}

// Every failed attempt is recorded alone and counted in my.billing.imports with its kind;
// throttling and unavailability are retried, the others wait for the next import.
func financeImportFailures(t *testing.T, e *financeEnv) {
	e.aws.SetMonth(billingMonth(t, "2026-10"), FakeBillingMonth{Rows: []FakeBillingRow{usd(fakeS3, "1.00")}})
	failing := func(want bool) {
		t.Helper()
		if got, err := e.svc.FailingSources(t.Context()); err != nil || !maps.Equal(got, map[string]bool{"aws": want}) {
			t.Errorf("FailingSources = %v, %v; want aws %v", got, err, want)
		}
	}
	failing(false) // no attempt yet
	for _, tc := range []struct {
		err  error
		kind appfinance.ImportErrorKind
		want string
	}{
		{appfinance.ErrBillingThrottled, appfinance.ImportErrorThrottled, "retry"},
		{appfinance.ErrBillingUnavailable, appfinance.ImportErrorUnavailable, "retry"},
		{appfinance.ErrBillingPermission, appfinance.ImportErrorPermission, "done"},
		{appfinance.ErrBillingNotEnabled, appfinance.ImportErrorNotEnabled, "done"},
		{fmt.Errorf("%w: a bad answer", appfinance.ErrInvalidBillingResponse), appfinance.ImportErrorInvalidResponse, "done"},
	} {
		e.aws.SetFailure(tc.err)
		e.importNow(t, "run:"+string(tc.kind), tc.want)
		if st := e.status(t); st.LastRun == nil || st.LastRun.ErrorKind != tc.kind || st.LastRun.Requests != 1 || st.LastSuccess != nil {
			t.Errorf("after %v: last run %+v, last success %+v", tc.err, st.LastRun, st.LastSuccess)
		}
		failing(true)
		e.clock.Advance(time.Second)
	}
	if got := e.heads(t); len(got) != 0 {
		t.Errorf("failed attempts recorded %v", got)
	}
	e.aws.SetFailure(nil)
	e.importNow(t, "run:ok", "done")
	if st := e.status(t); st.LastSuccess == nil || st.LastRun.ID != st.LastSuccess.ID || st.RequestsToday != 6 {
		t.Errorf("after a success: %+v", st)
	}
	failing(false)
	for _, kind := range []appfinance.ImportErrorKind{
		appfinance.ImportErrorThrottled, appfinance.ImportErrorUnavailable, appfinance.ImportErrorPermission,
		appfinance.ImportErrorNotEnabled, appfinance.ImportErrorInvalidResponse,
	} {
		match := map[string]string{
			appfinance.LabelBillingSource: "aws", appfinance.LabelOutcome: appfinance.ImportOutcomeFailed, appfinance.LabelErrorType: string(kind),
		}
		if got := e.meter.Sum(appfinance.BillingImports.Name, match); got != 1 {
			t.Errorf("%s%v = %v, want 1", appfinance.BillingImports.Name, match, got)
		}
	}
	success := map[string]string{appfinance.LabelBillingSource: "aws", appfinance.LabelOutcome: appfinance.ImportOutcomeSuccess}
	if got := e.meter.Sum(appfinance.BillingImports.Name, success); got != 1 {
		t.Errorf("%s%v = %v, want 1", appfinance.BillingImports.Name, success, got)
	}
	if err := e.meter.Err(); err != nil {
		t.Error(err)
	}
}

// importService returns a service on e's database that imports from sources, under the provider's
// names of names (plugin_billing_provider).
func (e *financeEnv) importService(sources []appfinance.BillingSource, names map[string]string) *appfinance.Service {
	return appfinance.NewService(appfinance.Deps{
		UnitOfWork: e.h.UnitOfWork, Repository: e.h.Finance, Clock: e.clock, IDs: testkit.NewIDGenerator(e.clock),
		Sources: sources, ProviderNames: names, Logger: DiscardLogger(),
	})
}

// importWith runs an attempt of svc's source and checks that it ends as done.
func importWith(t *testing.T, svc *appfinance.Service, source, runKey string) {
	t.Helper()
	if r := svc.Import(t.Context(), source, runKey); r.IsRetry() || r.IsFail() {
		t.Fatalf("Import(%s, %s) = %+v (%v), want done", source, runKey, r, r.Err())
	}
}

// importedHeads returns the newest revision of each key of source, in the order of ImportedHeads,
// as "provider|month|service|charge type: amount".
func (e *financeEnv) importedHeads(t *testing.T, source string) []string {
	t.Helper()
	list, err := e.h.Finance.ImportedHeads(t.Context(), source, nil)
	if err != nil {
		t.Fatalf("ImportedHeads(%s) = %v", source, err)
	}
	out := []string{}
	for _, h := range list {
		if h.Key.Source != source {
			t.Errorf("ImportedHeads(%s) returned a head of %s", source, h.Key.Source)
		}
		out = append(out, fmt.Sprintf("%s|%s|%s|%s: %d", h.Key.Provider, h.Key.Month, h.Key.Service, h.Key.ChargeType, h.Amount.Minor))
	}
	return out
}

// septemberLines returns the breakdown and the item lines of 2026-09 under svc, cash basis, as
// "provider|spelling: amount" and "provider|spelling|name|key: amount", the key of a cost item
// written as "item".
func septemberLines(t *testing.T, svc *appfinance.Service) (breakdown, items []string) {
	t.Helper()
	got, err := svc.Totals(t.Context(), appfinance.TotalsQuery{
		Granularity: finance.GranularityMonth, From: financeDate(t, "2026-09-01"), To: financeDate(t, "2026-09-30"), Basis: finance.BasisCash, Items: true,
	})
	if err != nil || len(got) != 1 {
		t.Fatalf("Totals of 2026-09 = %+v, %v", got, err)
	}
	breakdown, items = []string{}, []string{}
	for _, l := range got[0].Breakdown {
		breakdown = append(breakdown, fmt.Sprintf("%s|%s: %d %s", l.Key.Provider, l.ProviderName, l.Amount, l.Key.Currency))
	}
	for _, l := range got[0].Items {
		key := l.Item.Key
		if !strings.HasPrefix(key, "import:") {
			key = "item"
		}
		items = append(items, fmt.Sprintf("%s|%s|%s|%s: %d %s", l.Provider, l.ProviderName, l.Item.Name, key, l.Amount.Minor, l.Amount.Currency))
	}
	return breakdown, items
}

func providerRow(provider, service, amount string) FakeBillingRow {
	return FakeBillingRow{Provider: provider, Service: service, ChargeType: finance.ChargeUsage, Amount: amount, Currency: "USD"}
}

// The lines of a plugin are kept per provider: two providers' lines of the same month, service,
// and charge type both count, each under its provider's name, merged with the costs entered by
// hand for the same provider; a line without a provider, or with the source's own name, counts
// under plugin_billing_provider (ADR-0146 §11). The import status stays the source's.
func financeImportProviders(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	e.clock.Set(time.Date(2026, 10, 5, 1, 0, 0, 0, time.UTC)) // September is fetched again through the 15th
	plugin := NewFakeBillingSourceMethod(appfinance.SourcePlugin, time.UTC, appfinance.MethodPlugin)
	svc := e.importService([]appfinance.BillingSource{plugin}, map[string]string{appfinance.SourcePlugin: "Bundle Hosting"})
	plugin.SetMonth(billingMonth(t, "2026-09"), FakeBillingMonth{Final: true, Rows: []FakeBillingRow{
		providerRow("Hetzner", "Server", "10.00"),
		providerRow("Fly.io", "Server", "5.00"),
		providerRow("", "Server", "1.00"),
		providerRow("BUNDLE HOSTING", "Support", "2.00"),
	}})
	if _, err := svc.Create(ctx, appfinance.CreateInput{
		Recurrence: finance.Recurrence{Schedule: finance.ScheduleMonths, Interval: 1}, StartsOn: financeDate(t, "2026-09-01"),
		Price: finance.Money{Minor: 300, Currency: "USD"}, Label: finance.Label{Name: "Backups", Provider: "Hetzner", Category: finance.CategoryOther},
	}, ""); err != nil {
		t.Fatalf("Create = %v", err)
	}
	importWith(t, svc, appfinance.SourcePlugin, "run:1")

	wantHeads := []string{
		"|2026-09|Server|usage: 100",
		"|2026-09|Support|usage: 200",
		"Fly.io|2026-09|Server|usage: 500",
		"Hetzner|2026-09|Server|usage: 1000",
	}
	if got := e.importedHeads(t, appfinance.SourcePlugin); !slices.Equal(got, wantHeads) {
		t.Errorf("heads = %v, want %v", got, wantHeads)
	}
	breakdown, items := septemberLines(t, svc)
	if want := []string{"bundle hosting|Bundle Hosting: 300 USD", "fly.io|Fly.io: 500 USD", "hetzner|Hetzner: 1300 USD"}; !slices.Equal(breakdown, want) {
		t.Errorf("breakdown = %v, want %v", breakdown, want)
	}
	if want := []string{
		"bundle hosting|Bundle Hosting|Server|import:plugin:Server: 100 USD",
		"bundle hosting|Bundle Hosting|Support|import:plugin:Support: 200 USD",
		`fly.io|Fly.io|Server|import:plugin:"Fly.io":Server: 500 USD`,
		"hetzner|Hetzner|Backups|item: 300 USD",
		`hetzner|Hetzner|Server|import:plugin:"Hetzner":Server: 1000 USD`,
	}; !slices.Equal(items, want) {
		t.Errorf("item lines = %v, want %v", items, want)
	}
	if list, err := svc.ImportStatuses(ctx); err != nil || len(list) != 1 || list[0].Source != appfinance.SourcePlugin ||
		list[0].Provider != "Bundle Hosting" || list[0].LastSuccess == nil {
		t.Errorf("ImportStatuses = %+v, %v; want the plugin under Bundle Hosting, succeeded", list, err)
	}

	// A later import corrects one provider's line and leaves the other's.
	e.clock.Advance(time.Hour)
	plugin.SetMonth(billingMonth(t, "2026-09"), FakeBillingMonth{Final: true, Rows: []FakeBillingRow{
		providerRow("Hetzner", "Server", "12.00"),
		providerRow("Fly.io", "Server", "5.00"),
		providerRow("", "Server", "1.00"),
		providerRow("BUNDLE HOSTING", "Support", "2.00"),
	}})
	importWith(t, svc, appfinance.SourcePlugin, "run:2")
	wantHeads[3] = "Hetzner|2026-09|Server|usage: 1200"
	if got := e.importedHeads(t, appfinance.SourcePlugin); !slices.Equal(got, wantHeads) {
		t.Errorf("heads after the correction = %v, want %v", got, wantHeads)
	}

	if err := appfinance.RebuildProjections(ctx, e.h.UnitOfWork, e.h.Finance); err != nil {
		t.Fatalf("RebuildProjections = %v", err)
	}
	if got := e.importedHeads(t, appfinance.SourcePlugin); !slices.Equal(got, wantHeads) {
		t.Errorf("heads after the rebuild = %v, want %v", got, wantHeads)
	}
}

// A line whose provider's name a label cannot hold fails the attempt as an invalid response, which
// records nothing of the response; a name of 100 characters is one it can hold.
func financeImportInvalidProvider(t *testing.T, e *financeEnv) {
	ctx := t.Context()
	e.clock.Set(time.Date(2026, 10, 5, 1, 0, 0, 0, time.UTC)) // September is fetched again through the 15th
	plugin := NewFakeBillingSourceMethod(appfinance.SourcePlugin, time.UTC, appfinance.MethodPlugin)
	svc := e.importService([]appfinance.BillingSource{plugin}, map[string]string{appfinance.SourcePlugin: "Bundle Hosting"})
	september := billingMonth(t, "2026-09")
	long := strings.Repeat("x", 100)
	plugin.SetMonth(september, FakeBillingMonth{Final: true, Rows: []FakeBillingRow{
		providerRow("Hetzner", "Server", "10.00"),
		providerRow(long, "Server", "1.00"),
	}})
	importWith(t, svc, appfinance.SourcePlugin, "run:ok")
	before := []string{"Hetzner|2026-09|Server|usage: 1000", long + "|2026-09|Server|usage: 100"}
	if got := e.importedHeads(t, appfinance.SourcePlugin); !slices.Equal(got, before) {
		t.Fatalf("heads = %v, want %v", got, before)
	}
	for i, provider := range []string{strings.Repeat("x", 101), "Hetzner\nCloud", "Hetzner\x00", "Hetzner\tCloud"} {
		e.clock.Advance(time.Hour)
		plugin.SetMonth(september, FakeBillingMonth{Final: true, Rows: []FakeBillingRow{
			providerRow("Hetzner", "Server", "20.00"),
			providerRow(provider, "Server", "1.00"),
		}})
		if r := svc.Import(ctx, appfinance.SourcePlugin, fmt.Sprintf("run:bad:%d", i)); r.IsRetry() {
			t.Errorf("Import with the provider %q = a retry (%v), want none", provider, r.Err())
		}
		if req := plugin.Requests(); !slices.Contains(req[len(req)-1].Months, september) {
			t.Fatalf("the import asked for %v, not 2026-09", req[len(req)-1].Months)
		}
		list, err := svc.ImportStatuses(ctx)
		if err != nil || len(list) != 1 || list[0].LastRun == nil || list[0].LastRun.ErrorKind != appfinance.ImportErrorInvalidResponse {
			t.Errorf("ImportStatuses after the provider %q = %+v, %v; want invalid_response", provider, list, err)
		}
		if got := e.importedHeads(t, appfinance.SourcePlugin); !slices.Equal(got, before) {
			t.Errorf("heads after the provider %q = %v, want %v", provider, got, before)
		}
	}
}

// The built-in sources name their costs as they always did: AWS, Google Cloud, and Cloudflare.
func financeImportBuiltInNames(t *testing.T, e *financeEnv) {
	aws := NewFakeBillingSource("aws", time.UTC)
	gcp := NewFakeBillingSource("gcp", time.UTC)
	cloudflare := NewFakeBillingSourceMethod("cloudflare", time.UTC, appfinance.MethodBillableUsage)
	svc := e.importService([]appfinance.BillingSource{aws, gcp, cloudflare}, nil)
	for _, src := range []*FakeBillingSource{aws, gcp, cloudflare} {
		src.SetMonth(billingMonth(t, "2026-09"), FakeBillingMonth{Final: true, Rows: []FakeBillingRow{usd("Compute", "1.00")}})
		importWith(t, svc, src.Name(), "run:"+src.Name())
		if got, want := e.importedHeads(t, src.Name()), []string{"|2026-09|Compute|usage: 100"}; !slices.Equal(got, want) {
			t.Errorf("heads of %s = %v, want %v", src.Name(), got, want)
		}
	}
	breakdown, items := septemberLines(t, svc)
	if want := []string{"aws|AWS: 100 USD", "cloudflare|Cloudflare: 100 USD", "google cloud|Google Cloud: 100 USD"}; !slices.Equal(breakdown, want) {
		t.Errorf("breakdown = %v, want %v", breakdown, want)
	}
	if want := []string{
		"aws|AWS|Compute|import:aws:Compute: 100 USD",
		"cloudflare|Cloudflare|Compute|import:cloudflare:Compute: 100 USD",
		"google cloud|Google Cloud|Compute|import:gcp:Compute: 100 USD",
	}; !slices.Equal(items, want) {
		t.Errorf("item lines = %v, want %v", items, want)
	}
	list, err := svc.ImportStatuses(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, st := range list {
		names[st.Source] = st.Provider
	}
	if want := map[string]string{"aws": "AWS", "gcp": "Google Cloud", "cloudflare": "Cloudflare"}; !maps.Equal(names, want) {
		t.Errorf("the providers of the statuses = %v, want %v", names, want)
	}
}
