// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, test } from "bun:test";
import { scenario } from "@my/e2e/fake";
import { ProblemError } from "@mycroblog/mykit";
import { InfiniteQueryObserver } from "@tanstack/react-query";
import type { AppData } from "./app-data";
import { receiveDeletion } from "./arrivals";
import { fakeData } from "./test/data";
import { probe, probeOutside } from "./test/probe";
import { homeTimelineQuery, oncePerPost, shownPostOf, useHomeTimeline } from "./timeline";

/**
 * A server where the reader follows sam, whose `count` posts are their home timeline: 21 make two pages, of 20 and 1.
 * `ids` are the posts' IDs, newest first.
 */
function timeline(count = 21) {
  const keys = Array.from({ length: count }, (_, i) => `loaf-${String(i + 1)}`);
  const made = fakeData({
    seed: {
      people: scenario.people,
      follows: [{ follower: "yuki", followee: "sam" }],
      posts: keys.map((key) => ({ key, author: "sam", text: `Post ${key}.`, visibility: "public", language: "en" })),
    },
  });
  return { ...made, ids: keys.toReversed().map(made.fake.idOf) };
}

/** What a loader reads (ADR-0028 §6): the cache when it holds the query and it is not marked, else a fetch. */
const load = (data: AppData) => data.queryClient.infiniteQuery({ ...homeTimelineQuery(data), staleTime: Infinity });

describe("homeTimelineQuery", () => {
  test("fetches the first page without a cursor", async () => {
    const { data, requests, ids } = timeline();
    const result = await load(data);
    expect(result.pages.map((p) => p.items.map((s) => s.id))).toEqual([ids.slice(0, 20)]);
    expect(result.pageParams).toEqual([undefined]);
    expect(requests).toEqual(["GET /timelines/home"]);
  });

  test("a loader reads the cache until the query is marked", async () => {
    const { data, requests } = timeline(1);
    await load(data);
    await load(data);
    expect(requests).toHaveLength(1);
    await data.queryClient.invalidateQueries({ queryKey: homeTimelineQuery(data).queryKey });
    await load(data);
    expect(requests).toHaveLength(2);
  });

  test("its key is the one openapi-react-query gives the operation", () => {
    const { data } = timeline(0);
    expect([...homeTimelineQuery(data).queryKey]).toEqual(["get", "/timelines/home"]);
  });

  test("follows next_cursor until the last page", async () => {
    const { data, requests, ids } = timeline();
    await load(data);
    const observer = new InfiniteQueryObserver(data.queryClient, homeTimelineQuery(data));
    expect(observer.getCurrentResult().hasNextPage).toBe(true);
    const second = await observer.fetchNextPage();
    expect(second.data?.pages.flatMap((p) => p.items.map((s) => s.id))).toEqual(ids);
    expect(second.hasNextPage).toBe(false);
    expect(requests).toEqual(["GET /timelines/home", `GET /timelines/home?cursor=${ids[19] ?? ""}`]);
  });

  test("rejects with the problem the server answered, without retrying", async () => {
    const { fake, data, requests } = timeline(1);
    fake.script("GET /timelines/home", { fail: 500 });
    const error: unknown = await load(data).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(ProblemError);
    expect(requests).toHaveLength(1);
  });
});

/** What a column of the home timeline shows: its state, whether more follows, and the IDs of its statuses. */
const column = (data: AppData) => {
  const { status, hasNextPage, statuses } = probe(data, useHomeTimeline);
  return { status, hasNextPage, ids: statuses.map((s) => s.id) };
};

describe("useHomeTimeline", () => {
  test("shows the statuses of the cached pages, newest first", async () => {
    const { data, ids } = timeline();
    await load(data);
    expect(column(data)).toEqual({ status: "success", hasNextPage: true, ids: ids.slice(0, 20) });
  });

  test("is pending with no statuses before the first page", () => {
    const { data } = timeline();
    expect(column(data)).toEqual({ status: "pending", hasNextPage: false, ids: [] });
  });

  test("after its first page failed, refetch fetches it again", async () => {
    const { fake, data, requests, ids } = timeline(1);
    fake.script("GET /timelines/home", { times: 1, fail: 500 });
    await load(data).catch(() => undefined);
    const { refetch } = probe(data, useHomeTimeline);
    expect(data.queryClient.getQueryState(homeTimelineQuery(data).queryKey)?.status).toBe("error");
    refetch();
    await data.queryClient.getQueryCache().find({ queryKey: homeTimelineQuery(data).queryKey })?.promise;
    expect(requests).toHaveLength(2);
    expect(column(data)).toEqual({ status: "success", hasNextPage: false, ids });
  });

  test("after its next page failed, it keeps the pages before and says the next page failed", async () => {
    const { fake, data, ids } = timeline();
    await load(data);
    fake.script("GET /timelines/home", { times: 1, fail: 500 });
    await new InfiniteQueryObserver(data.queryClient, homeTimelineQuery(data)).fetchNextPage();
    const { failedNextPage } = probe(data, useHomeTimeline);
    expect({ ...column(data), failedNextPage }).toEqual({
      status: "error",
      hasNextPage: true,
      ids: ids.slice(0, 20),
      failedNextPage: true,
    });
  });

  test("fails outside AppDataProvider", () => {
    expect(() => {
      probeOutside(useHomeTimeline);
    }).toThrow(/outside AppDataProvider/);
  });
});

// One post appears once in a timeline (#3665): of a boost and its original, or of two boosts of one post, the later
// stands, the first of the newest-first timeline, across every page loaded.

/**
 * A server where the reader follows layla, sam and hana: layla's `original` post, then `others` posts of hers, then a
 * boost of the original by each of `boosts`, in that order. `raw` is the home timeline's pages as the server answers
 * them; `boostBy(username)` the ID of that person's boost, `others` the IDs of layla's later posts, newest first.
 */
async function boostedOnce({ others = 1, boosts = ["sam"] }: { others?: number; boosts?: readonly string[] }) {
  const later = Array.from({ length: others }, (_, i) => `later-${String(i + 1)}`);
  const made = fakeData({
    seed: {
      people: scenario.people,
      follows: ["layla", "sam", "hana"].map((followee) => ({ follower: "yuki", followee })),
      posts: ["original", ...later].map((key) => ({
        key,
        author: "layla",
        text: `Translating ${key}.`,
        visibility: "public",
        language: "en",
      })),
      interactions: boosts.map((by) => ({ kind: "boost", by, post: "original" })),
    },
  });
  const original = made.fake.idOf("original");
  const raw = await load(made.data);
  const boostBy = (username: string) => {
    const boost = raw.pages
      .flatMap((p) => p.items)
      .find((s) => s.boost?.id === original && s.account.username === username);
    if (boost === undefined) throw new Error(`test: the home timeline holds no boost by ${username}`);
    return boost.id;
  };
  return { ...made, raw, original, boostBy, others: later.toReversed().map(made.fake.idOf) };
}

describe("one post once in the home timeline (#3665)", () => {
  test("of a post and a boost of it, the column shows the boost alone, where the boost is", async () => {
    const { data, raw, original, boostBy, others } = await boostedOnce({});
    // The server answers both.
    expect(raw.pages.flatMap((p) => p.items.map((s) => s.id))).toEqual([boostBy("sam"), ...others, original]);
    expect(column(data).ids).toEqual([boostBy("sam"), ...others]);
  });

  test("of two boosts of one post, the later stands, and the original does not show", async () => {
    const { data, raw, original, boostBy, others } = await boostedOnce({ boosts: ["sam", "hana"] });
    expect(raw.pages.flatMap((p) => p.items.map((s) => s.id))).toEqual([
      boostBy("hana"),
      boostBy("sam"),
      ...others,
      original,
    ]);
    expect(column(data).ids).toEqual([boostBy("hana"), ...others]);
  });

  test("the original on the second page and its boost on the first show once; the older page drops no shown entry", async () => {
    const { data, raw, original, boostBy, others } = await boostedOnce({ others: 20 });
    // 22 statuses: the boost and the 19 newest on the first page, the oldest of the later posts and the original on
    // the second.
    expect(raw.pages.map((p) => p.items.map((s) => s.id))).toEqual([[boostBy("sam"), ...others.slice(0, 19)]]);
    const shown = column(data).ids;
    expect(shown).toEqual([boostBy("sam"), ...others.slice(0, 19)]);

    await new InfiniteQueryObserver(data.queryClient, homeTimelineQuery(data)).fetchNextPage();
    const pages = data.queryClient.getQueryData(homeTimelineQuery(data).queryKey)?.pages;
    const oldest = others.slice(19);
    expect(pages?.[1]?.items.map((s) => s.id)).toEqual([...oldest, original]);
    expect(column(data)).toEqual({ status: "success", hasNextPage: false, ids: [...shown, ...oldest] });
  });

  test("the later boost deleted, the original shows again, in its own place", async () => {
    const { data, original, boostBy, others } = await boostedOnce({});
    receiveDeletion(data, boostBy("sam"));
    expect(column(data).ids).toEqual([...others, original]);
  });

  test("of two boosts, the later deleted, the earlier stands in its place", async () => {
    const { data, boostBy, others } = await boostedOnce({ boosts: ["sam", "hana"] });
    receiveDeletion(data, boostBy("hana"));
    expect(column(data).ids).toEqual([boostBy("sam"), ...others]);
  });
});

describe("oncePerPost", () => {
  test("keeps the first status of each post shown, a boost and its original being one post", async () => {
    const { raw, original, boostBy, others } = await boostedOnce({ boosts: ["sam", "hana"] });
    const statuses = raw.pages.flatMap((p) => p.items);
    expect(oncePerPost(statuses).map((s) => s.id)).toEqual([boostBy("hana"), ...others]);
    expect(statuses.map(shownPostOf)).toEqual([original, original, ...others, original]);
  });

  test("returns the very array it was given when nothing drops", async () => {
    const { raw } = await boostedOnce({ boosts: [] });
    const statuses = raw.pages.flatMap((p) => p.items);
    expect(oncePerPost(statuses)).toBe(statuses);
  });
});
