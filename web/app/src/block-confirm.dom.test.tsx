// SPDX-License-Identifier: AGPL-3.0-only

// The confirmation of a block, from each place that offers one (a profile, a post's menu, a report), on the fake API
// (ADR-0161 §18, #4266): for an account of this server it says beforehand that the two leave each other's upcoming
// events; for one of another server, which has no part in them, it does not. Cancel blocks nobody, Block does, and a
// block the server fails is said and can be tried again. Blocking an event's organizer from the event's own report
// takes the event from the reader, while the report still says what was done.

import { expect, test } from "bun:test";
import { scenario, type FakeOptions } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { feedOf, openMore } from "./test/posts";
import { fakeApp } from "./test/server";

const ofEvents = {
  en: "You leave their upcoming events, and they leave yours.",
  ja: "あなたは相手のこれからのイベントから外れ、相手はあなたのイベントから外れます。",
} as const;

/** `text` without the marks that isolate a name's direction. */
const plain = (text: string) =>
  text.replaceAll(String.fromCodePoint(0x2068), "").replaceAll(String.fromCodePoint(0x2069), "");

/** The confirmation that asks whether to block `handle`, once it is open. */
const asking = async (handle: string) =>
  within(await screen.findByRole("alertdialog", { name: (name) => plain(name) === `Block ${handle}?` }));

/** The sentences of a confirmation. */
const sentences = (dialog: Awaited<ReturnType<typeof asking>>) =>
  dialog.getAllByRole("paragraph").map((p) => plain(words(p)));

/** The card of the profile of `name`. */
const card = async (name: string) => within(await screen.findByRole("region", { name }));

/** Chooses Block… of the menu of the profile of `name`. */
async function blockFromProfile(app: TestApp, name: string) {
  await app.user.click(await (await card(name)).findByRole("button", { name: "More" }));
  await app.user.click(
    within(await screen.findByRole("menu", { name: "More" })).getByRole("menuitem", { name: "Block…" }),
  );
}

const noDialog = () =>
  waitFor(() => {
    if (screen.queryAllByRole("alertdialog").length > 0) throw new Error("test: the confirmation is still open");
  });

/** A home that shows one post of sam's and one of an account of another server, boosted by sam. */
const home: FakeOptions = {
  seed: {
    people: scenario.people,
    follows: [{ follower: "yuki", followee: "sam" }],
    posts: [
      { key: "loaf", author: "sam", text: "The first loaf.", visibility: "public", language: "en" },
      { key: "film", author: "sora@photos.example", text: "The first roll.", visibility: "public", language: "en" },
    ],
    interactions: [{ kind: "boost", by: "sam", post: "film" }],
  },
};

test.each([
  ["this server", "sam", "Sam Rivera", true],
  ["another server", "kobo@bread.example", "Bakery Kobo", false],
] as const)(
  "from the profile of an account of %s, the confirmation tells of the events as they are answered",
  async (_, acct, name, told) => {
    const app = await renderApp(`/@${acct}`);
    await blockFromProfile(app, name);
    expect(sentences(await asking(`@${acct}`)).includes(ofEvents.en)).toBe(told);
  },
);

test.each([
  ["this server", "sam", "Sam Rivera", "The first loaf.", true],
  ["another server", "sora@photos.example", "Sora そら", "The first roll.", false],
] as const)(
  "from the menu of a post of an account of %s, the confirmation tells of the events as they are answered",
  async (_, acct, name, text, told) => {
    const app = await renderApp("/", home);
    const [post] = (await within(await feedOf("Home timeline")).findAllByRole("article", { name })).filter((article) =>
      words(article).includes(text),
    );
    if (post === undefined) throw new Error(`test: the home timeline shows no post of ${name}`);
    const menu = await openMore(app, post);
    await app.user.click(within(menu).getByRole("menuitem", { name: /^Block.*…$/ }));
    expect(sentences(await asking(`@${acct}`)).includes(ofEvents.en)).toBe(told);
  },
);

test("in Japanese the confirmation tells of the events in Japanese", async () => {
  const app = await renderApp("/@sam", {
    locale: "ja",
    preferences: { locale: "ja", locale_follows_browser: false },
  });
  await app.user.click(await (await card("Sam Rivera")).findByRole("button", { name: "その他" }));
  await app.user.click(
    within(await screen.findByRole("menu", { name: "その他" })).getByRole("menuitem", { name: /^ブロック/ }),
  );
  const dialog = within(await screen.findByRole("alertdialog"));
  expect(sentences(dialog)).toContain(ofEvents.ja);
});

test("Cancel closes the confirmation and blocks nobody", async () => {
  const app = await renderApp("/@sam");
  const block = app.fake.script("POST /accounts/{id}/block");
  await blockFromProfile(app, "Sam Rivera");
  await app.user.click((await asking("@sam")).getByRole("button", { name: "Cancel" }));
  await noDialog();
  expect(block.seen).toHaveLength(0);
  expect((await card("Sam Rivera")).queryAllByRole("button", { name: "Unblock" })).toHaveLength(0);
});

test("Block blocks the account and takes the reader from its upcoming events", async () => {
  const on = fakeApp();
  expect(on.fake.events.shown("book-swap")?.viewer.answer).toBe("going");
  const app = await renderApp("/@mio", { on });
  await blockFromProfile(app, "Mio 澪");
  await app.user.click((await asking("@mio")).getByRole("button", { name: "Block" }));
  await noDialog();
  await (await card("Mio 澪")).findByRole("button", { name: "Unblock" });
  expect(app.fake.events.shown("book-swap")).toBeUndefined();
  // The answer does not come back with the end of the block.
  await app.user.click((await card("Mio 澪")).getByRole("button", { name: "Unblock" }));
  await waitFor(() => {
    if (app.fake.events.shown("book-swap") === undefined) throw new Error("test: the block has not ended");
  });
  expect(app.fake.events.shown("book-swap")?.viewer.answer).toBeUndefined();
});

test("a block the server fails is said, blocks nobody, and Try again blocks", async () => {
  const app = await renderApp("/@mio");
  app.fake.script("POST /accounts/{id}/block", { fail: 500, times: 1 });
  await blockFromProfile(app, "Mio 澪");
  await app.user.click((await asking("@mio")).getByRole("button", { name: "Block" }));
  const again = await screen.findByRole("button", { name: "Try again" });
  expect((await card("Mio 澪")).queryAllByRole("button", { name: "Unblock" })).toHaveLength(0);
  expect(app.fake.events.shown("book-swap")?.viewer.answer).toBe("going");
  await app.user.click(again);
  await (await card("Mio 澪")).findByRole("button", { name: "Unblock" });
});

/** Reports the event of the page as spam, and gives the panel that says the report was sent. */
async function reportedEvent(app: TestApp) {
  await app.user.click(await main().findByRole("button", { name: "More" }));
  await app.user.click(
    within(await screen.findByRole("menu", { name: "More" })).getByRole("menuitem", { name: "Report the event…" }),
  );
  const panel = within(await screen.findByRole("dialog", { name: /^Report the event / }));
  await app.user.click(panel.getByRole("radio", { name: /^Spam/ }));
  await app.user.click(panel.getByRole("button", { name: "Send report" }));
  return within(await screen.findByRole("dialog", { name: "Report sent" }));
}

test("blocking the organizer from the event's own report takes the event away, and the report still says what was done", async () => {
  const on = fakeApp();
  const app = await renderApp(`/events/${on.fake.events.id("book-swap")}`, { on });
  const sent = await reportedEvent(app);
  await app.user.click(sent.getByRole("button", { name: /^Block .*@mio.*…$/ }));
  const dialog = await asking("@mio");
  expect(sentences(dialog)).toContain(ofEvents.en);
  await app.user.click(dialog.getByRole("button", { name: "Block" }));

  // The event is no longer the reader's to see: the page behind the panel says so.
  await waitFor(() => {
    const page = words(screen.getByRole("main", { hidden: true }));
    if (!page.includes("This event does not exist, or you cannot see it."))
      throw new Error(`test: the page says ${page}`);
  });
  const still = within(screen.getByRole("dialog", { name: "Report sent" }));
  expect(still.getByText((text) => plain(text) === "You blocked @mio.")).toBeDefined();
  await app.user.click(still.getByRole("button", { name: "Done" }));
  await waitFor(() => {
    if (screen.queryAllByRole("dialog").length > 0) throw new Error("test: the report is still open");
  });
});
