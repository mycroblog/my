// SPDX-License-Identifier: AGPL-3.0-only

// How large the pictures of a post (its images, GIFs and videos) are drawn on this device (ADR-0028 §18, the device's
// state), kept beside the colour scheme (theme.ts) and the motion (motion.ts): large, the one box as wide as the post,
// or small, a tile each. It is kept on the device, not with the account, and nothing of it goes to the server. The
// design system reads it from `<html data-picture-size>` ("small", or absent for large), which
// `followPictureSizeChoice` keeps up to date with the choice, here and in the app's other tabs.

import { readDeviceValue, writeDeviceValue } from "./device-values";

/** The reader's choice of the size of a post's pictures. */
export type PictureSizeChoice = "large" | "small";

/** The device's key of the choice, by which another tab's change is told too (the `storage` event). */
const key = "my:picture-size";

/** The choice kept on this device; large when none is kept. */
export function readPictureSizeChoice(): PictureSizeChoice {
  return readDeviceValue(key) === "small" ? "small" : "large";
}

/** Puts `choice` on the document: `data-picture-size` on its root, absent for large. */
function applyPictureSizeChoice(choice: PictureSizeChoice, doc: Document = document): void {
  const root = doc.documentElement;
  if (choice === "large") delete root.dataset["pictureSize"];
  else root.dataset["pictureSize"] = choice;
}

const listeners = new Set<() => void>();

/** Keeps `choice` on this device and applies it at once, here and in the app's other tabs. */
export function keepPictureSizeChoice(choice: PictureSizeChoice): void {
  writeDeviceValue(key, choice === "large" ? null : choice);
  applyPictureSizeChoice(choice);
  for (const listener of listeners) listener();
}

/**
 * Calls `listener` when the choice changes, here or in another tab of the app (which this tab applies too, once
 * `followPictureSizeChoice` runs); returns the call that stops it.
 */
export function watchPictureSizeChoice(listener: () => void): () => void {
  listeners.add(listener);
  const fromElsewhere = (e: StorageEvent) => {
    if (e.key === key || e.key === null) listener();
  };
  window.addEventListener("storage", fromElsewhere);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", fromElsewhere);
  };
}

/** Applies the kept choice now, and the one another tab keeps from then on: the app's entry calls it before it renders. */
export function followPictureSizeChoice(doc: Document = document): void {
  applyPictureSizeChoice(readPictureSizeChoice(), doc);
  watchPictureSizeChoice(() => {
    applyPictureSizeChoice(readPictureSizeChoice(), doc);
  });
}
