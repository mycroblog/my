// SPDX-License-Identifier: AGPL-3.0-only

package instance

import (
	"fmt"
	"slices"
	"strings"
)

// NavigationPlace is a place of the navigation that readers may sort (ADR-0110 §11). The places of
// the reader's rights and "about this server" are not places of the order: they stay at the end
// of the menu.
type NavigationPlace string

// The sortable places of the navigation, in their built-in order.
const (
	NavigationHome           NavigationPlace = "home"
	NavigationLocal          NavigationPlace = "local"
	NavigationFederated      NavigationPlace = "federated"
	NavigationNotifications  NavigationPlace = "notifications"
	NavigationDirectMessages NavigationPlace = "direct_messages"
	NavigationSearch         NavigationPlace = "search"
	NavigationProfile        NavigationPlace = "profile"
	NavigationBookmarks      NavigationPlace = "bookmarks"
	NavigationFavourites     NavigationPlace = "favourites"
	NavigationSettings       NavigationPlace = "settings"
	NavigationLists          NavigationPlace = "lists"
	NavigationAnnouncements  NavigationPlace = "announcements"
	NavigationVoiceRooms     NavigationPlace = "voice_rooms"
	NavigationEvents         NavigationPlace = "events"
	NavigationSupporters     NavigationPlace = "supporters"
	NavigationFunding        NavigationPlace = "funding"
)

// NavigationMenuDivider is the token of a SettingNavigationOrder value after which the places go
// into the menu.
const NavigationMenuDivider = "menu"

// navigationPlaces are the sortable places in their built-in order, which is the order that the
// places a value leaves out join the end of the menu in.
var navigationPlaces = []NavigationPlace{
	NavigationHome, NavigationLocal, NavigationFederated, NavigationNotifications, NavigationDirectMessages,
	NavigationSearch, NavigationProfile, NavigationBookmarks, NavigationFavourites, NavigationSettings,
	NavigationLists, NavigationAnnouncements, NavigationVoiceRooms, NavigationEvents, NavigationSupporters,
	NavigationFunding,
}

// defaultNavigationOrder is the default of SettingNavigationOrder: the phone's tab bar and the
// rail keep the places they had before the order could be changed.
const defaultNavigationOrder = "home,local,federated,notifications,search,direct_messages,profile,bookmarks,favourites,settings," +
	"menu,lists,announcements,voice_rooms,events,supporters,funding"

// NavigationPlaces returns the sortable places in their built-in order.
func NavigationPlaces() []NavigationPlace { return slices.Clone(navigationPlaces) }

// NavigationOrder is an order of the navigation: the places before the divider (Bar) and after it
// (Menu). A complete order holds every place of NavigationPlaces once.
type NavigationOrder struct {
	Bar, Menu []NavigationPlace
}

// ParseNavigationOrder parses a SettingNavigationOrder value: comma-separated places, each at most
// once, and NavigationMenuDivider exactly once. A place the value leaves out joins the end of the
// menu, in the built-in order, so the order it returns is complete.
func ParseNavigationOrder(v string) (NavigationOrder, error) {
	var o NavigationOrder
	seen := map[NavigationPlace]bool{}
	divided := false
	for token := range strings.SplitSeq(v, ",") {
		token = strings.TrimSpace(token)
		if token == NavigationMenuDivider {
			if divided {
				return NavigationOrder{}, fmt.Errorf("has %q more than once", NavigationMenuDivider)
			}
			divided = true
			o.Menu = []NavigationPlace{}
			continue
		}
		p := NavigationPlace(token)
		if !slices.Contains(navigationPlaces, p) {
			return NavigationOrder{}, fmt.Errorf("has %q, which is not a place of the navigation", token)
		}
		if seen[p] {
			return NavigationOrder{}, fmt.Errorf("has %q more than once", token)
		}
		seen[p] = true
		if divided {
			o.Menu = append(o.Menu, p)
		} else {
			o.Bar = append(o.Bar, p)
		}
	}
	if !divided {
		return NavigationOrder{}, fmt.Errorf("has no %q", NavigationMenuDivider)
	}
	if o.Bar == nil {
		o.Bar = []NavigationPlace{}
	}
	for _, p := range navigationPlaces {
		if !seen[p] {
			o.Menu = append(o.Menu, p)
		}
	}
	return o, nil
}

// canonicalNavigationOrder validates v as a SettingNavigationOrder value and returns it as stored:
// its tokens without the spaces around them, the places it leaves out still left out, so that the
// value reads the same once a later version adds a place.
func canonicalNavigationOrder(v string) (string, error) {
	if _, err := ParseNavigationOrder(v); err != nil {
		return "", err
	}
	tokens := strings.Split(v, ",")
	for i := range tokens {
		tokens[i] = strings.TrimSpace(tokens[i])
	}
	return strings.Join(tokens, ","), nil
}

// String returns o as a SettingNavigationOrder value.
func (o NavigationOrder) String() string {
	tokens := make([]string, 0, len(o.Bar)+1+len(o.Menu))
	for _, p := range o.Bar {
		tokens = append(tokens, string(p))
	}
	tokens = append(tokens, NavigationMenuDivider)
	for _, p := range o.Menu {
		tokens = append(tokens, string(p))
	}
	return strings.Join(tokens, ",")
}

// NavigationOrder returns the server's default order of the navigation, SettingNavigationOrder,
// complete: a place the stored value leaves out is at the end of the menu.
func (s Settings) NavigationOrder() NavigationOrder {
	v, _ := s.Value(SettingNavigationOrder)
	o, err := ParseNavigationOrder(v)
	if err != nil {
		o, _ = ParseNavigationOrder(defaultNavigationOrder)
	}
	return o
}
