// SPDX-License-Identifier: AGPL-3.0-only

// What the emoji picker's grid answers to a pointer that rests on an emoji, or to the keyboard's focus on it: its
// tooltip (a custom emoji's shortcode, a Unicode emoji's name) and, under the pointer, the moving image of an animated
// one, also where the app moves less, as the images of a post under the pointer do (ImagesMove). The grid has hundreds
// of cells and is scrolled and swept over, so it has one tooltip for all of them, and nothing is drawn or fetched until
// the pointer has settled: a pointer that passes, and a scroll under it, only start a timer again. Then the one cell
// and the tooltip are drawn, never the grid. As the tooltips of icons do, the first waits `tooltip.delay`, the next
// shows without that wait, and a press, a scroll and Escape (which closes the picker) close it. The pointer goes
// through it to the emoji it covers, whose own it then shows.

import { tooltip } from "@my/design-tokens";
import { useMemo, useSyncExternalStore } from "react";
import { TooltipTriggerStateContext } from "react-aria-components";
import { TipBubble } from "./tooltip";

/** How long, in ms, the pointer stays on an emoji before it counts as resting there, and not as passing over it. */
const settle = 80;

/** How long, in ms, after a tooltip went the next one shows without the wait of the first. */
const warmth = 300;

/** An emoji of the grid that the pointer or the focus is on. */
type RestTarget = {
  element: HTMLElement;
  name: string;
  /** Plays its moving image (true) or puts it back to its still one, where it has one to play. */
  play?: ((moves: boolean) => void) | undefined;
};

/** Where the pointer or the focus rests in one grid. Its functions are stable: a cell that takes it never redraws for it. */
export type Rest = {
  enter: (target: RestTarget) => void;
  leave: (element: Element) => void;
  /** The grid scrolled: what was shown goes, and the emoji there once it stops shows its own. */
  scrolled: () => void;
  /** The tooltip goes, until another emoji is entered; the image goes on moving. */
  hush: () => void;
  subscribe: (listener: () => void) => () => void;
  /** The emoji whose tooltip shows. */
  shown: () => RestTarget | undefined;
};

/** Whether `element` is inside the view of the grid that scrolls it: the focused emoji may be scrolled out of it. */
function inView(element: HTMLElement): boolean {
  const grid = element.closest("[role=grid]");
  if (grid === null) return false;
  const cell = element.getBoundingClientRect();
  const view = grid.getBoundingClientRect();
  return cell.bottom >= view.top && cell.top <= view.bottom;
}

export function createRest(): Rest {
  let at: RestTarget | undefined;
  let playing: RestTarget | undefined;
  let shown: RestTarget | undefined;
  let listener: (() => void) | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let warmUntil = 0;

  const show = (target: RestTarget | undefined) => {
    if (shown === target) return;
    if (target === undefined) warmUntil = performance.now() + warmth;
    shown = target;
    listener?.();
  };
  const hush = () => {
    clearTimeout(timer);
    show(undefined);
  };
  const stop = () => {
    hush();
    playing?.play?.(false);
    playing = undefined;
  };
  const wait = (warm: boolean) => {
    timer = setTimeout(() => {
      // The virtualizer took its row away under the pointer.
      if (at === undefined || !at.element.isConnected || !inView(at.element)) return;
      playing = at;
      at.play?.(true);
      if (warm) show(at);
      else
        timer = setTimeout(() => {
          if (at?.element.isConnected === true) show(at);
        }, tooltip.delay - settle);
    }, settle);
  };
  return {
    enter: (target) => {
      stop();
      at = target;
      wait(performance.now() < warmUntil);
    },
    leave: (element) => {
      if (at?.element !== element) return;
      stop();
      at = undefined;
    },
    scrolled: () => {
      if (at === undefined) return;
      stop();
      wait(false);
    },
    hush,
    subscribe: (next) => {
      listener = next;
      return () => {
        clearTimeout(timer);
        listener = undefined;
      };
    },
    shown: () => shown,
  };
}

/** The one tooltip of the grid, over the emoji that `rest` is on. */
export function RestTip({ rest }: { rest: Rest }) {
  const shown = useSyncExternalStore(rest.subscribe, rest.shown, () => undefined);
  const triggerRef = useMemo(() => ({ current: shown?.element ?? null }), [shown]);
  const state = useMemo(
    () => ({ isOpen: true, shouldSkipAnimation: true, open: () => undefined, close: rest.hush }),
    [rest],
  );
  if (shown === undefined) return null;
  return (
    <TooltipTriggerStateContext value={state}>
      <TipBubble triggerRef={triggerRef} placement="top" through>
        {shown.name}
      </TipBubble>
    </TooltipTriggerStateContext>
  );
}
