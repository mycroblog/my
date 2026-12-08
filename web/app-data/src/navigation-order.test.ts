// SPDX-License-Identifier: AGPL-3.0-only

// The reader's order of the navigation (ADR-0110 §11 as #3910 revised it): one list of the sortable places with a
// divider, kept per account on the device, the server's default where the device holds none. What the shell draws of
// it is web/app's (navigation-order.dom.test.tsx); these tests hold the order itself.

import { afterEach, beforeEach, expect, test } from "bun:test";
import type { FakeOptions } from "@my/e2e/fake";
import { instanceQuery, type Instance } from "./instance";
import {
  builtInNavigationOrder,
  firstNavigationPlace,
  keepNavigationOrder,
  keptNavigationOrder,
  loadNavigationOrder,
  navigationPlaces,
  parseNavigationOrder,
  serializeNavigationOrder,
  shownNavigationOrder,
  type NavigationOrder,
  type NavigationPlace,
} from "./navigation-order";
import { fakeData } from "./test/data";

/** The instance of a fake server of `options`, as the app reads it. */
function instanceOf(options: FakeOptions = {}): Promise<Instance> {
  const { data } = fakeData(options);
  return data.queryClient.query(instanceQuery(data));
}

/** An order of the places, its divider after `bar`: what a device keeps, and what a server gives as its default. */
type Order = { bar: NavigationPlace[]; menu: NavigationPlace[] };

/** An order whose divider is after `bar`: every other place in the menu, in the places' own order. */
const dividedAfter = (...bar: NavigationPlace[]): Order => ({
  bar,
  menu: navigationPlaces.filter((p) => !bar.includes(p)),
});

/** `order` without `place`, as a device keeps it once the place was not offered when the reader sorted. */
const without = (order: NavigationOrder, place: NavigationPlace): Order => ({
  bar: order.bar.filter((p) => p !== place),
  menu: order.menu.filter((p) => p !== place),
});

// Bun has no storage of its own: the device's is a map for each test, as a browser's local storage.
const kept = new Map<string, string>();
const device: Storage = {
  get length() {
    return kept.size;
  },
  clear: () => {
    kept.clear();
  },
  getItem: (key) => kept.get(key) ?? null,
  key: (i) => [...kept.keys()][i] ?? null,
  removeItem: (key) => {
    kept.delete(key);
  },
  setItem: (key, value) => {
    kept.set(key, value);
  },
};
const had = Object.getOwnPropertyDescriptor(globalThis, "localStorage");

beforeEach(() => {
  Object.defineProperty(globalThis, "localStorage", { value: device, configurable: true, writable: true });
});

afterEach(() => {
  kept.clear();
  if (had === undefined) Reflect.deleteProperty(globalThis, "localStorage");
  else Object.defineProperty(globalThis, "localStorage", had);
});

test("the sortable places are the specification's, the rights' places and About this server not among them", () => {
  const specified: NavigationPlace[] = [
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
  expect([...navigationPlaces].sort()).toEqual(specified.sort());
  // The built-in order holds each of them once, before or after the divider.
  expect([...builtInNavigationOrder.bar, ...builtInNavigationOrder.menu].sort()).toEqual([...navigationPlaces].sort());
});

test("an order read back from its text is the order written, and a place the client does not know is left out", () => {
  const order = dividedAfter("notifications", "home");
  expect(parseNavigationOrder(serializeNavigationOrder(order))).toEqual(order);
  const empty: NavigationOrder = { bar: [], menu: [...navigationPlaces] };
  expect(parseNavigationOrder(serializeNavigationOrder(empty))).toEqual(empty);

  const newer = serializeNavigationOrder({ bar: ["home", "lists"], menu: ["search"] }).replace("lists", "wormholes");
  expect(parseNavigationOrder(newer)).toEqual({ bar: ["home"], menu: ["search"] });
  expect(parseNavigationOrder(null)).toBeUndefined();
  expect(parseNavigationOrder(undefined)).toBeUndefined();
});

test("the device keeps an order per account, under its key, until it is forgotten", () => {
  const order = dividedAfter("notifications", "home");
  expect(keptNavigationOrder("1")).toBeUndefined();

  keepNavigationOrder("1", order);
  expect(keptNavigationOrder("1")).toEqual(order);
  expect(device.getItem("my:navigation-order:1")).not.toBeNull();
  // Another account of the same device has none of its own.
  expect(keptNavigationOrder("2")).toBeUndefined();

  keepNavigationOrder("1", null);
  expect(keptNavigationOrder("1")).toBeUndefined();
  expect(device.getItem("my:navigation-order:1")).toBeNull();
});

test("with no order on the device the server's default applies, without the places the server does not offer", async () => {
  const navigation = dividedAfter("search", "home");
  const instance = await instanceOf({ navigation });

  // The fake's server has no supporter program: its page is not offered.
  expect(shownNavigationOrder(undefined, instance, true)).toEqual(without(navigation, "supporters"));
});

test("an order the device holds applies whatever the server's default is, and a change of the default leaves it", async () => {
  const order = dividedAfter("notifications", "home");
  const before = await instanceOf({ navigation: dividedAfter("search", "home", "local") });
  const after = await instanceOf({ navigation: dividedAfter("bookmarks") });

  expect(shownNavigationOrder(order, before, true)).toEqual(without(order, "supporters"));
  expect(shownNavigationOrder(order, after, true)).toEqual(without(order, "supporters"));
});

test("a place the server turns off disappears from the order the device holds", async () => {
  const order = dividedAfter("home", "voice_rooms", "local", "notifications");

  const voiceOff = shownNavigationOrder(order, await instanceOf({ voiceOff: true }), true);
  expect(voiceOff.bar).toEqual(["home", "local", "notifications"]);
  expect(voiceOff.menu).not.toContain("voice_rooms");

  const localOff = await instanceOf({ timelines: { local: "off", federated: "everyone" } });
  const shown = shownNavigationOrder(order, localOff, true);
  expect(shown.bar).toEqual(["home", "voice_rooms", "notifications"]);
  expect(shown.menu).not.toContain("local");
});

test("a place the server turns on again joins the end of the menu of an order kept while it was off", async () => {
  // The order the reader sorted while the voice rooms were off, which offered them for no place.
  const sorted = shownNavigationOrder(
    dividedAfter("notifications", "home"),
    await instanceOf({ voiceOff: true }),
    true,
  );
  expect([...sorted.bar, ...sorted.menu]).not.toContain("voice_rooms");

  const shown = shownNavigationOrder(sorted, await instanceOf(), true);
  expect(shown.bar).toEqual(["notifications", "home"]);
  expect(shown.menu).toEqual([...sorted.menu, "voice_rooms"]);
});

test("/ leads to the first place of the order: its bar's first, or the menu's first where the divider is first", () => {
  expect(firstNavigationPlace(dividedAfter("notifications", "home"))).toBe("notifications");
  expect(firstNavigationPlace({ bar: [], menu: ["search", "home"] })).toBe("search");
});

test("the order loaded for a reader is the one their device holds, else the server's default", async () => {
  const { data, fake } = fakeData({ navigation: dividedAfter("search", "home") });
  const id = fake.accountId("yuki");

  expect(firstNavigationPlace(await loadNavigationOrder(data))).toBe("search");
  keepNavigationOrder(id, dividedAfter("notifications", "home"));
  const loaded = await loadNavigationOrder(data);
  expect(loaded.bar).toEqual(["notifications", "home"]);
  expect(firstNavigationPlace(loaded)).toBe("notifications");
});
