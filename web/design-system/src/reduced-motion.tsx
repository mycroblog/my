// SPDX-License-Identifier: AGPL-3.0-only

// Whether the app moves less: what the app put on `<html data-motion>` ("reduce" or "full", from the reader's choice on
// this device or the device's own, @my/platform's motion.ts), or the device's `prefers-reduced-motion` where nothing
// put it there (a story, a test). The interface's transitions follow it: the screens' (motion.tsx, motion-css.ts), the
// motion tokens (Tailwind's `motion-reduce:`, styles.css), the overlays', the scrolls'. Under it an animated image (a
// custom emoji, a GIF, an avatar) stands still, unless what holds it lets it move (`ImagesMove`): the head of a profile,
// always, and a post while a pointer is over it or a touch holds it (Entry's `movesWhileHovered`).

import { createContext, use, useSyncExternalStore, type ReactNode } from "react";

const deviceQuery = "(prefers-reduced-motion: reduce)";

/** Whether the app moves less now, in `doc` (the page's by default). */
export function motionReduced(doc?: Document): boolean {
  const d = doc ?? (typeof document === "undefined" ? undefined : document);
  if (d === undefined) return false;
  const chosen = d.documentElement.dataset["motion"];
  if (chosen === "reduce") return true;
  if (chosen === "full") return false;
  const view = d.defaultView;
  return typeof view?.matchMedia === "function" && view.matchMedia(deviceQuery).matches;
}

function watchMotion(listener: () => void): () => void {
  const observer = new MutationObserver(listener);
  observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-motion"] });
  const media = typeof matchMedia === "function" ? matchMedia(deviceQuery) : undefined;
  media?.addEventListener("change", listener);
  return () => {
    observer.disconnect();
    media?.removeEventListener("change", listener);
  };
}

/** Whether the app moves less, as it changes. */
export function useMotionReduced(): boolean {
  return useSyncExternalStore(
    watchMotion,
    () => motionReduced(),
    () => false,
  );
}

const Moving = createContext(false);

/**
 * Lets the animated images inside move even when the app moves less, while `when` holds (always by default). Inside
 * another that lets them, they move too.
 */
export function ImagesMove({ when = true, children }: { when?: boolean | undefined; children: ReactNode }) {
  const around = use(Moving);
  return <Moving value={around || when}>{children}</Moving>;
}

/** Whether an animated image here moves: the app moves in full, or what holds the image lets it move. */
export function useImagesMove(): boolean {
  const reduced = useMotionReduced();
  const allowed = use(Moving);
  return !reduced || allowed;
}
