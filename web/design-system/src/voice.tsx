// SPDX-License-Identifier: AGPL-3.0-only

// The parts of a voice chat room (ADR-0100 §5, §8, §10): who is in it, as tiles on its stage (the host, the co-hosts
// and the speakers) and as compact tiles in the long list of its listeners; the emoji reactions that rise over the
// stage and are gone; a room as a line of a list (the rooms' screen, a hashtag's page, a profile); a room as the card
// of a post that links to it (§17), open with a way in, or ended; and the room's bar of controls (the microphone with its level, a raised hand, a reaction, leaving). What stands over the
// controls is voice-hands.tsx's, and the microphone's level voice-level.tsx's. The call's bar, which crosses the screens, is
// the frame's (shell.tsx).
//
// Everything is drawn in the text's color on the page's surface, with no hue: who speaks has a ring of the text's
// color around their avatar, its halo swelling while they speak, still with reduced motion; a microphone off and a
// hand raised are badges knocked out of the text's color on the avatar's corners; a role is muted words under the name.
// Nothing marks a participant the reader blocks (ADR-0100 §18). A control that is on (muted, a hand raised) is
// knocked out as a toggle on is. The words are the screen's: every label comes in a prop.

import { motion } from "@my/design-tokens";
import type { ReactNode } from "react";
import { Children, cloneElement, Fragment, useRef, type ReactElement } from "react";
import { Button as AriaButton, Heading, Link, Toolbar } from "react-aria-components";
import { tv } from "tailwind-variants/lite";
import { Avatar } from "./avatar";
import { ActsOn, LinkButton, raisedSurface } from "./button";
import { usePreviewStill } from "./preview";
import { Faces } from "./faces";
import { Icon, icons, type IconName } from "./icons";
import { Box, Pin, Row, Spoken, Stack } from "./layout";
import { useGuard } from "./voice-hands";
import { MicrophoneLevel, type WatchLevel } from "./voice-level";
import { Tip, TipTarget } from "./tooltip";

/** Where a participant's tile sits: on the stage (who may speak), or in the list of listeners, compact. */
export type ParticipantSize = "stage" | "listener";

const tile = tv({
  slots: {
    // The ring of who speaks and the badges' cut take the surface under them, hovered or not.
    root: [
      "box-border rounded-control border-0 bg-transparent p-voice-tile-padding font-sans text-text",
      "outline-hidden data-focus-visible:shadow-focus",
      "[--face-cut-color:var(--color-surface)] [--voice-cut:var(--color-surface)]",
      "data-hovered:bg-surface-hover data-hovered:[--face-cut-color:var(--color-surface-hover)]",
      "data-hovered:[--voice-cut:var(--color-surface-hover)]",
      "data-pressed:bg-surface-pressed data-pressed:[--face-cut-color:var(--color-surface-pressed)]",
      "data-pressed:[--voice-cut:var(--color-surface-pressed)] data-pressed:translate-y-press",
    ],
    face: "rounded-full",
    badge: "rounded-full bg-text text-surface shadow-face-cut",
    name: "text-caption font-label",
    // A caption is a word or two: cut at the tile's edge, never broken inside a word.
    caption: "text-caption text-muted-text [overflow-wrap:normal] [word-break:keep-all]",
  },
  variants: {
    size: {
      stage: { badge: "size-voice-badge" },
      listener: { badge: "size-voice-badge-small" },
    },
    // The halo swells and settles while they speak; with reduced motion the ring stays still.
    speaking: { true: { face: "shadow-speaking animate-speaking motion-reduce:animate-none" } },
    // Only a tile a press does something on looks pressable.
    pressable: { true: { root: "cursor-pointer" } },
  },
});

/** The letters written from right to left. */
const leftward =
  /[\p{Script=Arabic}\p{Script=Hebrew}\p{Script=Syriac}\p{Script=Thaana}\p{Script=Nko}\p{Script=Adlam}]/u;
const leftwards = new RegExp(leftward, "gu");

/**
 * Whether `name` has letters of both directions. The side of its box where such a name is cut is the start of a word
 * of the other direction: it is cut between words instead, at its own end.
 */
const twoWays = (name: string): boolean => leftward.test(name) && /\p{L}/u.test(name.replace(leftwards, ""));

export type ParticipantTileProps = {
  /** The account's display name, under the avatar, cut to one line. */
  name: string;
  /** The avatar's image. */
  src?: string | undefined;
  size: ParticipantSize;
  /** The tile is the reader's own: the words for it ("You"), a line of their own, which the name's cut never takes. */
  self?: string | undefined;
  /** Their role, while they have one that is not a speaker's or a listener's: "Host", "Co-host". */
  role?: string | undefined;
  /** While they speak (the stream says so; nothing here listens): the words for it ("Speaking"). */
  speaking?: string | undefined;
  /** While their microphone is off: the words for it ("Microphone off"). */
  muted?: string | undefined;
  /** While their hand is raised to speak: the words for it ("Hand raised"). */
  hand?: string | undefined;
  /**
   * What a press does (opens what the reader may do with them). Without it the tile is no control: a picture named by
   * all it shows, which nothing presses or focuses.
   */
  onPress?: (() => void) | undefined;
};

/**
 * A badge knocked out of the text's color on a corner of the avatar, its glyph in its on shape when `on`; a tooltip
 * shows `label`, which the tile's name says to assistive technology.
 */
function Badge({
  size,
  icon,
  label,
  on = false,
}: {
  size: ParticipantSize;
  icon: IconName;
  label: string;
  on?: boolean;
}) {
  return (
    <Tip label={label}>
      <Row as={<TipTarget />} inline rigid align="center" justify="center" className={tile({ size }).badge()}>
        <Icon name={icon} place="caption" on={on} />
      </Row>
    </Tip>
  );
}

/**
 * A participant of a room, pressed as one where a press does something: their avatar, ringed while they speak, a hand
 * raised on its top corner at the end, past the edge of a listener's small face so that it covers little of it, and the microphone off on its bottom one; their name under it, cut to one line,
 * then whether it is the reader's own, and their role, muted, each on a line of its own that is cut
 * rather than broken inside a word. Its name for assistive technology says all of them, the name first, once: a
 * button's, or without `onPress` an image's, whose parts are not read again.
 */
export function ParticipantTile({ name, src, size, self, role, speaking, muted, hand, onPress }: ParticipantTileProps) {
  const s = tile({ size, speaking: speaking !== undefined, pressable: onPress !== undefined });
  const label = [name, self, role, speaking, muted, hand].filter((w) => w !== undefined && w !== "").join(", ");
  return (
    <Stack
      as={
        onPress === undefined ? (
          <div role="img" className={s.root()} aria-label={label} />
        ) : (
          <AriaButton className={s.root()} aria-label={label} onPress={onPress} />
        )
      }
      justify="center"
      pack="start"
      gap="hair"
    >
      <Box as="span" anchor rigid display="inline-block" spaceBelow="voice-ring" className={s.face()}>
        <Avatar name={name} src={src} size={size === "stage" ? "preview" : "post"} decorative />
        {hand !== undefined && (
          <Pin
            as="span"
            top={size === "stage" ? "0" : "voice-badge-rise"}
            end={size === "stage" ? "0" : "voice-badge-reach"}
          >
            <Badge size={size} icon="hand" label={hand} />
          </Pin>
        )}
        {muted !== undefined && (
          <Pin as="span" bottom="0" end="0">
            <Badge size={size} icon="microphone" label={muted} on />
          </Pin>
        )}
      </Box>
      {/* The words shown are apart by spaces, so that they read as words of its name (WCAG 2.5.3). */}
      <Box as="span" lines={twoWays(name) ? "word" : 1} className={s.name()} dir="auto">
        {name}
      </Box>
      {[self, role].map(
        (words) =>
          words !== undefined && (
            <Fragment key={words}>
              {" "}
              <Box as="span" lines={1} className={s.caption()}>
                {words}
              </Box>
            </Fragment>
          ),
      )}
    </Stack>
  );
}

const grid = tv({
  base: "m-0 grid list-none gap-voice-tile-gap p-0 [&>li]:grid [&>li]:min-w-0",
  variants: {
    size: {
      stage: "grid-cols-[repeat(auto-fill,minmax(var(--voice-stage),1fr))]",
      listener: "grid-cols-[repeat(auto-fill,minmax(var(--voice-listener),1fr))]",
    },
  },
});

/**
 * The tiles of one kind of participant (the stage's, or the listeners'), in as many columns alike as fit, each at
 * least a tile's width, row after row.
 */
export function ParticipantGrid({
  label,
  size,
  children,
}: {
  /** What the list is, for assistive technology ("Speakers"). */
  label: string;
  size: ParticipantSize;
  /** The `ParticipantTile`s, in order. */
  children: ReactNode;
}) {
  return (
    <ul className={grid({ size })} aria-label={label}>
      {Children.map(children, (child) => (
        <li>{child}</li>
      ))}
    </ul>
  );
}

/** A reaction sent in the room: who sent it is not shown; `emoji` is a Unicode emoji, or a `CustomEmoji`. */
export type Reaction = { id: string; emoji: ReactNode };

/** The lanes reactions rise in, from the stage's end. */
const lanes = 4;

/** The lane of a reaction, by its id, so that one keeps its lane while those around it come and go. */
function laneOf(id: string): number {
  let sum = 0;
  for (const c of id) sum = (sum * 31 + (c.codePointAt(0) ?? 0)) % 9973;
  return sum % lanes;
}

const flow = tv({
  slots: {
    root: "relative isolate",
    // Over what it flows over, taking none of its presses.
    over: "pointer-events-none absolute inset-0 z-1",
    lane: "absolute bottom-0",
  },
  variants: {
    lane: {
      0: { lane: "end-0" },
      1: { lane: "end-voice-lane" },
      2: { lane: "end-[calc(var(--voice-lane)*2)]" },
      3: { lane: "end-[calc(var(--voice-lane)*3)]" },
    },
  },
});

/** What reactions rise over, and the layer over it they rise in, hidden from assistive technology. */
function ReactionPlace({ over, children }: { over: ReactNode; children: ReactNode }) {
  const s = flow();
  return (
    <div className={s.root()}>
      {children}
      <div className={s.over()} aria-hidden="true">
        {over}
      </div>
    </div>
  );
}

/** A lane of reactions, from the bottom of what they rise over, so many lanes' widths from its end. */
function ReactionLane({ lane, children }: { lane: number; children: ReactNode }) {
  return <span className={flow({ lane: lane as 0 | 1 | 2 | 3 }).lane()}>{children}</span>;
}

const bubble = tv({
  base: "text-[length:var(--voice-reaction)] leading-none",
  variants: {
    // Rising, or held at a moment of the rise in a story (`PreviewStill`), at one of three heights.
    step: {
      moving: "animate-reaction motion-reduce:animate-reaction-still",
      0: "-translate-y-[calc(var(--voice-rise)*0.15)]",
      1: "-translate-y-[calc(var(--voice-rise)*0.4)]",
      2: "-translate-y-[calc(var(--voice-rise)*0.65)] opacity-60",
    },
  },
});

/** One reaction: it rises and fades, or, with reduced motion, fades in and out where it is; then it is done. */
function Rising({ index, onDone, children }: { index: number; onDone: () => void; children: ReactNode }) {
  const still = usePreviewStill();
  const step = still ? ((index % 3) as 0 | 1 | 2) : "moving";
  return (
    <Box as="span" display="inline-block" className={bubble({ step })} onAnimationEnd={onDone}>
      {children}
    </Box>
  );
}

/**
 * What the room's reactions rise over (its stage), and the reactions rising from its bottom at the end, in a few
 * lanes, each once, over what is under them without taking its presses. The owner adds a reaction as it arrives and
 * removes it at `onDone`. They are hidden from assistive technology: they come too fast to be heard, and say nothing a
 * participant must know.
 */
export function ReactionFlow({
  reactions,
  onDone,
  children,
}: {
  reactions: readonly Reaction[];
  /** A reaction has risen and faded: the owner removes it. */
  onDone: (id: string) => void;
  children: ReactNode;
}) {
  return (
    <ReactionPlace
      over={reactions.map((r, i) => (
        <ReactionLane key={r.id} lane={laneOf(r.id)}>
          <Rising
            index={i}
            onDone={() => {
              onDone(r.id);
            }}
          >
            {r.emoji}
          </Rising>
        </ReactionLane>
      ))}
    >
      {children}
    </ReactionPlace>
  );
}

const headcount = tv({ slots: { root: "", glyph: "", figure: "tabular-nums" } });

/** How many are in a room, as a figure. */
export type Headcount = {
  /** The figure, as the reader's locale writes it ("20"). */
  shown: string;
  /** What it says to assistive technology ("20 in the room"). */
  label: string;
  /** As many as the room holds, or more ("10/10", "12/10"): where it is shown muted, it stands out. */
  full?: boolean | undefined;
};

/**
 * How many are in a room: the people's glyph and the figure, the same wherever a room shows it (its title, its line
 * in a list, the call's bar), heard as its label, which a tooltip shows.
 */
export function HeadcountMark({
  count,
  place = "caption",
  glyph = "members",
}: {
  count: Headcount;
  place?: "caption" | "action";
  /** Whom it counts, where not who is there: the glyph of an answer to an event (maybe). */
  glyph?: IconName;
}) {
  const s = headcount();
  return (
    <Tip label={count.label}>
      <Row as={<TipTarget />} inline rigid align="center" gap="hair" className={s.root()}>
        <Row as="span" inline className={s.glyph()} aria-hidden="true">
          <Icon name={glyph} place={place} />
        </Row>
        <span className={s.figure()} aria-hidden="true">
          {count.shown}
        </span>
        <Spoken>{count.label}</Spoken>
      </Row>
    </Tip>
  );
}

const title = tv({
  slots: {
    root: "text-title font-normal",
    emoji: "leading-none",
    count: "text-body text-muted-text",
  },
  variants: {
    full: { true: { count: "font-label text-text" } },
  },
});

/**
 * The title of a room's screen: its icon emoji, its name, which wraps, and how many are in it, muted, where that is
 * shown (not to a visitor, nor once the room ended), in the text's color at the label's weight once the room is full.
 */
export function RoomTitle({ icon, name, count }: { icon?: ReactNode; name: string; count?: Headcount | undefined }) {
  const s = title({ full: count?.full === true });
  return (
    <Row as={<Heading level={2} className={s.root()} />} wrap align="center" gapX="entry-caption">
      {icon !== undefined && (
        <Row as="span" inline rigid className={s.emoji()} aria-hidden="true">
          {icon}
        </Row>
      )}
      <span dir="auto">{name}</span>
      {count !== undefined && (
        <Row as="span" inline rigid className={s.count()}>
          <HeadcountMark count={count} place="action" />
        </Row>
      )}
    </Row>
  );
}

const line = tv({
  slots: {
    // The whole line is the link: the surface on hover and the ring on focus. The ring that cuts a face out takes
    // the surface under it.
    root: [
      "rounded-control px-screen-row-inline py-screen-row-block text-text no-underline outline-hidden",
      "[--face-cut-color:var(--color-surface)]",
      "data-hovered:bg-surface-hover data-hovered:[--face-cut-color:var(--color-surface-hover)]",
      "data-pressed:translate-y-press data-pressed:bg-surface-pressed",
      "data-pressed:[--face-cut-color:var(--color-surface-pressed)]",
      "data-focus-visible:shadow-focus",
    ],
    box: "size-voice-room-box text-[length:var(--voice-room-emoji)] leading-none",
    glyph: "text-muted-text",
    name: "text-body font-label [word-break:auto-phrase]",
    caption: "text-caption text-muted-text [word-break:auto-phrase]",
  },
});

export type RoomLineProps = {
  /** The room's screen. */
  href: string;
  /** The room's name, on two lines at most. */
  name: string;
  /** Its icon emoji (FR-923): a Unicode emoji, or a `CustomEmoji`; without one, the room's glyph stands in. */
  icon?: ReactNode;
  /** Who hosts it, in the reader's words ("Hosted by Mika"). */
  caption: ReactNode;
  /** How many are in it. */
  count: Headcount;
  /** Who speaks in it now, the first first; the first three show. */
  speakers?: readonly { name: string; src?: string | undefined }[] | undefined;
};

/**
 * A room going on, as a line of a list that is one link to it: its icon emoji (or the room's glyph) at the start, its
 * name over who hosts it and how many are in it (the people's glyph and the figure), after the glyph of a call going
 * on, and the faces of who speaks at the end.
 */
export function RoomLine({ href, name, icon, caption, count, speakers = [] }: RoomLineProps) {
  const s = line();
  return (
    <Row
      as={<Link href={href} className={s.root()} />}
      align="center"
      gap="screen-row-gap"
      bleedInline="screen-row-inline"
    >
      <Row as="span" inline rigid align="center" justify="center" className={s.box()} aria-hidden="true">
        {icon ?? (
          <Row as="span" inline className={s.glyph()}>
            <Icon name="room" place="action" />
          </Row>
        )}
      </Row>
      <Stack as="span" grow gap="hair">
        <Box as="span" lines={2} className={s.name()} dir="auto">
          {name}
        </Box>
        <Row as="span" align="start" gap="entry-caption" className={s.caption()}>
          <Row as="span" line rigid align="center">
            <Icon name="live" place="caption" />
          </Row>
          <Row as="span" wrap align="baseline" gapX="entry-caption">
            <span>{caption}</span>
            <HeadcountMark count={count} />
          </Row>
        </Row>
      </Stack>
      {speakers.length > 0 && (
        <Faces limit={3}>
          {speakers.map((p, i) => (
            <Avatar key={i} name={p.name} src={p.src} size="row" decorative />
          ))}
        </Faces>
      )}
    </Row>
  );
}

/** One of the people of a room as its card shows them: the name, which the initials come from, and the avatar's image. */
export type RoomPerson = { name: string; src?: string | undefined };

export type RoomCardProps = {
  /** The room's name, on two lines at most. */
  name: string;
  /** Its icon emoji: a Unicode emoji, or a `CustomEmoji`; without one, the room's glyph stands in. */
  icon?: ReactNode;
} & (
  | {
      ended?: undefined;
      /** That the room is going on, in the reader's words ("Open now"), after the glyph of a call going on. */
      live: string;
      /** The room's page, where the reader joins it. */
      href: string;
      /** The way in ("Join"); assistive technology hears the room's name after it ("Join Morning coffee"). */
      join: string;
      /** Who hosts it: their face beside the words. */
      host: RoomPerson;
      /** Who hosts it, in the reader's words ("Hosted by Mika"), which wrap rather than lose their end. */
      hostedBy: ReactNode;
      /** Up to three speakers other than the host, the first first. */
      speakers?: readonly RoomPerson[] | undefined;
      /** What the speakers' faces are, in the reader's words ("speaking"), after them; shown only with faces. */
      speaking: string;
      /** How many are in it, the host counted. */
      count: Headcount;
    }
  | {
      /** That the room ended, in the reader's words ("Ended"): the card then has no way in. */
      ended: string;
    }
);

const roomCard = tv({
  slots: {
    // Something embedded in a post, on the raised surface, as a link card is; the card itself is no link, its Join is.
    root: "rounded-control bg-surface-raised p-embed text-text",
    box: "size-voice-room-box text-[length:var(--voice-room-emoji)] leading-none",
    glyph: "text-muted-text",
    name: "text-body font-label [word-break:auto-phrase]",
    // The room's state, over its name: going on in the text's color at the label's weight, ended muted.
    state: "text-caption",
    caption: "text-caption text-muted-text [word-break:auto-phrase] [overflow-wrap:anywhere]",
  },
  variants: {
    live: { true: { state: "font-label text-text" }, false: { state: "text-muted-text" } },
  },
});

/**
 * A voice chat room as the card of a post that links to it (ADR-0100 §17), where a link card would be: after the
 * text, before the actions, on the raised surface. Its icon emoji stands beside its state and its name alone; what
 * follows runs the card's whole width. Open, it invites: the glyph of a call going on and its word over the name; who
 * hosts it, their face and the words, which wrap; the faces of up to three other speakers, said to be speaking, and how
 * many are in it all told; and Join at that line's end, the one coral control, a link to the room's page (it does not
 * join at once). Ended, it is calm and no link: the icon, the word that it ended, muted, over the name, and nothing
 * else. A face sits in its ring of the page's surface, so that one on the light backing, which the raised surface
 * matches in light, still shows its circle. It shows the room as the post was read.
 */
export function RoomCard(props: RoomCardProps) {
  const { name, icon } = props;
  const open = props.ended === undefined;
  const s = roomCard({ live: open });
  const head = (
    <Row align="center" gap="screen-row-gap">
      <Row as="span" inline rigid align="center" justify="center" className={s.box()} aria-hidden="true">
        {icon ?? (
          <Row as="span" inline className={s.glyph()}>
            <Icon name="room" place="action" />
          </Row>
        )}
      </Row>
      <Stack as="span" grow gap="hair">
        <Row as="span" align="center" gap="entry-caption" className={s.state()}>
          {open && (
            <Row as="span" line rigid align="center">
              <Icon name="live" place="caption" />
            </Row>
          )}
          <span>{open ? props.live : props.ended}</span>
        </Row>
        <Box as="span" lines={2} className={s.name()} dir="auto">
          {name}
        </Box>
      </Stack>
    </Row>
  );

  if (props.ended !== undefined) return <Stack className={s.root()}>{head}</Stack>;

  const { href, join, host, hostedBy, speakers = [], speaking, count } = props;
  const others = speakers.slice(0, 3);
  return (
    <Stack gap="embed-gap" className={s.root()} {...raisedSurface}>
      {head}
      <Row align="center" gap="entry-caption" className={s.caption()}>
        <Faces>{[<Avatar key="host" name={host.name} src={host.src} size="inline" decorative />]}</Faces>
        <span>{hostedBy}</span>
      </Row>
      <Row align="center" gap="screen-row-gap">
        <Row as="span" wrap align="center" gapX="entry-caption" className={s.caption()}>
          {others.length > 0 && (
            <Row as="span" rigid align="center" gap="entry-caption">
              <Faces>
                {others.map((p, i) => (
                  <Avatar key={i} name={p.name} src={p.src} size="row" decorative />
                ))}
              </Faces>
              <span>{speaking}</span>
            </Row>
          )}
          <HeadcountMark count={count} />
        </Row>
        <Row push="end" rigid>
          <ActsOn value={name}>
            <LinkButton href={href} kind="primary" size="timeline">
              {join}
            </LinkButton>
          </ActsOn>
        </Row>
      </Row>
    </Stack>
  );
}

const control = tv({
  slots: {
    root: [
      "group box-border min-w-voice-control-width cursor-pointer rounded-control border-0 bg-transparent p-0",
      "font-sans text-caption font-label text-text outline-hidden data-focus-visible:shadow-focus",
      "data-pressed:translate-y-press data-disabled:cursor-not-allowed data-disabled:opacity-disabled",
    ],
    tile: "size-voice-control rounded-overlay",
    label: "[word-break:auto-phrase]",
    level: "w-voice-level-width",
    spinner: [
      "box-border size-icon-navigation rounded-full border-spinner border-solid border-spinner-track border-t-current",
      "animate-spin",
      motion.spin.reduced === "still" ? "motion-reduce:animate-none" : "",
    ],
  },
  variants: {
    look: {
      rest: {
        tile: "bg-surface-raised group-data-hovered:bg-surface-raised-hover group-data-pressed:bg-surface-raised-pressed",
      },
      // On, it is knocked out: the text's color as its fill, with no hue.
      on: { tile: "bg-text text-surface" },
      // What the reader is to press now, the room's main action.
      main: {
        tile: "bg-accent text-on-accent group-data-hovered:bg-accent-hover group-data-pressed:bg-accent-pressed",
      },
    },
  },
});

/** Whether a glyph has an on shape of its own, which a knocked-out tile shows; else the tile alone says it is on. */
function ownOn(name: IconName): boolean {
  const entry = icons[name];
  return "on" in entry && entry.on !== "tile";
}

export type RoomControlProps = {
  icon: IconName;
  /**
   * Its name, shown under its glyph: what a press does now, which follows its state ("Mute", and "Unmute" while
   * muted; "Raise hand", and "Lower hand" while raised).
   */
  label: string;
  /** Its state is on (the microphone off, the hand raised): knocked out, its glyph in its on shape. */
  on?: boolean | undefined;
  /** What a press does; or it is a trigger (the emoji picker's popover, a `MenuSurface`). */
  onPress?: (() => void) | undefined;
  isDisabled?: boolean | undefined;
  /** It is what the reader is to press now (Speak, once a host let them): the main action's fill. */
  main?: boolean | undefined;
  /** What it was pressed for is on its way: a spinner in its glyph's place, no press heard, and the focus kept. */
  busy?: boolean | undefined;
  /** How loud the microphone hears the reader, under its glyph, while it is on; it keeps its identity. */
  level?: WatchLevel | undefined;
  /**
   * What stands here, for a control another takes the place of (Raise hand, Speak, the microphone): as it comes and
   * each time this changes, it takes no pointer for a moment, since the press was aimed at what stood here before.
   */
  stands?: string | undefined;
};

/**
 * A control of the room's bar, a button: its glyph on a raised tile a finger's size, its name under it. While its
 * state is on, the tile is knocked out and its glyph takes its on shape where it has one of its own (the microphone
 * crossed out), so that glyph and fill say the state, and its name says what a press does then: one name, no
 * pressed state beside it, so that what is shown and what is heard agree.
 */
export function RoomControl({
  icon,
  label,
  on = false,
  onPress,
  isDisabled,
  main = false,
  busy = false,
  level,
  stands,
}: RoomControlProps) {
  const root = useRef<HTMLButtonElement>(null);
  useGuard(root, stands);
  const s = control({ look: on ? "on" : main ? "main" : "rest" });
  const glyph = (
    <Row as="span" inline rigid anchor align="center" justify="center" className={s.tile()}>
      {busy ? (
        <span className={s.spinner()} aria-hidden="true" />
      ) : (
        <Icon name={icon} place="navigation" on={on && ownOn(icon)} />
      )}
      {level !== undefined && (
        <Pin as="span" bottom="voice-level-inset" insetInline="0">
          <Row as="span" justify="center">
            <Box as="span" display="block" className={s.level()}>
              <MicrophoneLevel watch={level} on />
            </Box>
          </Row>
        </Pin>
      )}
    </Row>
  );
  const props = {
    className: s.root(),
    ...(onPress === undefined ? {} : { onPress }),
    ...(isDisabled === undefined ? {} : { isDisabled }),
    ...(busy ? { isPending: true, "aria-busy": true } : {}),
  };
  return (
    <Stack as={<AriaButton ref={root} {...props} data-room-control="" />} justify="center" gap="hair">
      {glyph}
      <span className={s.label()}>{label}</span>
    </Stack>
  );
}

/**
 * The room's bar of controls, one toolbar that the arrow keys move along: the reader's controls side by side (the
 * microphone or a raised hand, a reaction), and `end` (leaving) last and apart, at the end. Put it in the screen's
 * `FrameFoot`, so that it stays in reach while the room scrolls.
 */
export function RoomControls({ label, children, end }: { label: string; children: ReactNode; end?: ReactNode }) {
  return (
    <ControlsPlace as={<Toolbar aria-label={label} />}>
      {children}
      {end !== undefined && (
        <Row push="end" rigid gap="voice-control-gap">
          {end}
        </Row>
      )}
    </ControlsPlace>
  );
}

/**
 * The row of a room's controls, as `as`: side by side, each at least a control's width, and narrower where four do not
 * fit at that width (a speaker's on a phone's 320 px), so that each takes a quarter of the row, less the gap, and its
 * name wraps under its glyph.
 */
function ControlsPlace({ as, children }: { as: ReactElement<{ className?: unknown }>; children: ReactNode }) {
  return (
    <Row
      as={cloneElement(as, {
        className:
          "@container [&_[data-room-control]]:min-w-[min(var(--voice-control-width),calc(25cqi-var(--voice-control-gap)))]",
      })}
      align="start"
      gap="voice-control-gap"
    >
      {children}
    </Row>
  );
}
