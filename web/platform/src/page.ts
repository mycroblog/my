// SPDX-License-Identifier: AGPL-3.0-only

// The page going away (ADR-0101 §7): what outlives every screen of the app but not the page (a call) hears that the
// page is hidden for good or unloaded (`pagehide`), and holds an unload the reader did not ask for (a reload, a link
// to a page outside the app) behind the browser's own question (`beforeunload`). And the page in sight: whether it is
// visible, and when the reader comes back to it.

type Target = Pick<EventTarget, "addEventListener" | "removeEventListener">;

const pageTarget = (): Target | undefined => (typeof window === "undefined" ? undefined : window);

/** Calls `listener` when the page goes away (pagehide), until the function it returns is called. */
export function watchPageHide(listener: () => void, target: Target | undefined = pageTarget()): () => void {
  if (target === undefined) return () => undefined;
  target.addEventListener("pagehide", listener);
  return () => {
    target.removeEventListener("pagehide", listener);
  };
}

/**
 * Has the browser ask the reader before the page unloads, until the function it returns is called: a reload, a link
 * to a page outside the app, closing the tab.
 */
export function holdUnload(target: Target | undefined = pageTarget()): () => void {
  if (target === undefined) return () => undefined;
  const ask = (event: Event) => {
    event.preventDefault();
  };
  target.addEventListener("beforeunload", ask);
  return () => {
    target.removeEventListener("beforeunload", ask);
  };
}

/** Whether the page is visible to the reader; true where the browser cannot say. */
export function isPageVisible(): boolean {
  return typeof document === "undefined" || document.visibilityState !== "hidden";
}

/**
 * Calls `listener` when the reader comes back to the page: it becomes visible (visibilitychange) or its window gets the
 * focus, until the function it returns is called.
 */
export function watchPageReturn(
  listener: () => void,
  doc: Target | undefined = typeof document === "undefined" ? undefined : document,
  win: Target | undefined = pageTarget(),
  isVisible: () => boolean = isPageVisible,
): () => void {
  const shown = () => {
    if (isVisible()) listener();
  };
  doc?.addEventListener("visibilitychange", shown);
  win?.addEventListener("focus", listener);
  return () => {
    doc?.removeEventListener("visibilitychange", shown);
    win?.removeEventListener("focus", listener);
  };
}
