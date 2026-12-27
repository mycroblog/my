// SPDX-License-Identifier: AGPL-3.0-only

// How loud a voice chat room's microphone hears the reader (ADR-0100 §5): a bar under the microphone's control in the
// room (voice.tsx) and beside the choice of the microphone in the sound settings, with the words that say it. It
// follows the readings it is given without a render: what is read ten times a second is written to the element.

import { voice } from "@my/design-tokens";
import { useEffect, useRef, type ReactNode } from "react";
import { tv } from "tailwind-variants/lite";
import { Box, Row, Stack } from "./layout";
import { useMotionReduced } from "./reduced-motion";

/**
 * Calls `listener` with each reading of the microphone, from 0 (no voice) to 1 (a loud one), every
 * `voice.duration.level` ms while it is read, until the function it returns is called. It keeps its identity while the
 * microphone is the same.
 */
export type WatchLevel = (listener: (share: number) => void) => () => void;

/** The share of the bar a voice fills with reduced motion, where the bar does not follow it. */
const steady = 0.62;

/** After so many readings missed, the microphone is read no more (its device went): the bar is empty. */
const missed = 3;

const level = tv({
  slots: {
    // The track: the text's color, faint.
    root: "h-voice-level-bar rounded-control bg-[color-mix(in_oklab,currentColor_25%,transparent)]",
    fill: "bg-current transform-[translateX(calc((var(--level,0)-1)*100%*var(--my-direction,1)))]",
  },
  variants: {
    // Off, or with reduced motion, it stands where it is told at once.
    still: {
      false: { fill: "[transition:transform_var(--voice-level-duration)_var(--voice-level-ease)]" },
      true: {},
    },
  },
});

/**
 * How loud the microphone hears the reader: a bar as wide as its place that rises with the voice at once, and falls
 * from full to empty in `levelFall` ms; empty while it is not `on` (muted, no device). With reduced motion it stands at
 * one length while the reader talks, short pauses included. It is for the eye: what it shows is said in words where
 * it matters (`MicrophoneCheck`), or by the control it is in.
 */
export function MicrophoneLevel({ watch, on }: { watch: WatchLevel; on: boolean }) {
  const bar = useRef<HTMLSpanElement>(null);
  const reduced = useMotionReduced();
  useEffect(() => {
    if (!on) return undefined;
    const el = bar.current;
    const { level: step, levelFall } = voice.duration;
    let shown = 0;
    let silent = Number.POSITIVE_INFINITY;
    let gone: ReturnType<typeof setTimeout> | undefined;
    const show = (share: number) => {
      shown = share;
      el?.style.setProperty("--level", String(share));
    };
    const unwatch = watch((share) => {
      silent = share > 0 ? 0 : silent + step;
      show(reduced ? (silent < levelFall ? steady : 0) : Math.max(share, shown - step / levelFall, 0));
      clearTimeout(gone);
      gone = setTimeout(() => {
        show(0);
      }, missed * step);
    });
    return () => {
      unwatch();
      clearTimeout(gone);
      show(0);
    };
  }, [watch, on, reduced]);
  const s = level({ still: !on || reduced });
  return (
    <Box as="span" display="block" clip className={s.root()} aria-hidden="true" data-microphone-level="">
      <Box as={<span ref={bar} />} display="block" full="block" className={s.fill()} />
    </Box>
  );
}

/**
 * The words of what the microphone hears: as tall as two lines whatever they say, so that they move nothing under them;
 * the second line is in the space before what is under them, which one line leaves as wide as any other.
 */
function WordsPlace({ children }: { children: ReactNode }) {
  return (
    <p className="-mb-[1lh] min-h-[2lh] text-caption text-muted-text" dir="auto">
      {children}
    </p>
  );
}

/**
 * Whether the microphone chosen hears the reader, under its choice: what turns it off and on (`control`), its level
 * beside it, and the words of what it hears now under both.
 */
export function MicrophoneCheck({
  watch,
  on,
  control,
  children,
}: {
  watch: WatchLevel;
  /** The microphone is on. */
  on: boolean;
  control: ReactNode;
  /** What it hears, in words. */
  children: ReactNode;
}) {
  return (
    <Stack gap="entry-line">
      <Row align="center" gap="entry-caption">
        <Row rigid>{control}</Row>
        <Box grow>
          <MicrophoneLevel watch={watch} on={on} />
        </Box>
      </Row>
      <WordsPlace>{children}</WordsPlace>
    </Stack>
  );
}
