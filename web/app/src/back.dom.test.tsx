// SPDX-License-Identifier: AGPL-3.0-only

// A screen's own Back (#3662) moves as the browser's Back does: it pops to the screen's parent and leaves no entry
// behind it, so that the browser's Back afterwards goes on to what came before and never returns to the screen left.
// Opened directly, with nothing behind it in the history, the screen's Back still lands on its parent, as a pop. A
// conversation's Back is named by the place it leads to (Direct messages), a settings entry's by the menu (Settings).

import { expect, test } from "bun:test";
import { within } from "@testing-library/react";
import { main, renderApp, type Move, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

/** A screen that shows little, to start from: the moves under test come after it. */
const light = "/lists";

/** The list of the reader's conversations. */
const list = () => main().findByRole("feed", { name: "Direct messages" });
/** The messages of the conversation with Sam, on its screen; the names in its name are isolated from the words around. */
const messages = () => main().findByRole("feed", { name: /^Direct messages with ⁨?Sam Rivera⁩?$/ });
/** The settings' menu, as the screen at /settings shows it. */
const menu = () => main().findByRole("navigation", { name: "Settings" });
/** The entry Display and posting, once its screen is drawn. */
const display = () => main().findByRole("combobox", { name: "Display language" });

/**
 * Presses the screen's own way back, the button named `name`, and returns how the app moved once it is at `parent`:
 * each navigation the press made, in their order.
 */
async function pressBack(app: TestApp, name: string, parent: string): Promise<readonly Move[]> {
  const before = app.moves().length;
  await app.user.click(main().getByRole("button", { name }));
  await app.arrived(parent);
  return app.moves().slice(before);
}

test("a conversation's Back pops to the list, and the browser's Back then leaves the list for the screen before it", async () => {
  const app = await renderApp(light);
  await app.navigate("/conversations");
  await app.user.click(
    within(await within(await list()).findByRole("article", { name: "Sam Rivera" })).getByRole("time"),
  );
  await messages();
  expect(app.path()).toMatch(/^\/conversations\/[^/]+$/);

  expect(await pressBack(app, "Direct messages", "/conversations")).toEqual(["pop"]);
  await list();

  await app.back();
  expect(app.path()).toBe(light);
});

test("a conversation opened by its address goes back to the list as a pop, and the browser's Back does not return to it", async () => {
  const on = fakeApp();
  const at = on.fake.conversationPath(1);
  const app = await renderApp(at, { on });
  await messages();

  expect(await pressBack(app, "Direct messages", "/conversations")).toEqual(["pop"]);
  await list();

  await app.back();
  expect(app.path()).toBe("/conversations");
  expect(await list()).toBeDefined();
});

test("a settings entry's Back pops to the menu, and the browser's Back then leaves the menu for the screen before it", async () => {
  const app = await renderApp(light);
  await app.navigate("/settings");
  await app.user.click(within(await menu()).getByRole("link", { name: /^Display and posting/ }));
  await display();
  expect(app.path()).toBe("/settings/display");

  expect(await pressBack(app, "Settings", "/settings")).toEqual(["pop"]);
  await menu();

  await app.back();
  expect(app.path()).toBe(light);
});

test("a settings entry opened by its address goes back to the menu as a pop, and the browser's Back does not return to it", async () => {
  const app = await renderApp("/settings/display");
  await display();

  expect(await pressBack(app, "Settings", "/settings")).toEqual(["pop"]);
  await menu();

  await app.back();
  expect(app.path()).toBe("/settings");
  expect(await menu()).toBeDefined();
});
