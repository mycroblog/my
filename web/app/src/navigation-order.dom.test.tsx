// SPDX-License-Identifier: AGPL-3.0-only

// The navigation follows the reader's order (#3912): the places before the divider are the rail's and the sidebar's
// links, and on a phone the tab bar's, five at most, then Menu, which holds the rest. The order is kept per account on
// the device, else the server's default applies. Home is at /home, and / leads a signed-in reader to the first place
// of their order (#3914). No simulation lays a page out: the rail and the tab bar both render (test/viewport.ts), and
// which of them a width shows is the browser's.

import { expect, onTestFinished, test } from "bun:test";
import {
  keepNavigationOrder,
  keptNavigationOrder,
  navigationPlaces,
  type NavigationOrder,
  type NavigationPlace,
} from "@my/app-data";
import type { FakeOptions } from "@my/e2e/fake";
import { cleanup, screen, within } from "@testing-library/react";
import { placeOf } from "./shell/places";
import { main, renderApp, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";
import { onAPhone, rail, tabBar } from "./test/viewport";

/** An order whose divider is after `bar`: every other place in the menu, in the places' own order. */
const dividedAfter = (...bar: NavigationPlace[]): { bar: NavigationPlace[]; menu: NavigationPlace[] } => ({
  bar,
  menu: navigationPlaces.filter((p) => !bar.includes(p)),
});

/** The addresses of the sortable places. */
const sortable: ReadonlySet<string> = new Set(navigationPlaces.map((p) => placeOf(p).href));

/** The addresses of `places`. */
const hrefsOf = (...places: NavigationPlace[]) => places.map((p) => placeOf(p).href);

/** The addresses the links of `part` lead to, in their order, of the sortable places alone. */
const placesIn = (part: HTMLElement, role: "link" | "menuitem" = "link") =>
  within(part)
    .queryAllByRole(role)
    .map((a) => a.getAttribute("href") ?? "")
    .filter((href) => sortable.has(href));

/** The button of `navigation` that opens the menu, whatever its name says of what is in it. */
const menuButtonOf = (navigation: HTMLElement) => within(navigation).getByRole("button", { name: /^Menu\b/ });

/** Opens the menu from the rail, and returns it once it is open. */
async function openMenu(app: TestApp, from: HTMLElement): Promise<HTMLElement> {
  await app.user.click(menuButtonOf(from));
  return screen.findByRole("menu", { name: "Menu" });
}

/**
 * Renders the app at `at` for yuki, whose device holds `order` (none when undefined), on a server of `options`; the
 * device forgets the order when the test ends.
 */
async function withOrder(at: string, order: NavigationOrder | undefined, options: FakeOptions = {}) {
  const on = fakeApp(options);
  const id = on.fake.accountId("yuki");
  keepNavigationOrder(id, order ?? null);
  onTestFinished(() => {
    keepNavigationOrder(id, null);
  });
  return { app: await renderApp(at, { on }), id };
}

test("with the divider after two places a phone shows two tabs and Menu, and the rail those two and the rest in its menu", async () => {
  onAPhone();
  const order = dividedAfter("notifications", "home");
  const { app } = await withOrder("/lists", order);

  expect(placesIn(tabBar())).toEqual(hrefsOf("notifications", "home"));
  expect(menuButtonOf(tabBar())).toBeDefined();
  expect(placesIn(rail())).toEqual(hrefsOf("notifications", "home"));

  const menu = await openMenu(app, tabBar());
  // The fake's server has no supporter program, whose page it does not offer.
  expect(placesIn(menu, "menuitem")).toEqual(hrefsOf(...order.menu.filter((p) => p !== "supporters")));
});

test("from a tablet's width the rail shows the places before the divider and its menu the rest, in their order", async () => {
  const order = dividedAfter("search", "bookmarks");
  const { app } = await withOrder("/lists", order);

  expect(placesIn(rail())).toEqual(hrefsOf("search", "bookmarks"));
  const menu = await openMenu(app, rail());
  expect(placesIn(menu, "menuitem")).toEqual(hrefsOf(...order.menu.filter((p) => p !== "supporters")));
});

test("a phone shows five tabs at most and Menu, where the rail shows every place before the divider", async () => {
  onAPhone();
  const bar: NavigationPlace[] = ["home", "notifications", "search", "local", "federated", "bookmarks", "lists"];
  const { app } = await withOrder("/lists", dividedAfter(...bar));

  expect(placesIn(tabBar())).toEqual(hrefsOf(...bar.slice(0, 5)));
  expect(placesIn(rail())).toEqual(hrefsOf(...bar));
  const menu = await openMenu(app, tabBar());
  expect(placesIn(menu, "menuitem").slice(0, 2)).toEqual(hrefsOf("bookmarks", "lists"));
});

test("with no order on the device the server's default applies, and the device is given none of its own", async () => {
  onAPhone();
  const { id } = await withOrder("/lists", undefined, { navigation: dividedAfter("search", "home", "lists") });

  expect(placesIn(tabBar())).toEqual(hrefsOf("search", "home", "lists"));
  expect(placesIn(rail())).toEqual(hrefsOf("search", "home", "lists"));
  // Not kept, so that a later change of the default applies to this device too.
  expect(keptNavigationOrder(id)).toBeUndefined();
});

test("a change of the server's default does not change an order the device holds", async () => {
  onAPhone();
  const order = dividedAfter("notifications", "home");
  const { id } = await withOrder("/lists", order, { navigation: dividedAfter("search", "local", "lists") });

  expect(placesIn(tabBar())).toEqual(hrefsOf("notifications", "home"));
  expect(placesIn(rail())).toEqual(hrefsOf("notifications", "home"));
  expect(keptNavigationOrder(id)?.bar).toEqual(order.bar);
});

test("a place the server turns off is neither a tab nor in the menu", async () => {
  onAPhone();
  const { app } = await withOrder("/lists", dividedAfter("home", "voice_rooms", "notifications"), { voiceOff: true });

  expect(placesIn(tabBar())).toEqual(hrefsOf("home", "notifications"));
  expect(placesIn(rail())).toEqual(hrefsOf("home", "notifications"));
  const menu = await openMenu(app, tabBar());
  expect(placesIn(menu, "menuitem")).not.toContain(placeOf("voice_rooms").href);
});

test("a place the server turns on again is at the end of the menu of an order kept while it was off", async () => {
  // The device's order, sorted while the voice rooms were off, holds no place of theirs.
  const kept = dividedAfter("home", "notifications");
  const order = { bar: kept.bar, menu: kept.menu.filter((p) => p !== "voice_rooms") };
  const { app } = await withOrder("/lists", order);

  expect(placesIn(rail())).toEqual(hrefsOf("home", "notifications"));
  const menu = await openMenu(app, rail());
  expect(placesIn(menu, "menuitem")).toEqual(hrefsOf(...order.menu.filter((p) => p !== "supporters"), "voice_rooms"));
});

test("a place the server turned off while the app was open is at the end of the menu once it is turned on again", async () => {
  const order = dividedAfter("home", "voice_rooms", "notifications");
  const { id } = await withOrder("/lists", order, { voiceOff: true });
  expect(placesIn(rail())).toEqual(hrefsOf("home", "notifications"));

  // The app opened again, on the same device, once the server turned the voice rooms on again.
  cleanup();
  const app = await renderApp("/lists", { on: fakeApp() });
  expect(keptNavigationOrder(id)?.bar).not.toContain("voice_rooms");
  expect(placesIn(rail())).toEqual(hrefsOf("home", "notifications"));
  const menu = await openMenu(app, rail());
  expect(placesIn(menu, "menuitem").at(-1)).toBe(placeOf("voice_rooms").href);
});

test("the direct messages' unread count is on their tab while it is one", async () => {
  onAPhone();
  await withOrder("/lists", dividedAfter("home", "direct_messages"));

  const tab = within(tabBar()).getByRole("link", { name: /^Direct messages\s*\d+ unread$/ });
  expect(tab.getAttribute("href")).toBe(placeOf("direct_messages").href);
  expect(within(tabBar()).getByRole("button", { name: /^Menu$/ })).toBeDefined();
});

test("the direct messages' unread count is on Menu where their place is not a tab, and on the rail's link while it is one", async () => {
  onAPhone();
  // Sixth before the divider: a link of the rail, and in the phone's Menu.
  await withOrder("/lists", dividedAfter("home", "notifications", "search", "local", "federated", "direct_messages"));

  expect(within(tabBar()).getByRole("button", { name: /^Menu\s*\d+ unread in direct messages$/ })).toBeDefined();
  expect(within(tabBar()).queryByRole("link", { name: /^Direct messages\b/ })).toBeNull();
  expect(within(rail()).getByRole("link", { name: /^Direct messages\s*\d+ unread$/ })).toBeDefined();
  expect(within(rail()).getByRole("button", { name: /^Menu$/ })).toBeDefined();
});

test("the direct messages' unread count is on the rail's Menu where their place is after the divider", async () => {
  await withOrder("/lists", dividedAfter("home", "notifications"));

  expect(within(rail()).getByRole("button", { name: /^Menu\s*\d+ unread in direct messages$/ })).toBeDefined();
});

test("/home shows the home timeline, marked as the place the reader is at", async () => {
  const { app } = await withOrder("/home", undefined);

  expect(app.path()).toBe("/home");
  expect(await main().findByRole("feed", { name: "Home timeline" })).toBeDefined();
  for (const navigation of [rail(), tabBar()]) {
    const home = within(navigation).getByRole("link", { name: "Home" });
    expect(home.getAttribute("href")).toBe("/home");
    expect(home.getAttribute("aria-current")).toBe("page");
  }
  expect(
    within(rail())
      .getByRole("link", { name: /^Notifications\b/ })
      .getAttribute("aria-current"),
  ).toBeNull();
});

test("a signed-in reader opening / lands at the first place of their order", async () => {
  const { app } = await withOrder("/", dividedAfter("notifications", "home"));

  expect(app.path()).toBe("/notifications");
  expect(await main().findByRole("heading", { level: 1, name: "Notifications" })).toBeDefined();
});

test("a signed-in reader whose device holds no order opening / lands at the server's default first place", async () => {
  const { app } = await withOrder("/", undefined, { navigation: dividedAfter("search", "home") });

  expect(app.path()).toBe("/search");
});

test("/ leads to the first place in place of itself: Back returns to the screen before it, not to /", async () => {
  const { app } = await withOrder("/lists", dividedAfter("notifications", "home"));

  await app.navigate("/");
  expect(app.path()).toBe("/notifications");
  await app.back();
  expect(app.path()).toBe("/lists");
});

test("a visitor's / is the landing page, whatever the server's default puts first", async () => {
  const app = await renderApp("/", {
    visitor: true,
    timelines: { local: "everyone", federated: "everyone" },
    navigation: dividedAfter("local", "search"),
  });

  expect(app.path()).toBe("/");
  expect(screen.getByRole("region", { name: "Account" })).toBeDefined();
  expect(app.left()).toEqual([]);
});
