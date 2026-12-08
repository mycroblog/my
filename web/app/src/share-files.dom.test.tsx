// SPDX-License-Identifier: AGPL-3.0-only

// Files shared from another app (#3903): the Service Worker keeps them under a key and sends the page to
// /share?files=<key>&text=…; the share page takes the files once and opens the composer with them attached and the
// text written. A key whose files are gone (taken already, pruned, or never kept) opens the composer without them and
// says no error. Back to your post brings the post back without attaching the files again. What the worker keeps is
// web/app/sw/share-target.test.ts's; what the composer does with handed files, refused ones among them, is
// web/app-features/src/compose/handed-files.dom.test.tsx's.

import { expect, test } from "bun:test";
import { sharedFilesCache } from "@my/platform/sw-protocol";
import { screen, waitFor, within } from "@testing-library/react";
import { renderApp } from "./test/app";
import { fakeCacheStorage, keptShared } from "./test/cache-storage";
import { composerOf, heldBy } from "./test/composer";
import { imageFile } from "./test/files";
import { fakeApp } from "./test/server";

const text = "Seen on the walk";
const video = () => new File([new Uint8Array([0, 0, 0, 0x18])], "tide.mp4", { type: "video/mp4" });

/** The address the worker sends the page to for the files kept under `key`, with the shared text. */
const sharedAt = (key: string) => `/share?files=${key}&text=${encodeURIComponent(text)}`;

/** The app at `at`, signed in, with the browser's Cache Storage holding `files` under `key`, and its uploads. */
async function sharing(key: string, files: readonly File[], at = sharedAt(key)) {
  const held = fakeCacheStorage(location.origin);
  await keptShared(key, files);
  const on = fakeApp();
  const uploads = on.fake.script("POST /media");
  const app = await renderApp(at, { on });
  const composer = await composerOf("New post");
  const attached = () => within(composer.dialog).queryAllByRole("button", { name: "Remove" }).length;
  return { app, held, uploads, composer, attached };
}

test("an image and a video shared: the composer opens with both attached and the text written, and posts them", async () => {
  const s = await sharing("k-both", [imageFile("ridge.png"), video()]);

  await waitFor(() => {
    expect(s.attached()).toBe(2);
  });
  await waitFor(() => {
    expect(heldBy(s.composer.text)).toBe(text);
  });
  await waitFor(() => {
    expect(s.uploads.seen).toHaveLength(2);
  });
  // Taken once: the browser holds them no more.
  expect(s.held.entries(sharedFilesCache)).toEqual([]);

  const posts = s.app.fake.script("POST /statuses", {});
  await waitFor(() => {
    expect(within(s.composer.dialog).getByRole("button", { name: "Post" }).hasAttribute("disabled")).toBe(false);
  });
  await s.app.user.click(within(s.composer.dialog).getByRole("button", { name: "Post" }));
  const sent = (await posts.served()).body;
  expect([sent.text, sent.media?.length]).toEqual([text, 2]);
});

test("a key whose files are gone: the composer opens with the text alone, and says no error", async () => {
  const s = await sharing("k-gone", [], sharedAt("k-gone"));

  await waitFor(() => {
    expect(heldBy(s.composer.text)).toBe(text);
  });
  expect(s.attached()).toBe(0);
  expect(s.uploads.seen).toHaveLength(0);
  expect(
    within(s.composer.dialog)
      .queryAllByRole("alert")
      .filter((alert) => alert.textContent.trim() !== ""),
  ).toEqual([]);
});

test("Back to your post brings the post back without attaching the shared files again", async () => {
  const s = await sharing("k-back", [imageFile("ridge.png")]);
  await waitFor(() => {
    expect(s.uploads.seen).toHaveLength(1);
  });
  await waitFor(() => {
    expect(s.attached()).toBe(1);
  });

  await s.app.user.click(within(s.composer.dialog).getByRole("button", { name: "Close" }));
  await screen.findByRole("heading", { name: "Not posted yet" });
  await s.app.user.click(await screen.findByRole("button", { name: "Back to your post" }));
  const again = await composerOf("New post");
  await waitFor(() => {
    expect(heldBy(again.text)).toBe(text);
  });

  expect(within(again.dialog).queryAllByRole("button", { name: "Remove" }).length).toBeLessThanOrEqual(1);
  expect(s.uploads.seen).toHaveLength(1);
});
