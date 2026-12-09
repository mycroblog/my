// SPDX-License-Identifier: AGPL-3.0-only

// Package finance_test runs the flows of the finance module through the moderation module's audit
// log once, on SQLite (ADR-0153 §1).
package finance_test

import (
	"errors"
	"testing"
	"time"

	sqlitefinance "github.com/mycroblog/my/internal/adapter/db/sqlite/finance"
	sqlitemoderation "github.com/mycroblog/my/internal/adapter/db/sqlite/moderation"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/finance"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/flowtest"
	"github.com/mycroblog/my/pkg/testkit"
)

type ratesEnv struct {
	clock  *testkit.Clock
	audit  *sqlitemoderation.Repository
	rates  *sqlitefinance.Repository
	native *appfinance.Service
	plugin *appfinance.Service
}

func newRatesEnv(t *testing.T) *ratesEnv {
	t.Helper()
	projectors := &uow.Projectors{}
	db := flowtest.SQLite(t, uow.Options{Retry: uow.RetryPolicy{MaxAttempts: 20}, Projectors: projectors})
	repo := sqlitefinance.NewRepository(db)
	audit := sqlitemoderation.NewRepository(db)
	appfinance.RegisterProjectors(projectors, repo)
	appmoderation.RegisterAuditProjector(projectors, audit)
	clock := testkit.NewClock(time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC))
	ids := testkit.NewIDGenerator(clock)
	deps := appfinance.Deps{UnitOfWork: db, Repository: repo, Clock: clock, IDs: ids}
	native := appfinance.NewService(deps)
	deps.ExchangeRates = finance.RatePlugin
	return &ratesEnv{clock: clock, audit: audit, rates: repo, native: native, plugin: appfinance.NewService(deps)}
}

func (e *ratesEnv) auditEntries(t *testing.T) []moderation.AuditEntry {
	t.Helper()
	entries, err := e.audit.ListAuditEntries(t.Context(), appmoderation.AuditQuery{TargetKind: moderation.AuditTargetExchangeRate}, 100)
	if err != nil {
		t.Fatalf("ListAuditEntries = %v", err)
	}
	return entries
}

// TestAddedRateIsAudited checks the done-when of #3997: in native mode a holder of manage_finance
// adds USD:JPY = 150 effective from a past date, the history of the pair lists it, and the audit
// log records it (ADR-0067 §24, ADR-0058).
func TestAddedRateIsAudited(t *testing.T) {
	t.Parallel()
	e := newRatesEnv(t)
	ctx := t.Context()
	treasurer := testkit.NamedID("treasurer")
	past, err := finance.ParseDate("2026-04-01")
	if err != nil {
		t.Fatal(err)
	}
	at := e.clock.Now()
	pair := finance.Pair{From: "USD", To: "JPY"}
	r, err := e.native.AddRate(ctx, appfinance.AddRateInput{Pair: pair, Rate: "150", EffectiveOn: &past}, treasurer)
	if err != nil {
		t.Fatalf("AddRate = %v", err)
	}
	history, err := e.native.RateHistory(ctx, pair, "", 10)
	if err != nil || len(history) != 1 || history[0].ID != r.ID || history[0].Rate != "150" || history[0].EffectiveOn != past ||
		history[0].Source != finance.RateNative || history[0].RecordedByUserID != treasurer {
		t.Fatalf("RateHistory = %+v, %v; want the rate %+v", history, err, r)
	}

	entries := e.auditEntries(t)
	if len(entries) != 1 {
		t.Fatalf("audit entries = %+v, want one", entries)
	}
	got := entries[0]
	if got.Action != moderation.AuditExchangeRateAdded || got.TargetKind != moderation.AuditTargetExchangeRate || got.TargetID != r.ID ||
		got.TargetLabel != "USD:JPY" || got.ActorKind != moderation.AuditActorUser || got.ActorUserID != treasurer || !got.OccurredAt.Equal(at) {
		t.Errorf("audit entry = %+v, want exchange_rate_added on %s labeled USD:JPY by %s at %s", got, r.ID, treasurer, at)
	}
	if byAction, err := e.audit.ListAuditEntries(ctx, appmoderation.AuditQuery{Action: moderation.AuditExchangeRateAdded}, 10); err != nil || len(byAction) != 1 {
		t.Errorf("ListAuditEntries(exchange_rate_added) = %+v, %v; want the entry", byAction, err)
	}

	// From the CLI, the system is the actor.
	e.clock.Advance(time.Second)
	cli, err := e.native.AddRate(ctx, appfinance.AddRateInput{Pair: pair.Inverse(), Rate: "0.0067"}, "")
	if err != nil {
		t.Fatalf("AddRate(CLI) = %v", err)
	}
	entries = e.auditEntries(t)
	if len(entries) != 2 || entries[0].TargetID != cli.ID || entries[0].TargetLabel != "JPY:USD" || entries[0].ActorUserID != "" ||
		entries[0].ActorKind == moderation.AuditActorUser {
		t.Errorf("audit entries after the CLI = %+v, want the CLI's newest, labeled JPY:USD, without a user", entries)
	}
}

// TestRefusedRateIsNotAudited checks that a rate refused in plugin mode, or for invalid input,
// leaves neither a rate nor an audit entry.
func TestRefusedRateIsNotAudited(t *testing.T) {
	t.Parallel()
	e := newRatesEnv(t)
	ctx := t.Context()
	pair := finance.Pair{From: "USD", To: "JPY"}
	if _, err := e.plugin.AddRate(ctx, appfinance.AddRateInput{Pair: pair, Rate: "150"}, testkit.NamedID("treasurer")); !errors.Is(err, appfinance.ErrRatesFromPlugin) {
		t.Errorf("AddRate in plugin mode = %v, want ErrRatesFromPlugin", err)
	}
	if _, err := e.native.AddRate(ctx, appfinance.AddRateInput{Pair: pair, Rate: "0"}, testkit.NamedID("treasurer")); !errors.Is(err, finance.ErrInvalidRate) {
		t.Errorf("AddRate(0) = %v, want ErrInvalidRate", err)
	}
	if entries := e.auditEntries(t); len(entries) != 0 {
		t.Errorf("audit entries = %+v, want none", entries)
	}
	if all, err := e.rates.AllExchangeRates(ctx); err != nil || len(all) != 0 {
		t.Errorf("AllExchangeRates = %+v, %v; want none", all, err)
	}
}
