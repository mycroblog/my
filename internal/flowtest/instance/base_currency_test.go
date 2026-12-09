// SPDX-License-Identifier: AGPL-3.0-only

package instance_test

import (
	"errors"
	"testing"
	"time"

	sqliteinstance "github.com/mycroblog/my/internal/adapter/db/sqlite/instance"
	sqlitemoderation "github.com/mycroblog/my/internal/adapter/db/sqlite/moderation"
	appfinance "github.com/mycroblog/my/internal/app/finance"
	appinstance "github.com/mycroblog/my/internal/app/instance"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/flowtest"
	"github.com/mycroblog/my/pkg/testkit"
)

// financeCurrencies is the port appinstance.Currencies on the finance module's checks, as
// internal/platform assembles it.
type financeCurrencies struct{}

func (financeCurrencies) CheckFundingTarget(amount, currency string) error {
	return appfinance.CheckFundingTarget(amount, currency)
}

func (financeCurrencies) CheckCurrency(code string) error { return appfinance.CheckCurrency(code) }

// TestBaseCurrencySetting checks the done-when of #3997: the base currency
// (finance_base_currency, ADR-0067 §24) can be set and cleared in the instance settings, each
// change audited as setting_changed; an unknown code is refused without a change; and where the
// rates come from (exchange_rates) is not an instance setting.
func TestBaseCurrencySetting(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	projectors := &uow.Projectors{}
	db := flowtest.SQLite(t, uow.Options{Retry: uow.RetryPolicy{MaxAttempts: 20}, Projectors: projectors})
	repo := sqliteinstance.NewRepository(db)
	audit := sqlitemoderation.NewRepository(db)
	appinstance.RegisterProjectors(projectors, repo)
	appmoderation.RegisterAuditProjector(projectors, audit)
	clock := testkit.NewClock(time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC))
	svc := appinstance.NewService(appinstance.Deps{
		UnitOfWork: db, Repository: repo, Clock: clock, IDs: testkit.NewIDGenerator(clock), Currencies: financeCurrencies{},
	})
	admin := testkit.NamedID("admin")
	key := instance.SettingFinanceBaseCurrency

	value := func() (string, bool) {
		t.Helper()
		s, err := svc.Settings(ctx)
		if err != nil {
			t.Fatalf("Settings = %v", err)
		}
		return s.Value(key)
	}
	if v, stored := value(); v != "" || stored {
		t.Errorf("default = %q, %v; want empty, not stored", v, stored)
	}

	// Unknown codes, alone or with another setting, change nothing.
	for _, code := range []string{"XYZ", "ABC", "xyz", "US", "USDD", "円"} {
		_, err := svc.SetSettings(ctx, []appinstance.SetSettingInput{
			{Key: instance.SettingRegistrationMode, Value: "invite", RevisedByUserID: admin},
			{Key: key, Value: code, RevisedByUserID: admin},
		})
		var se *appinstance.SettingError
		if !errors.As(err, &se) || se.Key != key || !errors.Is(err, instance.ErrInvalidValue) {
			t.Errorf("SetSettings(%s = %q) = %v, want a SettingError of %s wrapping ErrInvalidValue", key, code, err, key)
		}
	}
	if cur, err := repo.ListCurrentSettings(ctx); err != nil || len(cur) != 0 {
		t.Errorf("ListCurrentSettings = %+v, %v; want nothing written", cur, err)
	}

	clock.Advance(time.Second)
	if _, err := svc.SetSetting(ctx, appinstance.SetSettingInput{Key: key, Value: "JPY", RevisedByUserID: admin}); err != nil {
		t.Fatalf("SetSetting(JPY) = %v", err)
	}
	if v, stored := value(); v != "JPY" || !stored {
		t.Errorf("after setting = %q, %v; want JPY, stored", v, stored)
	}
	// A code in lower case is stored in its canonical upper case.
	clock.Advance(time.Second)
	if rev, err := svc.SetSetting(ctx, appinstance.SetSettingInput{Key: key, Value: "usd", RevisedByUserID: admin}); err != nil || rev.Value != "USD" {
		t.Fatalf("SetSetting(usd) = %+v, %v; want USD", rev, err)
	}
	clock.Advance(time.Second)
	if _, err := svc.SetSetting(ctx, appinstance.SetSettingInput{Key: key, Value: "", RevisedByUserID: admin}); err != nil {
		t.Fatalf("SetSetting(empty) = %v", err)
	}
	if v, _ := value(); v != "" {
		t.Errorf("after clearing = %q, want empty", v)
	}

	entries, err := audit.ListAuditEntries(ctx, appmoderation.AuditQuery{Action: moderation.AuditSettingChanged}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("setting_changed entries = %+v, want the two settings and the clearing", entries)
	}
	for _, e := range entries {
		if e.TargetKind != moderation.AuditTargetSetting || e.TargetLabel != string(key) || e.ActorUserID != admin {
			t.Errorf("audit entry = %+v, want setting_changed of %s by %s", e, key, admin)
		}
	}

	// exchange_rates is configuration, never an instance setting.
	if _, err := instance.Lookup("exchange_rates"); !errors.Is(err, instance.ErrUnknownKey) {
		t.Errorf("Lookup(exchange_rates) = %v, want ErrUnknownKey", err)
	}
	if _, err := svc.SetSetting(ctx, appinstance.SetSettingInput{Key: "exchange_rates", Value: "plugin", RevisedByUserID: admin}); !errors.Is(err, instance.ErrUnknownKey) {
		t.Errorf("SetSetting(exchange_rates) = %v, want ErrUnknownKey", err)
	}
}
