// SPDX-License-Identifier: AGPL-3.0-only

// Opening the notifications reads them (#3821): the visit of the screen reads what its tab lists while the page is
// visible, the count drops when the server answers, and the notifications that were unread keep their mark until the
// screen is opened again. Neither a click nor a scroll reads, and there is no "Mark all as read".

import { afterEach, expect, test } from "bun:test";
import { receiveNotification, useUnreadNotifications, type NotificationFilter } from "@my/app-data";
import { fakeHost, type FakeOptions } from "@my/e2e/fake";
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { PostActions } from "../post-actions";
import { dataOn, fakeData, renderFeature } from "../test/feature";
import { Notifications } from "./notifications";
import { loadNotifications } from "./load";

// The scenario's notifications of sam, newest first: Hana reacted to, boosted and favourited sam's post, Yuki
// favourited it, Yuki mentioned sam in three posts, then Marco, Layla, Yuki and Hana followed sam. Unless a test says
// otherwise, the reader has not read the three newest.

/** Every notification of the scenario unread. */
const everything = { unreadNotifications: 11 } as const;

/** What the page says of itself: visible, or hidden behind another tab or app. */
let visibility: DocumentVisibilityState = "visible";

/** The page hidden or shown, as the browser tells it: the state, then `visibilitychange`. */
async function pageIs(state: DocumentVisibilityState) {
  visibility = state;
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => visibility });
  await act(async () => {
    document.dispatchEvent(new Event("visibilitychange"));
    await Promise.resolve();
  });
}

afterEach(() => {
  cleanup();
  visibility = "visible";
  Reflect.deleteProperty(document, "visibilityState");
});

/** The count of unread notifications the app shows elsewhere (the navigation's), beside the screen. */
function Count() {
  const count = useUnreadNotifications();
  return <output aria-label="Unread count">{count === undefined ? "unknown" : String(count)}</output>;
}

/** The count the app shows now; `undefined` while it is not known. */
const count = () => {
  const said = screen.getByRole("status", { name: "Unread count" }).textContent;
  return said === "unknown" ? undefined : Number(said);
};

const feed = () => screen.getByRole("feed", { name: "Notifications" });
/** How many notifications of the list carry the Unread mark. */
const marks = () => within(feed()).queryAllByRole("img", { name: "Unread" }).length;

/** The screen drawn on `made`'s data under `filter`, as a route opens it; returns the reader's hands. */
async function draw(made: ReturnType<typeof fakeData>, filter: NotificationFilter = "all") {
  await loadNotifications(made.data);
  const user = renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <Count />
      <Notifications instance={fakeHost} defaultFilter={filter} />
    </PostActions>,
  );
  await waitFor(() => {
    if (within(feed()).queryAllByRole("article").length === 0) throw new Error("test: the list is not drawn yet");
  });
  return user;
}

/**
 * sam's notifications on a server of `options`, with the reads the server was asked counted: `moves()` the places the
 * marker was asked to move to, `alone()` the notifications read on their own. `id(n)` is the `n`th notification, 0 the
 * newest.
 */
async function server(options: FakeOptions = {}) {
  const made = fakeData({ viewer: "sam", ...options });
  const { data: page } = await made.data.api.GET("/notifications");
  const id = (n: number) => page?.items[n]?.id ?? `no notification ${String(n)}`;
  const marker = made.fake.script("PUT /notifications/marker");
  const one = made.fake.script("POST /notifications/{id}/read");
  return {
    ...made,
    id,
    moves: () => marker.seen.map((s) => s.body.last_read_id),
    alone: () => one.seen.map((s) => s.url.pathname.split("/").at(-2)),
  };
}

/** Lets the screen's effects and the writes they started run, for a test that asserts that nothing was asked. */
const settled = () =>
  act(async () => {
    await Bun.sleep(20);
  });

test("opening the screen moves the server's marker to the newest notification, and the count drops to zero", async () => {
  const on = await server();
  await draw(on);

  await waitFor(() => {
    expect(count()).toBe(0);
  });
  expect(on.moves()).toEqual([on.id(0)]);
  expect(on.alone()).toEqual([]);
});

test("the count drops when the server answers the marker's move, not before", async () => {
  const on = await server();
  const held = on.fake.script("PUT /notifications/marker", { hold: "response" });
  await draw(on);
  await held.served();

  expect(count()).toBe(3);
  held.release();
  await waitFor(() => {
    expect(count()).toBe(0);
  });
});

test("the reader's other devices read none unread once the screen opened on one", async () => {
  const on = await server();
  await draw(on);
  await waitFor(() => {
    expect(count()).toBe(0);
  });

  const other = dataOn(on.fake);
  const { data: marker } = await other.data.api.GET("/notifications/marker");
  expect(marker).toEqual({ last_read_id: on.id(0), unread_count: 0 });
});

test("a visit with nothing unread asks the server nothing", async () => {
  const on = await server({ unreadNotifications: 0 });
  await draw(on);
  await settled();

  expect(on.moves()).toEqual([]);
  expect(on.alone()).toEqual([]);
  expect(count()).toBe(0);
});

test("the notifications that were unread keep their mark for the visit, and the next visit shows none", async () => {
  const on = await server();
  await draw(on);
  await waitFor(() => {
    expect(count()).toBe(0);
  });
  expect(marks()).toBe(3);
  for (const name of ["Hana 花 boosted your post", "Hana 花 favourited your post"])
    expect(within(within(feed()).getByRole("article", { name })).getAllByRole("img", { name: "Unread" })).toHaveLength(
      1,
    );

  // The screen left and opened again, in the same app.
  cleanup();
  await draw(on);
  await settled();
  expect(marks()).toBe(0);
  expect(on.moves()).toEqual([on.id(0)]);
});

test("the next visit on another device shows no mark either", async () => {
  const on = await server();
  await draw(on);
  await waitFor(() => {
    expect(count()).toBe(0);
  });

  cleanup();
  await draw(dataOn(on.fake));
  await settled();
  expect(marks()).toBe(0);
  expect(count()).toBe(0);
});

test("under Mentions only the mentions are read, each on its own, and the rest stay unread until All opens", async () => {
  const on = await server(everything);
  const user = await draw(on, "mentions");

  // Yuki's three mentions are the fifth to the seventh newest; the four follows under them stay unread.
  await waitFor(() => {
    expect(count()).toBe(8);
  });
  expect(on.alone().toSorted()).toEqual([on.id(4), on.id(5), on.id(6)].toSorted());
  expect(on.moves()).toEqual([]);
  expect(marks()).toBe(3);

  await user.click(screen.getByRole("tab", { name: "All" }));
  await waitFor(() => {
    expect(count()).toBe(0);
  });
  expect(on.moves()).toEqual([on.id(0)]);
});

test("a notification that arrives while the screen is visible is read, and keeps its mark for the visit", async () => {
  const on = await server();
  await draw(on);
  await waitFor(() => {
    expect(count()).toBe(0);
  });

  const arrived = on.fake.newNotification();
  act(() => {
    receiveNotification(on.data, arrived);
  });

  await waitFor(() => {
    expect(on.moves()).toEqual([on.id(0), arrived.id]);
  });
  await waitFor(() => {
    expect(count()).toBe(0);
  });
  expect(marks()).toBe(4);
});

test("while the page is hidden opening the screen reads nothing, and it reads once the page shows", async () => {
  await pageIs("hidden");
  const on = await server();
  await draw(on);
  await settled();

  expect(on.moves()).toEqual([]);
  expect(count()).toBe(3);
  expect(marks()).toBe(3);

  await pageIs("visible");
  await waitFor(() => {
    expect(count()).toBe(0);
  });
  expect(on.moves()).toEqual([on.id(0)]);
  expect(marks()).toBe(3);
});

test("a notification that arrives while the page is hidden is read once it shows", async () => {
  const on = await server();
  await draw(on);
  await waitFor(() => {
    expect(count()).toBe(0);
  });

  await pageIs("hidden");
  const arrived = on.fake.newNotification();
  act(() => {
    receiveNotification(on.data, arrived);
  });
  await settled();
  expect(on.moves()).toEqual([on.id(0)]);
  expect(count()).toBe(1);

  await pageIs("visible");
  await waitFor(() => {
    expect(count()).toBe(0);
  });
  expect(on.moves()).toEqual([on.id(0), arrived.id]);
  expect(marks()).toBe(4);
});

test("neither a click on a notification nor a scroll reads it", async () => {
  // Hidden, so that the visit reads nothing and a read can only come from the click or the scroll.
  await pageIs("hidden");
  const on = await server();
  const user = await draw(on);
  await settled();

  await user.click(within(feed()).getByRole("article", { name: "Hana 花 boosted your post" }));
  fireEvent.scroll(window);
  fireEvent.scroll(feed());
  await settled();

  expect(on.moves()).toEqual([]);
  expect(on.alone()).toEqual([]);
  expect(count()).toBe(3);
});

test("there is no Mark all as read", async () => {
  const on = await server();
  await draw(on);

  expect(screen.queryAllByRole("button", { name: /mark all as read/i })).toHaveLength(0);
  expect(screen.queryAllByRole("menuitem", { name: /mark all as read/i })).toHaveLength(0);
});
