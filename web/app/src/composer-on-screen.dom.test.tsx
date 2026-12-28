// SPDX-License-Identifier: AGPL-3.0-only

// A reader keeps the composer on the timelines (ADR-0110 §11, #4214): an option of this device, off by default. With
// it off, on a phone, and on every screen but a timeline, the app is as without it: New post opens the dialog. With it on, from a
// tablet's width, Home has the composer at the head of its column, whole and live, and it does not take the caret on
// arriving. A post written there is posted as from the dialog, and lands first under the composer at rest, the focus
// on the heading; while it is sent Post is busy, the text read-only, and Escape and Discard do nothing; unsent or
// refused, the dialog's alert stands over the row and what is written stays. Escape discards what is written with
// Undo, and with nothing written gives the focus to the first post; New post and `n` only give the composer the
// caret. What is written when the reader leaves Home (another screen, the option turned off, the window narrower than
// a tablet) is kept on the page and as a draft on the server, without a word, is in the dialog New post opens
// elsewhere, and in the composer again when Home is back; a post still on its way is kept on the page alone. Reply,
// quote, edit and a draft of the list open the dialog as before. No request carries the choice.
//
// No simulation lays a page out: where the composer is held, how tall, where it is cut, and what a post sent from
// further down the timeline does (the notice, Show the post) are a browser's to say
// (web/e2e/catalog/specs/layout/composer-on-screen.spec.ts, web/e2e/specs/composer-on-screen.spec.ts).

import { expect, onTestFinished, test } from "bun:test";
import { createAppData, watchServer } from "@my/app-data";
import { createFakeApi, fakeOrigin, type FakeApi, type FakeOptions } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { main, renderApp, type TestApp } from "./test/app";
import { composerHolding, composerOf, heldBy, paste, type Composer } from "./test/composer";
import type { FakeApp } from "./test/server";
import { changingWidth, onAPhone, rail } from "./test/viewport";

const key = "my:composer-on-screen";

/** The composer kept on Home: its region and its text. */
type Standing = { region: HTMLElement; text: HTMLElement };

/** The device keeps the choice until the test ends, when it forgets it. */
function keeping() {
  localStorage.setItem(key, "on");
  onTestFinished(() => {
    localStorage.removeItem(key);
  });
}

/** Another tab of the app keeps the choice `on`: the storage the tabs share, and the event the browser gives this one. */
async function otherTabKeeps(on: boolean) {
  await act(async () => {
    if (on) localStorage.setItem(key, "on");
    else localStorage.removeItem(key);
    window.dispatchEvent(
      Object.assign(new Event("storage"), { key, oldValue: on ? null : "on", newValue: on ? "on" : null }),
    );
    await Promise.resolve();
  });
}

/** The composers standing in the screen's column. */
const standingNow = () => main().queryAllByRole("region", { name: "New post" });

/** The composer of Home, once its text and its tools are there. */
async function standing(): Promise<Standing> {
  const region = await main().findByRole("region", { name: "New post" });
  const text = await within(region).findByRole("textbox", { name: "Text" });
  await within(region).findByRole("button", { name: "Add images" });
  return { region, text };
}

/** The composer of Home once it holds `words`. */
const standingWith = (words: string): Promise<Standing> =>
  waitFor(() => {
    const [region] = standingNow();
    if (region === undefined) throw new Error("test: no composer stands on the screen");
    const text = within(region).getByRole("textbox", { name: "Text" });
    if (heldBy(text) !== words) throw new Error(`test: the composer holds "${heldBy(text)}", not "${words}"`);
    return { region, text };
  });

/** The app at Home with the choice kept, its composer standing with nothing written. */
async function home(options: FakeOptions & { on?: FakeApp } = {}): Promise<{ app: TestApp } & Standing> {
  keeping();
  const app = await renderApp("/home", options);
  const c = await standing();
  expect(heldBy(c.text)).toBe("");
  return { app, ...c };
}

/**
 * A test of what is written in the composer: when it fails, what it left written is discarded before the app is
 * taken away, since the page keeps a post left there for the tests after it, which would then fail with it.
 */
function writing(body: () => Promise<void>): () => Promise<void> {
  return async () => {
    try {
      await body();
    } catch (error) {
      await discardLeft();
      throw error;
    }
  };
}

/** Discards what the page holds of a new post, wherever the failed test left the app; it gives up without a word. */
async function discardLeft(): Promise<void> {
  const user = userEvent.setup();
  try {
    localStorage.setItem(key, "on");
    for (const open of screen.queryAllByRole("dialog")) {
      const [box] = within(open).queryAllByRole("textbox", { name: "Text" });
      if (box !== undefined) await user.click(box);
      await user.keyboard("{Escape}");
    }
    const [region] = standingNow();
    if (region === undefined) {
      // Elsewhere, or with the option off: the dialog New post opens holds it.
      await user.click(within(rail()).getByRole("button", { name: "New post" }));
      const dialog = await composerOf("New post");
      await user.click(dialog.text);
      await user.keyboard("{Escape}");
      return;
    }
    const text = within(region).getByRole("textbox", { name: "Text" });
    if (heldBy(text) === "") return;
    await user.click(text);
    await user.keyboard("{Escape}");
    await standingWith("");
  } catch {
    // The failure the test reports is its own.
  }
}

/** The button named `name` of the composer `c`. */
const button = (c: { region: HTMLElement }, name: string) => within(c.region).getByRole("button", { name });

/** What the statuses and the alerts of the page say, the empty ones left out. */
const said = () =>
  [...screen.queryAllByRole("status"), ...screen.queryAllByRole("alert")]
    .map((notice) => notice.textContent)
    .filter((words) => words !== "");

/** The notice that says `words`, once it stands. */
const notice = (words: string) =>
  waitFor(() => {
    const found = screen.queryAllByRole("status").filter((status) => status.textContent.includes(words));
    if (found.length !== 1)
      throw new Error(`test: ${String(found.length)} notices say "${words}": ${said().join(" | ")}`);
    return found[0] as HTMLElement;
  });

/** The texts of the drafts the server holds, asked past the app as another device does. */
async function draftsHeld(fake: FakeApi): Promise<string[]> {
  const answer = await fake.serve(new Request(`${fakeOrigin}/api/v1/drafts?limit=40`));
  const page = (await answer.json()) as { items: { text?: string }[] };
  return page.items.map((draft) => draft.text ?? "");
}

/** The posts of the home timeline, by their words, in its order. */
const timeline = () =>
  within(main().getByRole("feed", { name: "Home timeline" }))
    .getAllByRole("article")
    .map((post) => post.textContent);

/** The dialog's backdrop: the layer's outermost element, which covers the page around it. */
function backdropOf(dialog: HTMLElement): HTMLElement {
  let backdrop = dialog;
  while (backdrop.parentElement !== null && backdrop.parentElement !== document.body) backdrop = backdrop.parentElement;
  return backdrop;
}

/** Waits until no dialog is open. */
const noDialog = () =>
  waitFor(() => {
    if (screen.queryAllByRole("dialog").length > 0) throw new Error("test: a dialog is still open");
  });

/** Opens the dialog of a new post from the rail's New post, once it holds `words`. */
async function dialogWith(app: TestApp, words: string): Promise<Composer> {
  await app.user.click(within(rail()).getByRole("button", { name: "New post" }));
  return composerHolding("New post", words);
}

/** Opens the drafts' menu of the composer `c`. */
async function draftsMenu(app: TestApp, c: { region: HTMLElement }): Promise<HTMLElement> {
  await app.user.click(button(c, "Drafts"));
  return screen.findByRole("menu", { name: "Drafts" });
}

/** The names of the items of `menu`, in its order. */
const items = (menu: HTMLElement) =>
  within(menu)
    .getAllByRole("menuitem")
    .map((item) => item.textContent);

/** Waits until `element` has the focus: the composer takes the caret a turn after it is asked to. */
const focusOn = (app: TestApp, element: Element, what: string) =>
  waitFor(() => {
    if (app.focused() !== element) throw new Error(`test: the focus is not on ${what}`);
  });

/** Whether `later` comes after `earlier` in the reading order. */
const follows = (later: Element, earlier: Element) =>
  (earlier.compareDocumentPosition(later) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

// As today: the option off, a phone, the other screens.

test("with no choice kept, Home is as before: no composer in its column, and New post opens the dialog", async () => {
  const app = await renderApp("/home");
  await main().findByRole("feed", { name: "Home timeline" });

  expect(standingNow()).toEqual([]);

  await app.user.click(within(rail()).getByRole("button", { name: "New post" }));
  const dialog = await composerOf("New post");
  expect(app.focused()).toBe(dialog.text);
  expect(standingNow()).toEqual([]);
});

test("a value the device keeps that the app does not know is no choice", async () => {
  localStorage.setItem(key, "true");
  onTestFinished(() => {
    localStorage.removeItem(key);
  });
  await renderApp("/home");
  await main().findByRole("feed", { name: "Home timeline" });

  expect(standingNow()).toEqual([]);
});

test("on a phone the choice changes nothing: Home has no composer, and New post opens the composer as before", async () => {
  keeping();
  onAPhone();
  const app = await renderApp("/home");
  await main().findByRole("feed", { name: "Home timeline" });

  expect(standingNow()).toEqual([]);

  await app.user.click(within(rail()).getByRole("button", { name: "New post" }));
  await composerOf("New post");
  expect(standingNow()).toEqual([]);
});

for (const [what, at] of [
  ["the notifications", "/notifications"],
  ["the bookmarks", "/bookmarks"],
  ["the lists", "/lists"],
] as const)
  test(`on ${what} the composer does not stand, and New post and its key open the dialog`, async () => {
    keeping();
    const app = await renderApp(at);

    expect(standingNow()).toEqual([]);

    await app.user.click(within(rail()).getByRole("button", { name: "New post" }));
    const dialog = await composerOf("New post");
    expect(app.focused()).toBe(dialog.text);
    await app.user.keyboard("{Escape}");
    await noDialog();

    await app.user.keyboard("n");
    await composerOf("New post");
    expect(standingNow()).toEqual([]);
  });

test("a visitor's app has no composer, whatever the device keeps", async () => {
  keeping();
  await renderApp("/", { visitor: true });

  expect(screen.queryAllByRole("region", { name: "New post" })).toEqual([]);
});

// On every timeline, from a tablet's width.

/** The app with the choice kept, at the timeline of the reader's first list. */
async function atAList(): Promise<TestApp> {
  const app = await renderApp("/lists");
  const lists = await waitFor(() => {
    const found = main()
      .getAllByRole("link")
      .filter((link) => /^\/lists\/[^/]+$/.test(link.getAttribute("href") ?? ""));
    if (found[0] === undefined) throw new Error("test: the reader has no list");
    return found[0];
  });
  await app.user.click(lists);
  return app;
}

for (const [what, open] of [
  ["the local timeline", () => renderApp("/local")],
  ["the federated timeline", () => renderApp("/public")],
  ["a hashtag's timeline", () => renderApp("/tags/photography")],
  ["a list's timeline", atAList],
] as const)
  test(
    `on ${what} the composer stands, New post gives it the caret, and a post sent there says so and opens`,
    writing(async () => {
      keeping();
      const app = await open();
      const c = await standing();
      expect(standingNow()).toHaveLength(1);

      // As on Home: a caret that was in the text once, since the simulation gives an editor none before that.
      await app.user.click(c.text);
      act(() => {
        c.text.blur();
      });
      await app.user.click(within(rail()).getByRole("button", { name: "New post" }));
      await focusOn(app, c.text, "the composer");
      await noDialog();
      const words = `Sent from ${what}.`;
      await paste(app, c.text, words);
      await app.user.click(button(c, "Post"));
      await standingWith("");

      // The timeline may not list it: the notice opens the post itself.
      const posted = await notice("Posted");
      await app.user.click(within(posted).getByRole("button", { name: "Show the post" }));
      await main().findByText(words);
      expect(standingNow()).toEqual([]);
    }),
  );

test("a visitor's hashtag has no composer", async () => {
  keeping();
  await renderApp("/tags/photography", { visitor: true });
  expect(standingNow()).toEqual([]);
});

test(
  "what is written goes along from one timeline to the next",
  writing(async () => {
    const words = "Begun on Home, finished on the local timeline.";
    const { app, text } = await home();
    await paste(app, text, words);
    for (const at of ["/local", "/public", "/home"]) {
      await app.navigate(at);
      const c = await standingWith(words);
      expect(c.region.contains(app.focused())).toBe(false);
      expect(said()).toEqual([]);
    }
    const c = await standingWith(words);
    await app.user.click(c.text);
    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

test(
  "a post on its way goes along through the timelines, being sent, and is sent once",
  writing(async () => {
    const words = "On its way through the timelines.";
    const { app, region, text } = await home();
    await paste(app, text, words);
    const drafts = app.fake.script("POST /drafts");
    const posts = app.fake.script("POST /statuses", { hold: "request" });
    await app.user.click(button({ region }, "Post"));
    await posts.arrived();
    for (const at of ["/local", "/public"]) {
      await app.navigate(at);
      const c = await standingWith(words);
      expect(c.text.getAttribute("aria-readonly")).toBe("true");
    }

    posts.release();
    await posts.served();
    await standingWith("");
    expect(posts.seen).toHaveLength(1);
    expect(drafts.seen).toEqual([]);
    await app.navigate("/home");
    await standingWith("");
    expect(timeline().filter((post) => post.includes(words))).toHaveLength(1);
  }),
);

// At Home.

test(
  "at Home the composer stands at the head of the column, whole and live, before the timeline, and does not take the caret",
  writing(async () => {
    const { app, region, text } = await home();
    const heading = main().getByRole("heading", { level: 1, name: "Home" });
    const feed = main().getByRole("feed", { name: "Home timeline" });

    expect(standingNow()).toEqual([region]);
    expect([follows(region, heading), follows(feed, region)]).toEqual([true, true]);
    // Arriving, the reader reads: the caret is not in it.
    expect(region.contains(app.focused())).toBe(false);
    expect(screen.queryAllByRole("dialog")).toEqual([]);
    // Nothing opens or folds it: its text with the placeholder, its tools, the drafts' menu and Post are there.
    expect(text.getAttribute("aria-placeholder")).toBeTruthy();
    expect(text.getAttribute("contenteditable")).toBe("true");
    const names = within(region)
      .getAllByRole("button")
      .map((control) => control.getAttribute("aria-label") ?? control.textContent);
    expect(names.slice(0, 4)).toEqual(["Add emoji", "Add images", "Add a poll", "Add a content warning"]);
    expect(names.slice(-2)).toEqual(["Drafts", "Post"]);
    expect(names).toContain("Schedule");
    expect(within(region).queryAllByRole("button", { name: "Close" })).toEqual([]);
    // With nothing written there is nothing to post or to discard.
    expect(button({ region }, "Post").hasAttribute("disabled")).toBe(true);
    expect(items(await draftsMenu(app, { region }))).toEqual(["Save as draft", "Drafts and scheduled posts"]);
  }),
);

test(
  "a post written there is sent as the dialog sends it, and lands first under the composer at rest, with no notice and the focus on the heading",
  writing(async () => {
    const words = "Posted from the composer on Home.";
    const { app, region, text } = await home();
    const posts = app.fake.script("POST /statuses");
    await paste(app, text, words);
    expect(button({ region }, "Post").hasAttribute("disabled")).toBe(false);

    await app.user.click(button({ region }, "Post"));

    const here = await posts.served();
    const again = await standingWith("");
    expect(button(again, "Post").hasAttribute("disabled")).toBe(true);
    await waitFor(() => {
      expect(timeline()[0]).toContain(words);
    });
    expect(timeline().filter((post) => post.includes(words))).toHaveLength(1);
    expect(app.focused()).toBe(main().getByRole("heading", { level: 1, name: "Home" }));
    expect(said()).toEqual([]);
    // It is the server's post now: nothing of it is left as a draft.
    expect(await draftsHeld(app.fake)).not.toContain(words);

    // The same words through the dialog, on a screen without the composer.
    await app.navigate("/lists");
    const dialog = await dialogWith(app, "");
    await paste(app, dialog.text, words);
    await app.user.click(within(dialog.dialog).getByRole("button", { name: "Post" }));
    const there = await posts.served(2);
    expect(here.body).toEqual(there.body);
    expect(here.body).toMatchObject({ text: words });
    expect([...here.headers.keys()].sort()).toEqual([...there.headers.keys()].sort());
    expect(here.headers.get("Idempotency-Key")).not.toBe(there.headers.get("Idempotency-Key"));
  }),
);

test(
  "while the post is sent, Post is busy, the text is read-only, and Escape and Discard the post do nothing",
  writing(async () => {
    const words = "A post on its way.";
    const { app, region, text } = await home();
    await paste(app, text, words);
    const posts = app.fake.script("POST /statuses", { hold: "request" });

    await app.user.click(button({ region }, "Post"));
    await posts.arrived();

    const post = button({ region }, "Post");
    expect([post.getAttribute("aria-busy"), post.getAttribute("aria-disabled")]).toEqual(["true", "true"]);
    expect(text.getAttribute("contenteditable")).toBe("false");
    expect(text.getAttribute("aria-readonly")).toBe("true");

    act(() => {
      text.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
    });
    // Whatever of Discard the post the drafts' menu still offers discards nothing.
    const menu = await draftsMenu(app, { region });
    const discard = within(menu)
      .queryAllByRole("menuitem", { name: "Discard the post" })
      .filter((item) => item.getAttribute("aria-disabled") !== "true");
    for (const item of discard) await app.user.click(item);
    if (discard.length === 0) await app.user.keyboard("{Escape}");

    expect(heldBy(text)).toBe(words);
    expect(said()).toEqual([]);
    // A second press sends nothing more.
    await app.user.click(post);
    expect(posts.seen).toHaveLength(1);

    posts.release();
    await standingWith("");
    await waitFor(() => {
      expect(timeline()[0]).toContain(words);
    });
  }),
);

test(
  "a post that got no answer: the dialog's alert in the composer, what is written and the focus staying, and Post sends it again",
  writing(async () => {
    const words = "A post that gets no answer at first.";
    const { app, region, text } = await home();
    await paste(app, text, words);
    const posts = app.fake.script("POST /statuses");
    app.fake.script("POST /statuses", { fail: "network", times: 1 });

    // The post's key, from the text: the caret stays where the reader writes.
    await app.user.keyboard("{Control>}{Enter}{/Control}");

    const alert = await within(region).findByRole("alert");
    const unsent = alert.textContent;
    expect(unsent).not.toBe("");
    expect(heldBy(text)).toBe(words);
    expect(app.focused()).toBe(text);
    const post = button({ region }, "Post");
    expect([post.getAttribute("aria-busy"), post.hasAttribute("disabled")]).toEqual([null, false]);
    // The alert stands over the row: after what is written, before the tools and Post.
    expect([follows(alert, text), follows(button({ region }, "Add images"), alert), follows(post, alert)]).toEqual([
      true,
      true,
      true,
    ]);

    await app.user.click(post);
    await standingWith("");
    await waitFor(() => {
      expect(timeline()[0]).toContain(words);
    });
    expect(posts.seen).toHaveLength(2);
    expect(within(region).queryAllByRole("alert")).toEqual([]);

    // The dialog says the same of a post that got no answer.
    await app.navigate("/lists");
    const dialog = await dialogWith(app, "");
    await paste(app, dialog.text, "Unsent from the dialog.");
    app.fake.script("POST /statuses", { fail: "network", times: 1 });
    await app.user.click(within(dialog.dialog).getByRole("button", { name: "Post" }));
    expect((await within(dialog.dialog).findByRole("alert")).textContent).toBe(unsent);
    // Posted at the second press, the dialog lets go of it, for the tests after this one.
    await app.user.click(within(dialog.dialog).getByRole("button", { name: "Post" }));
    await noDialog();
  }),
);

test(
  "a post the server refuses: its alert in the composer, and what is written stays",
  writing(async () => {
    const words = "A post the server refuses.";
    const { app, region, text } = await home();
    await paste(app, text, words);
    app.fake.script("POST /statuses", {
      times: 1,
      fail: {
        type: "about:blank",
        title: "Unprocessable Content",
        status: 422,
        detail: "This server takes no post about the harbour today.",
      },
    });

    await app.user.click(button({ region }, "Post"));

    const alert = await within(region).findByRole("alert");
    expect(alert.textContent).not.toBe("");
    expect(heldBy(text)).toBe(words);
    expect(text.getAttribute("contenteditable")).toBe("true");
    expect(timeline().filter((post) => post.includes(words))).toEqual([]);
    expect(await draftsHeld(app.fake)).not.toContain(words);

    await app.user.click(text);
    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

// Discarding.

// Where the caret is after Undo is a browser's to say: on a simulation the editor takes no caret it is given.
test(
  "Escape with something written discards it and says so with Undo, which puts it back in the composer",
  writing(async () => {
    const words = "Discarded by Escape, then put back.";
    const { app, text } = await home();
    const writes = [app.fake.script("POST /drafts"), app.fake.script("POST /statuses")];
    await paste(app, text, words);

    await app.user.keyboard("{Escape}");

    const emptied = await standingWith("");
    const discarded = await notice("Post discarded");
    expect(button(emptied, "Post").hasAttribute("disabled")).toBe(true);
    expect(app.focused()).toBe(emptied.text);

    await app.user.click(within(discarded).getByRole("button", { name: "Undo" }));

    const back = await standingWith(words);
    expect(said().filter((line) => line.includes("Post discarded"))).toEqual([]);
    // Discarding and putting back are the page's: the server heard nothing.
    expect(writes.flatMap((script) => script.seen)).toEqual([]);

    await app.user.click(back.text);
    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

test(
  "Escape while an input method composes cancels the composition, and what is written stays",
  writing(async () => {
    const words = "かな漢字変換の途中";
    const { text, app } = await home();
    await paste(app, text, words);

    act(() => {
      text.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true, isComposing: true }),
      );
    });

    expect(heldBy(text)).toBe(words);
    expect(said()).toEqual([]);

    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

test(
  "Discard the post is in the drafts' menu only while something is written, discards with Undo, and leaves the focus on the menu's button",
  writing(async () => {
    const words = "Discarded from the menu.";
    const { app, region, text } = await home();
    await paste(app, text, words);

    const menu = await draftsMenu(app, { region });
    expect(items(menu)).toEqual(["Save as draft", "Drafts and scheduled posts", "Discard the post"]);
    await app.user.click(within(menu).getByRole("menuitem", { name: "Discard the post" }));

    const emptied = await standingWith("");
    const discarded = await notice("Post discarded");
    await focusOn(app, button(emptied, "Drafts"), "the menu's button");
    expect(items(await draftsMenu(app, emptied))).toEqual(["Save as draft", "Drafts and scheduled posts"]);
    await app.user.keyboard("{Escape}");

    await app.user.click(within(discarded).getByRole("button", { name: "Undo" }));
    await standingWith(words);
    await app.user.click(emptied.text);
    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

test(
  "Escape with nothing written gives the focus to the first post under the composer",
  writing(async () => {
    const { app, text } = await home();
    await app.user.click(text);
    expect(app.focused()).toBe(text);

    await app.user.keyboard("{Escape}");

    const [first] = within(main().getByRole("feed", { name: "Home timeline" })).getAllByRole("article");
    expect(app.focused()).toBe(first as HTMLElement);
    expect(said()).toEqual([]);
  }),
);

// The caret.

// A composer that never had the caret takes it in a browser alone (the catalog's browser spec): on a simulation the
// editor takes the caret it is given only once it has had one, so the reader here wrote in it before.
test(
  "on Home, New post keeps its name and only gives the composer the caret, and so does its key",
  writing(async () => {
    const { app, text } = await home();
    const newPost = within(rail()).getByRole("button", { name: "New post" });
    const [first] = within(main().getByRole("feed", { name: "Home timeline" })).getAllByRole("article");
    if (first === undefined) throw new Error("test: Home has no post");
    /** The reader goes on reading: the focus on a post of the timeline. */
    const reading = () => {
      act(() => {
        first.focus();
      });
      expect(app.focused()).toBe(first);
    };
    await app.user.click(text);
    reading();

    await app.user.click(newPost);
    await focusOn(app, text, "the composer's text");
    expect(screen.queryAllByRole("dialog")).toEqual([]);

    reading();
    await app.user.keyboard("n");
    await focusOn(app, text, "the composer's text");
    expect(screen.queryAllByRole("dialog")).toEqual([]);
    // The key is not written.
    expect(heldBy(text)).toBe("");
  }),
);

test(
  "New post gives the caret to a composer that holds a post, and writes nothing over it",
  writing(async () => {
    const words = "Still being written.";
    const { app, text } = await home();
    await paste(app, text, words);
    act(() => {
      text.blur();
    });

    await app.user.click(within(rail()).getByRole("button", { name: "New post" }));

    await focusOn(app, text, "the composer's text");
    expect(heldBy(text)).toBe(words);
    expect(screen.queryAllByRole("dialog")).toEqual([]);

    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

// Reply, quote, edit and a draft of the list.

/**
 * Opens the dialog `name` from Home by `open`, which is given Home's timeline, and closes it: the composer stays as it
 * was. Each way in is a test of its own, as each draws Home and a dialog.
 */
const opensDialogOnHome = (name: string, open: (app: TestApp, feed: HTMLElement) => Promise<void>) =>
  writing(async () => {
    const { app, text } = await home();
    await open(app, main().getByRole("feed", { name: "Home timeline" }));
    await composerOf(name);
    await app.user.keyboard("{Escape}");
    await noDialog();
    expect(standingNow()).toHaveLength(1);
    expect(heldBy(text)).toBe("");
  });

/** The first post of `feed` that anyone may boost, and so quote. */
const boostable = (feed: HTMLElement) => {
  const [first] = within(feed)
    .getAllByRole("article")
    .filter((post) => within(post).queryAllByRole("button", { name: "Boost" }).length === 1);
  if (first === undefined) throw new Error("test: Home has no post to boost");
  return first;
};

test(
  "a reply opens the dialog on Home, and the composer stays as it was",
  opensDialogOnHome("Reply", async (app, feed) => {
    await app.user.click(within(boostable(feed)).getByRole("button", { name: "Reply" }));
  }),
);

test(
  "a quote opens the dialog on Home, and the composer stays as it was",
  opensDialogOnHome("Quote", async (app, feed) => {
    await app.user.click(within(boostable(feed)).getByRole("button", { name: "Boost" }));
    await app.user.click(await screen.findByRole("menuitem", { name: "Quote" }));
  }),
);

test(
  "an edit opens the dialog on Home, and the composer stays as it was",
  opensDialogOnHome("Edit post", async (app, feed) => {
    const [own] = within(feed)
      .getAllByRole("article", { name: "Yuki 雪" })
      .filter((post) => !post.textContent.includes(" boosted"));
    if (own === undefined) throw new Error("test: Home has no post of the reader's");
    await app.user.click(within(own).getByRole("button", { name: "More" }));
    const more = await screen.findByRole("menu", { name: "More" });
    await app.user.click(await within(more).findByRole("menuitem", { name: "Edit" }));
  }),
);

test(
  "a draft opened from the list opens in the dialog, not in the composer on Home",
  writing(async () => {
    const river = "Walked along the river this morning. The first frost turned every leaf on the path silver.";
    const { app, region, text } = await home();

    const menu = await draftsMenu(app, { region });
    await app.user.click(within(menu).getByRole("menuitem", { name: "Drafts and scheduled posts" }));
    const list = await screen.findByRole("dialog", { name: "Drafts and scheduled posts" });
    const row = await waitFor(() => {
      const [found] = within(within(list).getByRole("list", { name: "Drafts" }))
        .getAllByRole("listitem")
        .filter((item) => item.textContent.includes(river));
      if (found === undefined) throw new Error("test: no draft of the list holds the river's words");
      return found;
    });
    const [open] = within(row)
      .getAllByRole("button")
      .filter((control) => control.textContent.includes(river));
    if (open === undefined) throw new Error("test: the row opens nothing");
    await app.user.click(open);

    const dialog = await composerHolding("New post", river);
    expect(heldBy(text)).toBe("");
    // Closed unchanged, it is let go without a word, and the composer on Home is still empty.
    await app.user.click(within(dialog.dialog).getByRole("button", { name: "Close" }));
    await noDialog();
    expect(heldBy((await standing()).text)).toBe("");
    expect(said()).toEqual([]);
    // Nor is it in the composer when Home is back.
    await app.navigate("/lists");
    await app.navigate("/home");
    expect(heldBy((await standing()).text)).toBe("");
  }),
);

// Leaving Home with something written.

test(
  "leaving Home keeps what is written on the page and as a draft on the server, without a word: New post elsewhere opens the dialog with it, and it is in the composer when Home is back",
  writing(async () => {
    const words = "Written on Home, then left for another screen.";
    const { app, text } = await home();
    await paste(app, text, words);
    const creates = app.fake.script("POST /drafts");
    // A post the server holds as a draft is sent by publishing the draft, from the dialog too.
    const posts = [app.fake.script("POST /statuses"), app.fake.script("POST /drafts/{id}/publish")];

    await app.navigate("/notifications");

    expect((await creates.served()).body).toMatchObject({ text: words });
    expect(await draftsHeld(app.fake)).toContain(words);
    expect(said().filter((line) => /draft|discard|saved/i.test(line))).toEqual([]);
    expect(standingNow()).toEqual([]);

    const dialog = await dialogWith(app, words);
    // Left again by accident, it stays kept.
    await app.user.click(backdropOf(dialog.dialog));
    await noDialog();

    await app.navigate("/home");
    const back = await standingWith(words);
    // Arriving, the composer does not take the caret, though it holds a post.
    expect(back.region.contains(app.focused())).toBe(false);
    expect(button(back, "Post").hasAttribute("disabled")).toBe(false);
    expect(creates.seen).toHaveLength(1);

    // Posted from there, it is the post and no longer a draft.
    await app.user.click(button(back, "Post"));
    await standingWith("");
    await waitFor(() => {
      expect(timeline()[0]).toContain(words);
    });
    expect(posts.flatMap((script) => script.seen)).toHaveLength(1);
    expect(timeline().filter((post) => post.includes(words))).toHaveLength(1);
    expect(await draftsHeld(app.fake)).not.toContain(words);
  }),
);

test(
  "the option turned off while something is written takes the composer away and keeps the post: on the server as a draft, and in the dialog New post opens",
  writing(async () => {
    const words = "Written on Home, then the option was turned off.";
    const { app, text } = await home();
    await paste(app, text, words);
    const creates = app.fake.script("POST /drafts");

    await otherTabKeeps(false);

    await waitFor(() => {
      expect(standingNow()).toEqual([]);
    });
    expect((await creates.served()).body).toMatchObject({ text: words });
    expect(await draftsHeld(app.fake)).toContain(words);
    expect(said()).toEqual([]);
    // Home is as without the choice: New post opens the dialog, with the post.
    const dialog = await dialogWith(app, words);
    await app.user.click(backdropOf(dialog.dialog));
    await noDialog();

    // Turned on again, it is in the composer.
    await otherTabKeeps(true);
    const back = await standingWith(words);
    await app.user.click(back.text);
    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

test(
  "the window made narrower than a tablet takes the composer away and keeps the post, and wide again it is in the composer",
  writing(async () => {
    const words = "Written on Home, then the window was made narrow.";
    keeping();
    const width = changingWidth();
    const app = await renderApp("/home");
    const { text } = await standing();
    await paste(app, text, words);
    const creates = app.fake.script("POST /drafts");

    act(() => {
      width.phone(true);
    });

    await waitFor(() => {
      expect(standingNow()).toEqual([]);
    });
    expect((await creates.served()).body).toMatchObject({ text: words });
    expect(await draftsHeld(app.fake)).toContain(words);
    expect(said()).toEqual([]);

    act(() => {
      width.phone(false);
    });

    const back = await standingWith(words);
    await app.user.click(back.text);
    await app.user.keyboard("{Escape}");
    await standingWith("");
  }),
);

test(
  "a post still on its way when the reader leaves Home is kept on the page alone, and once it landed nothing of it is left to post again",
  writing(async () => {
    const words = "On its way while the reader left Home.";
    const { app, region, text } = await home();
    await paste(app, text, words);
    const drafts = [app.fake.script("POST /drafts"), app.fake.script("PUT /drafts/{id}")];
    const posts = app.fake.script("POST /statuses", { hold: "request" });
    await app.user.click(button({ region }, "Post"));
    await posts.arrived();

    await app.navigate("/notifications");
    posts.release();
    await posts.served();

    // A draft on the server beside the post would be posted a second time.
    expect(drafts.flatMap((script) => script.seen)).toEqual([]);
    expect(await draftsHeld(app.fake)).not.toContain(words);
    await dialogWith(app, "");
    await app.user.keyboard("{Escape}");
    await noDialog();

    await app.navigate("/home");
    await standingWith("");
    expect(timeline().filter((post) => post.includes(words))).toHaveLength(1);
    expect(posts.seen).toHaveLength(1);
  }),
);

test(
  "a post on its way, opened in the dialog elsewhere meanwhile, is not left in the composer once it landed",
  writing(async () => {
    const words = "On its way, and looked at in the dialog.";
    const { app, region, text } = await home();
    await paste(app, text, words);
    const posts = app.fake.script("POST /statuses", { hold: "request" });
    await app.user.click(button({ region }, "Post"));
    await posts.arrived();
    await app.navigate("/notifications");
    // The page keeps it while it is on its way: the dialog opens with it.
    const dialog = await dialogWith(app, words);

    posts.release();
    await posts.served();
    await app.user.click(backdropOf(dialog.dialog));
    await noDialog();
    await app.navigate("/home");

    // It is posted once: what the composer still held of it would be posted a second time.
    await main().findByRole("feed", { name: "Home timeline" });
    expect(timeline().filter((post) => post.includes(words))).toHaveLength(1);
    const back = await standing();
    expect(heldBy(back.text)).toBe("");
    expect(await draftsHeld(app.fake)).not.toContain(words);
  }),
);

// The choice is this device's.

/**
 * The app's server as `fakeApp` makes it, which keeps every request the app sends it: its method and address, its
 * headers and its body, as text.
 */
function recording(options: FakeOptions = {}): FakeApp & { sent: string[] } {
  const fake = createFakeApi(options);
  const sent: string[] = [];
  const watch = watchServer({
    server: fakeOrigin,
    fetch: async (request) => {
      const copy = request.clone();
      const headers = Array.from(copy.headers, ([name, value]) => `${name}: ${value}`).join("\n");
      sent.push(`${copy.method} ${copy.url}\n${headers}\n\n${await copy.text()}`);
      return fake.serve(request);
    },
    followDevice: false,
  });
  const api = createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: watch.fetch });
  const data = createAppData(api, undefined, watch);
  return {
    fake,
    watch,
    data: { ...data, connection: { server: fakeOrigin, fetch: watch.fetch } },
    visitor: false,
    sent,
  };
}

test(
  "the switch of the display settings puts the composer on Home with no reload and takes it away again, and no request carries the choice",
  writing(async () => {
    const words = "A post from Home after the switch.";
    const left = "Left on Home as a draft.";
    onTestFinished(() => {
      localStorage.removeItem(key);
    });
    const on = recording();
    const app = await renderApp("/settings/display", { on });
    const row = () => main().findByRole<HTMLInputElement>("switch", { name: "Keep the post form on timelines" });
    expect((await row()).checked).toBe(false);
    const before = on.sent.length;

    await app.user.click(await row());
    expect((await row()).checked).toBe(true);
    expect(localStorage.getItem(key)).toBe("on");

    await app.navigate("/home");
    const c = await standing();
    await paste(app, c.text, words);
    await app.user.click(button(c, "Post"));
    await standingWith("");
    await waitFor(() => {
      expect(timeline()[0]).toContain(words);
    });
    // Written and left: the draft the server is sent says nothing of the choice either.
    await paste(app, c.text, left);
    await app.navigate("/settings/display");

    await app.user.click(await row());
    expect((await row()).checked).toBe(false);
    expect(localStorage.getItem(key)).toBeNull();
    await app.navigate("/home");
    await main().findByRole("feed", { name: "Home timeline" });
    expect(standingNow()).toEqual([]);

    // The app went on asking the server: it posted, saved a draft and read screens anew.
    const since = on.sent.slice(before);
    const lines = since.map((request) => request.split("\n")[0] ?? "");
    expect(lines.filter((line) => /^POST \S+\/(statuses|drafts)$/.test(line))).toHaveLength(2);
    expect(lines.filter((line) => line.includes("/preferences") && !line.startsWith("GET "))).toEqual([]);
    expect(since.filter((request) => /composer|on[-_ ]?screen|post[-_ ]?form|keep/i.test(request))).toEqual([]);

    // Let go of the draft the page keeps, for the tests after this one.
    await dialogWith(app, left);
    await app.user.keyboard("{Escape}");
    await noDialog();
  }),
);

// The strings are in the catalogs, in ja too.

test(
  "in Japanese the composer on Home, its drafts' menu and the notice of a discarded post read in Japanese",
  writing(async () => {
    keeping();
    const app = await renderApp("/home", {
      locale: "ja",
      preferences: { locale: "ja", locale_follows_browser: false },
    });
    const region = await main().findByRole("region", { name: "新しい投稿" });
    const text = await within(region).findByRole("textbox", { name: "本文" });
    await within(region).findByRole("button", { name: "画像を添付" });

    expect(text.getAttribute("aria-placeholder")).toBe("いまどうしてる？");
    expect(within(region).getByRole("button", { name: "絵文字を入れる" })).toBeDefined();
    expect(within(region).getByRole("button", { name: "投稿する" }).hasAttribute("disabled")).toBe(true);

    await paste(app, text, "下書きにしない投稿");
    await app.user.click(within(region).getByRole("button", { name: "下書き" }));
    const menu = await screen.findByRole("menu", { name: "下書き" });
    expect(items(menu)).toEqual(["下書きに保存", "下書きと予約投稿", "投稿を破棄"]);
    await app.user.click(within(menu).getByRole("menuitem", { name: "投稿を破棄" }));

    const discarded = await notice("投稿を破棄しました");
    expect(within(discarded).getByRole("button", { name: "元に戻す" })).toBeDefined();
    expect(heldBy(text)).toBe("");
  }),
);
