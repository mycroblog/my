// SPDX-License-Identifier: AGPL-3.0-only

// The server's announcements: the line above the home timeline that counts the unread and leads to their list, where
// one the reader opens is read. The reader is Sam, who has read none of the scenario's three.

import { expect, test } from "bun:test";
import type { Announcement } from "@my/app-data";
import { scenario } from "@my/e2e/fake";
import { waitFor, within } from "@testing-library/react";
import { main, renderApp } from "./test/app";
import { fakeApp } from "./test/server";

test("a line above the home timeline counts the unread announcements and leads to the list, where one opened is read", async () => {
  const [opened] = scenario.announcements;
  if (opened === undefined) throw new Error("test: the scenario has no announcement");
  const all = scenario.announcements.length;
  // The line stands above the timeline whatever it holds: the server has the announcements and no post.
  const app = await renderApp("/", {
    viewer: "sam",
    seed: { people: scenario.people, announcements: scenario.announcements },
  });

  await app.user.click(await main().findByRole("link", { name: `${String(all)} unread announcements` }));

  expect(await main().findByRole("heading", { level: 1, name: "Announcements" })).toBeDefined();
  const entry = await main().findByRole("article", { name: opened.title });
  expect(within(entry).getByRole("img", { name: "Unread" })).toBeDefined();
  const read = app.fake.script("POST /announcements/{id}/read");
  await app.user.click(within(entry).getByRole("link", { name: opened.title }));
  expect(await main().findByRole("heading", { level: 1, name: opened.title })).toBeDefined();
  await read.arrived();

  await app.navigate("/");
  expect(await main().findByRole("link", { name: `${String(all - 1)} unread announcements` })).toBeDefined();
});

// Home's banner, Notifications and Announcements agree on which announcements are unread (#3930). Yuki read "Welcome
// to the demo server…" of the scenario's three. The fake sends no notification of an announcement but one of each
// server notice (`everyKind: "notices"`), so its page is scripted: it holds the three newest notifications, which
// become one of each announcement, as the server answers them when the page is read, unread by the marker as on the demo.

test("Home's banner, Notifications and Announcements agree on the unread announcements, before and after one is read", async () => {
  const welcome = "Welcome to the demo server: read the rules before you post";
  const emoji = "Custom emoji requests are open";
  const maintenance = "Scheduled maintenance on Sunday, 03:00–04:00 UTC";
  // No post: home is drawn twice here for the line above its timeline, and the scenario's posts under it would be most
  // of what the test draws.
  const on = fakeApp({
    everyKind: "notices",
    seed: { people: scenario.people, announcements: scenario.announcements },
  });
  const { data: list } = await on.data.api.GET("/announcements");
  const announcements: readonly Announcement[] = list?.items ?? [];
  expect(announcements.map((a) => [a.title, a.read])).toEqual([
    [maintenance, false],
    [emoji, false],
    [welcome, true],
  ]);
  const reads = on.fake.script("POST /announcements/{id}/read");
  const read = (a: Announcement) => a.read || reads.seen.some((s) => s.url.pathname.split("/").at(-2) === a.id);
  on.fake.script("GET /notifications", {
    change: (page) => ({
      ...page,
      items: page.items
        .filter((n) => n.type !== "announcement")
        .slice(0, announcements.length)
        .map((n, i) => {
          const a = announcements[i];
          if (a === undefined) return n;
          // What an announcement's notification does not carry: the parts of the notice it was.
          const {
            status: _status,
            account: _account,
            reaction: _reaction,
            scheduled_status_failure: _failure,
            ...kept
          } = n;
          return { ...kept, type: "announcement" as const, announcement: { ...a, read: read(a) } };
        }),
    }),
  });
  const app = await renderApp("/", { on });

  /** The titles whose notifications carry the Unread mark on the Notifications screen. */
  const unreadNotified = async () => {
    const feed = await main().findByRole("feed", { name: "Notifications" });
    await within(feed).findByRole("article", { name: (name) => name.includes(maintenance) });
    return [maintenance, emoji, welcome].filter(
      (title) =>
        within(within(feed).getByRole("article", { name: (name) => name.includes(title) })).queryAllByRole("img", {
          name: "Unread",
        }).length > 0,
    );
  };
  /** The titles the Announcements screen marks unread. */
  const unreadListed = async () => {
    await main().findByRole("article", { name: welcome });
    return [maintenance, emoji, welcome].filter(
      (title) =>
        within(main().getByRole("article", { name: title })).queryAllByRole("img", { name: "Unread" }).length > 0,
    );
  };

  expect(await main().findByRole("link", { name: "2 unread announcements" })).toBeDefined();
  await app.navigate("/notifications");
  expect(await unreadNotified()).toEqual([maintenance, emoji]);
  await app.navigate("/announcements");
  expect(await unreadListed()).toEqual([maintenance, emoji]);

  // The reader opens one of the two and reads it.
  await app.user.click(within(main().getByRole("article", { name: emoji })).getByRole("link", { name: emoji }));
  expect(await main().findByRole("heading", { level: 1, name: emoji })).toBeDefined();
  await reads.served();

  await app.navigate("/notifications");
  await waitFor(async () => {
    expect(await unreadNotified()).toEqual([maintenance]);
  });
  await app.navigate("/announcements");
  expect(await unreadListed()).toEqual([maintenance]);
  await app.navigate("/");
  expect(await main().findByRole("link", { name: /^1 unread announcements?$/ })).toBeDefined();
});
