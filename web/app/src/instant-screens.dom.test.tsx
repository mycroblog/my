// SPDX-License-Identifier: AGPL-3.0-only

// A screen changes at once (#3715, ADR-0028 §6): no screen's loader waits for its data, on the app's first screen or
// after it. A screen the cache lacks shows its own state of waiting while its read is held, then what it read; a list a
// write marked shows what the cache held, the feed's mark at its top saying that what is new is being read, then the
// written change once the read again answers; a next page read at the feed's end shows no such mark. A change between
// the places of the navigation (Home, Local, Federated) runs no View Transition, while a push and a pop still do. What
// the feed's mark is in each state is the design system's test (pull.dom.test.tsx), where it stands at each width the
// catalog's (layout/feed.spec.ts).

import { expect, onTestFinished, test } from "bun:test";
import { scenario, type FakeOptions } from "@my/e2e/fake";
import { act, screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { feedOf, postOf } from "./test/posts";
import { fakeApp } from "./test/server";
import { rail } from "./test/viewport";

/** What the feed's mark says while its first page is read again behind its entries. */
const loadingNewer = "Loading what’s new…";

/** Whether a live region of the screen says that what is new is being read. */
const saysLoadingNewer = () =>
  main()
    .queryAllByRole("status")
    .some((status) => status.textContent.includes(loadingNewer));

/** The live regions of the screen that say something. */
const said = () =>
  main()
    .queryAllByRole("status")
    .map((status) => status.textContent.trim())
    .filter((text) => text !== "");

/** The first-level heading of the screen in place. */
const heading = () => main().getByRole("heading", { level: 1 }).textContent;

test("a timeline the cache lacks is in place before its read answers, waiting, then shows what it read", async () => {
  const app = await renderApp("/lists");
  const read = app.fake.script("GET /timelines/local", { hold: "request" });

  await app.navigate("/local");
  await read.arrived();

  expect(app.path()).toBe("/local");
  expect(heading()).toBe("Local");
  expect(said()).toContain("Loading posts…");
  expect(main().queryAllByRole("article")).toHaveLength(0);

  read.release();
  const feed = await feedOf("Local timeline");
  await waitFor(() => {
    expect(within(feed).getAllByRole("article").length).toBeGreaterThan(0);
  });
  expect(said()).not.toContain("Loading posts…");
});

test("the app's first screen is in place before its read answers", async () => {
  const on = fakeApp();
  const read = on.fake.script("GET /timelines/local", { hold: "request" });

  const app = await renderApp("/local", { on });
  await read.arrived();

  expect(app.path()).toBe("/local");
  expect(heading()).toBe("Local");
  expect(said()).toContain("Loading posts…");

  read.release();
  const feed = await feedOf("Local timeline");
  await waitFor(() => {
    expect(within(feed).getAllByRole("article").length).toBeGreaterThan(0);
  });
});

test("a profile's posts the cache lacks: the profile is in place, its posts waiting, before they answer", async () => {
  const app = await renderApp("/lists");
  const read = app.fake.script("GET /accounts/{id}/statuses", { hold: "request" });

  await app.navigate("/@sam");
  await read.arrived();

  expect(app.path()).toBe("/@sam");
  expect(heading()).toMatch(/^Sam Rivera/);
  expect(words(screen.getByRole("tabpanel"))).toContain("Loading posts…");

  read.release();
  await waitFor(() => {
    expect(within(screen.getByRole("tabpanel")).getAllByRole("article").length).toBeGreaterThan(0);
  });
});

test("an administration screen the cache lacks is in place, waiting, before its read answers", async () => {
  const app = await renderApp("/lists", { viewer: "hana" });
  const read = app.fake.script("GET /admin/settings", { hold: "request" });

  await app.navigate("/admin/settings/general");
  await read.arrived();

  expect(app.path()).toBe("/admin/settings/general");
  expect(heading()).toBe("General");
  expect(said()).toContain("Loading the settings…");

  read.release();
  await main().findByRole("button", { name: "Save" });
});

const sam = "Sam Rivera";
const rye = "The rye came out dense.";
const starter = "The starter doubled overnight.";
const crumb = "The crumb is finally open.";

/** A server where the reader follows sam, and favourited sam's `older` and then `newer`, and not `other`. */
const favourited: FakeOptions = {
  seed: {
    people: scenario.people,
    follows: [{ follower: "yuki", followee: "sam" }],
    posts: [
      { key: "other", author: "sam", text: rye, visibility: "public", language: "en" },
      { key: "older", author: "sam", text: starter, visibility: "public", language: "en" },
      { key: "newer", author: "sam", text: crumb, visibility: "public", language: "en" },
    ],
    interactions: [
      { kind: "favourite", by: "yuki", post: "older" },
      { kind: "favourite", by: "yuki", post: "newer" },
    ],
  },
};

/** The texts of the posts the favourites list, in their order. */
const favourites = async () =>
  within(await feedOf("Favourites"))
    .queryAllByRole("article")
    .map((post) => [rye, starter, crumb].find((text) => post.textContent.includes(text)));

/** Waits until the favourites list the posts of `texts`, in their order. */
const lists = (texts: readonly (string | undefined)[]) =>
  waitFor(async () => {
    const now = await favourites();
    if (JSON.stringify(now) !== JSON.stringify(texts))
      throw new Error(`test: the favourites list ${JSON.stringify(now)}`);
  });

test("a favourite made on another screen: the favourites show what they held at once, marked as read again, then the new one once the read answers", async () => {
  const app = await renderApp("/favourites", favourited);
  await lists([crumb, starter]);

  await app.navigate("/home");
  const write = app.fake.script("POST /statuses/{id}/favourite");
  await app.user.click(
    within(postOf(await feedOf("Home timeline"), sam, rye)).getByRole("button", { name: /^Favourite/, pressed: false }),
  );
  await write.served();

  const read = app.fake.script("GET /favourites", { hold: "request" });
  await app.navigate("/favourites");
  await read.arrived();

  expect(app.path()).toBe("/favourites");
  expect(heading()).toBe("Favourites");
  expect(await favourites()).toEqual([crumb, starter]);
  expect(saysLoadingNewer()).toBe(true);

  read.release();
  await lists([rye, crumb, starter]);
  await waitFor(() => {
    expect(saysLoadingNewer()).toBe(false);
  });
});

/**
 * The browser's IntersectionObserver, held by the test until it ends: `reach` says that everything watched came into
 * view, as the end of a feed does when the reader scrolls to it. happy-dom's observer never calls back.
 */
function watching() {
  const watchers: { callback: IntersectionObserverCallback; watched: Element[]; self: IntersectionObserver }[] = [];
  const real = globalThis.IntersectionObserver;
  class Held implements IntersectionObserver {
    readonly root = null;
    readonly rootMargin = "";
    readonly scrollMargin = "";
    readonly thresholds = [];
    readonly #watcher: (typeof watchers)[number];
    constructor(callback: IntersectionObserverCallback) {
      this.#watcher = { callback, watched: [], self: this };
      watchers.push(this.#watcher);
    }
    observe(target: Element) {
      this.#watcher.watched.push(target);
    }
    unobserve(target: Element) {
      this.#watcher.watched = this.#watcher.watched.filter((element) => element !== target);
    }
    disconnect() {
      this.#watcher.watched = [];
    }
    takeRecords() {
      return [];
    }
  }
  globalThis.IntersectionObserver = Held;
  onTestFinished(() => {
    globalThis.IntersectionObserver = real;
  });
  return {
    reach: () => {
      act(() => {
        for (const { callback, watched, self } of watchers)
          if (watched.length > 0)
            callback(
              watched.map(
                (target) => ({ isIntersecting: true, intersectionRatio: 1, target }) as IntersectionObserverEntry,
              ),
              self,
            );
      });
    },
  };
}

test("a next page read at the feed's end shows no mark of reading what is new", async () => {
  const { reach } = watching();
  const app = await renderApp("/");
  const feed = await feedOf("Home timeline");
  const first = await waitFor(() => {
    const shown = within(feed).getAllByRole("article").length;
    if (shown === 0) throw new Error("test: the home timeline shows no post yet");
    return shown;
  });
  const next = app.fake.script("GET /timelines/home", { hold: "request" });

  reach();
  await next.arrived();

  // The read is of the next page: it names the cursor the first page gave.
  expect(new URL(next.seen[0]?.url ?? "https://x.test").searchParams.has("cursor")).toBe(true);
  expect(saysLoadingNewer()).toBe(false);

  next.release();
  await waitFor(() => {
    expect(within(feed).getAllByRole("article").length).toBeGreaterThan(first);
  });
  expect(saysLoadingNewer()).toBe(false);
});

/**
 * Counts the View Transitions the app starts from now until the test ends: the browser's `startViewTransition`, which
 * no simulation has, in its place, running the change at once.
 */
function viewTransitions(): { count: () => number } {
  let started = 0;
  Reflect.set(document, "startViewTransition", (given: unknown) => {
    started += 1;
    const update =
      typeof given === "function" ? (given as () => unknown) : (given as { update?: () => unknown }).update;
    const done = Promise.resolve(update?.()).then(() => undefined);
    return { finished: done, ready: done, updateCallbackDone: done, skipTransition: () => undefined, types: new Set() };
  });
  onTestFinished(() => {
    Reflect.deleteProperty(document, "startViewTransition");
  });
  return { count: () => started };
}

/** Presses the place `name` of the rail, and returns once the app is at `path`. */
async function toPlace(app: TestApp, name: string, path: string) {
  await app.user.click(within(rail()).getByRole("link", { name }));
  await app.arrived(path);
}

/**
 * A server where every timeline holds one post of sam, whom the reader follows. How a navigation moves reads its paths
 * alone; the scenario's timelines, drawn whole on each of its six screens, took two seconds of a core, which a loaded
 * machine stretched past the test's limit.
 */
const onePost: FakeOptions = {
  seed: {
    people: scenario.people,
    follows: [{ follower: "yuki", followee: "sam" }],
    posts: [{ key: "rye", author: "sam", text: rye, visibility: "public", language: "en" }],
  },
};

test("between the places of the navigation no View Transition runs; a push and a pop still run one", async () => {
  const transitions = viewTransitions();
  const app = await renderApp("/", onePost);
  await feedOf("Home timeline");
  const before = app.moves().length;

  await toPlace(app, "Local", "/local");
  await toPlace(app, "Federated", "/public");
  await toPlace(app, "Home", "/home");

  expect(app.moves().slice(before)).toEqual(["none", "none", "none"]);
  expect(transitions.count()).toBe(0);

  await app.navigate("/@sam");
  expect(app.moves().at(-1)).toBe("push");
  expect(transitions.count()).toBe(1);

  await app.back();
  expect(app.path()).toBe("/home");
  expect(app.moves().at(-1)).toBe("pop");
  expect(transitions.count()).toBe(2);
});
