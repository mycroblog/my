// SPDX-License-Identifier: AGPL-3.0-only

// The frame of the post composer kept on the screen (ADR-0110 §11, #4214): the composer's parts (composer.tsx) with no
// head and no surface of their own, at the head of the main column, where the app puts it (Home, from `tablet`), whole
// and live at every moment. Every word is the caller's. The rules it keeps:
//
// What. The text is a field on the raised surface (`ComposerText`'s `field`), and an inset under what is written
// stands the row: the tools from the start, the count and the action at the end. A line about how it is sent and the
// form's error stand directly over the row, outside what scrolls.
//
// Held. It stays at the head of the main column while the page scrolls under it: of the column's room over it all but
// an inset scrolls away. At the head of the page it shows all that is written, however tall. A taller one is cut as
// the page scrolls: its lower edge goes up with what follows it until the whole (the room over it, the composer, an
// inset under it) is half the viewport tall, and holds there; it is whole again as the reader comes back to the head.
// Cut, what is written scrolls inside it and the row stays; an error adds its height over that half. It keeps the room
// of the composer whole in the page, so that what follows never moves as it is cut.
//
// Edges. It is on the page's surface, an inset wider than the column at each side, so that nothing shows beside it,
// and nothing marks its sides. At the head of the page it casts nothing; once the page has scrolled at all, a shadow
// under its lower edge alone (`--shadow-composer-edge`), and, cut, its row casts one up over what scrolls under it
// (`--shadow-composer-row`), as wide and as firm. Each is cast by a box behind, half an inset narrower than the column
// at each side, so that it is as wide as the column and fades out at its ends: the column's edges fall on half
// pixels, and a shadow clipped at the composer's sides leaves a line.
//
// In the frame of the scroll. The cut follows the scroll without a state: the scroll's handler writes how far the
// page has scrolled past where the composer is held to a custom property, and the layout does the rest. How tall it is
// held is written where it stands (`--shell-head` on its parent), which the frame's main column makes the scroll
// margin of what follows it (shell.tsx), so that what the keyboard reaches is whole under it; and it is said to the
// scroll's mechanism (`holdViewStart`, scroll.tsx) before a change of it is painted, so that a feed under it keeps its
// place. Where the feed keeps none, its head in view under the composer, a composer that shrinks takes the page back
// by as much, so that the posts stay where they are; scrolled less far than it shrinks by, the page ends at its head.

import { useEffectEvent, useLayoutEffect, useRef, type KeyboardEvent, type ReactNode } from "react";
import { DropMark, type ComposerDrop } from "./composer";
import { focusEntryUnder } from "./feed";
import { useFileDrop, type FileDrop } from "./file-drop";
import { Row } from "./layout";
import { useReader } from "./locale";
import { holdViewStart, scrollerOf } from "./scroll";

/** The custom properties the composer's measures are written to, on its own element and, the last, on its parent. */
const tallProperty = "--composer-tall";
const byProperty = "--composer-by";
const headProperty = "--shell-head";

/**
 * What the composer holds of the viewport's height besides what is written, where it is cut to half of it: the room
 * over it and under it, and its row with the gap over that; what is written keeps the rest (the class of its box).
 */
const besides = "var(--shell-gap) + var(--shell-inset) + var(--entry-gap) + var(--control-timeline-height)";

/** A pixel's leeway for heights that round. */
const leeway = 1;

/** What the measuring reads and writes: the parts of the composer on the page. */
type Parts = {
  /** A mark with no height where the composer stands in the page, which scrolls with it. */
  mark: HTMLElement;
  /** What holds the composer in view. */
  hold: HTMLElement;
  /** The composer's bar: what shows of it. */
  bar: HTMLElement;
  /** What is written, as far as it shows, and all of it. */
  body: HTMLElement;
  written: HTMLElement;
  /** As tall as what is written shows at least where it is cut: what half the viewport leaves it. */
  least: HTMLElement;
};

/** What the measuring wrote last: the room it keeps in the page, how tall it is held, and how far the page scrolled. */
type Measures = { room: number; held: number; by: number; gap: number };

/**
 * Lays the composer out for where the page is: how tall what is written is and how far the page has scrolled past
 * where the composer is held go to its custom properties, the room it keeps in the page to its height, how tall it is
 * held to its parent's property and to the scroll's mechanism, and whether posts pass under it and whether it is cut
 * to its attributes. What
 * follows it in the page hears a change of its height before the measure of the scroll is taken, since it may scroll
 * the page to keep its place; where it keeps none and the composer shrank, the page goes back by as much, to its head
 * at most. It answers whether the head of what follows is in view under it.
 */
function layOut({ mark, hold, bar, body, written, least }: Parts, was: Measures): boolean {
  // To the fraction of a pixel a line of text is tall by: what follows starts where the composer ends.
  const tall = written.getBoundingClientRect().height;
  const rest = bar.getBoundingClientRect().height - body.getBoundingClientRect().height;
  const room = tall + rest;
  const held = rest + Math.min(tall, least.getBoundingClientRect().height);
  if (room !== was.room || held !== was.held) {
    const scroller = scrollerOf(hold);
    const less = was.room - room;
    hold.style.setProperty(tallProperty, `${String(tall)}px`);
    hold.style.minBlockSize = `${String(room)}px`;
    hold.parentElement?.style.setProperty(
      headProperty,
      `calc(${String(rest)}px + min(${String(tall)}px, 50dvh - (${besides})))`,
    );
    was.room = room;
    was.held = held;
    was.gap = Number.parseFloat(hold.ownerDocument.defaultView?.getComputedStyle(hold).marginBottom ?? "") || 0;
    // Held under the system's bar where there is one (`--safe-top`): the view starts under both.
    const from = Number.parseFloat(hold.ownerDocument.defaultView?.getComputedStyle(hold).top ?? "") || 0;
    if (!holdViewStart(scroller, from + held) && less > 0 && scroller.scrollTop > 0)
      scroller.scrollTop = Math.max(0, scroller.scrollTop - less);
  }
  const top = hold.getBoundingClientRect().top;
  const from = mark.getBoundingClientRect().top;
  // Past what is written, a longer scroll cuts no more.
  const by = Math.min(tall, Math.max(0, top - from));
  if (by !== was.by) {
    hold.style.setProperty(byProperty, `${String(by)}px`);
    was.by = by;
  }
  hold.toggleAttribute("data-under", scrollerOf(hold).scrollTop > 0);
  hold.toggleAttribute("data-cut", written.offsetHeight > body.clientHeight + leeway);
  // What follows starts the gap under the room the composer keeps: in view while that is not above the bar's end.
  return from + room + was.gap >= top + bar.getBoundingClientRect().height - leeway;
}

/**
 * The composer where it is held: a mark where it stands, and at the head of what holds
 * it the bar, on the page's surface, an inset wider than its column at each side: what is written, which scrolls
 * inside it where it is cut, and at its end what stands over the row and the row of the tools, the count and the
 * action. It measures itself as the page scrolls and as what it holds changes its height (`layOut`), and tells
 * `onHeadChange` whether the head of what follows it is in view under it, when that changes.
 */
function ComposerHold({
  label,
  dir,
  onKeyDown,
  over,
  tools,
  count,
  action,
  drop,
  onHeadChange,
  children,
}: {
  label: string;
  dir: "ltr" | "rtl";
  onKeyDown: (e: KeyboardEvent<HTMLElement>) => void;
  over: ReactNode;
  tools: ReactNode;
  count: ReactNode;
  action: ReactNode;
  drop: { mark: ComposerDrop; at: FileDrop } | undefined;
  onHeadChange: ((atHead: boolean) => void) | undefined;
  children: ReactNode;
}) {
  const mark = useRef<HTMLDivElement>(null);
  const hold = useRef<HTMLDivElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const written = useRef<HTMLDivElement>(null);
  const least = useRef<HTMLDivElement>(null);
  const was = useRef<Measures>({ room: -1, held: -1, by: -1, gap: 0 });
  const atHead = useRef<boolean | undefined>(undefined);
  const headChange = useEffectEvent((at: boolean) => {
    onHeadChange?.(at);
  });
  const measure = useEffectEvent(() => {
    const parts = {
      mark: mark.current,
      hold: hold.current,
      bar: bar.current,
      body: body.current,
      written: written.current,
      least: least.current,
    };
    if (!parts.mark || !parts.hold || !parts.bar || !parts.body || !parts.written || !parts.least) return;
    const at = layOut(parts as Parts, was.current);
    if (at === atHead.current) return;
    atHead.current = at;
    headChange(at);
  });
  // Before each paint of a change of what it holds, and as the page scrolls, its room changes or what it holds grows
  // or shrinks without it (the text as it is typed, an image that loads).
  useLayoutEffect(() => {
    measure();
  });
  useLayoutEffect(() => {
    const el = hold.current;
    const view = el?.ownerDocument.defaultView;
    if (!el || !view) return undefined;
    const around = el.parentElement;
    const scroller = scrollerOf(el);
    const target: EventTarget = scroller === el.ownerDocument.scrollingElement ? view : scroller;
    const read = () => {
      measure();
    };
    target.addEventListener("scroll", read, { passive: true });
    view.addEventListener("resize", read);
    const sized = typeof ResizeObserver === "undefined" ? undefined : new ResizeObserver(read);
    for (const part of [bar.current, written.current]) if (part) sized?.observe(part);
    return () => {
      target.removeEventListener("scroll", read);
      view.removeEventListener("resize", read);
      sized?.disconnect();
      // Gone, it holds nothing of the view: what follows keeps its place.
      around?.style.removeProperty(headProperty);
      holdViewStart(scroller, undefined);
    };
  }, []);
  return (
    <>
      <div ref={mark} className="-mt-shell-inset h-0" aria-hidden="true" />
      <div
        ref={hold}
        className="group pointer-events-none sticky top-[var(--safe-top,0px)] z-2 -mx-shell-inset mb-[calc(var(--feed-gap)-var(--shell-inset))] [--shell-head:0px]"
        data-composer-on-screen=""
      >
        <div
          ref={least}
          className="invisible absolute h-[calc(50dvh-var(--shell-gap)-var(--shell-inset)-var(--entry-gap)-var(--control-timeline-height))] w-0"
          aria-hidden="true"
        />
        <div
          ref={bar}
          className="pointer-events-auto relative box-border bg-surface p-shell-inset font-sans text-body text-text"
          data-composer-bar=""
          dir={dir}
          onKeyDown={onKeyDown}
          {...drop?.at.handlers}
        >
          <div
            className="absolute inset-x-[calc(1.5*var(--shell-inset))] bottom-0 -z-1 hidden h-shell-edge shadow-composer-edge group-data-under:block"
            aria-hidden="true"
          />
          <section className="relative isolate flex min-h-0 flex-col gap-entry" aria-label={label}>
            <div
              ref={body}
              className="max-h-[max(calc(50dvh-var(--shell-gap)-var(--shell-inset)-var(--entry-gap)-var(--control-timeline-height)),calc(var(--composer-tall,100dvh)-var(--composer-by,0px)))] min-h-0 flex-initial overflow-y-auto"
              data-composer-body=""
            >
              <div ref={written} className="flex flex-col gap-entry">
                {children}
              </div>
            </div>
            <div
              className="pointer-events-none absolute inset-x-[calc(0.5*var(--shell-inset))] bottom-0 z-1 hidden h-control-timeline shadow-composer-row group-data-cut:block"
              aria-hidden="true"
            />
            <div className="relative z-2 -mx-shell-inset -mb-shell-inset grid gap-entry bg-surface px-shell-inset pb-shell-inset">
              {over}
              <Row align="center" gap="entry-caption">
                <Row grow wrap align="center" bleedStart="icon-button-inline" className="min-h-control-timeline">
                  {tools}
                </Row>
                {count}
                {action}
              </Row>
            </div>
          </section>
          {drop !== undefined && <DropMark over={drop.at.over} drop={drop.mark} />}
        </div>
      </div>
    </>
  );
}

export type ComposerOnScreenProps = {
  /** Its name, for assistive technology: it shows no title. */
  label: string;
  /**
   * Escape in what is written (the text, the content warning), but while an input method composes, where it cancels
   * the composition, and while what was written is sent (`busy`).
   */
  onEscape: () => void;
  /** What was written is being sent or saved: Escape does nothing. */
  busy?: boolean | undefined;
  /** A line about how it will be sent (when it is scheduled for), right above the row that sends it. */
  note?: ReactNode;
  /** The form's error, directly before the row that sends it. */
  alert?: ReactNode;
  /** The tools at the row's start: the glyphs and what they open. */
  tools?: ReactNode;
  /** What stands before the action: the count. */
  count?: ReactNode;
  /** The action that sends it (Post). */
  action?: ReactNode;
  /** Files dropped on it from outside the page; without it, a drop of files on it takes nothing. */
  drop?: ComposerDrop | undefined;
  /** Hears whether the head of what follows it in the page is in view under it, when that changes. */
  onHeadChange?: ((atHead: boolean) => void) | undefined;
  children: ReactNode;
};

/**
 * The composer kept on the screen: what is written, and at its end the form's error and the row of the tools, the
 * count and the action, held at the head of its column while the page scrolls under it. It is a region of the page
 * named `label`, never a dialog: nothing opens or closes it, and it does not hold the focus.
 */
export function ComposerOnScreen({
  label,
  onEscape,
  busy = false,
  note,
  alert,
  tools,
  count,
  action,
  drop,
  onHeadChange,
  children,
}: ComposerOnScreenProps) {
  const { direction } = useReader(undefined);
  // While it is shown, a drop of files anywhere else on the page takes nothing, in place of the browser leaving the app.
  const fileDrop = useFileDrop({
    takes: drop?.takes ?? false,
    onFiles: (files) => {
      drop?.onFiles(files);
    },
    defaultOver: drop?.over,
  });
  return (
    <ComposerHold
      label={label}
      dir={direction}
      onKeyDown={(e) => {
        if (e.key !== "Escape" || e.defaultPrevented || e.nativeEvent.isComposing || busy) return;
        // What is written is the text and the content warning: an editor each.
        if (!(e.target instanceof HTMLElement) || !e.target.isContentEditable) return;
        e.preventDefault();
        onEscape();
      }}
      over={
        <>
          {note}
          {alert}
        </>
      }
      tools={tools}
      count={count}
      action={action}
      drop={drop === undefined ? undefined : { mark: drop, at: fileDrop }}
      onHeadChange={onHeadChange}
    >
      {children}
    </ComposerHold>
  );
}

/**
 * The room the composer kept on the screen takes at rest (its text's field, its row, the feed's gap under it), held
 * where it will stand while it arrives, so that what follows it does not move when it comes.
 */
export function ComposerOnScreenRoom() {
  return (
    <div
      className="mb-feed h-[calc(var(--composer-field-lines)*var(--composer-text-leading)*var(--composer-text-size)+2*var(--composer-field-block)+var(--entry-gap)+var(--control-timeline-height))]"
      aria-busy="true"
    />
  );
}

/**
 * Moves the focus past the composer kept on the screen in `doc`, to the first entry of a feed that starts under it;
 * whether it did.
 */
export function focusUnderComposer(doc: Document): boolean {
  const held = doc.querySelector("[data-composer-on-screen] > [data-composer-bar]");
  return held !== null && focusEntryUnder(held);
}
