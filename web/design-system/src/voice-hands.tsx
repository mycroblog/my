// SPDX-License-Identifier: AGPL-3.0-only

// What stands over the controls of a voice chat room, in its foot (ADR-0100 §5): the lines of what the call goes
// through and what became of a hand or an answer (`StatusLines`), and, for a host and the co-hosts, the band of who
// waits with a raised hand (`RaisedHands`). Both come, change and go at once, whatever the reader's motion: the foot
// they are in grows upward, so that nothing under a finger moves. The words are the screen's.

import { voice } from "@my/design-tokens";
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type FocusEvent,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import { tv } from "tailwind-variants/lite";
import { Avatar } from "./avatar";
import { Button, raisedSurface, TextButton } from "./button";
import { IconButton } from "./icon-button";
import { Icon } from "./icons";
import { Box, Row, Stack } from "./layout";

/**
 * Lets `ref` take no pointer for `voice.duration.guard` from when it comes, and each time `what` stands there changes: a
 * press that soon was aimed at what was there before. It ends on what holds it and does nothing. The keyboard is not
 * held. `undefined` guards nothing.
 */
export function useGuard(ref: RefObject<HTMLElement | null>, what: string | undefined): void {
  useLayoutEffect(() => {
    const el = ref.current;
    if (what === undefined || el === null || typeof el.animate !== "function") return undefined;
    const held = el.animate({ pointerEvents: ["none", "none"] }, { duration: voice.duration.guard });
    // Cancelled as the next one comes: nothing waits for its end.
    held.finished.catch(() => undefined);
    return () => {
      held.cancel();
    };
  }, [ref, what]);
}

/** Moves the focus to what `next` gives when what had it in here is gone, and leaves it anywhere else. */
function useFocusKept(next: () => HTMLElement | null | undefined) {
  const within = useRef(false);
  useLayoutEffect(() => {
    if (!within.current || document.activeElement !== document.body) return;
    within.current = false;
    next()?.focus({ preventScroll: true });
  });
  return {
    onFocus: () => {
      within.current = true;
    },
    // What React takes away tells no blur, and a window that loses the focus keeps its active element.
    onBlur: (e: FocusEvent) => {
      if (document.activeElement !== e.target) within.current = false;
    },
  };
}

/** The first of the room's controls, which the focus goes to when what had it over them is gone. */
const firstControl = () => document.querySelector<HTMLElement>("[data-room-control]:not([disabled])");

// --- The lines ----------------------------------------------------------------------------------------------------

export type StatusLine = {
  key: string;
  /** A whole sentence. */
  words: string;
  /** What a press does about it ("Hear the room"), after the words. */
  action?: { label: string; onPress: () => void } | undefined;
  /** The reader closes it; without it the line goes as what it says ends. */
  onClose?: (() => void) | undefined;
};

/**
 * What the reader is told over the room's controls, a line each, on a raised surface of their own; nothing with no
 * line. Many lines scroll in it. They are for the eye: the screen's live region says them as they come.
 */
export function StatusLines({ lines, closeLabel }: { lines: readonly StatusLine[]; closeLabel: string }) {
  const surface = useRef<HTMLDivElement>(null);
  const kept = useFocusKept(() => surface.current?.querySelector<HTMLElement>("button") ?? firstControl());
  return (
    // With nothing in it, it takes no gap of the foot.
    <div className="empty:hidden" {...kept}>
      {lines.length > 0 && (
        <LinesPlace surface={surface}>
          {lines.map(({ key, words, action, onClose }) => (
            <Row key={key} align="start" gap="entry-caption">
              <Row grow wrap align="baseline" gapX="entry-caption">
                <Box as="p" text="body" dir="auto">
                  {words}
                </Box>
                {action !== undefined && (
                  <Box as="span" text="body">
                    <TextButton onPress={action.onPress}>{action.label}</TextButton>
                  </Box>
                )}
              </Row>
              {onClose !== undefined && (
                <Row rigid bleedBlock="icon-button-inline" bleedEnd="icon-button-inline">
                  <IconButton icon="close" label={closeLabel} onPress={onClose} />
                </Row>
              )}
            </Row>
          ))}
        </LinesPlace>
      )}
    </div>
  );
}

/** The surface of the lines: no taller than leaves the participants in sight, scrolling inside. */
function LinesPlace({ surface, children }: { surface: Ref<HTMLDivElement>; children: ReactNode }) {
  return (
    <Stack
      as={<div ref={surface} className="max-h-[30dvh] overflow-y-auto" />}
      gap="entry-line"
      surface="raised"
      radius="control"
      pad="embed"
      {...raisedSurface}
    >
      {children}
    </Stack>
  );
}

// --- The band -----------------------------------------------------------------------------------------------------

/** The most rows that show at once: five and a half, so that a cut row says that more follow. */
const rowsShown = 5.5;

export type RaisedHand = {
  /** This raise's own: a hand raised again is another. */
  key: string;
  /** Whose it is, as their profile names them. */
  name: string;
  src?: string | undefined;
  /** An answer is on its way: its button spins, and the other waits. */
  going?: "grant" | "decline" | undefined;
  /** What became of it, in a word or two, in the place of the answers; none while it is up. */
  became?: string | undefined;
  /** The names of the two answers, which begin with their words and tell whose hand they answer. */
  grantName: string;
  declineName: string;
};

export type RaisedHandsProps = {
  /** The name of the list, for assistive technology ("Raised hands"), and the band's heading once nobody waits. */
  label: string;
  /** How many wait ("4 hands raised"). */
  counted: (up: number) => string;
  /** How many others wait than the one shown ("3 more"): what unfolds them. */
  more: (others: number) => string;
  /** What folds them again ("Show less"). */
  fold: string;
  grant: string;
  decline: string;
  /** Who waits, in the order they rose, and those settled in their place among them, until `onSettled`. */
  hands: readonly RaisedHand[];
  onAnswer: (key: string, granted: boolean) => void;
  /** The hands that settled were shown their while: the owner takes them away. It keeps its identity. */
  onSettled: () => void;
  /** Unfolded from the start. */
  defaultOpen?: boolean | undefined;
};

const row = tv({
  slots: {
    root: "h-voice-hand-row rounded-control outline-hidden focus-visible:shadow-focus",
    // On two lines at most, never broken inside a word: one longer than its line ends in an ellipsis.
    name: "text-ellipsis [overflow-wrap:normal]! [word-break:normal]",
  },
});

/**
 * One whose hand is up: their face, their name, Decline, then the answer that lets them speak. Once it settled, a
 * word holds the row's place, as tall as it was.
 */
function HandLine({
  hand,
  grant,
  decline,
  onAnswer,
}: {
  hand: RaisedHand;
  grant: string;
  decline: string;
  onAnswer: (key: string, granted: boolean) => void;
}) {
  const line = useRef<HTMLLIElement>(null);
  useGuard(line, "row");
  // The button that had the focus is gone, by an answer or by their own hand: the row takes it, never a button.
  const kept = useFocusKept(() => line.current);
  const s = row();
  const { key, name, src, going, became, grantName, declineName } = hand;
  return (
    <Row as={<li ref={line} tabIndex={-1} className={s.root()} {...kept} />} align="center" gap="entry-caption">
      <Avatar name={name} src={src} size="row" decorative />
      <Box
        grow
        lines={2}
        dir="auto"
        text="body"
        weight="label"
        leading="entry"
        tone={became === undefined ? "text" : "muted"}
        className={s.name()}
      >
        {name}
      </Box>
      {became === undefined ? (
        <Row rigid align="center" gap="entry-caption">
          <Button
            size="timeline"
            kind="quiet"
            touch
            busy={going === "decline"}
            isDisabled={going === "grant"}
            aria-label={declineName}
            onPress={() => {
              onAnswer(key, false);
            }}
          >
            {decline}
          </Button>
          <Button
            size="timeline"
            kind="primary"
            touch
            busy={going === "grant"}
            isDisabled={going === "decline"}
            aria-label={grantName}
            onPress={() => {
              onAnswer(key, true);
            }}
          >
            {grant}
          </Button>
        </Row>
      ) : (
        <Box as="span" words text="caption" tone="muted" dir="auto">
          {became}
        </Box>
      )}
    </Row>
  );
}

/**
 * The band of who waits with a raised hand, over the room's controls: how many, the first with both answers, and the
 * others on a press, which unfolds the list upward to a height it then keeps. Nothing while `hands` is empty. A hand
 * that settles keeps its place: folded, for `voice.duration.settled` before the next takes it; unfolded, until the
 * list is folded or, for the same time, once nobody waits, so that no button changes whose it is under a finger.
 */
export function RaisedHands({
  label,
  counted,
  more,
  fold,
  grant,
  decline,
  hands,
  onAnswer,
  onSettled,
  defaultOpen = false,
}: RaisedHandsProps) {
  const [open, setOpen] = useState(defaultOpen);
  // How many rows tall the list is while it is unfolded.
  const [tall, setTall] = useState(hands.length);
  const up = hands.filter((h) => h.became === undefined);
  const shown = open ? hands : hands.slice(0, 1);
  const leaves = hands.length > 0 && (open ? up.length === 0 : shown.every((h) => h.became !== undefined));
  // Whom the time is for: nothing else that renders the room starts it again.
  const holding = leaves ? shown.map((h) => h.key).join(" ") : "";
  useEffect(() => {
    if (holding === "") return undefined;
    const timer = setTimeout(onSettled, voice.duration.settled);
    return () => {
      clearTimeout(timer);
    };
  }, [holding, onSettled]);
  // A band that went comes back folded.
  const gone = hands.length === 0;
  if (gone && open) setOpen(false);
  // Where the row or the button that had the focus is gone, the first row takes it, never a button of its; with the
  // band gone too, the first of the room's controls.
  const list = useRef<HTMLUListElement>(null);
  const kept = useFocusKept(() => list.current?.querySelector<HTMLElement>("li") ?? firstControl());
  const others = up.filter((h) => !shown.includes(h)).length;
  return (
    // With nothing in it, it takes no gap of the foot.
    <div className="empty:hidden" {...kept}>
      {!gone && (
        <Stack gap="hair" surface="raised" radius="control" pad="embed" {...raisedSurface}>
          <Row align="center" gap="entry-caption">
            <Icon name="hand" place="action" />
            <Box as="span" grow text="body" weight="label">
              <span dir="auto">{up.length === 0 ? label : counted(up.length)}</span>
            </Box>
            {(open || others > 0) && (
              <Row rigid bleedBlock="control-timeline-line" bleedEnd="control-timeline-inline">
                <Button
                  size="timeline"
                  kind="quiet"
                  touch
                  aria-expanded={open}
                  onPress={() => {
                    onSettled();
                    setTall(up.length);
                    setOpen(!open);
                  }}
                >
                  <Row as="span" inline align="center" gap="hair">
                    <span dir="auto">{open ? fold : more(others)}</span>
                    <Icon name={open ? "fold" : "expand"} place="caption" />
                  </Row>
                </Button>
              </Row>
            )}
          </Row>
          <HandList list={list} label={label} rows={open ? Math.min(tall, rowsShown) : undefined}>
            {shown.map((hand) => (
              <HandLine key={hand.key} hand={hand} grant={grant} decline={decline} onAnswer={onAnswer} />
            ))}
          </HandList>
        </Stack>
      )}
    </div>
  );
}

/** Under a third of the viewport, ending in the middle of a row. */
const halfRow =
  "round(down, calc(30dvh - var(--voice-hand-row) / 2), var(--voice-hand-row)) + var(--voice-hand-row) / 2";

/** The rows of the band, one under another: `rows` tall, or under a third of a low viewport, the rest scrolling in it. */
function HandList({
  list,
  label,
  rows,
  children,
}: {
  list: Ref<HTMLUListElement>;
  label: string;
  /** How many rows show, while the list is unfolded; else it is as tall as what it holds. */
  rows: number | undefined;
  children: ReactNode;
}) {
  return (
    <ul
      ref={list}
      aria-label={label}
      className={`m-0 list-none p-0 ${rows === undefined ? "" : "overflow-y-auto"}`}
      style={
        rows === undefined
          ? undefined
          : {
              blockSize: `min(calc(var(--voice-hand-row) * ${String(rows)}), ${halfRow})`,
              maxBlockSize: "30dvh",
            }
      }
    >
      {children}
    </ul>
  );
}
