// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/app/identity"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	domainidentity "github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/interface/clientapi"
)

// navigationEnv is a server with an administrator, "admin", and a moderator without
// manage_settings, "mod", both signed in to the web client.
type navigationEnv struct {
	*statusesClient
}

func newNavigationEnv(t *testing.T) *navigationEnv {
	t.Helper()
	c := newStatusesClient(t, "admin", "mod")
	ctx := t.Context()
	mod := identity.RoleChangeInput{UserID: c.userIDs["mod"], RoleKey: domainidentity.RoleModerator}
	if _, err := c.app.Identity.GrantRole(ctx, mod); err != nil {
		t.Fatalf("GrantRole(moderator): %v", err)
	}
	mod.RoleKey = domainidentity.RoleAdmin
	if _, err := c.app.Identity.RevokeRole(ctx, mod); err != nil {
		t.Fatalf("RevokeRole(admin): %v", err)
	}
	if ok, err := c.app.Identity.HasPermission(ctx, c.userIDs["mod"], domainidentity.PermManageSettings); err != nil || ok {
		t.Fatalf("the moderator may manage settings = %v, %v; want false", ok, err)
	}
	return &navigationEnv{c}
}

// set sends PATCH /admin/settings with navigation_order as user and returns the status and, for
// an error, its problem.
func (e *navigationEnv) set(user, value string) (int, clientapi.Problem) {
	e.t.Helper()
	res := e.do(user, http.MethodPatch, "/admin/settings", map[string]any{"values": map[string]string{"navigation_order": value}}, nil)
	var p clientapi.Problem
	if res.StatusCode >= 400 {
		if err := json.NewDecoder(res.Body).Decode(&p); err != nil {
			e.t.Fatal(err)
		}
	}
	return res.StatusCode, p
}

// navigation is the navigation of GET /instance as user ("" for a visitor).
func (e *navigationEnv) navigation(user string) clientapi.InstanceNavigation {
	e.t.Helper()
	var out clientapi.Instance
	if res := e.do(user, http.MethodGet, "/instance", nil, &out); res.StatusCode != http.StatusOK {
		e.t.Fatalf("GET /instance as %q = %d", user, res.StatusCode)
	}
	return out.Navigation
}

// stored is the setting as GET /admin/settings lists it.
func (e *navigationEnv) stored() clientapi.AdminSetting {
	e.t.Helper()
	var list clientapi.AdminSettingList
	if res := e.do("admin", http.MethodGet, "/admin/settings", nil, &list); res.StatusCode != http.StatusOK {
		e.t.Fatalf("GET /admin/settings = %d", res.StatusCode)
	}
	for _, item := range list.Items {
		if item.Key == clientapi.InstanceSettingKey(instance.SettingNavigationOrder) {
			return item
		}
	}
	e.t.Fatal("GET /admin/settings has no navigation_order")
	return clientapi.AdminSetting{}
}

func places(s string) []clientapi.NavigationPlace {
	out := []clientapi.NavigationPlace{}
	if s == "" {
		return out
	}
	for p := range strings.SplitSeq(s, ",") {
		out = append(out, clientapi.NavigationPlace(p))
	}
	return out
}

// readerName names the user of a request, "" being a visitor.
func readerName(user string) string {
	if user == "" {
		return "a visitor"
	}
	return user
}

func wantNavigation(t *testing.T, what string, got clientapi.InstanceNavigation, bar, menu string) {
	t.Helper()
	if !slices.Equal(got.Bar, places(bar)) || !slices.Equal(got.Menu, places(menu)) {
		t.Errorf("%s = bar %v, menu %v; want bar %v, menu %v", what, got.Bar, got.Menu, places(bar), places(menu))
	}
}

// TestNavigationOrderDefaultInInstance checks that, unset, GET /instance gives everyone, visitors
// included, today's order with the divider where the menu starts, every place included.
func TestNavigationOrderDefaultInInstance(t *testing.T) {
	t.Parallel()
	e := newNavigationEnv(t)
	bar := "home,local,federated,notifications,search,direct_messages,profile,bookmarks,favourites,settings"
	menu := "lists,announcements,voice_rooms,events,supporters,funding"
	for _, user := range []string{"", "mod", "admin"} {
		wantNavigation(t, "GET /instance navigation as "+readerName(user), e.navigation(user), bar, menu)
	}
	s := e.stored()
	if s.Stored || s.Kind != clientapi.InstanceSettingKind(instance.KindNavigationOrder) || s.Value != bar+",menu,"+menu || s.Default != s.Value {
		t.Errorf("GET /admin/settings navigation_order = %+v, want the default, unset", s)
	}
}

// TestNavigationOrderThroughTheAdminAPI checks that the setting is changed through PATCH
// /admin/settings only with manage_settings, that a value that is not an order is a 422 naming
// the field, that GET /instance gives the stored order with the left-out places at the end of the
// menu, and that each change, and only a change, is in the audit log.
func TestNavigationOrderThroughTheAdminAPI(t *testing.T) {
	t.Parallel()
	e := newNavigationEnv(t)

	// Without manage_settings the change is refused, and nothing changes.
	if status, p := e.set("mod", "notifications,home,menu"); status != http.StatusForbidden || p.Type != clientapi.ProblemTypeMissingPermission {
		t.Errorf("PATCH /admin/settings by a moderator = %d %+v, want 403 missing-permission", status, p)
	}
	if status, _ := e.set("", "notifications,home,menu"); status != http.StatusUnauthorized {
		t.Errorf("PATCH /admin/settings by a visitor = %d, want 401", status)
	}
	if s := e.stored(); s.Stored {
		t.Errorf("navigation_order after the refusals = %+v, want unset", s)
	}

	// A value that is not an order is a 422 naming the field, and nothing changes.
	for _, bad := range []string{
		"home,menu,nowhere",    // an unknown place
		"home,local,home,menu", // a place twice
		"home,menu,local,menu", // the divider twice
		"home,local",           // no divider
		"",                     // empty
		"home,,menu",           // an empty token
	} {
		status, p := e.set("admin", bad)
		if status != http.StatusUnprocessableEntity || p.Field == nil || *p.Field != "values.navigation_order" {
			t.Errorf("PATCH navigation_order = %q: %d, field %v; want 422 on values.navigation_order", bad, status, p.Field)
		}
	}
	if s := e.stored(); s.Stored {
		t.Errorf("navigation_order after the invalid values = %+v, want unset", s)
	}

	// An order with places left out is stored as given and read complete.
	if status, p := e.set("admin", "notifications,home,menu,funding"); status != http.StatusOK {
		t.Fatalf("PATCH navigation_order by the administrator = %d %+v", status, p)
	}
	if s := e.stored(); !s.Stored || s.Value != "notifications,home,menu,funding" {
		t.Errorf("GET /admin/settings navigation_order = %+v, want the value as given", s)
	}
	bar, menu := "notifications,home",
		"funding,local,federated,direct_messages,search,profile,bookmarks,favourites,settings,lists,announcements,voice_rooms,events,supporters"
	for _, user := range []string{"", "mod"} {
		wantNavigation(t, "GET /instance navigation as "+readerName(user), e.navigation(user), bar, menu)
	}

	// Every place before the divider leaves the menu empty.
	all := "funding,supporters,events,voice_rooms,announcements,lists,settings,favourites,bookmarks,profile,search,direct_messages,notifications,federated,local,home"
	if status, p := e.set("admin", all+",menu"); status != http.StatusOK {
		t.Fatalf("PATCH navigation_order with an empty menu = %d %+v", status, p)
	}
	wantNavigation(t, "GET /instance navigation with an empty menu", e.navigation(""), all, "")

	// Each change is audited as the administrator's; the refused ones are not.
	log, err := e.app.Moderation.AuditLog(t.Context(), appmoderation.AuditQuery{
		TargetKind: moderation.AuditTargetSetting, TargetID: string(instance.SettingNavigationOrder),
	}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) != 2 {
		t.Fatalf("audit log of navigation_order = %+v, want the 2 changes", log)
	}
	for _, entry := range log {
		if entry.Action != moderation.AuditSettingChanged || entry.ActorKind != moderation.AuditActorUser ||
			entry.ActorUserID != e.userIDs["admin"] || entry.SourceEventID == "" {
			t.Errorf("audit entry = %+v, want setting_changed by the administrator", entry)
		}
	}
}
