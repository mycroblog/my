// SPDX-License-Identifier: AGPL-3.0-only

// The places of the navigation (ADR-0110 §11, ADR-0058 §2, ADR-0070 §1, ADR-0152 §2): every width builds its
// navigation from the reader's order (app-data's navigation-order.ts), the places before its divider in the bar, those
// after it in the menu, then at the end of the menu the places of the reader's rights (moderation, admin, finance).
// The rail and the sidebar hold the whole bar; the phone's tab bar the first `phoneTabs` of it, and its menu's sheet
// the rest of the bar before the menu's places. A visitor without a session has the timelines the instance shows
// everyone and search, in the server's default order, and the sign-in in their menu.

import { costsPagePath, supportersPagePath } from "@my/app-components";
import {
  firstNavigationPlace,
  navigationPlaces,
  type NavigationOrder,
  type NavigationPlace,
  type Rights,
} from "@my/app-data";
import type { IconName } from "@my/design-system";
import type { MessageId } from "../messages.gen";

/** A place of the navigation; `count` names what its badge counts. */
export type Place = {
  readonly href: string;
  readonly icon: IconName;
  readonly label: MessageId;
  readonly count?: "notifications" | "direct" | "moderation";
};

/** The address of the home timeline. */
export const homePath = "/home";

const settings: Place = { href: "/settings", icon: "settings", label: "app.settings" };
const moderation: Place = { href: "/moderation", icon: "moderation", label: "app.moderation", count: "moderation" };
const admin: Place = { href: "/admin", icon: "admin", label: "app.admin" };
const finance: Place = { href: "/finance", icon: "finance", label: "app.finance" };

/** Each place a reader may sort, by its name in the order. */
const sortable: Readonly<Record<NavigationPlace, Place>> = {
  home: { href: homePath, icon: "home", label: "app.home" },
  local: { href: "/local", icon: "local", label: "app.local" },
  federated: { href: "/public", icon: "federated", label: "app.federated" },
  notifications: { href: "/notifications", icon: "notifications", label: "app.notifications", count: "notifications" },
  direct_messages: { href: "/conversations", icon: "directMessages", label: "app.direct_messages", count: "direct" },
  search: { href: "/search", icon: "search", label: "app.search" },
  profile: { href: "/profile", icon: "profile", label: "app.profile" },
  bookmarks: { href: "/bookmarks", icon: "bookmark", label: "app.bookmarks" },
  favourites: { href: "/favourites", icon: "favourite", label: "app.favourites" },
  settings,
  lists: { href: "/lists", icon: "list", label: "app.lists" },
  announcements: { href: "/announcements", icon: "announcements", label: "app.announcements" },
  voice_rooms: { href: "/voice", icon: "room", label: "app.voice_rooms" },
  events: { href: "/events", icon: "events", label: "app.events_place" },
  supporters: { href: supportersPagePath, icon: "funding", label: "app.supporters" },
  // The funding meter's place: the costs page, whose month's costs the meter says are covered (FR-905).
  funding: { href: costsPagePath, icon: "funding", label: "app.funding" },
};

/** The place of `name` in the order. */
export const placeOf = (name: NavigationPlace): Place => sortable[name];

/**
 * Every place a reader may sort, as the editors of the order show it (the reader's in the settings, the server's
 * default in the administration's): its glyph and its name in `t`, the app's strings, as the navigation names it.
 */
export const navOrderPlaces = (t: (id: MessageId) => string) =>
  navigationPlaces.map((id) => ({ id, icon: placeOf(id).icon, label: t(placeOf(id).label) }));

/** The places whose screens are a tree under their address. */
const trees: ReadonlySet<Place> = new Set([settings, moderation, admin]);

/**
 * Whether `place` is where the reader at `pathname` is: at its own address, or, for the settings, moderation and the
 * server's administration, at a screen under their root, which the navigation marks as the place too.
 */
export const isPlaceAt = (place: Place, pathname: string): boolean =>
  place.href === pathname || (trees.has(place) && pathname.startsWith(`${place.href}/`));

/** The sign-in at `href`, in a visitor's menu. */
export const signInPlace = (href: string): Place => ({ href, icon: "signIn", label: "app.sign_in_action" });

/**
 * Every place of the navigation, which a navigation between two of replaces the screen (transitions.ts): `/` among
 * them, which leads a signed-in reader to the first place of their order.
 */
export const navigationPaths: ReadonlySet<string> = new Set([
  "/",
  ...Object.values(sortable).map((p) => p.href),
  moderation.href,
  admin.href,
  finance.href,
]);

/** How many places of the bar the phone's tab bar holds, before Menu. */
export const phoneTabs = 5;

/**
 * The navigation of a reader: the places before the divider of their order (`bar`), those after it (`menu`), and
 * those of their rights, at the end of the menu at every width (`rights`).
 */
export type Navigation = {
  readonly bar: readonly Place[];
  readonly menu: readonly Place[];
  readonly rights: readonly Place[];
};

/** The navigation of the order `order` (as shown: the places the server offers alone) and the reader's rights. */
export function navigationFor(order: NavigationOrder, rights: Rights): Navigation {
  return {
    bar: order.bar.map(placeOf),
    menu: order.menu.map(placeOf),
    rights: [
      ...(rights.moderation ? [moderation] : []),
      ...(rights.admin ? [admin] : []),
      ...(rights.finance ? [finance] : []),
    ],
  };
}

/** The address of the first place of `order`, which `/` leads a signed-in reader to. */
export const firstPlaceHref = (order: NavigationOrder): string => placeOf(firstNavigationPlace(order)).href;

/**
 * Whether the screen at `pathname` is a timeline (a hashtag's and a list's too) or a profile, where a new post floats
 * on a phone.
 */
export const composesAt = (pathname: string) =>
  [homePath, "/local", "/public", "/profile"].includes(pathname) ||
  pathname.startsWith("/tags/") ||
  /^\/lists\/[^/]+$/.test(pathname) ||
  (pathname.startsWith("/@") && !pathname.includes("/status/"));
