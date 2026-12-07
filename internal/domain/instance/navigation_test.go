// SPDX-License-Identifier: AGPL-3.0-only

package instance_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/domain/instance"
)

// defaultNavigationOrder is today's order of the navigation, with the divider where the menu starts
// (#3911).
const defaultNavigationOrder = "home,local,federated,notifications,search,direct_messages,profile,bookmarks,favourites,settings,menu," +
	"lists,announcements,voice_rooms,events,supporters,funding"

// navigationOrder builds the order of bar and menu, written as comma-separated places.
func navigationOrder(bar, menu string) instance.NavigationOrder {
	split := func(s string) []instance.NavigationPlace {
		out := []instance.NavigationPlace{}
		if s == "" {
			return out
		}
		for p := range strings.SplitSeq(s, ",") {
			out = append(out, instance.NavigationPlace(p))
		}
		return out
	}
	return instance.NavigationOrder{Bar: split(bar), Menu: split(menu)}
}

func equalNavigationOrder(a, b instance.NavigationOrder) bool {
	return slices.Equal(a.Bar, b.Bar) && slices.Equal(a.Menu, b.Menu)
}

// TestNavigationPlacesInTheirBuiltInOrder checks the sortable places of ADR-0110 §11, in the built-in
// order that a left-out place takes at the end of the menu.
func TestNavigationPlacesInTheirBuiltInOrder(t *testing.T) {
	t.Parallel()
	want := []instance.NavigationPlace{
		instance.NavigationHome, instance.NavigationLocal, instance.NavigationFederated, instance.NavigationNotifications,
		instance.NavigationDirectMessages, instance.NavigationSearch, instance.NavigationProfile, instance.NavigationBookmarks,
		instance.NavigationFavourites, instance.NavigationSettings, instance.NavigationLists, instance.NavigationAnnouncements,
		instance.NavigationVoiceRooms, instance.NavigationEvents, instance.NavigationSupporters, instance.NavigationFunding,
	}
	if got := instance.NavigationPlaces(); !slices.Equal(got, want) {
		t.Errorf("NavigationPlaces() = %v, want %v", got, want)
	}
	for _, p := range want {
		if string(p) == instance.NavigationMenuDivider {
			t.Errorf("the place %q is the divider", p)
		}
	}
}

// TestNavigationOrderDefault checks the definition of the setting and that, unset, it reads as
// today's order with the divider where the menu starts.
func TestNavigationOrderDefault(t *testing.T) {
	t.Parallel()
	d, err := instance.Lookup(instance.SettingNavigationOrder)
	if err != nil {
		t.Fatalf("Lookup(navigation_order): %v", err)
	}
	if d.Kind != instance.KindNavigationOrder || d.Default != defaultNavigationOrder {
		t.Errorf("definition = %s %q, want navigation_order %q", d.Kind, d.Default, defaultNavigationOrder)
	}
	want := navigationOrder("home,local,federated,notifications,search,direct_messages,profile,bookmarks,favourites,settings",
		"lists,announcements,voice_rooms,events,supporters,funding")
	if got := (instance.Settings{}).NavigationOrder(); !equalNavigationOrder(got, want) {
		t.Errorf("NavigationOrder() unset = %+v, want %+v", got, want)
	}
	if got := instance.NewSettings(nil).NavigationOrder(); !equalNavigationOrder(got, want) {
		t.Errorf("NewSettings(nil).NavigationOrder() = %+v, want %+v", got, want)
	}
	if got := want.String(); got != defaultNavigationOrder {
		t.Errorf("String() of the default = %q, want %q", got, defaultNavigationOrder)
	}
}

// TestNavigationOrderAccepted checks the values the setting accepts: known places, each once, the
// divider once, spaces around the tokens; a left-out place joins the end of the menu, in the
// built-in order.
func TestNavigationOrderAccepted(t *testing.T) {
	t.Parallel()
	all := "home,local,federated,notifications,direct_messages,search,profile,bookmarks,favourites,settings,lists,announcements,voice_rooms,events,supporters,funding"
	for _, tc := range []struct {
		value string
		want  instance.NavigationOrder
	}{
		{defaultNavigationOrder, navigationOrder(
			"home,local,federated,notifications,search,direct_messages,profile,bookmarks,favourites,settings",
			"lists,announcements,voice_rooms,events,supporters,funding")},
		// Two places in the bar, the rest in the menu in the built-in order.
		{"notifications,home,menu", navigationOrder("notifications,home",
			"local,federated,direct_messages,search,profile,bookmarks,favourites,settings,lists,announcements,voice_rooms,events,supporters,funding")},
		// Places named after the divider come first in the menu, then the left-out ones.
		{"home,menu,funding,lists", navigationOrder("home",
			"funding,lists,local,federated,notifications,direct_messages,search,profile,bookmarks,favourites,settings,announcements,voice_rooms,events,supporters")},
		{"menu", navigationOrder("", all)},
		{"menu," + all, navigationOrder("", all)},
		{all + ",menu", navigationOrder(all, "")},
		{" search , menu ,  home ", navigationOrder("search",
			"home,local,federated,notifications,direct_messages,profile,bookmarks,favourites,settings,lists,announcements,voice_rooms,events,supporters,funding")},
	} {
		got, err := instance.ParseNavigationOrder(tc.value)
		if err != nil {
			t.Errorf("ParseNavigationOrder(%q): %v", tc.value, err)
			continue
		}
		if !equalNavigationOrder(got, tc.want) {
			t.Errorf("ParseNavigationOrder(%q) = %+v, want %+v", tc.value, got, tc.want)
		}
		// The order it gives is complete and round-trips.
		if n := len(got.Bar) + len(got.Menu); n != len(instance.NavigationPlaces()) {
			t.Errorf("ParseNavigationOrder(%q) holds %d places, want %d", tc.value, n, len(instance.NavigationPlaces()))
		}
		again, err := instance.ParseNavigationOrder(got.String())
		if err != nil || !equalNavigationOrder(again, got) {
			t.Errorf("ParseNavigationOrder(%q) = %+v, %v; want the order it came from", got.String(), again, err)
		}
		d, err := instance.Lookup(instance.SettingNavigationOrder)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := d.Parse(tc.value); err != nil {
			t.Errorf("the setting refused %q: %v", tc.value, err)
		}
	}
}

// TestNavigationOrderRefused checks the values the setting refuses: an unknown place, a place
// twice, the divider twice or not at all, an empty value, and an empty token.
func TestNavigationOrderRefused(t *testing.T) {
	t.Parallel()
	d, err := instance.Lookup(instance.SettingNavigationOrder)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{
		"home,menu,moderation", // a place of the reader's rights is not sortable
		"home,menu,about",      // nor is "about this server"
		"home,timeline,menu",   // an unknown place
		"Home,menu",            // places are lower case
		"home,local,home,menu", // a place twice
		"home,menu,home",       // a place on both sides of the divider
		"home,menu,local,menu", // the divider twice
		"home,local",           // no divider
		strings.ReplaceAll(defaultNavigationOrder, ",menu", ""), // every place, no divider
		"",            // empty
		" ",           // blank
		"home,,menu",  // an empty token
		"home,menu,",  // a trailing comma
		",home,menu",  // a leading comma
		"home, ,menu", // a blank token
	} {
		if got, err := instance.ParseNavigationOrder(value); err == nil {
			t.Errorf("ParseNavigationOrder(%q) = %+v, want an error", value, got)
		}
		if got, err := d.Parse(value); !errors.Is(err, instance.ErrInvalidValue) {
			t.Errorf("the setting's Parse(%q) = %q, %v; want ErrInvalidValue", value, got, err)
		}
	}
}

// TestSettingsNavigationOrder checks how a stored value reads: the places it leaves out join the end
// of the menu, and a value that does not parse reads as the default.
func TestSettingsNavigationOrder(t *testing.T) {
	t.Parallel()
	stored := func(v string) instance.Settings {
		return instance.NewSettings([]instance.CurrentSetting{{Key: instance.SettingNavigationOrder, RevisionID: testID(1), Value: v}})
	}
	got := stored("search,home,menu,events").NavigationOrder()
	want := navigationOrder("search,home",
		"events,local,federated,notifications,direct_messages,profile,bookmarks,favourites,settings,lists,announcements,voice_rooms,supporters,funding")
	if !equalNavigationOrder(got, want) {
		t.Errorf("NavigationOrder() of a partial value = %+v, want %+v", got, want)
	}
	if v, ok := stored("search,home,menu,events").Value(instance.SettingNavigationOrder); !ok || v != "search,home,menu,events" {
		t.Errorf("Value(navigation_order) = %q, %v; want the stored value as given", v, ok)
	}
	def, err := instance.ParseNavigationOrder(defaultNavigationOrder)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"home,nowhere,menu", "home,local"} {
		if got := stored(bad).NavigationOrder(); !equalNavigationOrder(got, def) {
			t.Errorf("NavigationOrder() of the stored %q = %+v, want the default", bad, got)
		}
	}
	// With sets the value as a change would.
	if got := (instance.Settings{}).With(instance.SettingNavigationOrder, "lists,menu").NavigationOrder(); len(got.Bar) != 1 || got.Bar[0] != instance.NavigationLists {
		t.Errorf("NavigationOrder() after With = %+v, want lists alone in the bar", got)
	}
}
