// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	appinstance "github.com/mycroblog/my/internal/app/instance"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

// fakeClosures keeps the service closure with the semantics of appinstance.Service: the domain
// validates the schedule and checks the transitions.
type fakeClosures struct {
	now     time.Time
	current instance.Closure
	calls   []string
}

func (f *fakeClosures) Closure(context.Context) (instance.Closure, error) { return f.current, nil }

func (f *fakeClosures) AnnounceClosure(_ context.Context, in appinstance.AnnounceClosureInput) (instance.Closure, error) {
	schedule, err := instance.NewClosureSchedule(in.ClosesAt, in.ExportUntil, in.Message)
	if err != nil {
		return instance.Closure{}, err
	}
	if err := f.current.Check(instance.ClosureEventAnnounced, f.now); err != nil {
		return instance.Closure{}, err
	}
	f.calls = append(f.calls, "announce by "+in.ByUserID)
	f.current = instance.Closure{State: instance.ClosureAnnounced, Schedule: schedule, AnnouncedAt: f.now, ChangedAt: f.now}
	return f.current, nil
}

func (f *fakeClosures) WithdrawClosure(_ context.Context, by string) (instance.Closure, error) {
	if err := f.current.Check(instance.ClosureEventWithdrawn, f.now); err != nil {
		return instance.Closure{}, err
	}
	f.calls = append(f.calls, "withdraw by "+by)
	f.current = instance.Closure{}
	return f.current, nil
}

func (f *fakeClosures) CheckClosure(context.Context) (appinstance.ClosureCheck, error) {
	return appinstance.ClosureCheck{LocalAccounts: 3, DeliveryInboxes: 4, EstimatedDeletes: 12, LiveSupporterSubscriptions: 1, PendingMigrations: 2, RetentionHolds: 1}, nil
}

func (f *fakeClosures) ClosureProgress(context.Context) (appinstance.ClosureProgress, bool, error) {
	if st := f.current.CurrentState(); st != instance.ClosureClosed && st != instance.ClosureDeliveryCompleted {
		return appinstance.ClosureProgress{}, false, nil
	}
	return appinstance.ClosureProgress{Accounts: 3, FanOuts: 1, Deliveries: map[string]int{"pending": 5, "succeeded": 4, "dead": 1}}, true, nil
}

func (f *fakeClosures) CloseService(_ context.Context, by string) (instance.Closure, error) {
	if err := f.current.Check(instance.ClosureEventClosed, f.now); err != nil {
		return instance.Closure{}, err
	}
	f.calls = append(f.calls, "close by "+by)
	f.current.State, f.current.ChangedAt = instance.ClosureClosed, f.now
	return f.current, nil
}

func newClosureEnv(t *testing.T) (*authEnv, *fakeClosures) {
	t.Helper()
	f := &fakeClosures{now: adminNow}
	e := newAuthEnv(t, func(o *clientapi.Options) {
		o.Permissions = fakePermissions{userOf(aliceAccountID): identity.AllPermissions()}
		o.Closures = f
	})
	e.auth.tokens["admin"] = bearer("admin", aliceAccountID)
	e.auth.tokens["bob-admin"] = bearer("admin", bobAccountID)
	e.auth.tokens["all"] = bearer("read write follow push admin", aliceAccountID)
	return e, f
}

func TestCloseService(t *testing.T) {
	e, f := newClosureEnv(t)
	check := decodeJSON[clientapi.AdminServiceClosureCheck](t, e.admin(t, http.MethodGet, "/admin/closure/check", "admin", nil))
	if check != (clientapi.AdminServiceClosureCheck{LocalAccounts: 3, DeliveryInboxes: 4, EstimatedDeletes: 12, LiveSupporterSubscriptions: 1, PendingMigrations: 2, RetentionHolds: 1}) {
		t.Errorf("check = %+v", check)
	}
	if res := e.send(t, http.MethodGet, "/admin/closure/check", "bob-admin", ""); res.StatusCode != http.StatusForbidden {
		t.Errorf("check by bob = %d, want 403", res.StatusCode)
	}

	// No announcement, then an announcement whose closing date has not come: 409.
	confirm := `{"confirm_domain":"social.example"}`
	for _, step := range []string{"none", "announced"} {
		if step == "announced" {
			f.current = instance.Closure{State: instance.ClosureAnnounced, AnnouncedAt: adminNow.Add(-time.Hour),
				Schedule: instance.ClosureSchedule{ClosesAt: adminNow.Add(time.Minute), ExportUntil: adminNow.Add(time.Hour)}}
		}
		res := e.send(t, http.MethodPost, "/admin/closure/close", "admin", confirm)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusConflict || p.Type != clientapi.ProblemTypeServiceClosureState {
			t.Errorf("close (%s) = %d %+v, want 409", step, res.StatusCode, p)
		}
	}
	f.current.Schedule.ClosesAt = adminNow.Add(-time.Minute)
	for _, body := range []string{`{"confirm_domain":"other.example"}`, `{"confirm_domain":""}`} {
		res := e.send(t, http.MethodPost, "/admin/closure/close", "admin", body)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != "confirm_domain" {
			t.Errorf("close with %s = %d %+v, want 422", body, res.StatusCode, p)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("a refused closure closed: %v", f.calls)
	}
	got := decodeJSON[clientapi.AdminServiceClosure](t, e.send(t, http.MethodPost, "/admin/closure/close", "admin", `{"confirm_domain":"Social.Example"}`))
	if got.State != clientapi.ServiceClosureStateClosed || len(f.calls) != 1 || f.calls[0] != "close by "+userOf(aliceAccountID) {
		t.Errorf("close = %+v, calls %v", got, f.calls)
	}

	// Once closed, GET /admin/closure carries the progress of the closure's Deletes.
	got = decodeJSON[clientapi.AdminServiceClosure](t, e.admin(t, http.MethodGet, "/admin/closure", "admin", nil))
	want := clientapi.AdminServiceClosureProgress{Accounts: 3, FanoutsPending: 1, Deliveries: clientapi.AdminServiceClosureDeliveries{Pending: 5, Succeeded: 4, Dead: 1}}
	if got.Progress == nil || *got.Progress != want {
		t.Errorf("progress = %+v, want %+v", got.Progress, want)
	}
}

// TestClosedServerRefusesTheClientAPI checks the gate of a closed server (ADR-0088 §2): the
// users' own data, the exports, the sessions, and GET /instance pass; every other operation, the
// streaming endpoint included, is the 403 service-closed, whoever asks.
func TestClosedServerRefusesTheClientAPI(t *testing.T) {
	e, f := newClosureEnv(t)
	f.current = instance.Closure{State: instance.ClosureClosed}
	for _, op := range []struct{ method, path, body string }{
		{http.MethodPost, "/statuses", `{"status":"hi"}`},
		{http.MethodPost, "/accounts/" + bobAccountID + "/follow", ""},
		{http.MethodPatch, "/preferences", `{}`},
		{http.MethodGet, "/timelines/home", ""},
		{http.MethodGet, "/streaming", ""},
		{http.MethodPut, "/admin/closure/announcement", `{"closes_at":"2027-01-01T00:00:00Z"}`},
		{http.MethodPost, "/accounts/delete", `{}`},
		{http.MethodDelete, "/admin/jobs/" + deadJobA, ""},
		{http.MethodDelete, "/admin/jobs?state=dead", ""},
	} {
		res := e.send(t, op.method, op.path, "all", op.body)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeServiceClosed {
			t.Errorf("%s %s while closed = %d %+v, want 403 service-closed", op.method, op.path, res.StatusCode, p)
		}
	}
	if res := e.get(t, "/timelines/federated", nil); res.StatusCode != http.StatusForbidden {
		t.Errorf("anonymous GET /timelines/federated while closed = %d, want 403", res.StatusCode)
	}
	if inst := decodeJSON[clientapi.Instance](t, e.get(t, "/instance", nil)); inst.Closure == nil || inst.Closure.State != clientapi.ServiceClosureStateClosed {
		t.Errorf("GET /instance while closed = %+v", inst.Closure)
	}
	if got := decodeJSON[clientapi.AdminServiceClosure](t, e.admin(t, http.MethodGet, "/admin/closure", "admin", nil)); got.State != clientapi.ServiceClosureStateClosed {
		t.Errorf("GET /admin/closure while closed = %+v", got)
	}
	// The same operations run during an announcement.
	f.current.State = instance.ClosureAnnounced
	if res := e.send(t, http.MethodGet, "/timelines/home", "all", ""); res.StatusCode != http.StatusOK {
		t.Errorf("GET /timelines/home while announced = %d, want 200", res.StatusCode)
	}
}

// countingClosures counts the reads of the closure.
type countingClosures struct {
	*fakeClosures
	mu    sync.Mutex
	reads int
}

func (c *countingClosures) Closure(ctx context.Context) (instance.Closure, error) {
	c.mu.Lock()
	c.reads++
	c.mu.Unlock()
	return c.fakeClosures.Closure(ctx)
}

func (c *countingClosures) take() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.reads
	c.reads = 0
	return n
}

// TestClosureTakesEffectOnTheNextRequest checks that the closure of the service refuses the
// request right after it, with nothing kept from the requests before, and that a request reads the
// closure at most once, GET /instance included.
func TestClosureTakesEffectOnTheNextRequest(t *testing.T) {
	f := &countingClosures{fakeClosures: &fakeClosures{now: adminNow}}
	e := newAuthEnv(t, func(o *clientapi.Options) {
		o.Permissions = fakePermissions{userOf(aliceAccountID): identity.AllPermissions()}
		o.Closures = f
	})
	e.auth.tokens["all"] = bearer("read write follow push admin", aliceAccountID)
	reads := func(what string) {
		t.Helper()
		if n := f.take(); n > 1 {
			t.Errorf("%s read the closure %d times, want at most once", what, n)
		}
	}
	for range 2 { // twice, so that a cache would have something to keep
		if res := e.send(t, http.MethodGet, "/timelines/home", "all", ""); res.StatusCode != http.StatusOK {
			t.Fatalf("GET /timelines/home while open = %d, want 200", res.StatusCode)
		}
		reads("GET /timelines/home")
		if inst := decodeJSON[clientapi.Instance](t, e.get(t, "/instance", nil)); inst.Closure != nil {
			t.Fatalf("GET /instance while open = closure %+v, want none", inst.Closure)
		}
		reads("GET /instance")
	}

	f.current = instance.Closure{State: instance.ClosureClosed, ChangedAt: adminNow}
	res := e.send(t, http.MethodGet, "/timelines/home", "all", "")
	if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeServiceClosed {
		t.Errorf("GET /timelines/home right after the closure = %d %+v, want 403 service-closed", res.StatusCode, p)
	}
	reads("GET /timelines/home while closed")
	if inst := decodeJSON[clientapi.Instance](t, e.get(t, "/instance", nil)); inst.Closure == nil || inst.Closure.State != clientapi.ServiceClosureStateClosed {
		t.Errorf("GET /instance right after the closure = closure %+v, want closed", inst.Closure)
	}
	reads("GET /instance while closed")
	if inst := decodeJSON[clientapi.Instance](t, e.send(t, http.MethodGet, "/instance", "all", "")); inst.Closure == nil || inst.Closure.State != clientapi.ServiceClosureStateClosed {
		t.Errorf("authenticated GET /instance right after the closure = closure %+v, want closed", inst.Closure)
	}
	reads("authenticated GET /instance while closed")

	// The gate follows the closure back as well: an announcement lets the same request through.
	f.current = instance.Closure{State: instance.ClosureAnnounced}
	if res := e.send(t, http.MethodGet, "/timelines/home", "all", ""); res.StatusCode != http.StatusOK {
		t.Errorf("GET /timelines/home right after the closure became an announcement = %d, want 200", res.StatusCode)
	}
	reads("GET /timelines/home while announced")
}

func TestServiceClosureOperationsNeedAPermission(t *testing.T) {
	e, f := newClosureEnv(t)
	f.current = instance.Closure{State: instance.ClosureAnnounced, AnnouncedAt: adminNow,
		Schedule: instance.ClosureSchedule{ClosesAt: adminNow.Add(time.Hour), ExportUntil: adminNow.Add(time.Hour)}}
	for _, op := range []struct{ method, path, body string }{
		{http.MethodGet, "/admin/closure", ""},
		{http.MethodPut, "/admin/closure/announcement", `{"closes_at":"2027-01-01T00:00:00Z"}`},
		{http.MethodDelete, "/admin/closure/announcement", ""},
	} {
		res := e.send(t, op.method, op.path, "bob-admin", op.body)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeMissingPermission ||
			p.Detail == nil || !strings.Contains(*p.Detail, "manage_service_closure") {
			t.Errorf("%s %s by bob = %d %+v, want 403 for manage_service_closure", op.method, op.path, res.StatusCode, p)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("a refused operation changed the closure: %v", f.calls)
	}
}

func TestManageServiceClosure(t *testing.T) {
	e, f := newClosureEnv(t)
	got := decodeJSON[clientapi.AdminServiceClosure](t, e.admin(t, http.MethodGet, "/admin/closure", "admin", nil))
	if got.State != clientapi.ServiceClosureStateNone || got.ClosesAt != nil || got.ShortNotice {
		t.Errorf("closure before an announcement = %+v", got)
	}
	if inst := decodeJSON[clientapi.Instance](t, e.get(t, "/instance", nil)); inst.Closure != nil {
		t.Errorf("Instance.closure without a closure = %+v", inst.Closure)
	}

	// A notice of 10 days is allowed, with a warning; export_until defaults to 30 days later.
	res := e.send(t, http.MethodPut, "/admin/closure/announcement", "admin", `{"closes_at":"2026-10-27T09:00:00Z","message":"Thank you."}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("announce = %d %+v", res.StatusCode, decodeProblem(t, res))
	}
	got = decodeJSON[clientapi.AdminServiceClosure](t, res)
	closes := time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)
	if got.State != clientapi.ServiceClosureStateAnnounced || !got.ShortNotice || got.ClosesAt == nil || !got.ClosesAt.Equal(closes) ||
		got.ExportUntil == nil || !got.ExportUntil.Equal(closes.Add(30*24*time.Hour)) || got.Message == nil || *got.Message != "Thank you." ||
		got.AnnouncedAt == nil || !got.AnnouncedAt.Equal(adminNow) {
		t.Errorf("announce = %+v", got)
	}
	inst := decodeJSON[clientapi.Instance](t, e.get(t, "/instance", nil))
	if c := inst.Closure; c == nil || c.State != clientapi.ServiceClosureStateAnnounced || !c.ClosesAt.Equal(closes) ||
		!c.ExportUntil.Equal(closes.Add(30*24*time.Hour)) || c.Message == nil || *c.Message != "Thank you." {
		t.Errorf("Instance.closure = %+v", inst.Closure)
	}

	// A change of the dates with a notice of 60 days has no warning.
	got = decodeJSON[clientapi.AdminServiceClosure](t, e.send(t, http.MethodPut, "/admin/closure/announcement", "admin",
		`{"closes_at":"2026-12-16T09:00:00Z","export_until":"2026-12-16T09:00:00Z"}`))
	if got.ShortNotice || got.ExportUntil == nil || !got.ExportUntil.Equal(time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)) || got.Message != nil {
		t.Errorf("change of the dates = %+v", got)
	}

	for _, tc := range []struct{ body, param string }{
		{`{"closes_at":"2026-12-16T09:00:00Z","export_until":"2026-12-15T09:00:00Z"}`, "export_until"},
		{`{"closes_at":"2026-12-16T09:00:00Z","message":"` + strings.Repeat("a", instance.MaxClosureMessageLength+1) + `"}`, "message"},
	} {
		res := e.send(t, http.MethodPut, "/admin/closure/announcement", "admin", tc.body)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != tc.param {
			t.Errorf("announce with a bad %s = %d %+v", tc.param, res.StatusCode, p)
		}
	}

	got = decodeJSON[clientapi.AdminServiceClosure](t, e.send(t, http.MethodDelete, "/admin/closure/announcement", "admin", ""))
	if got.State != clientapi.ServiceClosureStateNone {
		t.Errorf("withdraw = %+v", got)
	}
	res = e.send(t, http.MethodDelete, "/admin/closure/announcement", "admin", "")
	if p := decodeProblem(t, res); res.StatusCode != http.StatusConflict || p.Type != clientapi.ProblemTypeServiceClosureState {
		t.Errorf("withdraw without an announcement = %d %+v, want 409", res.StatusCode, p)
	}
	if want := []string{"announce by " + userOf(aliceAccountID), "announce by " + userOf(aliceAccountID), "withdraw by " + userOf(aliceAccountID)}; strings.Join(f.calls, ",") != strings.Join(want, ",") {
		t.Errorf("calls = %v, want %v", f.calls, want)
	}
}
