// SPDX-License-Identifier: AGPL-3.0-only

// The order of the navigation (ADR-0110 §11): one list of the places a reader may sort, with one divider after which
// the places go into the menu, in the form of the instance setting `navigation_order` (`home,local,...,menu,lists,...`).
// The order is the reader's, kept per account on the device; where the device holds none for the account, and for a
// visitor, the server's default (`GET /instance`'s `navigation`) applies, and a change of that default never touches
// an order the device holds. Only the places the server offers the reader are shown or kept: a place it no longer
// offers leaves the kept order once the instance says so, and a place it offers that the order lacks (offered again,
// or new) joins the end of the menu. A place no client knows is ignored.

import type { components } from "@mycroblog/mykit";
import { readDeviceValue, writeDeviceValue } from "@my/platform";
import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useSyncExternalStore } from "react";
import type { AppData } from "./app-data";
import { viewerQuery } from "./accounts";
import { instanceQuery, useInstance, type Instance } from "./instance";
import { useAppData } from "./provider";

/** A place of the navigation that the reader may sort. */
export type NavigationPlace = components["schemas"]["NavigationPlace"];

/** An order of the navigation: the places before the divider (`bar`) and after it, in the menu (`menu`). */
export type NavigationOrder = { readonly bar: readonly NavigationPlace[]; readonly menu: readonly NavigationPlace[] };

/** The token of the divider in the text of an order: the places after it go into the menu. */
export const navigationDivider = "menu";

/** Every place this client knows, in the built-in order the places an order lacks join the menu in. */
export const navigationPlaces: readonly NavigationPlace[] = [
  "home",
  "local",
  "federated",
  "notifications",
  "direct_messages",
  "search",
  "profile",
  "bookmarks",
  "favourites",
  "settings",
  "lists",
  "announcements",
  "voice_rooms",
  "events",
  "supporters",
  "funding",
];

const known: ReadonlySet<string> = new Set(navigationPlaces);
const isPlace = (token: string): token is NavigationPlace => known.has(token);

/** The server's built-in default, which applies until the instance answers. */
export const builtInNavigationOrder: NavigationOrder = {
  bar: [
    "home",
    "local",
    "federated",
    "notifications",
    "search",
    "direct_messages",
    "profile",
    "bookmarks",
    "favourites",
    "settings",
  ],
  menu: ["lists", "announcements", "voice_rooms", "events", "supporters", "funding"],
};

/**
 * The order the text `text` writes (comma-separated places and the divider, the form of `navigation_order`): a place
 * no client knows and a place written again are left out; without the divider every place is before it. Undefined for
 * no text.
 */
export function parseNavigationOrder(text: string | null | undefined): NavigationOrder | undefined {
  if (text === null || text === undefined || text.trim() === "") return undefined;
  const bar: NavigationPlace[] = [];
  const menu: NavigationPlace[] = [];
  const seen = new Set<NavigationPlace>();
  let divided = false;
  for (const raw of text.split(",")) {
    const token = raw.trim();
    if (token === navigationDivider) {
      divided = true;
      continue;
    }
    if (!isPlace(token) || seen.has(token)) continue;
    seen.add(token);
    (divided ? menu : bar).push(token);
  }
  return { bar, menu };
}

/** The text of `order`, in the form of `navigation_order`. */
export const serializeNavigationOrder = (order: NavigationOrder): string =>
  [...order.bar, navigationDivider, ...order.menu].join(",");

/**
 * Whether the supporters' page has something for the reader: the plans or the tips, or the supporters list the
 * instance shows.
 */
export function supportersPageShows(instance: Instance | undefined): boolean {
  if (instance === undefined) return false;
  const offers = instance.supporters_enabled || instance.tips_enabled;
  const list = instance.supporters_enabled && instance.supporter_list_visibility !== "off";
  return offers || list;
}

/** The places a visitor has: those the API serves without a session. */
const visitorPlaces: ReadonlySet<NavigationPlace> = new Set(["local", "federated", "search"]);

/**
 * Whether the server offers `place` to a reader signed in or not, by what `instance` says (every timeline until it
 * answered): a timeline it turns off for them, the voice rooms while they are off, the supporters' page while it has
 * nothing and the funding page without a funding meter are not offered; a visitor has the timelines shown to everyone
 * and search alone.
 */
export function offersNavigationPlace(place: NavigationPlace, instance: Instance | undefined, signedIn: boolean) {
  if (!signedIn && !visitorPlaces.has(place)) return false;
  const timeline = (audience: "off" | "signed_in" | "everyone" | undefined) =>
    audience === undefined ? true : signedIn ? audience !== "off" : audience === "everyone";
  switch (place) {
    case "local":
      return timeline(instance?.timelines.local);
    case "federated":
      return timeline(instance?.timelines.federated);
    case "voice_rooms":
      return instance?.voice_enabled === true;
    case "supporters":
      return supportersPageShows(instance);
    case "funding":
      return instance?.funding_meter !== undefined;
    default:
      return true;
  }
}

/** `order` with the places `offered` lets through alone. */
const offeredOf = (order: NavigationOrder, offered: (place: NavigationPlace) => boolean): NavigationOrder => ({
  bar: order.bar.filter(offered),
  menu: order.menu.filter(offered),
});

/**
 * The order the navigation shows a reader signed in or not: their kept order (`kept`), else the server's default
 * (`instance.navigation`, the built-in one until it answers), with the places the server offers alone, and the
 * offered places it lacks at the end of the menu, in the default's order.
 */
export function shownNavigationOrder(
  kept: NavigationOrder | undefined,
  instance: Instance | undefined,
  signedIn: boolean,
): NavigationOrder {
  // A newer server may name places this client does not know: they are left out.
  const offered = (place: NavigationPlace) => isPlace(place) && offersNavigationPlace(place, instance, signedIn);
  const defaults = instance?.navigation ?? builtInNavigationOrder;
  const base = offeredOf(signedIn && kept !== undefined ? kept : defaults, offered);
  const has = new Set([...base.bar, ...base.menu]);
  const joining = [...defaults.bar, ...defaults.menu, ...navigationPlaces].filter(
    (place, i, all) => all.indexOf(place) === i && !has.has(place) && offered(place),
  );
  return { bar: base.bar, menu: [...base.menu, ...joining] };
}

/** The first place of `order`, which `/` leads a signed-in reader to; home where it has none. */
export const firstNavigationPlace = (order: NavigationOrder): NavigationPlace =>
  order.bar[0] ?? order.menu[0] ?? "home";

// ---- Kept per account, on this device -----------------------------------------------------------------------------

/** The device's key of the order of the account of `id`; kept on sign-out. */
const orderKey = (id: string) => `my:navigation-order:${id}`;

const listeners = new Set<() => void>();

const subscribe = (listener: () => void) => {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
};

/** The order the device keeps for the account of `id`; undefined where it keeps none. */
export const keptNavigationOrder = (id: string): NavigationOrder | undefined =>
  parseNavigationOrder(readDeviceValue(orderKey(id)));

/** Keeps `order` as the account of `id`'s on this device, or forgets the kept one with null. */
export function keepNavigationOrder(id: string, order: NavigationOrder | null): void {
  writeDeviceValue(orderKey(id), order === null ? null : serializeNavigationOrder(order));
  for (const listener of listeners) listener();
}

/**
 * The order the navigation shows the reader of `data`, read for a decision of a loader (where `/` leads): the viewer
 * and the instance as the server answers them, the default where it does not. Without a session, a visitor's.
 */
export async function loadNavigationOrder(data: AppData | null): Promise<NavigationOrder> {
  if (data === null) return shownNavigationOrder(undefined, undefined, false);
  const [viewer, instance] = await Promise.all([
    data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined),
    data.queryClient.query(instanceQuery(data)).catch(() => undefined),
  ]);
  return shownNavigationOrder(viewer === undefined ? undefined : keptNavigationOrder(viewer.id), instance, true);
}

/** The reader's order of the navigation, and how a screen changes it. */
export type NavigationOrderState = {
  /** The order shown: the kept one, else the server's default; the places the server offers alone. */
  readonly order: NavigationOrder;
  /** The server's default as the reader would see it, without an order of their own. */
  readonly defaults: NavigationOrder;
  /** Whether this device keeps an order of the reader's account. */
  readonly kept: boolean;
  /**
   * Keeps `order` as the reader's on this device, the places the server offers alone, and the navigation follows at
   * once; nothing without a session, or before the reader's account is read.
   */
  readonly keep: (order: NavigationOrder) => void;
  /** Forgets the reader's order on this device: the server's default applies again. */
  readonly forget: () => void;
};

/**
 * The order of the navigation of a reader signed in (`signedIn`) or not: the order kept on this device for their
 * account, else the server's default; the server's default for a visitor, and until the account is read. Once the
 * instance answered, a place it no longer offers leaves the kept order, so that it joins the end of the menu when it
 * is offered again.
 */
export function useNavigationOrder(signedIn: boolean): NavigationOrderState {
  const instance = useInstance();
  const account = useQuery({ ...viewerQuery(useAppData()), enabled: signedIn }).data?.id;
  const id = signedIn ? account : undefined;
  const text = useSyncExternalStore(
    subscribe,
    () => (id === undefined ? null : readDeviceValue(orderKey(id))),
    () => null,
  );
  const kept = useMemo(() => parseNavigationOrder(text), [text]);
  const order = useMemo(() => shownNavigationOrder(kept, instance, signedIn), [kept, instance, signedIn]);
  const defaults = useMemo(() => shownNavigationOrder(undefined, instance, signedIn), [instance, signedIn]);
  useEffect(() => {
    if (id === undefined || kept === undefined || instance === undefined) return;
    const pruned = offeredOf(kept, (place) => offersNavigationPlace(place, instance, true));
    if (serializeNavigationOrder(pruned) !== text) keepNavigationOrder(id, pruned);
  }, [id, kept, instance, text]);
  const keep = useCallback(
    (next: NavigationOrder) => {
      if (id === undefined) return;
      keepNavigationOrder(
        id,
        instance === undefined ? next : offeredOf(next, (place) => offersNavigationPlace(place, instance, true)),
      );
    },
    [id, instance],
  );
  const forget = useCallback(() => {
    if (id !== undefined) keepNavigationOrder(id, null);
  }, [id]);
  return { order, defaults, kept: kept !== undefined, keep, forget };
}
