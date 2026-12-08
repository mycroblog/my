// SPDX-License-Identifier: AGPL-3.0-only
/// <reference types="bun" />

// The share target (#3903, ADR-0028 §3): another app shares a link, text, or files to the installed client, which
// posts them to /share as a multipart form. The Service Worker takes that post, keeps every file named `media` in Cache
// Storage under a key of its own, and sends the page to the share page with the shared words and the key. Files kept
// longer than an hour are pruned; files that cannot all be kept are kept none of, and the address then names no key.
// How the page takes them is web/app/src/shared-files.test.ts's.

import { afterEach, expect, setSystemTime, test } from "bun:test";
import {
  sharedFileExpired,
  sharedFileHeaders,
  sharedFileOf,
  sharedFilePath,
  sharedFilesCache,
  sharedFilesMaxAgeMs,
  sharedFilesQuery,
} from "@my/platform/sw-protocol";
import { fakeCacheStorage } from "../src/test/cache-storage";
import { keyOf, sentTo, sharedFile as file, sharePost } from "../src/test/share-target";
import { classify, type RequestFacts } from "./routing";
import { receiveShare, sharedAddress } from "./share-target";

const origin = "https://my.example";

afterEach(() => {
  setSystemTime();
});

/** Where the worker sends the page for the share of `words` and `files`, with `others` beside them. */
const share = async (
  words: Parameters<typeof sharePost>[1],
  files: readonly File[] = [],
  others: Record<string, File> = {},
) => sentTo(await receiveShare(sharePost(origin, words, files, others), origin), origin);

/** The facts of a navigation of the page to `url` with `method`. */
const navigation = (url: string, method: string): RequestFacts => ({
  url,
  method,
  mode: "navigate",
  destination: "document",
  authorized: false,
});

// ---- the route ------------------------------------------------------------------------------------------------------

test("a post to /share of this origin is the share target's; a GET of /share and another origin's post are not", () => {
  expect(classify(navigation(`${origin}/share`, "POST"), origin)).toBe("share");
  expect(classify(navigation(`${origin}/share`, "GET"), origin)).toBe("navigation");
  expect(classify(navigation("https://other.example/share", "POST"), origin)).not.toBe("share");
  expect(classify(navigation(`${origin}/shared`, "POST"), origin)).not.toBe("share");
});

// ---- words alone ----------------------------------------------------------------------------------------------------

test("a link and text: the share page with title, text and url, no files, and nothing kept", async () => {
  const held = fakeCacheStorage(origin);
  const to = await share({
    title: "Canal path",
    text: "Notes from a morning. ?&=#",
    url: "https://blog.example/canal",
  });

  expect(to.path).toBe("/share");
  expect(Object.fromEntries(to.query)).toEqual({
    title: "Canal path",
    text: "Notes from a morning. ?&=#",
    url: "https://blog.example/canal",
  });
  expect(held.entries(sharedFilesCache)).toEqual([]);
});

test("the empty words are left out of the address", async () => {
  fakeCacheStorage(origin);
  const to = await share({ title: "", text: "Only text", url: "" });

  expect(Object.fromEntries(to.query)).toEqual({ text: "Only text" });
});

test("sharedAddress names the non-empty words and the key, and no key when it has none", () => {
  const words: Record<string, string> = { title: "T", text: "", url: "https://a.example/" };
  const address = (key: string | undefined) =>
    new URL(
      sharedAddress((name) => words[name] ?? null, key),
      origin,
    );

  const withKey = address("k1");
  expect(withKey.pathname).toBe("/share");
  expect(Object.fromEntries(withKey.searchParams)).toEqual({
    title: "T",
    url: "https://a.example/",
    [sharedFilesQuery]: "k1",
  });
  expect(Object.fromEntries(address(undefined).searchParams)).toEqual({ title: "T", url: "https://a.example/" });
});

// ---- files ----------------------------------------------------------------------------------------------------------

test("an image and a video are kept one entry each under a fresh key, and the address names the key", async () => {
  const held = fakeCacheStorage(origin);
  const image = file("ridge.png", "image/png");
  const video = file("tide.mp4", "video/mp4", [9, 8, 7]);

  const to = await share({ text: "From the gallery" }, [image, video], { other: file("x.txt", "text/plain") });
  const key = keyOf(to);

  expect(to.path).toBe("/share");
  expect(to.query.get("text")).toBe("From the gallery");
  const entries = held.entries(sharedFilesCache);
  expect(entries.map((entry) => entry.path)).toEqual([sharedFilePath(key, 0), sharedFilePath(key, 1)]);
  expect(entries.map((entry) => entry.headers.get(sharedFileHeaders.name))).toEqual(["ridge.png", "tide.mp4"]);
  const now = Date.now();
  for (const entry of entries) {
    const at = entry.headers.get(sharedFileHeaders.at);
    expect(sharedFileExpired(at, now)).toBe(false);
    expect(sharedFileExpired(at, now + sharedFilesMaxAgeMs + 60_000)).toBe(true);
  }
  const second = held.held(sharedFilesCache, sharedFilePath(key, 1));
  expect(second === undefined ? [] : Array.from(new Uint8Array(await second.arrayBuffer()))).toEqual([9, 8, 7]);
});

test("two shares are kept under two keys", async () => {
  fakeCacheStorage(origin);
  const first = keyOf(await share({}, [file("a.png", "image/png")]));
  const second = keyOf(await share({}, [file("b.png", "image/png")]));

  expect(first).not.toBe(second);
});

test("files that cannot all be kept are kept none of, and the address names no key but keeps the words", async () => {
  const held = fakeCacheStorage(origin);
  held.refusePut(2, true);

  const to = await share({ text: "Two pictures" }, [file("a.png", "image/png"), file("b.png", "image/png")]);

  expect(to.path).toBe("/share");
  expect(Object.fromEntries(to.query)).toEqual({ text: "Two pictures" });
  expect(held.entries(sharedFilesCache)).toEqual([]);
});

test("a browser that took the caches away still sends the page to the share page with the words", async () => {
  const held = fakeCacheStorage(origin);
  held.breakAll();

  const to = await share({ url: "https://a.example/" }, [file("a.png", "image/png")]);

  expect(Object.fromEntries(to.query)).toEqual({ url: "https://a.example/" });
});

test("files kept longer than an hour are pruned when the next share comes", async () => {
  const held = fakeCacheStorage(origin);
  const start = new Date("2031-05-01T09:00:00Z").getTime();
  setSystemTime(new Date(start));
  const old = keyOf(await share({}, [file("old.png", "image/png")]));
  setSystemTime(new Date(start + 30 * 60_000));
  const recent = keyOf(await share({}, [file("recent.png", "image/png")]));

  setSystemTime(new Date(start + sharedFilesMaxAgeMs + 60_000));
  const next = keyOf(await share({}, [file("next.png", "image/png")]));

  expect(held.entries(sharedFilesCache).map((entry) => entry.path)).toEqual([
    sharedFilePath(recent, 0),
    sharedFilePath(next, 0),
  ]);
  expect(old).not.toBe(recent);
});

// ---- the paths ------------------------------------------------------------------------------------------------------

test("a shared file's path reads back as its key and index, and no other path does", () => {
  expect(sharedFileOf(sharedFilePath("k-1", 3))).toEqual({ key: "k-1", index: 3 });
  expect(sharedFileOf(sharedFilePath("k-1", 0))).toEqual({ key: "k-1", index: 0 });
  expect(sharedFilePath("k-1", 2)).toBe("/shared-files/k-1/2");
  for (const path of ["/home", "/shared-files", "/shared-files/k-1", "/shared-files/k-1/x", "/share"])
    expect([path, sharedFileOf(path)]).toEqual([path, undefined]);
});
