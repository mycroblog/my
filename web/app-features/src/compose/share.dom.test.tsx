// SPDX-License-Identifier: AGPL-3.0-only

// What the share page (#3902) and the reply intent (#3917) open the composer for: a new post with the text when they
// answer no post, a reply to or a quote of the post they name once it is found (by its ID on this server, or by its
// address through `useStatusAt`), and a new post with the text when that post cannot be had, so that the composer
// stays usable. A reply is handed the visibility as given: the composer narrows it (handed.dom.test.tsx).

import { describe, expect, test } from "bun:test";
import { useStatusAt, type Status } from "@my/app-data";
import { fakeOrigin } from "@my/e2e/fake";
import { waitFor } from "@testing-library/react";
import { fakeData, renderFeature, type FakeData } from "../test/feature";
import type { Handed } from "./model";
import type { Shared } from "./share";
import { useSharedOpening } from "./use-share";

/** Every value `hook` gave as it rendered on `on`'s data, in order. */
function watched<T>(on: FakeData, hook: () => T): T[] {
  const seen: T[] = [];
  function Watch() {
    seen.push(hook());
    return null;
  }
  renderFeature(on.data, <Watch />);
  return seen;
}

/** The last value of `seen` once `ready` holds of it. */
const last = <T,>(seen: readonly T[], ready: (value: T) => boolean, what: string) =>
  waitFor(() => {
    const value = seen.at(-1);
    if (value === undefined || !ready(value)) throw new Error(`test: ${what} not yet`);
    return value;
  });

/** The status of the scenario's post `key` as the reader reads it, asked past the app. */
async function statusOf(on: FakeData, key: string): Promise<Status> {
  const answer = await on.fake.serve(new Request(`${fakeOrigin}/api/v1/statuses/${on.fake.idOf(key)}`));
  if (!answer.ok) throw new Error(`test: the fake does not show ${key}`);
  return (await answer.json()) as Status;
}

/** What an opening is for and written with, without its opener's `onLeft`. */
const what = (opening: Handed) => ({ kind: opening.kind, target: opening.target, fill: opening.fill });

/** The opening of `shared` once it is decided. */
const opened = (seen: readonly (Handed | undefined)[]) => last(seen, () => true, "the opening");

const text = "Bread at dawn\nhttps://bakery.example/a";

describe("useSharedOpening", () => {
  test("answering no post, a new post with the text and the visibility, at once", () => {
    const on = fakeData();
    const seen = watched(on, () => useSharedOpening({ text, visibility: "unlisted" }));
    const [first] = seen;
    expect(first === undefined ? undefined : what(first)).toEqual({
      kind: "handed",
      target: { kind: "new" },
      fill: { text, visibility: "unlisted" },
    });
  });

  for (const [kind, by] of [
    ["reply", "id"],
    ["reply", "uri"],
    ["quote", "id"],
    ["quote", "uri"],
  ] as const)
    test(`a ${kind} by ${by}: nothing while the post is read, then a ${kind} of it with the text`, async () => {
      const on = fakeData();
      const post = await statusOf(on, "sam-bread");
      const read = on.fake.script(by === "id" ? "GET /statuses/{id}" : "GET /statuses/lookup", {
        hold: "response",
      });
      const shared: Shared = { text, to: { kind, by, value: by === "id" ? post.id : post.uri } };
      const seen = watched(on, () => useSharedOpening(shared));
      await read.served();
      expect(seen.at(-1)).toBeUndefined();

      read.release();
      const opening = await last(seen, (o) => o !== undefined, `the ${kind}`);
      expect(what(opening)).toEqual({ kind: "handed", target: { kind, id: post.id }, fill: { text } });
    });

  test("a reply by the address of the post's page, not its ActivityPub id, is a reply to it", async () => {
    const on = fakeData();
    const post = await statusOf(on, "sam-bread");
    const seen = watched(on, () => useSharedOpening({ text, to: { kind: "reply", by: "uri", value: post.url ?? "" } }));
    expect((await last(seen, (o) => o !== undefined, "the reply")).target).toEqual({ kind: "reply", id: post.id });
  });

  for (const by of ["id", "uri"] as const)
    test(`a boost found by ${by} counts as the post it shows`, async () => {
      const on = fakeData();
      const post = await statusOf(on, "sam-bread");
      const other = await statusOf(on, "sam-poll");
      // The boost is a status of its own, which shows the post.
      const boost = (): Status => ({ ...other, boost: post });
      on.fake.script(by === "id" ? "GET /statuses/{id}" : "GET /statuses/lookup", { change: boost });
      const value = by === "id" ? other.id : other.uri;
      const replied = watched(on, () => useSharedOpening({ text, to: { kind: "reply", by, value } }));
      const quoted = watched(on, () => useSharedOpening({ text, to: { kind: "quote", by, value } }));
      expect((await last(replied, (o) => o !== undefined, "the reply")).target).toEqual({
        kind: "reply",
        id: post.id,
      });
      expect((await last(quoted, (o) => o !== undefined, "the quote")).target).toEqual({
        kind: "quote",
        id: post.id,
      });
    });

  test("a post no one has, by ID or by address, is a new post with the text and the visibility", async () => {
    const on = fakeData();
    for (const to of [
      { kind: "reply", by: "id", value: "no-such-post" },
      { kind: "quote", by: "uri", value: "https://far.example/notes/none" },
    ] as const) {
      const seen = watched(on, () => useSharedOpening({ text, visibility: "private", to }));
      expect(what(await opened(seen))).toEqual({
        kind: "handed",
        target: { kind: "new" },
        fill: { text, visibility: "private" },
      });
    }
  });

  for (const [why, fail] of [
    ["refused (403)", { type: "/api/v1/problems/federation-restricted", title: "Forbidden", status: 403 }],
    ["limited (429)", 429],
    ["unanswered", "network"],
  ] as const)
    for (const by of ["id", "uri"] as const)
      test(`a read of the post by ${by} ${why} is a new post with the text`, async () => {
        const on = fakeData();
        const post = await statusOf(on, "sam-bread");
        on.fake.script(by === "id" ? "GET /statuses/{id}" : "GET /statuses/lookup", { fail });
        const value = by === "id" ? post.id : post.uri;
        const seen = watched(on, () => useSharedOpening({ text, to: { kind: "reply", by, value } }));
        expect(what(await opened(seen))).toEqual({ kind: "handed", target: { kind: "new" }, fill: { text } });
      });

  for (const [handed, of] of [
    ["direct", "public"],
    ["private", "public"],
    ["public", "private"],
  ] as const)
    test(`a reply handed ${handed} to a ${of} post is handed ${handed}`, async () => {
      const on = fakeData();
      const post = await statusOf(on, "sam-bread");
      // The post reads so wherever it is read: by its address, and by its ID.
      on.fake.script("GET /statuses/lookup", { change: (s) => ({ ...s, visibility: of }) });
      on.fake.script("GET /statuses/{id}", { change: (s) => ({ ...s, visibility: of }) });
      const seen = watched(on, () =>
        useSharedOpening({ text, visibility: handed, to: { kind: "reply", by: "uri", value: post.uri } }),
      );
      const opening = await last(seen, (o) => o !== undefined, "the reply");
      expect(opening.target).toEqual({ kind: "reply", id: post.id });
      expect(opening.fill?.visibility).toBe(handed);
    });
});

describe("useStatusAt", () => {
  test("nothing without an address, and nothing asked", async () => {
    const on = fakeData();
    const lookups = on.fake.script("GET /statuses/lookup", {});
    const seen = watched(on, () => useStatusAt(undefined));
    await Bun.sleep(20);
    expect(seen.at(-1)).toEqual({ status: undefined, failed: false });
    expect(lookups.seen).toHaveLength(0);
  });

  test("the post at its address, looked up by it, after nothing while it is looked up", async () => {
    const on = fakeData();
    const post = await statusOf(on, "sam-bread");
    const lookups = on.fake.script("GET /statuses/lookup", { hold: "response" });
    const seen = watched(on, () => useStatusAt(post.uri));
    const asked = await lookups.served();
    expect(asked.url.searchParams.get("uri")).toBe(post.uri);
    expect(seen.at(-1)).toEqual({ status: undefined, failed: false });

    lookups.release();
    const found = await last(seen, (r) => r.status !== undefined, "the post");
    expect([found.status?.id, found.failed]).toEqual([post.id, false]);
  });

  for (const [why, fail] of [
    ["at no post (404)", 404],
    ["refused (403)", { type: "/api/v1/problems/federation-restricted", title: "Forbidden", status: 403 }],
    ["limited (429)", 429],
    ["unanswered", "network"],
  ] as const)
    test(`a lookup ${why} fails, and is not asked again by itself`, async () => {
      const on = fakeData();
      const lookups = on.fake.script("GET /statuses/lookup", { fail });
      const seen = watched(on, () => useStatusAt("https://far.example/notes/1"));
      const failed = await last(seen, (r) => r.failed, "the failure");
      expect(failed.status).toBeUndefined();
      await Bun.sleep(1200);
      expect(lookups.seen).toHaveLength(1);
    });
});
