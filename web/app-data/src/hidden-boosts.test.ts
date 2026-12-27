// SPDX-License-Identifier: AGPL-3.0-only

// The boosts of an account the reader follows, hidden and shown again (#4257): what the change sends, the relationship
// the cache then holds, with the follow and the subscription to new posts as they were, and the home timeline and the
// lists read again without the boosts, the account's own posts still there.

import { describe, expect, test } from "bun:test";
import { scenario, type FakeOptions } from "@my/e2e/fake";
import { ProblemError } from "@mycroblog/mykit";
import { InfiniteQueryObserver } from "@tanstack/react-query";
import { changeRelationship, relationshipQuery, useRelationship } from "./accounts";
import type { AppData } from "./app-data";
import { fakeData } from "./test/data";
import { probe } from "./test/probe";
import { homeTimelineQuery, listTimelineQuery } from "./timeline";

/** A server where the reader follows sam and lists them; sam posted once, and boosted a post of hana, not followed. */
const server = (options: FakeOptions = {}) => {
  const made = fakeData({
    seed: {
      people: scenario.people,
      follows: [{ follower: "yuki", followee: "sam" }],
      posts: [
        { key: "boosted", author: "hana", text: "Slides are up.", visibility: "public", language: "en" },
        { key: "own", author: "sam", text: "The crumb is finally open.", visibility: "public", language: "en" },
      ],
      interactions: [{ kind: "boost", by: "sam", post: "boosted" }],
      lists: [{ key: "bread", owner: "yuki", name: "Bread", members: ["sam"] }],
    },
    ...options,
  });
  return { ...made, sam: made.fake.accountId("sam"), list: made.fake.listPath(0).replace("/lists/", "") };
};

const shown = (data: AppData, id: string) => probe(data, () => useRelationship(id));

/** The timelines that leave hidden boosts out, each as a screen observes it. */
const timelines = {
  "the home timeline": (data: AppData) => new InfiniteQueryObserver(data.queryClient, homeTimelineQuery(data)),
  "a list's timeline": (data: AppData, list: string) =>
    new InfiniteQueryObserver(data.queryClient, listTimelineQuery(data, list)),
} as const;

/** A timeline a screen shows: what it holds now, each a post's author and whether it is a boost. */
function watched(observer: ReturnType<(typeof timelines)[keyof typeof timelines]>) {
  const stop = observer.subscribe(() => undefined);
  const items = () =>
    observer
      .getCurrentResult()
      .data?.pages.flatMap((page) =>
        page.items.map((s) => `${s.account.username} ${s.boost == null ? "posted" : "boosted"}`),
      );
  return { items, stop };
}

/** Waits until `check` holds. */
async function until(check: () => boolean, what: string) {
  for (let i = 0; i < 200; i++) {
    if (check()) return;
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
  throw new Error(`test: ${what} did not happen`);
}

for (const [change, before, after] of [
  ["hide-boosts", true, false],
  ["show-boosts", false, true],
] as const)
  describe(change, () => {
    const options = { hiddenBoosts: before ? [] : ["sam"], subscriptions: ["sam"] };

    test(`sends the follow with show_boosts ${String(after)} alone, and the cache holds the answer, still following and subscribed`, async () => {
      const { fake, data, requests, sam } = server(options);
      const sent = fake.script("POST /accounts/{id}/follow");
      await data.queryClient.query(relationshipQuery(data, sam));
      expect(shown(data, sam)).toMatchObject({ following: true, notify: true, show_boosts: before });

      await changeRelationship(data, sam, change);

      expect(requests.filter((r) => !r.startsWith("GET "))).toEqual([`POST /accounts/${sam}/follow`]);
      expect(sent.seen.map((s) => s.body)).toEqual([{ show_boosts: after }]);
      expect(shown(data, sam)).toMatchObject({ following: true, notify: true, show_boosts: after });
    });

    for (const [name, observed] of Object.entries(timelines))
      test(`reads ${name} again, ${after ? "with" : "without"} the account's boosts and with its own posts`, async () => {
        const { data, sam, list } = server(options);
        const timeline = watched(observed(data, list));
        await until(() => timeline.items() !== undefined, "the first read");
        expect(timeline.items()?.includes("sam boosted")).toBe(before);

        await changeRelationship(data, sam, change);

        await until(() => timeline.items()?.includes("sam boosted") === after, "the timeline read again");
        expect(timeline.items()).toContain("sam posted");
        timeline.stop();
      });

    test("refused, rejects with the server's problem and leaves the relationship as it was", async () => {
      const { fake, data, sam } = server(options);
      fake.script("POST /accounts/{id}/follow", { fail: 500 });
      await data.queryClient.query(relationshipQuery(data, sam));

      const refused = await changeRelationship(data, sam, change).then(
        () => undefined,
        (error: unknown) => error,
      );

      expect(refused).toBeInstanceOf(ProblemError);
      expect(shown(data, sam)).toMatchObject({ following: true, notify: true, show_boosts: before });
    });
  });
