// SPDX-License-Identifier: AGPL-3.0-only

// How large the pictures of a post are drawn: what the app put on `<html data-picture-size>` ("small", from the
// reader's choice on this device, @my/platform's picture-size.ts), or large where nothing put it there (no choice kept,
// a story, a test). The media of a post at the full width follow it (media.tsx): one box as wide as the post, or a
// small tile a picture.

import { useSyncExternalStore } from "react";

/** The size of a post's pictures: `large`, one box as wide as the post; `small`, a tile each in a row. */
export type PictureSize = "large" | "small";

/** How large a post's pictures are drawn now, in `doc` (the page's by default). */
export function pictureSize(doc?: Document): PictureSize {
  const d = doc ?? (typeof document === "undefined" ? undefined : document);
  return d?.documentElement.dataset["pictureSize"] === "small" ? "small" : "large";
}

function watchPictureSize(listener: () => void): () => void {
  const observer = new MutationObserver(listener);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-picture-size"] });
  return () => {
    observer.disconnect();
  };
}

/** How large a post's pictures are drawn, as it changes. */
export function usePictureSize(): PictureSize {
  return useSyncExternalStore(
    watchPictureSize,
    () => pictureSize(),
    () => "large",
  );
}
