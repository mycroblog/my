// SPDX-License-Identifier: AGPL-3.0-only

// The share page (/share, #3902) and the intents page (/intent, #3917), which another site, a bookmarklet, an app or a
// remote button of another server opens, usually in a popup. A signed-out reader goes to the sign-in, which comes back
// to the whole address. Signed in, /share reads its raw query, says it looks the post up while it does, and opens the
// composer filled from it, with a line when the post to reply to was not found; once the composer is left, the page
// says how (Posted, Saved, Not posted yet) and offers to close the window, go home, or go back to the post. A window the
// browser does not close says so. /intent?reply= is the share page replying; /intent?follow= looks the account up and
// opens its profile, or says it was not found with a search for it. The page stands outside the app's frame. The
// words come from the catalog (web/app/locales/en/app.json).

import { expect, onTestFinished, test } from "bun:test";
import { fakeOrigin, type FakeApi } from "@my/e2e/fake";
import type { Status } from "@my/app-data";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, type AppOptions, type TestApp } from "./test/app";
import { composerOf, heldBy } from "./test/composer";
import { fakeApp } from "./test/server";

const shared = {
  title: "Walking the old canal path",
  text: "Notes from a morning.",
  url: "https://blog.example/canal",
};
const body = `${shared.title}\n${shared.text}\n${shared.url}`;

/** The address of the share page for `query`. */
const sharePath = (query: Record<string, string>) => `/share?${new URLSearchParams(query).toString()}`;

/** The query of where the app is. */
const queryOf = (app: TestApp) => new URLSearchParams(app.path().split("?")[1] ?? "");

/** The path of where the app is, without its query. */
const pathOf = (app: TestApp) => app.path().split("?")[0];

/** The status of the scenario's post `key` as the reader reads it, asked past the app. */
async function statusOf(fake: FakeApi, key: string): Promise<Status> {
  const answer = await fake.serve(new Request(`${fakeOrigin}/api/v1/statuses/${fake.idOf(key)}`));
  if (!answer.ok) throw new Error(`test: the fake does not show ${key}`);
  return (await answer.json()) as Status;
}

/** Whether `before` comes before `after` in the document. */
const follows = (before: Element, after: Element) =>
  (before.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

/** The page's buttons named `names`, which must stand in that order, the first the primary. */
async function inOrder(...names: string[]): Promise<HTMLElement[]> {
  const buttons = await Promise.all(names.map((name) => screen.findByRole("button", { name })));
  for (let i = 1; i < buttons.length; i++)
    expect(follows(buttons[i - 1] as HTMLElement, buttons[i] as HTMLElement)).toBe(true);
  return buttons;
}

/** Presses Post in the composer `dialog` and returns what the server was sent. */
async function post(app: TestApp, dialog: HTMLElement) {
  const posts = app.fake.script("POST /statuses", {});
  await app.user.click(within(dialog).getByRole("button", { name: "Post" }));
  return (await posts.served()).body;
}

/** Saves what the composer `dialog` holds as a draft, from its Drafts menu. */
async function saveDraft(app: TestApp, dialog: HTMLElement) {
  await app.user.click(within(dialog).getByRole("button", { name: "Drafts" }));
  await app.user.click(
    await within(await screen.findByRole("menu", { name: "Drafts" })).findByRole("menuitem", { name: "Save as draft" }),
  );
}

/** Takes `window.close` from the browser until the test ends, as one that does not let the page close a tab does. */
function refusingClose(): { asked: () => number } {
  let asked = 0;
  const close: unknown = Reflect.get(window, "close");
  Reflect.set(window, "close", () => {
    asked += 1;
  });
  onTestFinished(() => {
    Reflect.set(window, "close", close);
  });
  return { asked: () => asked };
}

/** The app at `at`, signed in as yuki on a fake whose scripts `before` began before its first request. */
async function signedIn(at: string, before?: (fake: FakeApi) => void, options: AppOptions = {}) {
  const on = fakeApp(options);
  before?.(on.fake);
  return renderApp(at, { ...options, on });
}

// ---- /share --------------------------------------------------------------------------------------------------------

test("signed out: the sign-in, which comes back to the whole share address, and no share screen", async () => {
  const at = sharePath({ ...shared, visibility: "unlisted" });
  const app = await renderApp(at, { visitor: true });
  await waitFor(() => {
    expect(pathOf(app)).toBe("/login");
  });
  expect(queryOf(app).get("return_to")).toBe(at);
  expect(screen.queryByRole("dialog", { name: "New post" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "Posted" })).toBeNull();
});

test("signed in: the composer opens filled from title, text and url, outside the app's frame", async () => {
  const app = await signedIn(sharePath({ ...shared, visibility: "unlisted" }));
  const composer = await composerOf("New post");
  await waitFor(() => {
    expect(heldBy(composer.text)).toBe(body);
  });
  // No rail, no dock: the page is bare.
  expect(screen.queryAllByRole("navigation")).toHaveLength(0);

  const sent = await post(app, composer.dialog);
  expect([sent.text, sent.visibility]).toEqual([body, "unlisted"]);
});

test("the raw query: a 19-digit replyId is asked for as written, and said not found when no post has it", async () => {
  const replyId = "1234567890123456789";
  let reads: readonly { url: URL }[] = [];
  await signedIn(`/share?replyId=${replyId}&text=Hi`, (fake) => {
    reads = fake.script("GET /statuses/{id}", {}).seen;
  });
  const composer = await composerOf("New post");
  expect(within(composer.dialog).getByText("The post to reply to was not found.")).toBeDefined();
  expect(reads.map((r) => r.url.pathname.split("/").at(-1))).toEqual([replyId]);
});

test("the raw query: a text of digits is the text as written", async () => {
  const app = await signedIn("/share?text=2026");
  const composer = await composerOf("New post");
  await waitFor(() => {
    expect(heldBy(composer.text)).toBe("2026");
  });
  expect((await post(app, composer.dialog)).text).toBe("2026");
});

test("a replyUri: it says it looks the post up while it does, then the composer replies to it", async () => {
  const probe = fakeApp();
  const target = await statusOf(probe.fake, "sam-bread");
  const lookup = probe.fake.script("GET /statuses/lookup", { hold: "response" });
  const app = await renderApp(sharePath({ text: shared.text, replyUri: target.uri }), { on: probe });

  expect(await screen.findByText("Looking up the post to reply to…")).toBeDefined();
  expect(screen.queryByRole("dialog")).toBeNull();
  lookup.release();

  const composer = await composerOf("Reply");
  expect(within(composer.dialog).queryByText("The post to reply to was not found.")).toBeNull();
  const sent = await post(app, composer.dialog);
  expect(sent.in_reply_to_id).toBe(target.id);
  expect(sent.text.endsWith(shared.text)).toBe(true);
});

test("a quoteUri no server has: the composer opens as a new post with the text, and says the post was not found", async () => {
  const app = await signedIn(sharePath({ text: shared.text, quoteUri: "https://far.example/notes/none" }));
  const composer = await composerOf("New post");
  expect(within(composer.dialog).getByText("The post to quote was not found.")).toBeDefined();
  const sent = await post(app, composer.dialog);
  expect([sent.text, sent.quoted_status_id]).toEqual([shared.text, undefined]);
});

test("posted: Posted, with Close window first and Go to Home; Go to Home goes home", async () => {
  const app = await signedIn(sharePath(shared));
  const composer = await composerOf("New post");
  await post(app, composer.dialog);

  expect(await screen.findByRole("heading", { name: "Posted" })).toBeDefined();
  expect(screen.getByText("Your post is in your home timeline.")).toBeDefined();
  const [, home] = await inOrder("Close window", "Go to Home");
  await app.user.click(home as HTMLElement);
  await waitFor(() => {
    expect(app.path()).toBe("/");
  });
});

test("saved as a draft: Saved, with Close window first and Go to Home", async () => {
  const app = await signedIn(sharePath(shared));
  const composer = await composerOf("New post");
  await saveDraft(app, composer.dialog);

  expect(await screen.findByRole("heading", { name: "Saved" })).toBeDefined();
  expect(screen.getByText("You can open it from your drafts and scheduled posts.")).toBeDefined();
  await inOrder("Close window", "Go to Home");
});

test("closed without posting: Not posted yet; Back to your post brings back what was written", async () => {
  const app = await signedIn(sharePath(shared));
  const composer = await composerOf("New post");
  const posts = app.fake.script("POST /statuses", {});
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Close" }));

  expect(await screen.findByRole("heading", { name: "Not posted yet" })).toBeDefined();
  expect(screen.getByText("What you wrote is kept until you close this window.")).toBeDefined();
  const [back] = await inOrder("Back to your post", "Go to Home", "Close window");
  expect(posts.seen).toHaveLength(0);

  await app.user.click(back as HTMLElement);
  const again = await composerOf("New post");
  await waitFor(() => {
    expect(heldBy(again.text)).toBe(body);
  });
});

test("Close window asks the browser to close it; refused, the page says so and Go to Home comes first", async () => {
  const closing = refusingClose();
  const app = await signedIn(sharePath(shared));
  const composer = await composerOf("New post");
  await post(app, composer.dialog);
  await screen.findByRole("heading", { name: "Posted" });

  await app.user.click(await screen.findByRole("button", { name: "Close window" }));
  expect(closing.asked()).toBe(1);
  expect(
    await screen.findByText("Close this tab yourself. The browser did not let this page close it.", undefined, {
      timeout: 2000,
    }),
  ).toBeDefined();
  const [home] = await inOrder("Go to Home");
  for (const button of screen.queryAllByRole("button", { name: "Close window" }))
    expect(follows(home as HTMLElement, button)).toBe(true);
});

test("Close window refused on Not posted yet: the page says so, and Close window is gone", async () => {
  const closing = refusingClose();
  const app = await signedIn(sharePath(shared));
  const composer = await composerOf("New post");
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Close" }));
  await screen.findByRole("heading", { name: "Not posted yet" });

  await app.user.click(await screen.findByRole("button", { name: "Close window" }));
  expect(closing.asked()).toBe(1);
  expect(
    await screen.findByText("Close this tab yourself. The browser did not let this page close it.", undefined, {
      timeout: 2000,
    }),
  ).toBeDefined();
  await waitFor(() => {
    expect(screen.queryByRole("button", { name: "Close window" })).toBeNull();
  });
  await inOrder("Back to your post", "Go to Home");
});

// ---- /intent -------------------------------------------------------------------------------------------------------

test("reply: the share page replying to the post, in place of the intent", async () => {
  const probe = fakeApp();
  const target = await statusOf(probe.fake, "sam-bread");
  const app = await renderApp(`/intent?reply=${encodeURIComponent(target.uri)}`, { on: probe });
  await waitFor(() => {
    expect(pathOf(app)).toBe("/share");
  });
  expect(queryOf(app).get("replyUri")).toBe(target.uri);
  const composer = await composerOf("Reply");
  expect((await post(app, composer.dialog)).in_reply_to_id).toBe(target.id);
});

test("follow signed out: the sign-in, which comes back to the intent", async () => {
  const at = `/intent?follow=${encodeURIComponent("acct:kiri@far.example")}`;
  const app = await renderApp(at, { visitor: true });
  await waitFor(() => {
    expect(pathOf(app)).toBe("/login");
  });
  expect(queryOf(app).get("return_to")).toBe(at);
});

test("follow: it says it looks the account up, then opens its profile with its follow button", async () => {
  const probe = fakeApp();
  const lookup = probe.fake.script("GET /accounts/lookup", { hold: "response" });
  const app = await renderApp(`/intent?follow=${encodeURIComponent("acct:kiri@far.example")}`, { on: probe });

  expect(await screen.findByText(/^Looking up .*kiri@far\.example.* on its server…$/)).toBeDefined();
  lookup.release();
  await waitFor(() => {
    expect(pathOf(app)).toMatch(/^\/@kiri@far\.example\/?$/);
  });
  const profile = await screen.findByRole("region", { name: /Kiri|kiri/ });
  expect(await within(profile).findByRole("button", { name: /^(Follow|Request to follow)$/ })).toBeDefined();
});

for (const [object, q, named] of [
  ["acct:nobody@far.example", "@nobody@far.example", "nobody@far.example"],
  ["https://far.example/@nobody", "https://far.example/@nobody", "https://far.example/@nobody"],
] as const)
  test(`follow ${object} not found: Account not found, and Search for this account searches ${q}`, async () => {
    const app = await signedIn(`/intent?follow=${encodeURIComponent(object)}`);
    expect(await screen.findByRole("heading", { name: "Account not found" })).toBeDefined();
    expect(document.body.textContent).toContain(named);
    const [search] = await inOrder("Search for this account", "Go to Home");
    await app.user.click(search as HTMLElement);
    await waitFor(() => {
      expect(pathOf(app)).toBe("/search");
    });
    expect(queryOf(app).get("q")).toBe(q);
  });

test("follow not found: Go to Home goes home", async () => {
  const app = await signedIn(`/intent?follow=${encodeURIComponent("@nobody@far.example")}`);
  await screen.findByRole("heading", { name: "Account not found" });
  await app.user.click(screen.getByRole("button", { name: "Go to Home" }));
  await waitFor(() => {
    expect(app.path()).toBe("/");
  });
});

test("neither follow nor reply: the app's not-found screen, inside its frame", async () => {
  await signedIn("/intent?object=x");
  expect(
    (await main().findAllByText("This page does not exist. Check the address, or go to Home.")).length,
  ).toBeGreaterThan(0);
  expect(screen.queryAllByRole("navigation").length).toBeGreaterThan(0);
});
