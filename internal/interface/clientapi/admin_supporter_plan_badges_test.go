// SPDX-License-Identifier: AGPL-3.0-only

package clientapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	appidentity "github.com/mycroblog/my/internal/app/identity"
	appsupporters "github.com/mycroblog/my/internal/app/supporters"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/supporters"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

const (
	badgePlanID     = "01890a5d-ac96-774b-bcce-b302099a5201"
	badgePlanRoleID = "01890a5d-ac96-774b-bcce-b302099a5202"
	bareRoleID      = "01890a5d-ac96-774b-bcce-b302099a5203"
	barePlanID      = "01890a5d-ac96-774b-bcce-b302099a5204"
)

// fakeBadgePlans is the supporter program of the plan's badge: it keeps the plans, checks a badge
// as the use cases do (ADR-0070 §10), and records what it was asked.
type fakeBadgePlans struct {
	clientapi.Supporters
	plans   map[string]appsupporters.PlanView
	order   []string
	changes []string
}

func newFakeBadgePlans() *fakeBadgePlans {
	f := &fakeBadgePlans{plans: map[string]appsupporters.PlanView{}}
	f.put(badgePlan(badgePlanID, badgePlanRoleID, "patron", 2, &identity.RoleBadge{Label: "Patron", Color: identity.BadgeGreen}))
	f.put(badgePlan(barePlanID, bareRoleID, "fan", 1, nil))
	return f
}

func badgePlan(id, roleID, key string, rank int, badge *identity.RoleBadge) appsupporters.PlanView {
	return appsupporters.PlanView{
		PlanRecord: appsupporters.PlanRecord{
			Plan: supporters.Plan{ID: id, RoleID: roleID, Currency: "JPY", CreatedAt: adminNow},
			Revision: supporters.PlanRevision{PlanID: id, RevisedAt: adminNow, PlanTerms: supporters.PlanTerms{
				Name: key, MonthlyAmountMinor: 500, AnnualDiscountPercent: 10, EmojiLimit: 5, Rank: rank, Visibility: supporters.VisibilityPublic,
			}},
		},
		Role: appidentity.RoleWithPermissions{Role: identity.Role{ID: roleID, Key: key, Position: 10 * rank}, Badge: badge},
	}
}

func (f *fakeBadgePlans) put(p appsupporters.PlanView) {
	if _, ok := f.plans[p.ID]; !ok {
		f.order = append(f.order, p.ID)
	}
	f.plans[p.ID] = p
}

// badge checks b as the use cases do, and returns the badge it makes.
func checkedBadge(b *appidentity.BadgeInput) (*identity.RoleBadge, error) {
	label, err := identity.NormalizeRoleBadge(b.Label, b.Color)
	if err != nil {
		return nil, err
	}
	if !b.Color.Valid() {
		return nil, appidentity.ErrInvalidBadgeColor
	}
	return &identity.RoleBadge{Label: label, Color: b.Color}, nil
}

func describeBadge(b *appidentity.BadgeInput) string {
	if b == nil {
		return "no badge"
	}
	return fmt.Sprintf("the badge %s in %s", strings.TrimSpace(b.Label), b.Color)
}

func (f *fakeBadgePlans) Enabled(context.Context) (bool, error) { return true, nil }

func (f *fakeBadgePlans) Program(context.Context) (appsupporters.Program, error) {
	return appsupporters.Program{Enabled: true}, nil
}

func (f *fakeBadgePlans) Plans(context.Context) ([]appsupporters.PlanView, error) {
	out := []appsupporters.PlanView{}
	for _, id := range f.order {
		out = append(out, f.plans[id])
	}
	return out, nil
}

func (f *fakeBadgePlans) Plan(_ context.Context, id string) (appsupporters.PlanView, error) {
	p, ok := f.plans[id]
	if !ok {
		return appsupporters.PlanView{}, fmt.Errorf("plan %s: %w", id, appsupporters.ErrNotFound)
	}
	return p, nil
}

func (f *fakeBadgePlans) CreatePlan(_ context.Context, in appsupporters.PlanInput) (appsupporters.PlanView, error) {
	p := badgePlan("01890a5d-ac96-774b-bcce-b302099a5210", "01890a5d-ac96-774b-bcce-b302099a5211", in.RoleKey, in.Terms.Rank, nil)
	if in.RoleBadge != nil {
		b, err := checkedBadge(in.RoleBadge)
		if err != nil {
			return appsupporters.PlanView{}, err
		}
		p.Role.Badge = b
	}
	f.changes = append(f.changes, fmt.Sprintf("create %s with %s by %s", in.RoleKey, describeBadge(in.RoleBadge), in.ByUserID))
	f.put(p)
	return p, nil
}

func (f *fakeBadgePlans) RevisePlan(_ context.Context, in appsupporters.PlanUpdate) (appsupporters.PlanView, error) {
	p, ok := f.plans[in.ID]
	if !ok {
		return appsupporters.PlanView{}, fmt.Errorf("plan %s: %w", in.ID, appsupporters.ErrNotFound)
	}
	change := "revise " + p.Role.Key
	if in.SetRoleBadge {
		p.Role.Badge = nil
		if in.RoleBadge != nil {
			b, err := checkedBadge(in.RoleBadge)
			if err != nil {
				return appsupporters.PlanView{}, err
			}
			p.Role.Badge = b
		}
		change += " with " + describeBadge(in.RoleBadge)
	} else {
		change += " keeping the badge"
	}
	f.changes = append(f.changes, change+" by "+in.ByUserID)
	f.put(p)
	return p, nil
}

// newBadgePlansEnv is newAuthEnv with the supporter program: alice holds manage_supporters and
// not manage_roles, bob holds manage_roles and not manage_supporters.
func newBadgePlansEnv(t *testing.T) (*authEnv, *fakeBadgePlans) {
	t.Helper()
	f := newFakeBadgePlans()
	e := newAuthEnv(t, func(o *clientapi.Options) {
		o.Permissions = fakePermissions{
			userOf(aliceAccountID): {identity.PermManageSupporters},
			userOf(bobAccountID):   {identity.PermManageRoles},
		}
		o.Supporters = f
	})
	e.auth.tokens["admin"] = bearer("admin", aliceAccountID)
	e.auth.tokens["admin-read"] = bearer("admin:read", aliceAccountID)
	e.auth.tokens["bob-admin"] = bearer("admin", bobAccountID)
	return e, f
}

const newPlanBody = `{"role":"helper","name":"Helper","monthly_price":{"amount":"500","currency":"JPY"},` +
	`"annual_discount_percent":10,"emoji_limit":5,"rank":3,"visibility":"public"`

func planOf(t *testing.T, res *http.Response, status int) clientapi.AdminSupporterPlan {
	t.Helper()
	if res.StatusCode != status {
		t.Fatalf("status = %d %+v, want %d", res.StatusCode, decodeProblem(t, res), status)
	}
	return decodeJSON[clientapi.AdminSupporterPlan](t, res)
}

func wantPlanBadge(t *testing.T, what string, got *clientapi.RoleBadge, want *clientapi.RoleBadge) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: role.badge = %+v, want %+v", what, got, want)
	}
}

// A holder of manage_supporters without manage_roles sets, changes, and removes the badge of a
// plan's role, and is the user of the change.
func TestSupporterPlanFormSetsTheRoleBadge(t *testing.T) {
	e, f := newBadgePlansEnv(t)
	alice := userOf(aliceAccountID)

	got := planOf(t, e.send(t, http.MethodPost, "/admin/supporter_plans", "admin", newPlanBody+`,"role_badge":{"label":" Helper ","color":"teal"}}`), http.StatusCreated)
	wantPlanBadge(t, "create with a badge", got.Role.Badge, &clientapi.RoleBadge{Label: "Helper", Color: clientapi.BadgeColorTeal})
	id := string(got.Id)

	got = planOf(t, e.send(t, http.MethodPatch, "/admin/supporter_plans/"+id, "admin", `{"role_badge":{"label":"Helper+","color":"purple"}}`), http.StatusOK)
	wantPlanBadge(t, "change", got.Role.Badge, &clientapi.RoleBadge{Label: "Helper+", Color: clientapi.BadgeColorPurple})

	got = planOf(t, e.send(t, http.MethodPatch, "/admin/supporter_plans/"+id, "admin", `{"name":"Helpers"}`), http.StatusOK)
	wantPlanBadge(t, "a change without the badge", got.Role.Badge, &clientapi.RoleBadge{Label: "Helper+", Color: clientapi.BadgeColorPurple})

	got = planOf(t, e.send(t, http.MethodPatch, "/admin/supporter_plans/"+id, "admin", `{"remove_role_badge":true}`), http.StatusOK)
	wantPlanBadge(t, "remove", got.Role.Badge, nil)

	got = planOf(t, e.send(t, http.MethodPatch, "/admin/supporter_plans/"+id, "admin", `{"remove_role_badge":false}`), http.StatusOK)
	wantPlanBadge(t, "remove_role_badge false", got.Role.Badge, nil)

	got = planOf(t, e.send(t, http.MethodPost, "/admin/supporter_plans", "admin", strings.Replace(newPlanBody, `"helper"`, `"other"`, 1)+`}`), http.StatusCreated)
	wantPlanBadge(t, "create without a badge", got.Role.Badge, nil)

	want := []string{
		"create helper with the badge Helper in teal by " + alice,
		"revise helper with the badge Helper+ in purple by " + alice,
		"revise helper keeping the badge by " + alice,
		"revise helper with no badge by " + alice,
		"revise helper keeping the badge by " + alice,
		"create other with no badge by " + alice,
	}
	if !reflect.DeepEqual(f.changes, want) {
		t.Errorf("changes = %q, want %q", f.changes, want)
	}

	// manage_roles alone does not open the plans.
	for _, op := range []struct{ method, path, body string }{
		{http.MethodPost, "/admin/supporter_plans", newPlanBody + `,"role_badge":{"label":"Helper","color":"teal"}}`},
		{http.MethodPatch, "/admin/supporter_plans/" + id, `{"role_badge":{"label":"Helper","color":"teal"}}`},
		{http.MethodPatch, "/admin/supporter_plans/" + id, `{"remove_role_badge":true}`},
	} {
		res := e.send(t, op.method, op.path, "bob-admin", op.body)
		if p := decodeProblem(t, res); res.StatusCode != http.StatusForbidden || p.Type != clientapi.ProblemTypeMissingPermission {
			t.Errorf("%s %s by bob = %d %+v, want 403 for manage_supporters", op.method, op.path, res.StatusCode, p)
		}
	}
	if len(f.changes) != len(want) {
		t.Errorf("refused operations changed plans: %q", f.changes[len(want):])
	}
}

// AdminSupporterPlan.role.badge is the role's badge in every answer, and absent without one.
func TestSupporterPlanRoleBadgeInEveryAnswer(t *testing.T) {
	e, _ := newBadgePlansEnv(t)
	patron := &clientapi.RoleBadge{Label: "Patron", Color: clientapi.BadgeColorGreen}

	res := e.admin(t, http.MethodGet, "/admin/supporter_plans", "admin-read", nil)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list = %d %+v", res.StatusCode, decodeProblem(t, res))
	}
	var raw struct {
		Items []struct {
			ID   string                     `json:"id"`
			Role map[string]json.RawMessage `json:"role"`
		} `json:"items"`
	}
	if err := json.NewDecoder(res.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	if len(raw.Items) != 2 {
		t.Fatalf("list = %+v, want two plans", raw.Items)
	}
	for _, p := range raw.Items {
		b, ok := p.Role["badge"]
		switch p.ID {
		case badgePlanID:
			var got clientapi.RoleBadge
			if !ok || json.Unmarshal(b, &got) != nil || got != *patron {
				t.Errorf("list: the badge of patron = %s, want Patron in green", b)
			}
		case barePlanID:
			if ok {
				t.Errorf("list: the badge of fan = %s, want it absent", b)
			}
		}
	}

	wantPlanBadge(t, "update of the terms", planOf(t, e.send(t, http.MethodPatch, "/admin/supporter_plans/"+badgePlanID, "admin", `{"rank":4}`), http.StatusOK).Role.Badge, patron)
	res = e.send(t, http.MethodPatch, "/admin/supporter_plans/"+barePlanID, "admin", `{"rank":0}`)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("update fan = %d %+v", res.StatusCode, decodeProblem(t, res))
	}
	var one struct {
		Role map[string]json.RawMessage `json:"role"`
	}
	if err := json.NewDecoder(res.Body).Decode(&one); err != nil {
		t.Fatal(err)
	}
	if b, ok := one.Role["badge"]; ok {
		t.Errorf("update: the badge of fan = %s, want it absent", b)
	}
}

// A badge that breaks a rule of ADR-0070 §10 is a 422 whose reason names it, and changes nothing;
// so is role_badge with remove_role_badge.
func TestSupporterPlanBadgeProblems(t *testing.T) {
	e, f := newBadgePlansEnv(t)
	for _, tc := range []struct {
		name, badge string
		reason      clientapi.SupporterPlanProblemReason
	}{
		{"an empty label", `{"label":"   ","color":"red"}`, "badge_label"},
		{"a label of 33 characters", `{"label":"` + strings.Repeat("a", 33) + `","color":"red"}`, "badge_label"},
		{"a label of two lines", `{"label":"two\nlines","color":"red"}`, "badge_label"},
		{"an unknown color", `{"label":"Patron","color":"gold"}`, "badge_color"},
	} {
		for _, op := range []struct{ method, path, body string }{
			{http.MethodPost, "/admin/supporter_plans", newPlanBody + `,"role_badge":` + tc.badge + `}`},
			{http.MethodPatch, "/admin/supporter_plans/" + badgePlanID, `{"role_badge":` + tc.badge + `}`},
		} {
			wantPlanProblem(t, tc.name, e.send(t, op.method, op.path, "admin", op.body), tc.reason)
		}
	}
	for _, body := range []string{
		`{"remove_role_badge":true,"role_badge":{"label":"Patron","color":"red"}}`,
		`{"remove_role_badge":true,"role_badge":{"label":"Patron","color":"red"},"name":"Patrons"}`,
	} {
		wantPlanProblem(t, "role_badge with remove_role_badge", e.send(t, http.MethodPatch, "/admin/supporter_plans/"+badgePlanID, "admin", body), "badge_label")
	}
	if len(f.changes) != 0 {
		t.Errorf("refused changes were made: %q", f.changes)
	}
	if got := f.plans[badgePlanID].Role.Badge; got == nil || got.Label != "Patron" || got.Color != identity.BadgeGreen {
		t.Errorf("the badge after the refusals = %+v, want Patron in green", got)
	}
	if got := f.plans[badgePlanID].Revision.Name; got != "patron" {
		t.Errorf("the name after a refused change = %q, want patron", got)
	}
}

func wantPlanProblem(t *testing.T, what string, res *http.Response, reason clientapi.SupporterPlanProblemReason) {
	t.Helper()
	var p clientapi.SupporterPlanProblem
	if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if res.StatusCode != http.StatusUnprocessableEntity || p.Type != "/api/v1/problems/invalid-supporter-plan" || p.Reason == nil || *p.Reason != reason {
		t.Errorf("%s = %d %+v (reason %v), want 422 invalid-supporter-plan %s", what, res.StatusCode, p, p.Reason, reason)
	}
}
