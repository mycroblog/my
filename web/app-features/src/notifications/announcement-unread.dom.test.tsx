// SPDX-License-Identifier: AGPL-3.0-only

// An announcement is read or unread the same way wherever the app shows it (#3930): a notification of an announcement
// carries the Unread mark while its announcement is unread, on the Notifications screen and in the latest
// notifications beside the main column, as the Announcements screen and the count of unread announcements say; and
// marking the announcement read takes the mark away everywhere, without the notifications read again.
//
// Yuki has the scenario's three announcements, and read "Welcome to the demo server…" alone. The fake sends no
// notification of an announcement but one of each server notice (`everyKind: "notices"`), so the page is scripted: the
// three newest notifications become one of each announcement, as the server answers them, the newest first; the
// marker leaves the three unread, as on the demo, whatever their announcements say.

import { afterEach, expect, test } from "bun:test";
import { markAnnouncementRead, useAnnouncements, type Announcement } from "@my/app-data";
import { fakeHost } from "@my/e2e/fake";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import { AnnouncementList, AnnouncementPage } from "../announcements/announcements";
import { loadAnnouncement, loadAnnouncements } from "../announcements/load";
import { PostActions } from "../post-actions";
import { fakeData, renderFeature, type FakeData } from "../test/feature";
import { LatestNotifications } from "./latest";
import { Notifications } from "./notifications";
import { loadNotifications } from "./load";

afterEach(cleanup);

const welcome = "Welcome to the demo server: read the rules before you post";
const emoji = "Custom emoji requests are open";
const maintenance = "Scheduled maintenance on Sunday, 03:00–04:00 UTC";

/**
 * Yuki's server, whose notifications hold one of each of the reader's announcements: the newest three of the page,
 * each about its announcement as it stands on the server when the page is answered. Returns the announcements by title.
 */
async function server(): Promise<FakeData & { idOf: (title: string) => string }> {
  const made = fakeData({ everyKind: "notices" });
  const { data: list } = await made.data.api.GET("/announcements");
  const all: readonly Announcement[] = list?.items ?? [];
  if (all.length !== 3) throw new Error(`test: yuki has ${String(all.length)} announcements, not the scenario's 3`);
  // The reads the server took since, which the announcements of a later page carry.
  const reads = made.fake.script("POST /announcements/{id}/read");
  const read = (a: Announcement) => a.read || reads.seen.some((s) => s.url.pathname.split("/").at(-2) === a.id);
  made.fake.script("GET /notifications", {
    change: (page) => ({
      ...page,
      items: page.items
        .filter((n) => n.type !== "announcement")
        .map((n, i) => {
          const a = all[i];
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
  const idOf = (title: string) => {
    const found = all.find((a) => a.title === title);
    if (found === undefined) throw new Error(`test: yuki has no announcement "${title}"`);
    return found.id;
  };
  return { ...made, idOf };
}

/** The count of unread announcements that Home's banner says, from the same announcements, beside the screen. */
function UnreadAnnouncements() {
  const announcements = useAnnouncements();
  const count = announcements?.filter((a) => !a.read).length;
  return <output aria-label="Unread announcements">{count === undefined ? "unknown" : String(count)}</output>;
}

const unreadAnnouncements = () => screen.getByRole("status", { name: "Unread announcements" }).textContent;

const feed = () => screen.getByRole("feed", { name: "Notifications" });

/** The notification of the announcement titled `title` on the Notifications screen. */
const row = (title: string) => within(feed()).getByRole("article", { name: (name) => name.includes(title) });

/** Whether the notification of the announcement titled `title` carries the Unread mark on the Notifications screen. */
const marked = (title: string) => within(row(title)).queryAllByRole("img", { name: "Unread" }).length > 0;

/** The Notifications screen of `made`, with the count of unread announcements, as a route opens it. */
async function drawNotifications(made: FakeData, besides: React.ReactNode = null) {
  await loadNotifications(made.data);
  renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <UnreadAnnouncements />
      <Notifications instance={fakeHost} defaultFilter="all" />
      {besides}
    </PostActions>,
  );
  await waitFor(() => {
    row(maintenance);
  });
}

test("on the Notifications screen, the notification of the announcement Yuki read has no Unread mark, and the other two have one", async () => {
  const on = await server();
  await drawNotifications(on);

  expect(marked(welcome)).toBe(false);
  expect(marked(emoji)).toBe(true);
  expect(marked(maintenance)).toBe(true);
});

test("in the latest notifications beside the main column, the announcements are unread as on the Notifications screen", async () => {
  const on = await server();
  renderFeature(on.data, <LatestNotifications instance={fakeHost} />);

  /** Whether the latest notification of the announcement titled `title` carries the Unread mark. */
  const latest = async (title: string) => {
    const link = await screen.findByRole("link", { name: (name) => name.includes(title) });
    const item = screen.getAllByRole("listitem").find((li) => li.contains(link));
    if (item === undefined) throw new Error(`test: the latest notification of "${title}" is in no list`);
    return within(item).queryAllByRole("img", { name: "Unread" }).length > 0;
  };
  expect(await latest(welcome)).toBe(false);
  expect(await latest(emoji)).toBe(true);
  expect(await latest(maintenance)).toBe(true);
});

test("the Notifications screen, the Announcements screen and the count of unread announcements agree on which are unread", async () => {
  const on = await server();
  await loadAnnouncements(on.data);
  await drawNotifications(on, <AnnouncementList />);

  /** The titles the Announcements screen marks unread. */
  const unreadListed = () =>
    [welcome, emoji, maintenance].filter(
      (title) =>
        within(screen.getByRole("article", { name: title })).queryAllByRole("img", { name: "Unread" }).length > 0,
    );
  const unreadNotified = () => [welcome, emoji, maintenance].filter((title) => marked(title));

  expect(unreadListed()).toEqual([emoji, maintenance]);
  expect(unreadNotified()).toEqual(unreadListed());
  expect(unreadAnnouncements()).toBe("2");
});

test("marking an announcement read takes its notification's Unread mark away at once, and the other places say the same", async () => {
  const on = await server();
  await loadAnnouncements(on.data);
  await drawNotifications(on, <AnnouncementList />);
  const pages = on.fake.script("GET /notifications");
  expect(marked(emoji)).toBe(true);

  await act(async () => {
    await markAnnouncementRead(on.data, on.idOf(emoji));
  });

  await waitFor(() => {
    expect(marked(emoji)).toBe(false);
  });
  expect(marked(maintenance)).toBe(true);
  expect(marked(welcome)).toBe(false);
  expect(within(screen.getByRole("article", { name: emoji })).queryAllByRole("img", { name: "Unread" })).toHaveLength(
    0,
  );
  expect(
    within(screen.getByRole("article", { name: maintenance })).queryAllByRole("img", { name: "Unread" }),
  ).toHaveLength(1);
  expect(unreadAnnouncements()).toBe("1");
  // The notifications were not read again: the mark went with the cached page.
  expect(pages.seen).toHaveLength(0);
});

test("opening an unread announcement's page reads it, and its notification loses the Unread mark", async () => {
  const on = await server();
  const id = on.idOf(maintenance);
  await loadAnnouncement(on.data, id);
  const read = on.fake.script("POST /announcements/{id}/read");
  await drawNotifications(on, <AnnouncementPage id={id} onBack={() => undefined} />);

  await read.served();
  await waitFor(() => {
    expect(marked(maintenance)).toBe(false);
  });
  expect(marked(emoji)).toBe(true);
  expect(unreadAnnouncements()).toBe("1");
});
