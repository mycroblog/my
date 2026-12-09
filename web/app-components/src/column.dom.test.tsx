// SPDX-License-Identifier: AGPL-3.0-only

// A timeline's column, from what a timeline hook gives it: its posts as the entries of a named feed, and what it says
// and offers while the timeline loads, fails, is empty, or has more, and a list's column (ListColumn) given its
// states, each drawn through the design system's placeholder slot; and how it draws a timeline longer than a screen
// when it shows (#3723): the entries of its first screen first, then the rest. What a feed is to assistive technology
// and to the keyboard is the design system's (feed.dom.test.tsx).

import { describe, expect, onTestFinished, test } from "bun:test";
import { I18nProvider, RestoringPosition } from "@my/design-system";
import { act, cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { flushSync } from "react-dom";
import { createRoot } from "react-dom/client";
import { Column, ListColumn, type ColumnPostStates, type ColumnStates, type ColumnTimeline } from "./column";
import { inLocale, lena, status as post } from "./test/post";

const status = (id: string) =>
  post({ id, account: { ...lena, display_name: `Author of ${id}` }, content: `<p>Post ${id}</p>` });

/** The states a test's column says: an empty state of its own, the posts' words for the rest. */
const states: ColumnPostStates = { empty: { icon: "home", text: "Nobody posted here yet." } };

/** The column of a timeline with `over`, alone in the document, and what it asked of the timeline, in order. */
function column(over: Partial<ColumnTimeline> = {}, locale = "en") {
  cleanup();
  const asked: string[] = [];
  inLocale(
    <Column
      label="Home"
      statuses={[]}
      status="success"
      error={null}
      hasNextPage={false}
      isFetchingNextPage={false}
      failedNextPage={false}
      fetchNextPage={() => asked.push("next")}
      refetch={() => asked.push("again")}
      {...over}
      states={states}
    />,
    locale,
  );
  return asked;
}

const feed = (busy?: boolean) =>
  screen.getByRole("feed", busy === undefined ? { name: "Home" } : { name: "Home", busy });

/** The notice of the column, by its role: what it says without its button's words, and its buttons. */
function notice(role: "status" | "alert") {
  const found = screen.queryAllByRole(role).filter((element) => element.textContent !== "");
  const [one] = found;
  if (one === undefined || found.length > 1) return undefined;
  const buttons = within(one).queryAllByRole("button");
  const said = buttons.reduce((text, button) => text.replace(button.textContent, ""), one.textContent).trim();
  return { said, buttons: buttons.map((button) => button.textContent) };
}

/** The statuses of the column that say something: the column keeps an empty one in place for what it says later. */
const saying = () => screen.queryAllByRole("status").filter((element) => element.textContent !== "");

/** The one status of the column that says something. */
function sayingOne(): HTMLElement {
  const [one, ...more] = saying();
  if (one === undefined || more.length > 0) throw new Error(`test: ${String(saying().length)} statuses say something`);
  return one;
}

describe("the feed", () => {
  test("its posts are the articles of a named feed, each with its position, in order", () => {
    column({ statuses: [status("a"), status("b")] });

    const entries = within(feed(false)).getAllByRole("article");
    expect(entries.map((entry) => entry.getAttribute("aria-posinset"))).toEqual(["1", "2"]);
    expect(entries.map((entry) => entry.getAttribute("aria-setsize"))).toEqual(["2", "2"]);
    expect(within(feed()).getByRole("article", { name: "Author of a" }) === entries[0]).toBe(true);
    expect(within(feed()).getByRole("article", { name: "Author of b" }) === entries[1]).toBe(true);
  });

  test("while more may follow, its size is unknown", () => {
    column({ statuses: [status("a")], hasNextPage: true });

    expect(within(feed()).getByRole("article").getAttribute("aria-setsize")).toBe("-1");
  });

  test("what the reader asks of a post reaches the screen", async () => {
    const user = userEvent.setup();
    const actions: unknown[] = [];
    cleanup();
    inLocale(
      <Column
        label="Home"
        statuses={[status("a"), status("b")]}
        status="success"
        error={null}
        hasNextPage={false}
        isFetchingNextPage={false}
        failedNextPage={false}
        fetchNextPage={() => undefined}
        refetch={() => undefined}
        onAction={(action) => actions.push(action)}
        postProps={(shown) => ({ context: <p>{`Context of ${shown.id}`}</p> })}
        states={states}
      />,
    );
    const second = within(screen.getByRole("article", { name: "Author of b" }));

    expect(second.getByText("Context of b")).not.toBeNull();
    await user.click(second.getByRole("button", { name: /^Favourite/ }));

    expect(actions).toEqual([{ type: "favourite", id: "b" }]);
  });
});

describe("its states", () => {
  test("loading the first posts, it says so, and is no feed before it has an entry", () => {
    column({ status: "pending" });

    expect(notice("status")).toEqual({ said: "Loading posts…", buttons: [] });
    expect(screen.queryAllByRole("feed")).toHaveLength(0);
  });

  test("when the first posts failed, it alerts with a retry, which fetches the timeline again", async () => {
    const user = userEvent.setup();
    const asked = column({ status: "error", error: new Error("x") });

    expect(notice("alert")).toEqual({ said: "The posts could not be loaded.", buttons: ["Try again"] });
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(asked).toEqual(["again"]);
  });

  test("with no posts, it says the timeline's own empty sentence", () => {
    column();

    expect(notice("status")).toEqual({ said: "Nobody posted here yet.", buttons: [] });
  });

  test("loading more, it is busy and says so under its posts", () => {
    column({ statuses: [status("a")], hasNextPage: true, isFetchingNextPage: true });

    expect(feed(true)).not.toBeNull();
    expect(notice("status")).toEqual({ said: "Loading more posts…", buttons: [] });
    const said = screen.getByText("Loading more posts…");
    expect(screen.getByRole("article").compareDocumentPosition(said) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
  });

  // As TanStack Query gives a next page that failed: the query's status is error, with the pages fetched before.
  test("when more failed, it alerts with a retry under the posts, which fetches the next page", async () => {
    const user = userEvent.setup();
    const failed = { status: "error", error: new Error("x"), failedNextPage: true } as const;
    const asked = column({ ...failed, statuses: [status("a")], hasNextPage: true });

    expect(notice("alert")).toEqual({ said: "More posts could not be loaded.", buttons: ["Try again"] });
    expect(screen.getByRole("article")).not.toBeNull();
    await user.click(screen.getByRole("button", { name: "Try again" }));

    expect(asked).toEqual(["next"]);
  });

  test("while the retry of more loads, it says that more load", () => {
    const failed = { status: "error", error: new Error("x"), failedNextPage: true } as const;
    column({ ...failed, statuses: [status("a")], hasNextPage: true, isFetchingNextPage: true });

    expect(notice("status")).toEqual({ said: "Loading more posts…", buttons: [] });
    expect(notice("alert")).toBeUndefined();
  });

  test("with posts and nothing to say, it shows no notice", () => {
    column({ statuses: [status("a")] });

    expect(notice("status")).toBeUndefined();
    expect(notice("alert")).toBeUndefined();
  });

  test("its words are in the reader's language", () => {
    column({ status: "pending" }, "ja");

    expect(notice("status")).toEqual({ said: "投稿を読み込んでいます…", buttons: [] });
  });
});

describe("a timeline's column given its states, drawn through the placeholder slot (#3986)", () => {
  const states: ColumnPostStates = {
    empty: {
      icon: "home",
      text: "Follow someone to fill your home.",
      action: { label: "Find people", href: "/explore" },
    },
  };

  /** The column of a timeline with `over` and the states above, alone in the document. */
  function column(over: Partial<ColumnTimeline> = {}) {
    cleanup();
    inLocale(
      <Column
        label="Home"
        statuses={[]}
        status="success"
        error={null}
        hasNextPage={false}
        isFetchingNextPage={false}
        failedNextPage={false}
        fetchNextPage={() => undefined}
        refetch={() => undefined}
        states={states}
        {...over}
      />,
    );
  }

  test("with no posts, it says the screen's own empty sentence with its action", () => {
    column();

    const empty = sayingOne();
    expect(empty.getAttribute("aria-busy")).toBeNull();
    expect(within(empty).getByText("Follow someone to fill your home.")).not.toBeNull();
    expect(within(empty).getByRole("link", { name: "Find people" }).getAttribute("href")).toBe("/explore");
    expect(screen.queryAllByText("No posts yet.")).toHaveLength(0);
  });

  test("loading and failing, it says the posts' own words, which the screen did not give", () => {
    column({ status: "pending" });
    expect(screen.getByRole("status", { busy: true }).textContent).toContain("Loading posts…");

    column({ status: "error", error: new Error("x") });
    expect(notice("alert")).toEqual({ said: "The posts could not be loaded.", buttons: ["Try again"] });
  });
});

describe("a list's column, drawn through the placeholder slot (#3986)", () => {
  type Item = { id: string; name: string };
  type Over = Partial<Omit<ColumnTimeline, "statuses">> & { items?: readonly Item[] };

  const states: ColumnStates = {
    loading: "Loading lists…",
    loadingMore: "Loading more lists…",
    failed: "The lists could not be loaded.",
    failedMore: "More lists could not be loaded.",
    empty: { icon: "list", text: "No lists yet.", action: { label: "New list", href: "/lists/new" } },
  };

  /**
   * The column of a list with `over` and the states above changed by `words`, alone in the document, what it asked of
   * the list in order, and `redraw`, which draws it again with others, as a screen does on each change of its query.
   */
  function lists(over: Over = {}, words: Partial<ColumnStates> = {}) {
    cleanup();
    const asked: string[] = [];
    const draw = (now: Over, said: Partial<ColumnStates>) => (
      <I18nProvider locale="en">
        <ListColumn<Item>
          label="Lists"
          items={[]}
          keyOf={(item) => item.id}
          status="success"
          error={null}
          hasNextPage={false}
          isFetchingNextPage={false}
          failedNextPage={false}
          fetchNextPage={() => asked.push("next")}
          refetch={() => asked.push("again")}
          shape="row"
          // A new object on each draw, as a screen writes its words inline.
          states={{ ...states, ...said }}
          {...now}
        >
          {(item) => <p>{item.name}</p>}
        </ListColumn>
      </I18nProvider>
    );
    const { rerender } = render(draw(over, words));
    return {
      asked,
      redraw: (now: Over = {}, said: Partial<ColumnStates> = {}) => {
        rerender(draw(now, said));
      },
    };
  }

  const bakers: readonly Item[] = [{ id: "1", name: "Bakers" }];

  test("loading its first page, it is one busy status that says what loads, its skeletons hidden", () => {
    lists({ status: "pending" });

    const slot = sayingOne();
    expect(slot.getAttribute("aria-busy")).toBe("true");
    const heard = [...slot.children].filter((child) => child.getAttribute("aria-hidden") !== "true");
    expect(heard.map((child) => child.textContent)).toEqual(["Loading lists…"]);
    expect(screen.queryAllByRole("feed")).toHaveLength(0);
  });

  test("while the load lasts, its slot stays the same element, however often the screen draws it again", () => {
    const { redraw } = lists({ status: "pending" });
    const slot = screen.getByRole("status", { busy: true });

    redraw({ status: "pending" });
    redraw({ status: "pending", refreshing: true });
    redraw({ status: "pending", hasNextPage: true });

    expect(screen.getByRole("status", { busy: true }) === slot).toBe(true);
    expect(slot.isConnected).toBe(true);
  });

  test("its first page failed, it alerts with Try again, which fetches the list again and is busy while it does", async () => {
    const user = userEvent.setup();
    const { asked, redraw } = lists({ status: "error", error: new Error("x") });

    expect(notice("alert")).toEqual({ said: "The lists could not be loaded.", buttons: ["Try again"] });
    const alert = screen.getByRole("alert");
    await user.click(within(alert).getByRole("button", { name: "Try again" }));
    expect(asked).toEqual(["again"]);

    redraw({ status: "error", error: new Error("x"), refreshing: true });
    expect(within(screen.getByRole("alert")).getByRole("button", { name: "Try again", busy: true })).not.toBeNull();
    // The alert stays while it tries again: no second alert, no load said over it.
    expect(screen.getByRole("alert") === alert).toBe(true);
    expect(screen.queryAllByRole("status", { busy: true })).toHaveLength(0);
  });

  test("with no item, it says why with its action, and a filter's sentence replaces it while set", () => {
    const { redraw } = lists();

    const empty = sayingOne();
    expect(within(empty).getByText("No lists yet.")).not.toBeNull();
    expect(within(empty).getByRole("link", { name: "New list" }).getAttribute("href")).toBe("/lists/new");

    redraw({}, { filtered: "No lists match. Clear the filter to see them all." });
    expect(sayingOne().textContent).toBe("No lists match. Clear the filter to see them all.");
    expect(screen.queryAllByText("No lists yet.")).toHaveLength(0);
    expect(screen.queryAllByRole("link")).toHaveLength(0);

    redraw();
    expect(within(sayingOne()).getByText("No lists yet.")).not.toBeNull();
  });

  test("with items, it says nothing of empty or filtered, and shows them", () => {
    lists({ items: bakers }, { filtered: "No lists match. Clear the filter to see them all." });

    expect(screen.getByText("Bakers")).not.toBeNull();
    expect(saying()).toHaveLength(0);
    expect(screen.queryAllByRole("alert")).toHaveLength(0);
  });

  test("loading more stays a line under its items, and so does more that failed, whose Try again fetches the next page", async () => {
    const user = userEvent.setup();
    lists({ items: bakers, hasNextPage: true, isFetchingNextPage: true });
    expect(notice("status")).toEqual({ said: "Loading more lists…", buttons: [] });
    const item = screen.getByText("Bakers");
    expect(
      item.compareDocumentPosition(screen.getByText("Loading more lists…")) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).not.toBe(0);

    const { asked } = lists({
      items: bakers,
      hasNextPage: true,
      status: "error",
      error: new Error("x"),
      failedNextPage: true,
    });
    expect(notice("alert")).toEqual({ said: "More lists could not be loaded.", buttons: ["Try again"] });
    expect(screen.getByText("Bakers")).not.toBeNull();
    expect(screen.queryAllByText("The lists could not be loaded.")).toHaveLength(0);
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(asked).toEqual(["next"]);
  });
});

/**
 * The browser's IntersectionObserver, held by the test: `reach` says that everything watched came into view, inside
 * `act` unless the test draws outside it (`inAct: false`).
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
  const callBack = () => {
    for (const { callback, watched, self } of watchers)
      if (watched.length > 0)
        callback(
          watched.map(
            (target) => ({ isIntersecting: true, intersectionRatio: 1, target }) as IntersectionObserverEntry,
          ),
          self,
        );
  };
  return {
    reach: ({ inAct = true } = {}) => {
      if (inAct) act(callBack);
      else callBack();
    },
  };
}

describe("the next page", () => {
  test("near its end with more to come, it asks for the next page", () => {
    const { reach } = watching();
    const asked = column({ statuses: [status("a")], hasNextPage: true });

    reach();

    expect(asked).toEqual(["next"]);
  });

  test("with no more to come, or when more failed, it asks for no more by itself", () => {
    const { reach } = watching();
    const last = column({ statuses: [status("a")] });
    reach();
    expect(last).toEqual([]);

    const failed = column({
      status: "error",
      error: new Error("x"),
      failedNextPage: true,
      statuses: [status("a")],
      hasNextPage: true,
    });
    reach();
    expect(failed).toEqual([]);
  });
});

describe("a timeline longer than its first screen (#3723)", () => {
  /** As many entries as fill the viewport, the column's first screen: one per 150 px of its height, and one more. */
  const firstScreen = () => Math.ceil(window.innerHeight / 150) + 1;

  /** Twenty posts, newest first: more than a first screen holds at any height a test gives. */
  const twenty = Array.from({ length: 20 }, (_, i) => status(String(i + 1)));

  /**
   * Draws the column of a timeline of `statuses` with `over` in a root of the test's own, outside `act`, as the app
   * draws a screen: what is drawn when it shows is in the document as `draw` returns, and what React draws after it
   * (a transition) comes on its scheduler's own turn, which the test waits for. `draw` gives it other statuses.
   */
  function drawn(
    statuses: readonly ReturnType<typeof status>[],
    over: Partial<ColumnTimeline> = {},
    restoring?: boolean,
  ) {
    cleanup();
    const environment = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean };
    const wrapped = environment.IS_REACT_ACT_ENVIRONMENT;
    environment.IS_REACT_ACT_ENVIRONMENT = false;
    const place = document.body.appendChild(document.createElement("div"));
    const root = createRoot(place);
    onTestFinished(() => {
      root.unmount();
      place.remove();
      if (wrapped === undefined) delete environment.IS_REACT_ACT_ENVIRONMENT;
      else environment.IS_REACT_ACT_ENVIRONMENT = wrapped;
    });
    const asked: string[] = [];
    const draw = (shown: readonly ReturnType<typeof status>[]) => {
      const column = (
        <Column
          label="Home"
          statuses={[...shown]}
          status="success"
          error={null}
          hasNextPage={false}
          isFetchingNextPage={false}
          failedNextPage={false}
          fetchNextPage={() => asked.push("next")}
          refetch={() => asked.push("again")}
          {...over}
          states={states}
        />
      );
      flushSync(() => {
        root.render(
          <I18nProvider locale="en">
            {restoring === undefined ? column : <RestoringPosition value={restoring}>{column}</RestoringPosition>}
          </I18nProvider>,
        );
      });
    };
    draw(statuses);
    return { asked, draw };
  }

  /** The names of the posts a test draws: the twenty, and a new one. */
  const twentyAndMore = [...twenty.map((shown) => `Author of ${shown.id}`), "Author of new"];

  /**
   * What the column shows now: the names of its entries in their order, as a reader hears them, whether its feed is
   * busy, and whether it is marked drawing.
   */
  function shows() {
    const named = new Map<HTMLElement, string>();
    for (const name of twentyAndMore)
      for (const entry of within(feed()).queryAllByRole("article", { name })) named.set(entry, name);
    return {
      entries: within(feed())
        .queryAllByRole("article")
        .map((entry) => named.get(entry) ?? "an entry of no post drawn"),
      busy: feed().getAttribute("aria-busy") === "true",
      drawing: document.querySelectorAll("[data-feed-drawing]").length > 0,
    };
  }

  /** Waits until the column has nothing left to draw. */
  const whole = () =>
    waitFor(() => {
      if (document.querySelectorAll("[data-feed-drawing]").length > 0) throw new Error("test: the column still draws");
    });

  const authors = (from: number, to: number) => twentyAndMore.slice(from, to);

  test("it draws the entries of its first screen first, the top ones, then all of them", async () => {
    drawn(twenty);
    const first = firstScreen();

    expect(shows().entries).toEqual(authors(0, first));

    await whole();
    expect(shows().entries).toEqual(authors(0, 20));
  });

  test("its first screen is as many entries as fill the viewport's height", async () => {
    const dom = Reflect.get(window, "happyDOM") as { setViewport: (size: { width: number; height: number }) => void };
    const { innerWidth: width, innerHeight: height } = window;
    dom.setViewport({ width, height: 300 });
    onTestFinished(() => {
      dom.setViewport({ width, height });
    });
    drawn(twenty);

    expect(shows().entries).toEqual(authors(0, 3));

    await whole();
    expect(shows().entries).toHaveLength(20);
  });

  test("while it draws, its feed is busy and marked drawing; once drawn, neither", async () => {
    drawn(twenty);

    expect(shows()).toMatchObject({ busy: true, drawing: true });

    await whole();
    expect(shows()).toMatchObject({ busy: false, drawing: false });
  });

  test("while it draws it asks for no next page, though its end is near; once drawn, it asks once", async () => {
    const { reach } = watching();
    const { asked } = drawn(twenty, { hasNextPage: true });

    reach({ inAct: false });
    expect(asked).toEqual([]);

    await whole();
    await waitFor(() => {
      if (asked.length === 0) reach({ inAct: false });
      expect(asked).toEqual(["next"]);
    });
  });

  test("once drawn, a post taken out of its timeline is gone at once, and a new one is there at once", async () => {
    const { draw } = drawn(twenty);
    await whole();

    draw(twenty.filter((shown) => shown.id !== "3"));
    expect(shows()).toEqual({
      entries: authors(0, 20).filter((name) => name !== "Author of 3"),
      busy: false,
      drawing: false,
    });

    draw([status("new"), ...twenty]);
    expect(shows()).toEqual({ entries: ["Author of new", ...authors(0, 20)], busy: false, drawing: false });
  });

  test("on a screen that brings back the position it was left at, it draws all its entries at once", () => {
    drawn(twenty, {}, true);

    expect(shows()).toEqual({ entries: authors(0, 20), busy: false, drawing: false });
  });

  test("on a screen that does not, it draws its first screen first, as with no screen's word", async () => {
    drawn(twenty, {}, false);

    expect(shows()).toEqual({ entries: authors(0, firstScreen()), busy: true, drawing: true });
    await whole();
  });

  test("a timeline no longer than its first screen is drawn whole at once, and never marked drawing", () => {
    drawn(twenty.slice(0, 2));

    expect(shows()).toEqual({ entries: authors(0, 2), busy: false, drawing: false });
  });
});
