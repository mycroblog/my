// SPDX-License-Identifier: AGPL-3.0-only

// Share of an event (#4055), on the fake API: the event's More holds Share first, for every reader and for the
// organizer of a cancelled event alone, and hands the event's page here and its title to the device's share sheet, or
// copies the page's address where there is no sheet and says so.

import { expect, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words } from "./test/app";
import { fakeApp } from "./test/server";
import { device } from "./test/share";

/** Renders the app at the page of the fake's event of `key`, once its heading shows. */
async function atEvent(key: string) {
  const on = fakeApp();
  const id = on.fake.events.id(key);
  const title = on.fake.events.shown(key)?.title ?? key;
  const app = await renderApp(`/events/${id}`, { on });
  await main().findByRole("heading", { name: title, level: 2 });
  return { app, id, title };
}

/** Opens the event's More and returns its menu. */
async function more(app: Awaited<ReturnType<typeof atEvent>>["app"]) {
  await app.user.click(main().getByRole("button", { name: "More" }));
  return screen.findByRole("menu", { name: "More" });
}

/** The names of the items of `menu`, in their order. */
const itemsOf = (menu: HTMLElement) =>
  within(menu)
    .getAllByRole("menuitem")
    .map((item) => words(item));

/** The event's page on this server, whole. */
const eventPage = (id: string) => new URL(`/events/${id}`, document.URL).href;

/** Waits until the page says `sentence` in one of its live regions. */
const says = (sentence: string) =>
  waitFor(() => {
    const said = screen.queryAllByRole("status").map((s) => words(s));
    if (!said.includes(sentence)) throw new Error(`test: the live regions say ${JSON.stringify(said)}`);
  });

test("a reader's More holds Share first, which opens the share sheet with the event's page here and its title", async () => {
  const { app, id, title } = await atEvent("book-swap");
  const seen = device({ sheet: "shared" });

  const menu = await more(app);
  expect(itemsOf(menu)[0]).toBe("Share");
  await app.user.click(within(menu).getByRole("menuitem", { name: "Share" }));

  await waitFor(() => {
    if (seen.sheet.length === 0) throw new Error("test: the share sheet did not open");
  });
  expect(seen.sheet).toEqual([{ url: eventPage(id), title }]);
  expect(seen.copied).toEqual([]);
});

test("the organizer's More holds Share first too", async () => {
  const { app } = await atEvent("photo-walk");
  const menu = await more(app);
  expect(itemsOf(menu)[0]).toBe("Share");
  expect(itemsOf(menu)).toContain("Cancel the event…");
});

test("the organizer of an event they cancelled is left a More that holds Share alone", async () => {
  const { app } = await atEvent("photo-walk");
  await app.user.click(within(await more(app)).getByRole("menuitem", { name: "Cancel the event…" }));
  const dialog = await screen.findByRole("dialog", { name: "Cancel the event?" });
  await app.user.click(within(dialog).getByRole("button", { name: "Cancel the event" }));
  await says("You cancelled the event.");
  await waitFor(() => {
    if (screen.queryAllByRole("dialog").length > 0) throw new Error("test: the dialog is still open");
  });

  expect(itemsOf(await more(app))).toEqual(["Share"]);
});

test("with no share sheet, Share copies the event's page and says so; a refused copy says it failed", async () => {
  const { app, id } = await atEvent("book-swap");
  const seen = device({ clipboard: "copies" });

  await app.user.click(within(await more(app)).getByRole("menuitem", { name: "Share" }));

  await says("Link copied");
  expect(seen.copied).toEqual([eventPage(id)]);

  device({ clipboard: "refuses" });
  await app.user.click(within(await more(app)).getByRole("menuitem", { name: "Share" }));
  await says("The link could not be copied.");
});
