// SPDX-License-Identifier: AGPL-3.0-only

package supporterstest

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	appidentity "github.com/mycroblog/my/internal/app/identity"
	"github.com/mycroblog/my/internal/app/supporters"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/moderation"
	domain "github.com/mycroblog/my/internal/domain/supporters"
	"github.com/mycroblog/my/pkg/testkit"
)

// The badge of a plan's role, set from the plan's form (ADR-0070 §10, §11).

// planStaff registers a user who holds a staff role with manage_supporters and not
// manage_roles, the keeper of the plans.
func (e *supporterEnv) planStaff(t *testing.T) string {
	t.Helper()
	e.role(t, "treasurer", 200, identity.PermManageSupporters)
	id := e.Register(t, "tess").User.ID
	if _, err := e.Identity.GrantRole(t.Context(), appidentity.RoleChangeInput{UserID: id, RoleKey: "treasurer"}); err != nil {
		t.Fatalf("GrantRole(treasurer) = %v", err)
	}
	return id
}

// since returns the audit entries after the first n.
func (e *supporterEnv) since(n int) []moderation.AuditEntry {
	return e.audit.All()[n:]
}

func actionsOf(entries []moderation.AuditEntry) []moderation.AuditAction {
	var out []moderation.AuditAction
	for _, a := range entries {
		out = append(out, a.Action)
	}
	return out
}

// roleUpdatesBy checks that entries hold exactly one role_updated, by actor.
func roleUpdatesBy(t *testing.T, what string, entries []moderation.AuditEntry, actor string) {
	t.Helper()
	var n int
	for _, a := range entries {
		if a.Action != moderation.AuditRoleUpdated {
			continue
		}
		n++
		if a.ActorKind != moderation.AuditActorUser || a.ActorUserID != actor {
			t.Errorf("%s: role_updated by %s %q, want the user %s", what, a.ActorKind, a.ActorUserID, actor)
		}
	}
	if n != 1 {
		t.Errorf("%s: audit entries %v, want one role_updated", what, actionsOf(entries))
	}
}

func wantBadge(t *testing.T, what string, got *identity.RoleBadge, label string, color identity.BadgeColor) {
	t.Helper()
	if got == nil || got.Label != label || got.Color != color {
		t.Errorf("%s: badge %+v, want %s in %s", what, got, label, color)
	}
}

// supporterPlanBadgeOnCreate: the new plan's form sets the role's badge, or keeps the one it has,
// and refuses a badge that breaks a rule without writing anything.
func supporterPlanBadgeOnCreate(t *testing.T, e *supporterEnv) {
	ctx := t.Context()
	tess := e.planStaff(t)

	// Omitted, the role keeps its badge, and no role_updated is recorded.
	e.role(t, "fan", 10)
	if _, err := e.Identity.UpdateRole(ctx, appidentity.UpdateRoleInput{
		Key: "fan", Badge: &appidentity.BadgeInput{Label: "Fan", Color: identity.BadgePink}, SetBadge: true,
	}); err != nil {
		t.Fatal(err)
	}
	before := len(e.audit.All())
	fan, err := e.svc.CreatePlan(ctx, supporters.PlanInput{RoleKey: "fan", Currency: "JPY", Terms: terms("fan", 1, 500), ByUserID: tess})
	if err != nil {
		t.Fatalf("CreatePlan(fan) = %v", err)
	}
	wantBadge(t, "the plan made without a badge", fan.Role.Badge, "Fan", identity.BadgePink)
	if got := actionsOf(e.since(before)); !reflect.DeepEqual(got, []moderation.AuditAction{moderation.AuditSupporterPlanCreated}) {
		t.Errorf("audit of a plan made without a badge: %v, want supporter_plan_created only", got)
	}

	// Set, the label is trimmed and one role_updated by the form's user goes with the plan.
	e.role(t, "patron", 20)
	before = len(e.audit.All())
	patron, err := e.svc.CreatePlan(ctx, supporters.PlanInput{
		RoleKey: "patron", Currency: "JPY", Terms: terms("patron", 2, 1000),
		RoleBadge: &appidentity.BadgeInput{Label: " Patron ", Color: identity.BadgeGreen}, ByUserID: tess,
	})
	if err != nil {
		t.Fatalf("CreatePlan(patron, a badge) = %v", err)
	}
	wantBadge(t, "the plan made with a badge", patron.Role.Badge, "Patron", identity.BadgeGreen)
	wantBadge(t, "the plan read again", e.planOf(t, patron.ID).Role.Badge, "Patron", identity.BadgeGreen)
	entries := e.since(before)
	roleUpdatesBy(t, "a plan made with a badge", entries, tess)
	if !reflect.DeepEqual(actionsOf(entries), []moderation.AuditAction{moderation.AuditSupporterPlanCreated, moderation.AuditRoleUpdated}) &&
		!reflect.DeepEqual(actionsOf(entries), []moderation.AuditAction{moderation.AuditRoleUpdated, moderation.AuditSupporterPlanCreated}) {
		t.Errorf("audit of a plan made with a badge: %v, want supporter_plan_created and role_updated", actionsOf(entries))
	}
	roles, err := e.Identity.Roles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		if r.Key == "patron" {
			wantBadge(t, "the role of the plan", r.Badge, "Patron", identity.BadgeGreen)
		}
	}

	// A badge that breaks a rule makes no plan and leaves the role as it was.
	e.role(t, "broken", 30)
	plans, err := e.svc.Plans(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before = len(e.audit.All())
	for _, tc := range []struct {
		name string
		in   appidentity.BadgeInput
		want error
	}{
		{"an empty label", appidentity.BadgeInput{Label: "   ", Color: identity.BadgeRed}, appidentity.ErrInvalidBadgeLabel},
		{"a label of 33 characters", appidentity.BadgeInput{Label: strings.Repeat("a", 33), Color: identity.BadgeRed}, appidentity.ErrInvalidBadgeLabel},
		{"a label of two lines", appidentity.BadgeInput{Label: "two\nlines", Color: identity.BadgeRed}, appidentity.ErrInvalidBadgeLabel},
		{"an unknown color", appidentity.BadgeInput{Label: "Broken", Color: "gold"}, appidentity.ErrInvalidBadgeColor},
	} {
		in := tc.in
		_, err := e.svc.CreatePlan(ctx, supporters.PlanInput{
			RoleKey: "broken", Currency: "JPY", Terms: terms("broken", 3, 1500), RoleBadge: &in, ByUserID: tess,
		})
		if !errors.Is(err, tc.want) {
			t.Errorf("CreatePlan(%s) = %v, want %v", tc.name, err, tc.want)
		}
	}
	if got, _ := e.svc.Plans(ctx); len(got) != len(plans) {
		t.Errorf("plans after the refused badges: %d, want %d", len(got), len(plans))
	}
	if got := e.since(before); len(got) != 0 {
		t.Errorf("audit of the refused badges: %v, want none", actionsOf(got))
	}
	roles, _ = e.Identity.Roles(ctx)
	for _, r := range roles {
		if r.Key == "broken" {
			if r.Badge != nil {
				t.Errorf("the role of a refused plan has the badge %+v", r.Badge)
			}
			if e.managed(t, r.ID) {
				t.Error("the role of a refused plan is managed")
			}
		}
	}
	// A label of 32 characters is the longest.
	long := strings.Repeat("b", 32)
	p, err := e.svc.CreatePlan(ctx, supporters.PlanInput{
		RoleKey: "broken", Currency: "JPY", Terms: terms("broken", 3, 1500),
		RoleBadge: &appidentity.BadgeInput{Label: long, Color: identity.BadgeRed}, ByUserID: tess,
	})
	if err != nil {
		t.Fatalf("CreatePlan(a label of 32 characters) = %v", err)
	}
	wantBadge(t, "a label of 32 characters", p.Role.Badge, long, identity.BadgeRed)
}

// supporterPlanBadgeOnRevise: a plan's form sets, changes, and removes the role's badge; its
// holders keep their choice to show it across a change, and lose it with a removal.
func supporterPlanBadgeOnRevise(t *testing.T, e *supporterEnv) {
	ctx := t.Context()
	e.enable(t)
	tess := e.planStaff(t)
	plan := e.plan(t, "patron", 1, 10, 500)
	if plan.Role.Badge != nil {
		t.Fatalf("a new role's badge: %+v, want none", plan.Role.Badge)
	}
	alice := e.Register(t, "alice").User.ID
	e.users.put(supporters.User{
		ID: alice, AccountID: testkit.NamedID("acct-alice"), Handle: "@alice", Email: "alice@example.com", EmailVerified: true, Locale: "en",
	})
	e.subscribe(t, alice, plan, domain.IntervalMonth)
	if !e.holds(t, alice, plan.RoleID) {
		t.Fatal("alice does not hold the plan's role")
	}
	revise := func(what string, b *appidentity.BadgeInput) supporters.PlanView {
		t.Helper()
		p, err := e.svc.RevisePlan(ctx, supporters.PlanUpdate{ID: plan.ID, RoleBadge: b, SetRoleBadge: true, ByUserID: tess})
		if err != nil {
			t.Fatalf("RevisePlan(%s) = %v", what, err)
		}
		return p
	}
	profile := func() []identity.ProfileBadge {
		t.Helper()
		got, err := e.Identity.ProfileBadges(ctx, alice)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	choices := func() []identity.BadgeChoice {
		t.Helper()
		got, err := e.Identity.BadgeChoices(ctx, alice)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	// Set: a badge-only change records the revision and the role's change by the form's user.
	before := len(e.audit.All())
	p := revise("set", &appidentity.BadgeInput{Label: "Patron", Color: identity.BadgeGreen})
	wantBadge(t, "set", p.Role.Badge, "Patron", identity.BadgeGreen)
	entries := e.since(before)
	roleUpdatesBy(t, "set", entries, tess)
	if got := actionsOf(entries); len(got) != 2 || !slices.Contains(got, moderation.AuditSupporterPlanRevised) {
		t.Errorf("audit of a badge-only change: %v, want supporter_plan_revised and role_updated", got)
	}
	if _, err := e.Identity.SetBadgeDisplayed(ctx, alice, plan.RoleID, true); err != nil {
		t.Fatalf("SetBadgeDisplayed = %v", err)
	}
	if got := profile(); !reflect.DeepEqual(got, []identity.ProfileBadge{{RoleID: plan.RoleID, Label: "Patron", Color: identity.BadgeGreen}}) {
		t.Errorf("ProfileBadges after the choice = %+v, want Patron", got)
	}

	// Change: the holder keeps the choice.
	before = len(e.audit.All())
	p = revise("change", &appidentity.BadgeInput{Label: "Patron+", Color: identity.BadgePurple})
	wantBadge(t, "change", p.Role.Badge, "Patron+", identity.BadgePurple)
	wantBadge(t, "change, read again", e.planOf(t, plan.ID).Role.Badge, "Patron+", identity.BadgePurple)
	roleUpdatesBy(t, "change", e.since(before), tess)
	if got := profile(); !reflect.DeepEqual(got, []identity.ProfileBadge{{RoleID: plan.RoleID, Label: "Patron+", Color: identity.BadgePurple}}) {
		t.Errorf("ProfileBadges after the change = %+v, want Patron+ in purple: the choice stays", got)
	}

	// The same badge again records nothing, nor does the identity use case see a change.
	before = len(e.audit.All())
	revise("the same badge", &appidentity.BadgeInput{Label: "Patron+", Color: identity.BadgePurple})
	if got := e.since(before); len(got) != 0 {
		t.Errorf("audit of the same badge again: %v, want none", actionsOf(got))
	}
	var changed bool
	if err := e.h.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		var err error
		_, changed, err = e.Identity.UpdateManagedRole(ctx, tx, appidentity.ManagedRoleUpdate{
			RoleID: plan.RoleID, Badge: &appidentity.BadgeInput{Label: "Patron+", Color: identity.BadgePurple}, SetBadge: true,
			ByUserID: tess, At: e.Clock.Now(),
		})
		return err
	}); err != nil {
		t.Fatalf("UpdateManagedRole(the same badge) = %v", err)
	}
	if changed {
		t.Error("UpdateManagedRole(the same badge) changed something")
	}
	if got := e.since(before); len(got) != 0 {
		t.Errorf("audit of UpdateManagedRole with the same badge: %v, want none", actionsOf(got))
	}

	// A badge that breaks a rule changes nothing.
	before = len(e.audit.All())
	for _, tc := range []struct {
		in   appidentity.BadgeInput
		want error
	}{
		{appidentity.BadgeInput{Label: "", Color: identity.BadgeRed}, appidentity.ErrInvalidBadgeLabel},
		{appidentity.BadgeInput{Label: strings.Repeat("x", 33), Color: identity.BadgeRed}, appidentity.ErrInvalidBadgeLabel},
		{appidentity.BadgeInput{Label: "a\nb", Color: identity.BadgeRed}, appidentity.ErrInvalidBadgeLabel},
		{appidentity.BadgeInput{Label: "Patron", Color: "gold"}, appidentity.ErrInvalidBadgeColor},
	} {
		in := tc.in
		if _, err := e.svc.RevisePlan(ctx, supporters.PlanUpdate{ID: plan.ID, RoleBadge: &in, SetRoleBadge: true, ByUserID: tess}); !errors.Is(err, tc.want) {
			t.Errorf("RevisePlan(badge %+v) = %v, want %v", tc.in, err, tc.want)
		}
	}
	if got := e.since(before); len(got) != 0 {
		t.Errorf("audit of the refused badges: %v, want none", actionsOf(got))
	}
	wantBadge(t, "after the refused badges", e.planOf(t, plan.ID).Role.Badge, "Patron+", identity.BadgePurple)

	// A change of the terms alone keeps the badge.
	name := "Patron plan"
	if p, err := e.svc.RevisePlan(ctx, supporters.PlanUpdate{ID: plan.ID, Name: &name, ByUserID: tess}); err != nil {
		t.Fatalf("RevisePlan(name) = %v", err)
	} else {
		wantBadge(t, "a change of the name", p.Role.Badge, "Patron+", identity.BadgePurple)
	}

	// Remove: the badge and every holder's choice to show it go.
	before = len(e.audit.All())
	if p := revise("remove", nil); p.Role.Badge != nil {
		t.Errorf("remove: badge %+v, want none", p.Role.Badge)
	}
	if got := e.planOf(t, plan.ID).Role.Badge; got != nil {
		t.Errorf("remove, read again: badge %+v, want none", got)
	}
	roleUpdatesBy(t, "remove", e.since(before), tess)
	if got := choices(); len(got) != 0 {
		t.Errorf("BadgeChoices after the removal = %+v, want none", got)
	}
	if got := profile(); len(got) != 0 {
		t.Errorf("ProfileBadges after the removal = %+v, want none", got)
	}
	// A new badge starts hidden.
	revise("a new badge", &appidentity.BadgeInput{Label: "Patron", Color: identity.BadgeGreen})
	if got := profile(); len(got) != 0 {
		t.Errorf("ProfileBadges after a new badge = %+v, want none: the choice went with the removal", got)
	}
	if got := choices(); len(got) != 1 || got[0].RoleID != plan.RoleID || got[0].Displayed {
		t.Errorf("BadgeChoices after a new badge = %+v, want the plan's role, hidden", got)
	}
}
