// SPDX-License-Identifier: AGPL-3.0-only

// The height the software keyboard covers at the bottom of the layout viewport, which the browsers tell differently:
// Chrome on Android resizes the viewport itself (the page's `interactive-widget=resizes-content`), so nothing is
// covered; a browser that overlays the keyboard with the Virtual Keyboard API gives `env(keyboard-inset-height)` to
// CSS; Safari on iOS does neither: it shrinks the visual viewport, whose loss is measured here, and moves it down the
// page, which leaves what is fixed to the top over the display's edge by its offset. The app hands both to the design
// system's composer, which starts where the display does and keeps its row with Post right above the keyboard.
//
// An installed app on iOS may keep the size or the offset the keyboard gave the visual viewport once the keyboard has
// closed or the reader comes back to the app, without an event of the viewport. So it is measured again then, once
// more as iOS settles; a keyboard is counted only while a field that opens one has the focus; and an offset left
// without one is scrolled back, which the reader cannot do under a modal, whose scroll lock takes the touch.

import { watchPageReturn } from "./page";

type ViewportLike = Pick<VisualViewport, "height" | "offsetTop" | "scale" | "addEventListener" | "removeEventListener">;

/** What the display leaves out of the layout viewport, in whole px. */
type KeyboardInset = {
  /** The height the keyboard covers at its bottom. */
  bottom: number;
  /** The height over the display's top edge. */
  top: number;
};

/** What `viewport` leaves out of the layout viewport; `writing`, whether the focus is where a keyboard opens. */
export function keyboardInset(
  layoutHeight: number,
  viewport: Pick<VisualViewport, "height" | "offsetTop" | "scale">,
  writing: boolean,
): KeyboardInset {
  // Zoomed in, the offset is where the reader has panned to.
  const top = viewport.scale > 1.01 ? 0 : Math.max(0, Math.round(viewport.offsetTop));
  // Without a height (an app that comes back), the viewport says nothing of the keyboard.
  if (!writing || viewport.height <= 0) return { bottom: 0, top };
  return { bottom: Math.max(0, Math.round(layoutHeight - viewport.height - viewport.offsetTop)), top };
}

/** The types of an `input` that open no keyboard. */
const pressed = new Set(["button", "checkbox", "color", "file", "image", "radio", "range", "reset", "submit"]);

/** Whether the focus is where a keyboard opens: a text field, an editor, or a frame, which may hold one. */
function isWriting(): boolean {
  const active = document.activeElement;
  if (active instanceof HTMLInputElement) return !pressed.has(active.type);
  return (
    active instanceof HTMLTextAreaElement ||
    active instanceof HTMLIFrameElement ||
    (active instanceof HTMLElement && active.isContentEditable)
  );
}

/** Has the browser place the page again where it is scrolled to: a scroll to where it is already would do nothing. */
function placeAgain(): void {
  const { scrollX, scrollY } = window;
  window.scrollTo({ left: scrollX, top: scrollY + (scrollY > 0 ? -1 : 1), behavior: "instant" });
  window.scrollTo({ left: scrollX, top: scrollY, behavior: "instant" });
}

/** How long after the focus left a field, or the reader came back, iOS may still move the viewport, in ms. */
const settling = [300, 1000];

const browser = {
  layoutHeight: () => window.innerHeight,
  writing: isWriting,
  /** Calls back when the focus leaves an element. */
  onLeave: (listener: () => void): (() => void) => {
    document.addEventListener("focusout", listener);
    return () => {
      document.removeEventListener("focusout", listener);
    };
  },
  /** Calls back when the reader comes back to the page. */
  onReturn: (listener: () => void): (() => void) => watchPageReturn(listener),
  placeAgain,
  /** Calls back after `ms`. */
  after: (ms: number, listener: () => void): (() => void) => {
    const timer = setTimeout(listener, ms);
    return () => {
      clearTimeout(timer);
    };
  },
};

/**
 * Calls `onInset` with what the display leaves out now and whenever it changes, until the function it returns is
 * called. Without a visual viewport (an old browser, a server) it never calls.
 */
export function watchKeyboardInset(
  onInset: (inset: KeyboardInset) => void,
  env: Partial<typeof browser> & { viewport?: ViewportLike | null | undefined } = {},
): () => void {
  const viewport = "viewport" in env ? env.viewport : typeof visualViewport === "undefined" ? null : visualViewport;
  if (!viewport) return () => undefined;
  const on = { ...browser, ...env };
  let last: KeyboardInset | undefined;
  const measure = () => {
    const inset = keyboardInset(on.layoutHeight(), viewport, on.writing());
    if (inset.bottom === last?.bottom && inset.top === last.top) return;
    last = inset;
    onInset(inset);
  };
  let waiting: (() => void)[] = [];
  const stopWaiting = () => {
    for (const stop of waiting) stop();
    waiting = [];
  };
  // The focus may be on its way to another field, over which the keyboard stays: it is read once settled.
  const settle = () => {
    stopWaiting();
    waiting = settling.map((ms) =>
      on.after(ms, () => {
        if (!on.writing() && keyboardInset(on.layoutHeight(), viewport, false).top > 0) on.placeAgain();
        measure();
      }),
    );
  };
  measure();
  viewport.addEventListener("resize", measure);
  viewport.addEventListener("scroll", measure);
  const stopLeave = on.onLeave(settle);
  const stopReturn = on.onReturn(() => {
    measure();
    settle();
  });
  return () => {
    viewport.removeEventListener("resize", measure);
    viewport.removeEventListener("scroll", measure);
    stopLeave();
    stopReturn();
    stopWaiting();
  };
}
