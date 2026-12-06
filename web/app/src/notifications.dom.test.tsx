// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import { renderApp, type AppOptions } from "./test/app";
import { fakeApp } from "./test/server";

test("the address /notifications opens the screen of the reader's notifications, under its title", async () => {
  const app = await renderApp("/notifications", { viewer: "sam" });

  // The tab names the server after the screen.
  expect(app.title()).toBe("Notifications | mycroblog demo");
  const main = screen.getByRole("main");
  expect(within(main).getByRole("heading", { level: 1, name: "Notifications" })).toBeDefined();
  expect(within(main).getByRole("feed", { name: "Notifications" })).toBeDefined();
});

test("a notification's line leads to what it tells of, where the screen's heading takes the focus, and Back returns", async () => {
  const app = await renderApp("/notifications", { viewer: "sam" });
  const feed = within(screen.getByRole("main")).getByRole("feed", { name: "Notifications" });

  await app.user.click(within(feed).getByRole("link", { name: "Yuki 雪 followed you" }));

  const heading = await within(screen.getByRole("main")).findByRole("heading", { level: 1, name: /^Yuki 雪/ });
  expect(app.path()).toBe("/@yuki");
  expect(app.title()).toBe(`${heading.textContent} | mycroblog demo`);
  expect(app.focused()).toBe(heading);

  await app.back();
  expect(app.path()).toBe("/notifications");
  expect(app.title()).toBe("Notifications | mycroblog demo");
});

test("a visitor at the address a push opens is asked to sign in, and the link comes back to that address", async () => {
  const path = "/notifications/01890a5d-ac96-774b-bcce-b302099a8057";
  await renderApp(path, { visitor: true });

  const link = await within(screen.getByRole("main")).findByRole("link", { name: "Sign in" });
  const href = new URL(link.getAttribute("href") ?? "", "http://app.test");
  expect(href.pathname).toBe("/login");
  expect(href.searchParams.get("return_to")).toBe(path);
});

test("a visitor at the notifications is asked to sign in, in their language", async () => {
  await renderApp("/notifications", { visitor: true, locale: "ja" });

  const main = screen.getByRole("main");
  expect(within(main).getByRole("heading", { level: 1, name: "通知" })).toBeDefined();
  expect(within(main).getByRole("link", { name: "ログイン" }).getAttribute("href")).toBe("/login");
});

// What the app around the list adds: a dismissal's notice, and the address a push opens, which the navigation counts.

/** The notifications of sam. */
async function inbox(options: AppOptions = {}) {
  const app = await renderApp("/notifications", { viewer: "sam", ...options });
  const feed = () => within(screen.getByRole("main")).getByRole("feed", { name: "Notifications" });
  return { app, feed };
}

/** The rows of the scenario's notifications that carry something to press: each is found in the feed it is in. */
const rows = {
  follow: (feed: HTMLElement) => within(feed).getByRole("article", { name: "Marco followed you" }),
};

/** How many the navigation says are unread: its Notifications link, which the rail and the tab bar both render. */
const unreadCount = () => {
  const [link] = screen.getAllByRole("link", { name: /^Notifications/ });
  return Number(/(\d+) unread/.exec(link?.textContent ?? "")?.[1] ?? "0");
};

test("a dismissal the server fails brings the notification back with a notice, whose Try again dismisses it for good", async () => {
  const { app, feed } = await inbox({ dismissFails: true });
  const dismissed = app.fake.script("POST /notifications/{id}/dismiss");
  const name = "Marco followed you";
  const shown = () => within(feed()).queryAllByRole("article", { name });

  await app.user.click(within(rows.follow(feed())).getByRole("button", { name: "Dismiss notification" }));

  // The notice is the page's, under the screen.
  const notice = await waitFor(() => {
    const said = screen
      .getAllByRole("status")
      .find((status) => status.textContent.startsWith("The notification could not be dismissed."));
    if (said === undefined) throw new Error("test: no notice says that the dismissal failed");
    return said;
  });
  await waitFor(() => {
    if (shown().length !== 1) throw new Error("test: the notification is not back in the list");
  });
  expect(dismissed.seen).toHaveLength(1);

  await app.user.click(within(notice).getByRole("button", { name: "Try again" }));
  await waitFor(() => {
    if (shown().length !== 0) throw new Error("test: the notification is still in the list");
  });
  expect(dismissed.seen).toHaveLength(2);
  // Kept by the server: the list read again leaves it out.
  const { data: page } = await app.data.api.GET("/notifications");
  expect(page?.items.filter((item) => item.type === "follow" && item.account?.username === "marco")).toHaveLength(0);
});

// Opening the screen reads what it shows (#3821).

test("opening the notifications reads them: the navigation counts none unread, and each that was unread keeps its mark", async () => {
  const on = fakeApp({ viewer: "sam" });
  const marker = on.fake.script("PUT /notifications/marker");
  const { data: page } = await on.data.api.GET("/notifications");
  const newest = page?.items[0]?.id ?? "none";
  const { feed } = await inbox({ on });

  await marker.served();
  await waitFor(() => {
    expect(unreadCount()).toBe(0);
  });
  expect(marker.seen.map((s) => s.body.last_read_id)).toEqual([newest]);
  expect(within(feed()).getAllByRole("img", { name: "Unread" })).toHaveLength(3);
});

test("the address of the Mentions tab reads the mentions alone, and the navigation counts the rest", async () => {
  // Every notification of sam unread: Yuki's three mentions among eleven.
  const on = fakeApp({ viewer: "sam", unreadNotifications: 11 });
  const read = on.fake.script("POST /notifications/{id}/read");
  const marker = on.fake.script("PUT /notifications/marker");
  await renderApp("/notifications?tab=mentions", { on });

  await waitFor(() => {
    expect(read.seen).toHaveLength(3);
  });
  await waitFor(() => {
    expect(unreadCount()).toBe(8);
  });
  expect(marker.seen).toHaveLength(0);
});

// The notification a push or an email opens.

test("the address of a notification a push opens reads it, and the reader goes on to what it tells of", async () => {
  const on = fakeApp({ viewer: "sam" });
  const marker = on.fake.script("PUT /notifications/marker");
  const { data: page } = await on.data.api.GET("/notifications");
  // The oldest of the three unread: the favourite of Hana.
  const oldest = page?.items[2]?.id ?? "none";
  const app = await renderApp(`/notifications/${oldest}`, { on });
  await waitFor(() => {
    if (!/^\/@sam\/status\/[^/]+$/.test(app.path())) throw new Error(`test: the app is at ${app.path()}`);
  });
  await waitFor(() => {
    expect(unreadCount()).toBe(2);
  });
  expect(marker.seen.map((s) => s.body.last_read_id)).toEqual([oldest]);
});
