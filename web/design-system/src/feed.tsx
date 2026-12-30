// SPDX-License-Identifier: AGPL-3.0-only

// A feed (ADR-0110 §10, the WAI-ARIA feed pattern): entries (entry.tsx) one under another, a space apart, on the page's
// one surface. It carries role="feed" and aria-busy, and each entry its aria-posinset and aria-setsize (FeedItem).
// Page Down and Page Up move the focus to the next and the previous entry. Whenever the keyboard brings the focus to
// an entry (those keys, Tab, or a shortcut through `moveFeedFocus` or `enterFeed`), the page scrolls that entry to the
// top of the view: a click does not, nor does a focus given back to it (by a composer or a menu that closed, or a
// window shown again), which leaves the page where the reader left it. The scroll keeps the entry's scroll margin (--feed-scroll-margin, and under what is held at
// the column's head its height, `--shell-head`) and the scroller's scroll-padding-top, which the shell sets to the
// height of a sticky header; with reduced motion it jumps instead of gliding. Near its end it asks for more (onNearEnd). It is the `ActionScope` of the focus actions declared inside
// it (the next and the previous post), which act while focus is on an entry or inside one.
//
// Its scroll (scroll.tsx, ADR-0013 §4–§7): away from the top, entries inserted above leave what the reader sees where
// it was; at the top they show. It says whether its top is in view (a mark at its top, seen by an
// IntersectionObserver) and whether the reader is in it (focus or a selection inside), and floats the new entries'
// button (NewItems) over its top, which brings the reader to the top and the focus to the screen's heading; so does
// `showNewest`, as a press of that button, when the reader chooses the place already shown. When to insert is its
// owner's to decide. Each entry carries its key as `data-scroll-key`, by which a screen restores its position, and by
// which the feed tells which entry was clicked (onEntryClick). Where the app lets
// feeds be pulled (a phone's, `FeedPulls`), one with `onPull` is read anew by a pull from its top (pull.tsx). While its
// owner reads its first page again behind the entries it shows (`refreshing`), the pull's mark shows at its top in its
// loading phase, at every width.

import {
  createContext,
  use,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { tv } from "tailwind-variants/lite";
import { ButtonBase } from "./button";
import { Box, Layers, Stack } from "./layout";
import { anchoring, firstInView, scrollerOf, scrollToTop, viewTopOf, watchViewStart, type Anchoring } from "./scroll";
import { FeedPull, useFeedPulls } from "./pull";
import { motionReduced } from "./reduced-motion";
import { focusFrameHeading } from "./shell";
import { actionJoint } from "./sentence";
import { ActionScope } from "./shortcuts";

/** Where an entry stands in its feed, for aria-posinset and aria-setsize, and its key; undefined outside a feed. */
export type FeedPosition = { posinset: number; setsize: number; key: string };

const FeedSize = createContext<number>(-1);
const FeedPositionContext = createContext<FeedPosition | undefined>(undefined);

/** The position of the entry inside the nearest FeedItem, which Entry gives its article. */
export const useFeedPosition = () => use(FeedPositionContext);

const entrySelector = "[data-entry]";
const fieldSelector = "input, textarea, select, [contenteditable]:not([contenteditable='false'])";
// How far before the end of a feed it asks for more: one more height of the view.
const nearEndMargin = "0px 0px 100% 0px";

/** The entries of `feed`, in order, leaving out those of a feed inside it. */
function entriesOf(feed: Element): HTMLElement[] {
  return Array.from(feed.querySelectorAll<HTMLElement>(entrySelector)).filter(
    (el) => el.parentElement?.closest('[role="feed"]') === feed,
  );
}

/**
 * Scrolls `entry` to the top of its scroller, below its scroll margin and the scroller's scroll padding (a sticky
 * header's), gliding unless the app moves less.
 */
function scrollEntryToTop(entry: Element, jump = false): void {
  const reduced = motionReduced(entry.ownerDocument);
  entry.scrollIntoView({ block: "start", inline: "nearest", behavior: reduced || jump ? "instant" : "smooth" });
}

// The feeds that moved in the frame being drawn: a feed moves once a frame, so that a held key advances steadily
// instead of piling up moves the screen never shows.
const movedThisFrame = new WeakSet<Element>();

// When a feed last brought an entry to the top: until its glide has ended, or the reader scrolls by hand, the entry
// may still be out of view.
const broughtAt = new WeakMap<Element, number>();
// What scrolls a page by hand, and ends a glide.
const handScrolls = ["wheel", "touchmove"] as const;
/** The longest a glide takes, in ms. */
const glideTime = 1000;

/** Focuses `entry` of `feed` and brings it to the top of the view. */
function bring(feed: Element, entry: HTMLElement, jump = false): void {
  entry.focus({ preventScroll: true });
  broughtAt.set(feed, performance.now());
  scrollEntryToTop(entry, jump);
}

/** Whether the reader scrolled `entry` of `feed` out of view since the feed brought one to the top. */
export function leftBehind(feed: Element, entry: Element): boolean {
  if (performance.now() - (broughtAt.get(feed) ?? -glideTime) < glideTime) return false;
  const { top, bottom, height } = entry.getBoundingClientRect();
  const scroller = scrollerOf(feed);
  const end =
    scroller === entry.ownerDocument.scrollingElement ? scroller.clientHeight : scroller.getBoundingClientRect().bottom;
  return height > 0 && (bottom <= viewTopOf(scroller) || top >= end);
}

/**
 * The entry of `entries` a reader who looks at the page starts from: the first that starts in the view of their feed
 * or after it, else, inside the last one, that one.
 */
export function entryInView(feed: Element, entries: readonly HTMLElement[]): HTMLElement | undefined {
  const viewTop = viewTopOf(scrollerOf(feed));
  // An entry at the top of the view may stand a fraction of a pixel over it.
  return entries.find((el) => el.getBoundingClientRect().top >= viewTop - 1) ?? firstInView(entries, viewTop)?.element;
}

/**
 * Moves the focus from outside the posts into the first feed of the screen (`main`) of `doc`, to the first entry in
 * view, and brings it to the top; whether there was one.
 */
export function enterFeed(doc: Document): boolean {
  const feed = (doc.querySelector("main") ?? doc).querySelector('[role="feed"]');
  const entry = feed ? entryInView(feed, entriesOf(feed)) : undefined;
  if (!feed || !entry) return false;
  bring(feed, entry);
  return true;
}

/**
 * Moves the focus from `from` (an entry of a feed, or something inside one) to the entry `step` after it (1) or
 * before it (-1), and scrolls that entry to the top of the view: gliding for a single press, jumping while the key is
 * held (`repeat`), since each glide would cancel the one before and the screen would stand still. From inside the feed
 * but outside any entry, it moves to the first entry (1) or the last (-1); from an entry the reader scrolled out of
 * view, to the first entry in view. It moves at most once a frame; a press
 * within the same frame is taken without a move. It returns whether it took the press: not past either end, nor
 * outside a feed.
 */
export function moveFeedFocus(from: Element | null, step: 1 | -1, { repeat = false } = {}): boolean {
  const feed = from?.closest('[role="feed"]');
  if (!from || !feed) return false;
  const entries = entriesOf(feed);
  const current = from.closest<HTMLElement>(entrySelector);
  const i = current ? entries.indexOf(current) : -1;
  const next = i < 0 ? (step > 0 ? entries[0] : entries.at(-1)) : entries[i + step];
  const to = current && i >= 0 && leftBehind(feed, current) ? entryInView(feed, entries) : next;
  if (!to) return false;
  if (movedThisFrame.has(feed)) return true;
  const view = feed.ownerDocument.defaultView;
  if (view?.requestAnimationFrame) {
    movedThisFrame.add(feed);
    view.requestAnimationFrame(() => {
      movedThisFrame.delete(feed);
    });
  }
  bring(feed, to, repeat);
  return true;
}

/**
 * Moves the focus to the first entry of the page's feeds that starts under `held` (what is held over the view's
 * start: a composer kept on the screen), and brings it to the top of the view, as every entry the keyboard focuses;
 * whether there was one.
 */
export function focusEntryUnder(held: Element): boolean {
  const edge = held.getBoundingClientRect().bottom;
  const entry = Array.from(held.ownerDocument.querySelectorAll<HTMLElement>(entrySelector)).find(
    (el) => el.getBoundingClientRect().top >= edge,
  );
  if (entry === undefined) return false;
  entry.focus({ preventScroll: true });
  if (entry.matches(":focus-visible")) scrollEntryToTop(entry);
  return true;
}

const keySteps: Readonly<Record<string, 1 | -1>> = { PageDown: 1, PageUp: -1 };

/** The feed's keys: Page Down and Page Up move between its entries, outside a field and without a modifier. */
function onFeedKeyDown(
  e: Pick<
    KeyboardEvent,
    "key" | "altKey" | "ctrlKey" | "metaKey" | "shiftKey" | "target" | "preventDefault" | "defaultPrevented"
  > & { repeat?: boolean },
): void {
  const step = keySteps[e.key];
  const target = e.target as Element;
  if (step === undefined || e.defaultPrevented || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
  if (target.closest(fieldSelector)) return;
  if (moveFeedFocus(target, step, { repeat: e.repeat === true })) e.preventDefault();
}

// Whether Tab is moving the focus: from its keydown until the browser has done what the key does.
let tabbing = false;

/** Hears Tab go down anywhere on the page, before the focus moves. */
function onPageKeyDown(e: globalThis.KeyboardEvent): void {
  if (e.key !== "Tab") return;
  tabbing = true;
  setTimeout(() => {
    tabbing = false;
  });
}

/**
 * Scrolls an entry Tab focused to the top. An entry focused by a click stays put, and so does one the focus is given
 * back to; what moves the focus by a key of the feed scrolls by itself (`bring`).
 */
function onFeedFocus(e: { target: Element; currentTarget: Element }): void {
  const { target, currentTarget } = e;
  if (!target.matches(entrySelector) || target.parentElement?.closest('[role="feed"]') !== currentTarget) return;
  if (!tabbing) return;
  broughtAt.set(currentTarget, performance.now());
  scrollEntryToTop(target);
}

// The list, the mark at its top and the new entries' button share the first row of the grid, so that neither the
// mark nor the button takes room or a gap. The button keeps the overlay's shadow, so that it stands off whatever
// scrolls under it. The feed turns the browser's anchoring off, since it anchors itself.
const feed = tv({
  slots: {
    root: "[overflow-anchor:none]",
    top: "pointer-events-none h-px",
    newItemsButton: "rounded-control shadow-overlay",
  },
});

/**
 * Where the new entries' button floats: a strip with no height that holds its button at the middle of the feed's top,
 * scrolling with the page until it meets the shell's edge, or what the frame holds over the view's start
 * (`--shell-head`, a composer kept on the screen), then staying.
 */
function NewItemsPlace({ children }: { children: ReactNode }) {
  return (
    <div
      role="status"
      className="sticky top-[calc(var(--safe-top,0px)+var(--shell-head,0px)+var(--shell-gap))] z-2 flex h-0 justify-center self-start"
    >
      {children}
    </div>
  );
}

/** The new entries' button: what it says (how many), and what a press does before the feed goes to the top. */
export type NewItems = { label: string; onPress: () => void };

export type FeedProps = {
  /** The feed's name, for assistive technology (the timeline's). */
  label: string;
  /** How many entries it holds now. */
  count: number;
  /** Whether more entries may follow those it holds: its size is then unknown. */
  more: boolean;
  /** Whether entries are being added or taken away (aria-busy). */
  busy: boolean;
  /**
   * Whether entries it holds are still to be drawn, after those of the first screen (aria-busy, and
   * `data-feed-drawing` for what waits for a feed drawn whole).
   */
  drawing?: boolean | undefined;
  /** Asks for more entries when its end comes within a view's height; left out while none should be asked for. */
  onNearEnd?: (() => void) | undefined;
  /**
   * Reads the feed's newest again, when the reader pulls it down from the page's top where the app lets feeds be
   * pulled (`FeedPulls`); the mark shows until what it returns settles. Left out, the feed cannot be pulled.
   */
  onPull?: (() => Promise<unknown>) | undefined;
  /**
   * Whether its first page is being read again behind the entries it shows (not a next page): the pull's mark shows
   * at its top in its loading phase, at every width, and a polite live region says so, one mark with a pull's. Left
   * out, the feed never says that it is read again but by a pull.
   */
  refreshing?: boolean | undefined;
  /** The entries, each in a FeedItem. */
  children: ReactNode;
  /** What follows the entries, outside the feed: a FeedNotice of the loading, a failure, or no entries. */
  end?: ReactNode;
  /** Hears whether the feed's top is in view, when that changes. */
  onTopChange?: ((atTop: boolean) => void) | undefined;
  /** Hears whether the reader is in the feed (focus or a selection inside it), when that changes. */
  onReaderChange?: ((inside: boolean) => void) | undefined;
  /** The new entries' button, floating over the feed's top; left out while there are none to tell of. */
  newItems?: NewItems | undefined;
  /**
   * Hears the key of an entry the reader clicked or tapped, however deep inside it. A press that a control inside it
   * takes (a button, a menu) is the control's alone, and is not heard.
   */
  onEntryClick?: ((key: string) => void) | undefined;
  /** Its entries closer together, as one exchange (a conversation of direct messages). */
  tight?: boolean | undefined;
};

// What says that the reader scrolls by hand.
const takeOverEvents = ["wheel", "touchstart", "keydown"] as const;

// What each feed on the page does to bring the reader to its newest, as a press of its new entries' button: it tells
// whether it did, which a feed inside another leaves to the outer one.
const toNewest = new Set<() => boolean>();

/**
 * Brings the shown screen to its newest, as the reader who chooses the place already shown asks: each feed on the
 * page not inside another does what a press of its new entries' button does (what it holds goes in, the view goes to
 * the top, the focus to the screen's heading); a screen without one goes to its top, the focus to its heading.
 */
export function showNewest(doc: Document): void {
  let shown = false;
  for (const show of toNewest) shown = show() || shown;
  if (shown) return;
  scrollToTop(doc.scrollingElement ?? doc.documentElement);
  focusFrameHeading(doc);
}

/** Whether the document's selection, when there is one, starts or ends inside `el`. */
function selectsIn(el: Element): boolean {
  const selection = el.ownerDocument.getSelection();
  if (!selection || selection.isCollapsed) return false;
  return [selection.anchorNode, selection.focusNode].some((n) => n !== null && el.contains(n));
}

/**
 * Keeps the place of what the reader sees in `list` as entries go in above it (scroll.tsx), and tells `onTopChange`
 * whether its top is in view, by the mark `top`. Returns its anchoring, once the list is there.
 */
function useAnchoring(
  list: { readonly current: HTMLElement | null },
  top: { readonly current: HTMLElement | null },
  onTopChange: ((atTop: boolean) => void) | undefined,
) {
  const anchor = useRef<{ scroller: Element; anchoring: Anchoring } | null>(null);
  const topChange = useEffectEvent((atTop: boolean) => {
    onTopChange?.(atTop);
  });
  useLayoutEffect(() => {
    const el = list.current;
    const mark = top.current;
    if (!el || !mark) return;
    const scroller = scrollerOf(el);
    const page = scroller === el.ownerDocument.scrollingElement;
    const a = anchoring({
      list: el,
      items: () => entriesOf(el),
      scroller,
      viewTop: () => viewTopOf(scroller),
      edge: () => (page ? 0 : scroller.getBoundingClientRect().top),
    });
    anchor.current = { scroller, anchoring: a };
    a.measure();
    const target: EventTarget = page ? (el.ownerDocument.defaultView ?? scroller) : scroller;
    const onScroll = () => {
      a.measure();
    };
    target.addEventListener("scroll", onScroll, { passive: true });
    // A change of the entries' heights (an image that loads, a post that opens) keeps the place too.
    const resized =
      typeof ResizeObserver === "undefined"
        ? undefined
        : new ResizeObserver(() => {
            a.keep();
          });
    resized?.observe(el);
    // The top is in view when the mark is, below the scroller's padding (a sticky header, a composer kept on the
    // screen): the mark is watched anew when that padding changes.
    const watchTop = () => {
      if (typeof IntersectionObserver === "undefined") return undefined;
      const seen = new IntersectionObserver(
        (records) => {
          const last = records.at(-1);
          if (last) topChange(last.isIntersecting);
        },
        {
          root: page ? null : scroller,
          rootMargin: `${-(viewTopOf(scroller) - (page ? 0 : scroller.getBoundingClientRect().top))}px 0px 0px 0px`,
        },
      );
      seen.observe(mark);
      return seen;
    };
    let seen = watchTop();
    let padding = viewTopOf(scroller);
    // What is held over the view (`holdViewStart`) changed its height: the place is kept before that is painted.
    const unwatch = watchViewStart(() => {
      // Away from its top the place is the anchor's; with its top in view it keeps none.
      const anchored = !a.atTop();
      a.keep();
      const now = viewTopOf(scroller);
      if (now !== padding) {
        padding = now;
        seen?.disconnect();
        seen = watchTop();
      }
      return anchored;
    });
    return () => {
      target.removeEventListener("scroll", onScroll);
      resized?.disconnect();
      seen?.disconnect();
      unwatch();
      anchor.current = null;
    };
  }, [list, top]);
  // Before the browser paints a change of the entries, the place it moved from is taken back.
  useLayoutEffect(() => {
    anchor.current?.anchoring.keep();
  });
  return anchor;
}

/** A feed of entries, one under another, a space apart. */
export function Feed({
  label,
  count,
  more,
  busy,
  drawing = false,
  onNearEnd,
  onPull,
  refreshing,
  children,
  end,
  onTopChange,
  onReaderChange,
  newItems,
  onEntryClick,
  tight = false,
}: FeedProps) {
  const s = feed();
  const root = useRef<HTMLDivElement>(null);
  const pulls = useFeedPulls();
  const sentinel = useRef<HTMLDivElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const top = useRef<HTMLDivElement>(null);
  const anchor = useAnchoring(list, top, onTopChange);
  // Whether focus is in the feed and whether a selection is, which onReaderChange hears together.
  const reader = useRef({ focus: false, selection: false, inside: false });
  const readerChange = useEffectEvent((part: "focus" | "selection", on: boolean) => {
    const r = reader.current;
    r[part] = on;
    const inside = r.focus || r.selection;
    if (inside === r.inside) return;
    r.inside = inside;
    onReaderChange?.(inside);
  });
  useEffect(() => {
    const el = list.current;
    if (!el) return;
    const doc = el.ownerDocument;
    const onSelection = () => {
      readerChange("selection", selectsIn(el));
    };
    doc.addEventListener("selectionchange", onSelection);
    return () => {
      doc.removeEventListener("selectionchange", onSelection);
    };
  }, []);
  const goToTop = () => {
    const el = list.current;
    newItems?.onPress();
    if (!el) return;
    const a = anchor.current;
    // What the press inserts goes in above without keeping the place: the view is on its way to the top.
    if (a) {
      a.anchoring.holdUntilTop();
      // The reader who takes the scroll over before the top is reached gets the anchoring back.
      const view = el.ownerDocument.defaultView;
      const takeOver = () => {
        a.anchoring.release();
        for (const type of takeOverEvents) view?.removeEventListener(type, takeOver);
      };
      for (const type of takeOverEvents) view?.addEventListener(type, takeOver, { passive: true });
    }
    scrollToTop(a?.scroller ?? scrollerOf(el));
    focusFrameHeading(el.ownerDocument);
  };
  const showOwnNewest = useEffectEvent(() => {
    const el = list.current;
    if (!el || el.parentElement?.closest('[role="feed"]')) return false;
    goToTop();
    return true;
  });
  useEffect(() => {
    // Each feed hears it by a listener of its own, so that one that goes leaves the others'.
    const hear = (e: globalThis.KeyboardEvent) => {
      onPageKeyDown(e);
    };
    const scrolledByHand = () => {
      if (list.current) broughtAt.delete(list.current);
    };
    document.addEventListener("keydown", hear, true);
    for (const type of handScrolls) document.addEventListener(type, scrolledByHand, { passive: true });
    return () => {
      document.removeEventListener("keydown", hear, true);
      for (const type of handScrolls) document.removeEventListener(type, scrolledByHand);
    };
  }, []);
  useEffect(() => {
    const show = () => showOwnNewest();
    toNewest.add(show);
    return () => {
      toNewest.delete(show);
    };
  }, []);
  const asks = onNearEnd !== undefined;
  const nearEnd = useEffectEvent(() => {
    onNearEnd?.();
  });
  useEffect(() => {
    const el = sentinel.current;
    if (!el || !asks || busy || typeof IntersectionObserver === "undefined") return;
    // Observed anew whenever the entries change, so that an end still in view after a page asks again.
    const observer = new IntersectionObserver(
      (records) => {
        if (records.some((r) => r.isIntersecting)) nearEnd();
      },
      { rootMargin: nearEndMargin },
    );
    observer.observe(el);
    return () => {
      observer.disconnect();
    };
  }, [asks, busy, count]);
  return (
    <Stack as={<div ref={root} />} gap="feed" className={s.root()}>
      {/* The list, the mark at its top and the new entries' button share the first row, so that neither the mark nor
          the button takes room or a gap. */}
      <Layers>
        {/* Always there, so that a change of the count is read out (ADR-0013 §6); the button never takes the focus. */}
        <NewItemsPlace>
          {newItems && (
            <span className={s.newItemsButton()}>
              <ButtonBase kind="primary" size="notice" onPress={goToTop}>
                {newItems.label}
              </ButtonBase>
            </span>
          )}
        </NewItemsPlace>
        {((pulls && onPull) || refreshing !== undefined) && (
          <FeedPull target={root} onPull={pulls ? onPull : undefined} refreshing={refreshing === true && count > 0} />
        )}
        <Box as={<div ref={top} />} self="start" aria-hidden="true" className={s.top()} />
        <FeedSize value={more ? -1 : count}>
          {/* A feed owns its articles: with none yet (loading, failed, empty), the list is no feed, and the notice of
            `end` tells what it holds. */}
          <Stack
            as={<div ref={list} />}
            gap={tight ? "feed-tight" : "feed"}
            role={count > 0 ? "feed" : undefined}
            aria-label={count > 0 ? label : undefined}
            aria-busy={busy || drawing}
            data-feed-drawing={drawing ? "" : undefined}
            onKeyDown={onFeedKeyDown}
            onClick={(e) => {
              const entry = (e.target as Element).closest(entrySelector);
              const key = entry?.getAttribute("data-scroll-key");
              if (entry?.parentElement?.closest('[role="feed"]') === e.currentTarget && key) onEntryClick?.(key);
            }}
            onFocus={(e) => {
              readerChange("focus", true);
              onFeedFocus({ target: e.target, currentTarget: e.currentTarget });
            }}
            onBlur={(e) => {
              if (!(e.relatedTarget instanceof Node && e.currentTarget.contains(e.relatedTarget))) {
                readerChange("focus", false);
              }
            }}
          >
            <ActionScope target={list}>{children}</ActionScope>
          </Stack>
        </FeedSize>
      </Layers>
      {end}
      {asks && <div ref={sentinel} aria-hidden="true" />}
    </Stack>
  );
}

/**
 * One entry of a feed at `position` (from 1), which its Entry states with the feed's size, and its key: what it shows
 * (a post's id), by which a screen finds it again to restore its position.
 */
export function FeedItem({ id, position, children }: { id: string; position: number; children: ReactNode }) {
  const setsize = use(FeedSize);
  return <FeedPositionContext value={{ posinset: position, setsize, key: id }}>{children}</FeedPositionContext>;
}

const notice = tv({
  slots: {
    // Wrapping between phrases, never inside a word of ja, as a caption does.
    root: "[word-break:auto-phrase]",
    action: "whitespace-nowrap",
  },
  variants: {
    // Centered under a feed; at the start in a form, as its fields read.
    start: { true: { root: "text-start" }, false: { root: "text-center" } },
    // A caption, muted, after what a screen shows; or the screen's one sentence, as its text reads, its action a link.
    lead: {
      true: { root: "text-body text-text", action: "text-accent-text" },
      false: { root: "text-caption text-muted-text" },
    },
  },
});

/**
 * A line after a feed's entries, centered and muted: that it loads, that it failed (`alert`), or that it has none,
 * with an action after it (a `TextButton`, such as trying again), apart from words by a middle dot and from a full
 * sentence by its stop alone (sentence.ts); wrapping between phrases. `start` lines it up at the start instead, in a
 * form. `lead`: it is all the screen has to say (an address that names nothing), so it reads as the screen's text, in
 * its size and its color at the start, and its action, the one way on, in the links' color.
 */
export function FeedNotice({
  alert = false,
  start = false,
  lead = false,
  action,
  children,
}: {
  alert?: boolean | undefined;
  start?: boolean | undefined;
  lead?: boolean | undefined;
  action?: ReactNode;
  children: ReactNode;
}) {
  const s = notice({ start: start || lead, lead });
  return (
    <p role={alert ? "alert" : "status"} className={s.root()}>
      {children}
      {action !== undefined && (
        <>
          {actionJoint(children)}
          <span className={s.action()}>{action}</span>
        </>
      )}
    </p>
  );
}
