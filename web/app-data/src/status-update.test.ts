// SPDX-License-Identifier: AGPL-3.0-only

// A status_update event of a stream (#3885): the server's status, edited, takes the place of every copy the client
// holds of it, in every view and without reading anything again; writes still on their way stay on top of it.

import { describe, expect, test } from "bun:test";
import { createFakeApi, fakeOrigin, scenario, type FakeSeed } from "@my/e2e/fake";
import type { StreamEvent } from "@mycroblog/mykit";
import { accountStatusesQuery } from "./accounts";
import type { AppData } from "./app-data";
import { receiveHomeStatuses, receiveStatusUpdate, showHomeTimeline } from "./arrivals";
import { markStatus } from "./interactions";
import { notificationsQuery } from "./notifications";
import { cachedStatus, receiveGone, shadowed, shadowStatus } from "./shadow";
import type { Status } from "./statuses";
import { startStream, startTimelineStream } from "./stream";
import { dataOn } from "./test/data";
import { probe } from "./test/probe";
import { fakeBrowser, fakeStreams } from "./test/tabs";
import { statusContextQuery, statusQuery } from "./thread";
import { homeTimelineQuery, publicTimelineQuery, useHomeTimeline } from "./timeline";

type Post = FakeSeed["posts"][number];

const by = (author: string, key: string, more: Partial<Post> = {}): Post => ({
  key,
  author,
  text: `Post ${key}.`,
  visibility: "public",
  language: "en",
  ...more,
});

const edited = "<p>Bread at ten, not nine.</p>";

/**
 * A tab of a reader who follows sam and hana, on a server where sam's post `1` mentions the reader, hana boosted it and
 * quoted it in `q`, and sam replied to it in `r`. `copies()` is every copy of post 1 the tab holds, as each view shows
 * it: on the home timeline (alone, in hana's boost, in hana's quote), on the local timeline, among sam's posts, in the
 * notification of its mention, alone, and in the thread of the reply.
 */
async function tab() {
  const fake = createFakeApi({
    seed: {
      people: scenario.people,
      follows: ["sam", "hana"].map((followee) => ({ follower: "yuki", followee })),
      posts: [
        by("sam", "1", { text: "@yuki Bread at nine." }),
        by("hana", "q", { quote: "1" }),
        by("sam", "r", { replyTo: "1" }),
      ],
      interactions: [{ kind: "boost", by: "hana", post: "1" }],
    },
  });
  const made = dataOn(fake);
  const data: AppData = { ...made.data, connection: { server: fakeOrigin } };
  const [one, q, r] = ["1", "q", "r"].map(fake.idOf) as [string, string, string];
  const { queryClient } = data;
  const home = homeTimelineQuery(data);
  const local = publicTimelineQuery(data, "local");
  const posts = accountStatusesQuery(data, fake.accountId("sam"), "posts");
  const notifications = notificationsQuery(data, "all");
  await Promise.all([
    queryClient.infiniteQuery({ ...home, staleTime: Infinity }),
    queryClient.infiniteQuery({ ...local, staleTime: Infinity }),
    queryClient.infiniteQuery({ ...posts, staleTime: Infinity }),
    queryClient.infiniteQuery({ ...notifications, staleTime: Infinity }),
    queryClient.query(statusQuery(data, one)),
    queryClient.query(statusContextQuery(data, r)),
  ]);
  const shown = (s: Status | undefined) => (s === undefined ? undefined : shadowed(data, s));
  const items = (key: readonly unknown[]) =>
    queryClient.getQueryData<{ pages: { items: Status[] }[] }>(key)?.pages.flatMap((p) => p.items) ?? [];
  const copies = () => {
    const onHome = items(home.queryKey);
    return {
      home: shown(onHome.find((s) => s.id === one)),
      boost: shown(onHome.find((s) => s.boost?.id === one))?.boost,
      quote: shown(onHome.find((s) => s.id === q))?.quote?.quoted_status ?? undefined,
      local: shown(items(local.queryKey).find((s) => s.id === one)),
      posts: shown(items(posts.queryKey).find((s) => s.id === one)),
      notification: shown(
        queryClient
          .getQueryData(notifications.queryKey)
          ?.pages.flatMap((p) => p.items)
          .find((n) => n.status?.id === one)?.status ?? undefined,
      ),
      alone: shown(queryClient.getQueryData<Status>(statusQuery(data, one).queryKey)),
      thread: shown(
        queryClient
          .getQueryData<{ ancestors: Status[] }>(statusContextQuery(data, r).queryKey)
          ?.ancestors.find((s) => s.id === one),
      ),
      cached: cachedStatus(data, one),
    };
  };
  /** Post 1 as the server has it once edited. */
  const update = (): StreamEvent & { type: "status_update" } => {
    const was = cachedStatus(data, one);
    if (was === undefined) throw new Error("test: post 1 is not cached");
    return { type: "status_update", status: { ...was, content: edited } };
  };
  /** Marks every query read, so that one marked to be read again after it shows. */
  const markRead = () => {
    for (const query of queryClient.getQueryCache().getAll()) query.setState({ isInvalidated: false });
  };
  const readAgain = () =>
    queryClient
      .getQueryCache()
      .getAll()
      .filter((query) => query.state.isInvalidated)
      .map((query) => query.queryKey);
  return { fake, data, requests: made.requests, one, copies, update, markRead, readAgain };
}

type Tab = Awaited<ReturnType<typeof tab>>;

/** The content each view shows of post 1. */
const contents = (copies: Tab["copies"]) =>
  Object.fromEntries(Object.entries(copies()).map(([k, s]) => [k, s?.content]));

const everywhere = (content: string | undefined) => ({
  home: content,
  boost: content,
  quote: content,
  local: content,
  posts: content,
  notification: content,
  alone: content,
  thread: content,
  cached: content,
});

describe("a status_update", () => {
  test("of the user's stream shows the edited status in every view that holds it, reading nothing again", async () => {
    const t = await tab();
    const before = contents(t.copies);
    expect(before).toEqual(everywhere(before.home));
    expect(before.home).not.toBe(edited);
    const { run, streams } = fakeStreams();
    const stop = startStream(t.data, { tabs: fakeBrowser().join(), run });
    await Bun.sleep(0);
    streams[0]?.open(false);
    t.markRead();
    const asked = t.requests.length;
    streams[0]?.send(t.update());
    await Bun.sleep(0);
    expect(contents(t.copies)).toEqual(everywhere(edited));
    expect(t.readAgain()).toEqual([]);
    expect(t.requests).toHaveLength(asked);
    stop();
  });

  test("of a timeline's stream shows the edited status in every view that holds it, reading nothing again", async () => {
    const t = await tab();
    const { run, streams } = fakeStreams();
    const stop = startTimelineStream(t.data, "local", { tabs: fakeBrowser().join(), run });
    await Bun.sleep(0);
    expect(streams[0]?.options.timeline).toBe("local");
    streams[0]?.open(false);
    t.markRead();
    const asked = t.requests.length;
    streams[0]?.send(t.update());
    await Bun.sleep(0);
    expect(contents(t.copies)).toEqual(everywhere(edited));
    expect(t.readAgain()).toEqual([]);
    expect(t.requests).toHaveLength(asked);
    stop();
  });

  test("keeps a favourite still on its way on top of the edit, through its answer", async () => {
    const t = await tab();
    const write = t.fake.script("POST /statuses/{id}/favourite", { hold: "request" });
    const done = markStatus(t.data, t.one, { type: "favourite", on: true });
    receiveStatusUpdate(t.data, t.update().status);
    const both = (s: Status | undefined) => [s?.content, s?.favourited];
    expect(both(t.copies().home)).toEqual([edited, true]);
    expect(both(t.copies().alone)).toEqual([edited, true]);
    write.release();
    await done;
    expect(both(t.copies().home)).toEqual([edited, true]);
    expect(both(t.copies().alone)).toEqual([edited, true]);
  });

  test("replaces a change the server already took", async () => {
    const t = await tab();
    shadowStatus(t.data, t.one, (s) => ({ ...s, favourited: true, favourites_count: 1 })).confirm();
    expect(t.copies().home?.favourites_count).toBe(1);
    // By the time of the edit, others favourited the post too.
    receiveStatusUpdate(t.data, { ...t.update().status, favourited: true, favourites_count: 7 });
    expect(t.copies().home?.favourites_count).toBe(7);
    expect(t.copies().alone?.favourites_count).toBe(7);
  });

  test("of a status already gone leaves it gone", async () => {
    const t = await tab();
    const update = t.update();
    receiveGone(t.data, t.one);
    receiveStatusUpdate(t.data, update.status);
    const { home, boost, local, posts, notification, thread } = t.copies();
    expect({ home, boost, local, posts, notification, thread }).toEqual({
      home: undefined,
      boost: undefined,
      local: undefined,
      posts: undefined,
      notification: undefined,
      thread: undefined,
    });
  });
});

describe("a status_update of a status the shown home timeline holds back", () => {
  /** Posts that arrive on the home timeline while a screen shows it and holds them back. */
  async function holding() {
    const t = await tab();
    const leave = showHomeTimeline(t.data, () => false);
    const shownHome = () => probe(t.data, useHomeTimeline).statuses;
    return { ...t, leave, shownHome };
  }

  test("shows the edited status once it goes in", async () => {
    const t = await holding();
    const [post] = t.fake.newPosts(1);
    if (post === undefined) throw new Error("test: the fake made no post");
    receiveHomeStatuses(t.data, [post]);
    receiveStatusUpdate(t.data, { ...post, content: edited });
    t.leave();
    expect(t.shownHome().find((s) => s.id === post.id)?.content).toBe(edited);
  });

  test("shows the edited status inside a boost of it once the boost goes in", async () => {
    const t = await holding();
    const [post, later] = t.fake.newPosts(2).toReversed();
    if (post === undefined || later === undefined) throw new Error("test: the fake made no posts");
    const boost = { ...later, boost: post };
    receiveHomeStatuses(t.data, [boost]);
    receiveStatusUpdate(t.data, { ...post, content: edited });
    t.leave();
    expect(t.shownHome().find((s) => s.id === boost.id)?.boost?.content).toBe(edited);
  });
});
