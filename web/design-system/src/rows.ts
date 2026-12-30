// SPDX-License-Identifier: AGPL-3.0-only

// Moving through the rows of a screen by the keyboard: the lists that are no feed (the reader's lists, the voice chat
// rooms, the events, the accounts of a screen, the settings' menu and lists), whose rows carry `data-row`, and the Show
// more under them, which carries it too, so that a move past the last row reaches it. A row takes the focus on its
// first link or button: Enter does what the row is for, and Tab goes on to what else it holds. The posts of a feed
// move by the feed's own (feed.tsx).

import { enterFeed, entryInView, leftBehind } from "./feed";

const rowSelector = "[data-row]";
// Not what is hidden from assistive technology or left out of Tab's way (an avatar that repeats the name's link).
const pressable = ":is(a[href], button:not([disabled])):not([aria-hidden='true'], [tabindex='-1'])";

type RowStop = { readonly row: HTMLElement; readonly focus: HTMLElement };

/** The rows of the screen (`main`) of `doc` that hold something to press, in order; a row inside another is its part. */
function rowsOf(doc: Document): RowStop[] {
  return Array.from((doc.querySelector("main") ?? doc).querySelectorAll<HTMLElement>(rowSelector)).flatMap((row) => {
    if (row.parentElement?.closest(`${rowSelector}, [role="feed"]`)) return [];
    const focus = row.querySelector<HTMLElement>(pressable);
    return focus === null ? [] : [{ row, focus }];
  });
}

/**
 * Moves the focus of `doc` to the next item of its screen (1) or the previous (-1): from a row, to the row beside it,
 * or, once the reader scrolled it out of view, to the first in view; from outside the items, onwards alone, into the
 * screen's feed (`enterFeed`) or, on a screen without one, to its first row in view. The page scrolls no further than
 * shows the row. A held key (`repeat`) moves on from a row alone. It returns whether it moved.
 */
export function moveItemFocus(doc: Document, step: 1 | -1, { repeat = false } = {}): boolean {
  const stops = rowsOf(doc);
  const inView = () => {
    const [first] = stops;
    const row =
      first &&
      entryInView(
        first.row,
        stops.map((stop) => stop.row),
      );
    return stops.find((stop) => stop.row === row);
  };
  const i = stops.findIndex((stop) => stop.row.contains(doc.activeElement));
  const current = stops[i];
  if (current === undefined) {
    if (step < 0 || repeat) return false;
    if (enterFeed(doc)) return true;
  }
  const to = current === undefined || leftBehind(current.row, current.row) ? inView() : stops[i + step];
  if (to === undefined) return false;
  to.focus.focus({ preventScroll: true });
  to.row.scrollIntoView({ block: "nearest", inline: "nearest", behavior: "instant" });
  return true;
}
