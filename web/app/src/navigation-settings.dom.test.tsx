// SPDX-License-Identifier: AGPL-3.0-only

// The settings that order the navigation (#3913): a reader's order at /settings/display/navigation, kept on the device
// at each change, and the server's default in the general page of Server settings, saved with the page. Each list
// holds the places and the divider "From here, in the menu"; a row moves by its Move up and Move down buttons, pressed
// with the mouse or the keyboard, and by its handle, which the keyboard drags here (Enter, the arrows, Enter). A drag
// with the mouse needs the rows' boxes, which no simulation lays out: web/e2e/catalog/specs/browser/nav-order.spec.ts.
// The navigation's own rules (the divider, five tabs at most, the places a server turns off) are
// navigation-order.dom.test.tsx's.

import { expect, onTestFinished, test } from "bun:test";
import {
  keepNavigationOrder,
  keptNavigationOrder,
  navigationPlaces,
  type NavigationOrder,
  type NavigationPlace,
} from "@my/app-data";
import type { FakeOptions } from "@my/e2e/fake";
import { act, screen, waitFor, within } from "@testing-library/react";
import { placeOf } from "./shell/places";
import { main, renderApp, words, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";
import { onAPhone, rail, tabBar } from "./test/viewport";

const at = "/settings/display/navigation";
const title = "Order of the navigation";
const divider = "From here, in the menu";

/** The server's default order as the fake starts, and the built-in order of the server: ten places, then the menu. */
const builtIn =
  "home,local,federated,notifications,search,direct_messages,profile,bookmarks,favourites,settings,menu,lists,announcements,voice_rooms,events,supporters,funding";

/** The names of the rows of the built-in order, the divider among them. */
const builtInRows = [
  "Home",
  "Local",
  "Federated",
  "Notifications",
  "Search",
  "Direct messages",
  "Profile",
  "Bookmarks",
  "Favourites",
  "Settings",
  divider,
  "Lists",
  "Announcements",
  "Voice chat rooms",
  "Events",
  "Supporters",
  "Funding",
];

/** The built-in order's rows without the places the fake's server does not offer by default (no supporter program). */
const offeredRows = builtInRows.filter((row) => row !== "Supporters");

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
const placesIn = (part: HTMLElement) =>
  within(part)
    .queryAllByRole("link")
    .map((a) => a.getAttribute("href") ?? "")
    .filter((href) => sortable.has(href));

/**
 * The app at `to` as yuki, whose device holds `order` (none when undefined), on a server of `options`; the device
 * forgets the order when the test ends.
 */
async function withOrder(to: string, order: NavigationOrder | undefined, options: FakeOptions = {}) {
  const on = fakeApp(options);
  const id = on.fake.accountId("yuki");
  keepNavigationOrder(id, order ?? null);
  onTestFinished(() => {
    keepNavigationOrder(id, null);
  });
  const app = await renderApp(to, { on });
  await main().findByRole("grid", { name: title });
  return { app, id };
}

/** The list of the screen named `name`. */
const list = (name: string = title) => main().getByRole("grid", { name });

/** The names of the rows of `grid`, in their order. */
const rowsOf = (grid: HTMLElement) =>
  within(grid)
    .getAllByRole("row")
    .map((row) => row.getAttribute("aria-label") ?? "");

/** Presses the button `button` of the row `row` of `grid` with the mouse. */
const press = (app: TestApp, grid: HTMLElement, row: string, button: "Move up" | "Move down") =>
  app.user.click(within(within(grid).getByRole("row", { name: row })).getByRole("button", { name: button }));

/** Waits until a status of the page says `sentence`. */
const says = (sentence: string) =>
  waitFor(() => {
    if (!screen.queryAllByRole("status").some((status) => words(status) === sentence))
      throw new Error(`test: no status says ${JSON.stringify(sentence)}`);
  });

/** What has the focus, as words: its tag, then its name. */
const focused = () => {
  const element = document.activeElement;
  if (element === null) return "nothing";
  return `${element.tagName.toLowerCase()}: ${element.getAttribute("aria-label") ?? words(element)}`;
};

/** Puts the focus on the screen's title, from where a keyboard reader goes on with Tab. */
async function fromTheTitle() {
  const heading = main().getByRole("heading", { level: 1, name: title });
  await act(async () => {
    heading.focus();
    await Promise.resolve();
  });
}

// The reader's order.

test("Display and posting's Navigation leads to the order of the navigation, whose Back goes back to Display and posting", async () => {
  const app = await renderApp("/settings/display", {});
  const section = await main().findByRole("list", { name: "Navigation" });

  await app.user.click(within(section).getByRole("link", { name: new RegExp(`^${title}`) }));

  await main().findByRole("grid", { name: title });
  expect(app.path()).toBe(at);
  expect(main().getByRole("heading", { level: 1, name: title })).toBeDefined();
  expect(main().getByRole("heading", { name: "Places" })).toBeDefined();
  expect(words(main().getByRole("region", { name: "Places" }))).toContain(
    "Drag a place by its handle, or move it with its arrow buttons. The navigation follows at once.",
  );

  await app.user.click(main().getByRole("button", { name: "Display and posting" }));
  await main().findByRole("heading", { level: 1, name: "Display and posting" });
  expect(app.path()).toBe("/settings/display");
});

test("the reader's list holds the places the server offers and the divider, in the order the navigation shows", async () => {
  await withOrder(at, undefined, { voiceOff: true });

  expect(rowsOf(list())).toEqual(offeredRows.filter((row) => row !== "Voice chat rooms"));
});

test("a place moved down with the mouse is kept on the device at once, the navigation follows, and the screen says Saved", async () => {
  const { app, id } = await withOrder(at, undefined);

  await press(app, list(), "Notifications", "Move down");

  expect(rowsOf(list()).slice(0, 5)).toEqual(["Home", "Local", "Federated", "Search", "Notifications"]);
  expect(keptNavigationOrder(id)?.bar.slice(0, 5)).toEqual(["home", "local", "federated", "search", "notifications"]);
  await waitFor(() => {
    expect(placesIn(rail()).slice(0, 5)).toEqual(hrefsOf("home", "local", "federated", "search", "notifications"));
  });
  await says("Saved");
});

test("the divider moved up with the mouse puts the place it passes in the menu, and a phone's tab bar follows", async () => {
  onAPhone();
  const { app, id } = await withOrder(at, dividedAfter("home", "notifications", "search"));
  expect(placesIn(tabBar())).toEqual(hrefsOf("home", "notifications", "search"));

  await press(app, list(), divider, "Move up");

  expect(rowsOf(list()).slice(0, 3)).toEqual(["Home", "Notifications", divider]);
  expect(keptNavigationOrder(id)?.bar).toEqual(["home", "notifications"]);
  await waitFor(() => {
    expect(placesIn(tabBar())).toEqual(hrefsOf("home", "notifications"));
  });
  expect(placesIn(rail())).toEqual(hrefsOf("home", "notifications"));
});

test("with the keyboard alone, a place moves by its Move down button, and the navigation follows", async () => {
  const { app, id } = await withOrder(at, undefined);
  await fromTheTitle();

  // Into the list, down to Notifications, along its row to Move down.
  await app.user.tab();
  await app.user.tab();
  expect(focused()).toBe("div: Home");
  await app.user.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}{ArrowRight}{ArrowRight}{ArrowRight}");
  expect(focused()).toBe("button: Move down");
  await app.user.keyboard("{Enter}");

  expect(rowsOf(list()).slice(3, 5)).toEqual(["Search", "Notifications"]);
  expect(keptNavigationOrder(id)?.bar.slice(3, 5)).toEqual(["search", "notifications"]);
  await waitFor(() => {
    expect(placesIn(rail()).slice(3, 5)).toEqual(hrefsOf("search", "notifications"));
  });
  // The focus stays on the button pressed, which a reader presses again.
  expect(focused()).toBe("button: Move down");
});

test("with the keyboard alone, the divider moves up by its Move up button, and the place it passes leaves the rail", async () => {
  const { app, id } = await withOrder(at, dividedAfter("home", "notifications", "search"));
  await fromTheTitle();

  await app.user.tab();
  await app.user.tab();
  await app.user.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}");
  expect(focused()).toBe(`div: ${divider}`);
  // Along its row past its handle to Move up.
  await app.user.keyboard("{ArrowRight}{ArrowRight}");
  expect(focused()).toBe("button: Move up");
  await app.user.keyboard("{Enter}");

  expect(rowsOf(list()).slice(0, 3)).toEqual(["Home", "Notifications", divider]);
  expect(keptNavigationOrder(id)?.bar).toEqual(["home", "notifications"]);
  await waitFor(() => {
    expect(placesIn(rail())).toEqual(hrefsOf("home", "notifications"));
  });
});

test("with the keyboard alone, a place dragged by its handle (Enter, the arrows, Enter) lands where it is dropped", async () => {
  const { app, id } = await withOrder(at, undefined);
  await fromTheTitle();

  await app.user.tab();
  await app.user.tab();
  await app.user.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}{ArrowRight}");
  expect(focused()).toBe("button: Drag Notifications");
  // Each arrow passes one row; Enter drops between Profile and Bookmarks.
  await app.user.keyboard("{Enter}{ArrowDown}{ArrowDown}{ArrowDown}{Enter}");

  expect(rowsOf(list()).slice(3, 7)).toEqual(["Search", "Direct messages", "Profile", "Notifications"]);
  expect(keptNavigationOrder(id)?.bar.slice(3, 7)).toEqual(["search", "direct_messages", "profile", "notifications"]);
  await waitFor(() => {
    expect(placesIn(rail()).slice(3, 7)).toEqual(hrefsOf("search", "direct_messages", "profile", "notifications"));
  });
  expect(
    screen
      .getAllByRole("status")
      .map((status) => words(status))
      .join(" "),
  ).toContain("Notifications: 7 of 16");
});

test("Reset to the server's default shows only while the device keeps an order: not before a change, and after one", async () => {
  const { app } = await withOrder(at, undefined);
  const reset = () => main().queryAllByRole("button", { name: "Reset to the server's default" });
  expect(reset()).toHaveLength(0);

  await press(app, list(), "Home", "Move down");

  expect(reset()).toHaveLength(1);
});

test("Reset to the server's default forgets the device's order, the navigation follows the default, Saved shows, and the focus is on the title", async () => {
  const { app, id } = await withOrder(at, dividedAfter("notifications", "home"), {
    navigation: dividedAfter("search", "home", "lists"),
  });
  expect(placesIn(rail())).toEqual(hrefsOf("notifications", "home"));

  await app.user.click(main().getByRole("button", { name: "Reset to the server's default" }));

  expect(keptNavigationOrder(id)).toBeUndefined();
  await waitFor(() => {
    expect(placesIn(rail())).toEqual(hrefsOf("search", "home", "lists"));
  });
  expect(rowsOf(list()).slice(0, 4)).toEqual(["Search", "Home", "Lists", divider]);
  await says("Saved");
  // The title the screen shows (its first heading is for assistive technology alone, as on every settings screen).
  expect(
    main()
      .getAllByRole("heading", { name: title })
      .some((heading) => heading === document.activeElement),
  ).toBe(true);
  expect(main().queryAllByRole("button", { name: "Reset to the server's default" })).toHaveLength(0);
});

// The server's default.

/** The general page of Server settings as hana, the scenario's administrator, once its form is drawn. */
async function atDefault(options: FakeOptions = {}) {
  const app = await renderApp("/admin/settings/general", { viewer: "hana", ...options });
  await main().findByRole("grid", { name: "Default order of the navigation" });
  await waitFor(() => {
    if (app.data.queryClient.isFetching() > 0) throw new Error("test: the screen's reads are on their way");
  });
  return app;
}

/** The default's list. */
const defaultList = () => list("Default order of the navigation");

/** The value of the server's default order as the fake holds it now, read as a client does. */
async function heldDefault(app: TestApp) {
  const { data } = await app.data.api.GET("/admin/settings");
  return data?.items.find((setting) => setting.key === "navigation_order")?.value;
}

/** Presses the page's Save, and waits until the server holds `order`. */
async function saveAs(app: TestApp, order: string) {
  await app.user.click(main().getByRole("button", { name: "Save" }));
  await waitFor(async () => {
    expect(await heldDefault(app)).toBe(order);
  });
}

test("the default's list holds every place, those the server turns off too, and the divider, in the server's order", async () => {
  await atDefault({ voiceOff: true });

  expect(rowsOf(defaultList())).toEqual(builtInRows);
});

test("an administrator moves a place and the divider of the default, and the page's Save sends the order", async () => {
  const app = await atDefault();

  await press(app, defaultList(), "Notifications", "Move up");
  await press(app, defaultList(), divider, "Move up");

  expect(rowsOf(defaultList()).slice(0, 11)).toEqual([
    "Home",
    "Local",
    "Notifications",
    "Federated",
    "Search",
    "Direct messages",
    "Profile",
    "Bookmarks",
    "Favourites",
    divider,
    "Settings",
  ]);
  await saveAs(
    app,
    "home,local,notifications,federated,search,direct_messages,profile,bookmarks,favourites,menu,settings,lists,announcements,voice_rooms,events,supporters,funding",
  );
});

test("an administrator moves a place of the default with the keyboard alone", async () => {
  const app = await atDefault();
  // The list's first row, where Tab enters the list.
  const first = within(defaultList()).getByRole("row", { name: "Home" });
  await act(async () => {
    first.focus();
    await Promise.resolve();
  });

  // Down to Notifications, along its row to Move up, then Enter.
  await app.user.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}{ArrowRight}{ArrowRight}");
  expect(focused()).toBe("button: Move up");
  await app.user.keyboard("{Enter}");

  expect(rowsOf(defaultList()).slice(0, 4)).toEqual(["Home", "Local", "Notifications", "Federated"]);
  await saveAs(app, builtIn.replace("federated,notifications", "notifications,federated"));
});

test("Reset to the built-in order puts the default's list back, and the page's Save sends the built-in order", async () => {
  const app = await atDefault();
  await press(app, defaultList(), "Home", "Move down");
  await saveAs(app, builtIn.replace("home,local", "local,home"));
  expect(rowsOf(defaultList()).slice(0, 2)).toEqual(["Local", "Home"]);

  await app.user.click(main().getByRole("button", { name: "Reset to the built-in order" }));

  expect(rowsOf(defaultList())).toEqual(builtInRows);
  await saveAs(app, builtIn);
});

test("Reset to the built-in order is offered while the default is the built-in order too", async () => {
  await atDefault();

  expect(main().getAllByRole("button", { name: "Reset to the built-in order" })).toHaveLength(1);
});
