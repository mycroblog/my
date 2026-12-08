// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { rightsOf, shownNavigationOrder, supportersPageShows, type Instance, type Rights } from "@my/app-data";
import { instanceOf } from "../test/server";
import { composesAt, firstPlaceHref, isPlaceAt, navigationFor, navigationPaths, phoneTabs, type Place } from "./places";

const hrefs = (places: readonly Place[]) => places.map((p) => p.href);
const none: Rights = rightsOf([]);
const staff: Rights = rightsOf(["manage_reports", "manage_settings", "manage_finance"]);

/** The navigation of a reader signed in or not without an order of their own: the server's default. */
const navigationOf = (instance: Instance, signedIn = true, rights = none) =>
  navigationFor(shownNavigationOrder(undefined, instance, signedIn), rights);

test("the server's default puts Home, Local, Federated, Notifications and Search first, and the rest after", async () => {
  const { bar, menu, rights } = navigationOf(await instanceOf());
  expect(hrefs(bar.slice(0, phoneTabs))).toEqual(["/home", "/local", "/public", "/notifications", "/search"]);
  expect(hrefs(bar.slice(phoneTabs))).toEqual(["/conversations", "/profile", "/bookmarks", "/favourites", "/settings"]);
  expect(hrefs(menu)).toEqual(["/lists", "/announcements", "/voice", "/events", "/about/costs"]);
  expect(rights).toEqual([]);
});

test("Notifications and Direct messages carry the unread counts and Moderation the unhandled count", async () => {
  const { bar, rights } = navigationOf(await instanceOf(), true, staff);
  expect(bar.filter((p) => p.count !== undefined).map((p) => p.href)).toEqual(["/notifications", "/conversations"]);
  expect(rights.find((p) => p.href === "/moderation")?.count).toBe("moderation");
});

test("the timelines that GET /instance turns off are left out of the navigation", async () => {
  const off = await instanceOf({ timelines: { local: "off", federated: "everyone" } });
  expect(hrefs(navigationOf(off).bar.slice(0, 4))).toEqual(["/home", "/public", "/notifications", "/search"]);
  const one = await instanceOf({ singleUser: true });
  expect(hrefs(navigationOf(one).bar)).not.toContain("/local");
  expect(hrefs(navigationOf(one, false).bar)).toEqual(["/search"]);
});

test("a visitor has the timelines offered to everyone and Search", async () => {
  const open = await instanceOf({ timelines: { local: "everyone", federated: "signed_in" } });
  const { bar, menu } = navigationOf(open, false);
  expect(hrefs([...bar, ...menu])).toEqual(["/local", "/search"]);
});

test("Moderation, Admin and Finance are each for those with its rights", async () => {
  const i = await instanceOf();
  expect(hrefs(navigationOf(i, true, staff).rights)).toEqual(["/moderation", "/admin", "/finance"]);
  expect(hrefs(navigationOf(i, true, rightsOf(["manage_reports"])).rights)).toEqual(["/moderation"]);
  expect(hrefs(navigationOf(i, true, rightsOf(["view_finance"])).rights)).toEqual(["/finance"]);
});

test("the rights come from the permissions' areas of ADR-0058 §4: moderation, server administration, finance", () => {
  const moderation = ["manage_reports", "manage_accounts", "manage_domains", "manage_invites", "view_audit"] as const;
  expect(Object.fromEntries(moderation.map((p) => [p, rightsOf([p])]))).toEqual(
    Object.fromEntries(moderation.map((p) => [p, { moderation: true, admin: false, finance: false }])),
  );
  const admin = ["manage_settings", "manage_rules", "manage_roles", "manage_jobs", "manage_announcements"] as const;
  expect(Object.fromEntries(admin.map((p) => [p, rightsOf([p])]))).toEqual(
    Object.fromEntries(admin.map((p) => [p, { moderation: false, admin: true, finance: false }])),
  );
  expect(rightsOf(["view_finance"])).toEqual({ moderation: false, admin: false, finance: true });
  expect(rightsOf(["manage_finance"]).finance).toBe(true);
  // Member permissions open no staff place.
  expect(rightsOf(["create_custom_emojis", "start_voice_rooms", "create_invites"])).toEqual(none);
  expect(none).toEqual({ moderation: false, admin: false, finance: false });
});

test("the menu leaves out the voice rooms while off, the funding without a meter, and shows the supporters' page with something", async () => {
  expect(hrefs(navigationOf(await instanceOf({ voiceOff: true })).menu)).not.toContain("/voice");
  const noMeter = await instanceOf();
  Reflect.deleteProperty(noMeter, "funding_meter");
  expect(hrefs(navigationOf(noMeter).menu)).not.toContain("/about/costs");
  const supporting = await instanceOf({ supporters: {} });
  expect(hrefs(navigationOf(supporting).menu)).toContain("/about/supporters");
  expect(supportersPageShows(supporting)).toBe(true);
  expect(supportersPageShows(await instanceOf({ supporters: { program: false, tips: {} } }))).toBe(true);
});

test("/ leads to the first place of the order", async () => {
  const i = await instanceOf();
  expect(firstPlaceHref(shownNavigationOrder(undefined, i, true))).toBe("/home");
  expect(firstPlaceHref(shownNavigationOrder({ bar: ["notifications", "home"], menu: [] }, i, true))).toBe(
    "/notifications",
  );
});

test("moving between any two places of the navigation is a navigation between its items", async () => {
  const { bar, menu, rights } = navigationOf(await instanceOf(), true, staff);
  for (const href of hrefs([...bar, ...menu, ...rights])) expect(navigationPaths).toContain(href);
  expect(navigationPaths).not.toContain("/@yuki");
});

test("Settings is where the reader is at /settings and at every address under it, and Home at its address alone", async () => {
  const { bar } = navigationOf(await instanceOf());
  const place = (href: string) => {
    const found = bar.find((p) => p.href === href);
    if (found === undefined) throw new Error(`test: the navigation has no place at ${href}`);
    return found;
  };

  for (const at of ["/settings", "/settings/display", "/settings/nothing"])
    expect([at, isPlaceAt(place("/settings"), at)]).toEqual([at, true]);
  for (const at of ["/", "/settingsx", "/lists", "/bookmarks"])
    expect([at, isPlaceAt(place("/settings"), at)]).toEqual([at, false]);
  expect(isPlaceAt(place("/home"), "/home")).toBe(true);
  for (const at of ["/", "/home/x", "/notifications"]) expect([at, isPlaceAt(place("/home"), at)]).toEqual([at, false]);
});

test("the new post floats on the timelines and profiles alone", () => {
  for (const at of ["/home", "/local", "/public", "/profile", "/@yuki", "/@sam@remote.test"])
    expect(composesAt(at)).toBe(true);
  for (const at of ["/notifications", "/search", "/settings", "/bookmarks", "/announcements"])
    expect(composesAt(at)).toBe(false);
});
