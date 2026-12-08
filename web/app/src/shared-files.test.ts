// SPDX-License-Identifier: AGPL-3.0-only

// The files another app shared, from the Service Worker that kept them to the page that takes them (#3903):
// `takeSharedFiles` of @my/platform gives the files of a key in order with their names, removing each as it reads it,
// so that of two tabs taking one key each file goes to one; files kept past an hour are not given; and it gives none,
// never throwing, wherever the browser's caches fail. What the worker keeps is web/app/sw/share-target.test.ts's.

import { afterEach, expect, setSystemTime, test } from "bun:test";
import { takeSharedFiles } from "@my/platform";
import { sharedFilesCache, sharedFilesMaxAgeMs } from "@my/platform/sw-protocol";
import { receiveShare } from "../sw/share-target";
import { fakeCacheStorage } from "./test/cache-storage";
import { keyOf, sentTo, sharedFile as file, sharePost } from "./test/share-target";

const origin = "https://my.example";

afterEach(() => {
  setSystemTime();
});

/** Shares `files` through the worker, and returns the key it kept them under. */
const kept = async (files: readonly File[]) =>
  keyOf(sentTo(await receiveShare(sharePost(origin, {}, files), origin), origin));

/** The bytes of `f`. */
const bytesOf = async (f: File) => Array.from(new Uint8Array(await f.arrayBuffer()));

test("the page takes the files of the key in order, with their names and bytes, and they are gone once taken", async () => {
  const held = fakeCacheStorage(origin);
  const key = await kept([
    file("one.png", "image/png", [1]),
    file("two.mp4", "video/mp4", [2, 2]),
    file("three.png", "image/png", [3]),
  ]);

  const taken = await takeSharedFiles(key);

  expect(taken.map((f) => [f.name, f.type])).toEqual([
    ["one.png", "image/png"],
    ["two.mp4", "video/mp4"],
    ["three.png", "image/png"],
  ]);
  expect(await Promise.all(taken.map(bytesOf))).toEqual([[1], [2, 2], [3]]);
  expect(held.entries(sharedFilesCache)).toEqual([]);
  expect(await takeSharedFiles(key)).toEqual([]);
});

test("the page takes only the files of its key", async () => {
  fakeCacheStorage(origin);
  const mine = await kept([file("mine.png", "image/png")]);
  const other = await kept([file("other.png", "image/png")]);

  expect((await takeSharedFiles(mine)).map((f) => f.name)).toEqual(["mine.png"]);
  expect((await takeSharedFiles(other)).map((f) => f.name)).toEqual(["other.png"]);
});

test("two tabs taking one key at once take each file once between them", async () => {
  fakeCacheStorage(origin);
  const names = ["a.png", "b.png", "c.png"];
  const key = await kept(names.map((name) => file(name, "image/png")));

  const [first, second] = await Promise.all([takeSharedFiles(key), takeSharedFiles(key)]);

  expect([...first, ...second].map((f) => f.name).sort()).toEqual(names);
});

test("files kept longer than an hour are not given to the page", async () => {
  fakeCacheStorage(origin);
  const start = new Date("2031-05-01T09:00:00Z").getTime();
  setSystemTime(new Date(start));
  const key = await kept([file("late.png", "image/png")]);

  setSystemTime(new Date(start + sharedFilesMaxAgeMs + 60_000));
  expect(await takeSharedFiles(key)).toEqual([]);
});

test("a key that holds nothing, a browser that took the caches away and one without them give no file", async () => {
  const held = fakeCacheStorage(origin);
  expect(await takeSharedFiles("none")).toEqual([]);

  const key = await kept([file("a.png", "image/png")]);
  held.breakAll();
  expect(await takeSharedFiles(key)).toEqual([]);

  Reflect.deleteProperty(globalThis, "caches");
  expect(await takeSharedFiles(key)).toEqual([]);
});
