// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder slot: the one place where a list column, a section of a screen and a section of the side column show
// what stands in for their content, in one alignment, size and rhythm everywhere. A screen passes the state, its words
// and its action; it never draws a state. The list column, the table of records, the settings' empty list and the side
// column's section draw theirs through it.
//
// - Loading: skeletons in the shape of the content (a post, a notification's line, a row of a list), built from the
//   shared parts of a skeleton (a line of text, an avatar, a control), hidden from assistive technology; the slot is a
//   busy status that says what loads.
// - Empty: a glyph (the area's own), one sentence that says only that it is empty (G14), and the area's main action
//   where it has one (ADR-0110 §5); a status. Where the reader has nothing to read yet (Home's first run), the ways on
//   in its place: a group of doors under the sentence, close to one another and apart from it, no wider than a reading
//   column and centred under the glyph; the first, the one to take first, on the accent's fill, as the area's action,
//   the rest on the raised surface; each a title over a line that says where it leads (the decider's pick
//   `home-first-run`).
// - Filtered: emptied by a filter or a search, its one sentence alone, which says how to see all; a status.
// - Failed: one sentence and Try again (G18), the slot's own words; an alert.
//
// How it changes (the motion role's): the skeletons show only after `skeleton.delay`, the slot keeping their height
// and drawing nothing until then, so that a fast load does not flash them; they stand still, with no pulse or
// shimmer. The content, the empty state and the failed state take the slot at once, with no fade, and a list's first
// item replaces its empty state at once. Try again does not bring the skeletons back: the failed state stays, its
// button busy, until the content takes the slot or the button comes back to rest.
//
// Empty and failed stand centred in their area, as the decider picked (`placeholder-slot`): the glyph on its disc
// close over the sentence, the action under them.

import type { ReactNode } from "react";
import { tv } from "tailwind-variants/lite";
import type { AvatarSize } from "./avatar";
import { Button, LinkButton } from "./button";
import { Icon, type IconName } from "./icons";
import { Box, Row, Spoken, Stack, type Gap } from "./layout";
import { OpenRow, type OpenRowTarget } from "./list";
import { stringsIn, useReader } from "./locale";

// --- The shared parts of a skeleton ---------------------------------------------------------------------------------

const skeleton = tv({
  slots: {
    // A line of text: as tall as a line of its step, its bar a share of the step's size, on the raised surface.
    line: "h-placeholder-line",
    // A rounded bar, never `rounded-full`: that is 50%, a circle's, and turns a wide bar into an ellipse.
    bar: "h-placeholder-bar rounded-control bg-surface-raised",
    avatar: "rounded-full bg-surface-raised",
    control: "rounded-control bg-surface-raised",
  },
  variants: {
    step: { body: { line: "text-body" }, caption: { line: "text-caption" } },
    avatar: {
      inline: { avatar: "size-avatar-inline" },
      row: { avatar: "size-avatar-row" },
      post: { avatar: "size-avatar-post" },
      preview: { avatar: "size-avatar-preview" },
    },
    control: {
      icon: { control: "size-icon-action" },
      caption: { control: "size-icon-caption" },
      box: { control: "size-placeholder-box" },
    },
  },
});

/** A line of text of `step`, as wide as `share` of its container (0 to 1). */
function SkeletonText({ step = "body", share }: { step?: "body" | "caption"; share: number }) {
  const s = skeleton({ step });
  return (
    <Row align="center" className={s.line()}>
      <Box share={share} className={s.bar()} />
    </Row>
  );
}

/** An avatar of `size`, a circle. */
function SkeletonAvatar({ size }: { size: AvatarSize }) {
  return <Box rigid className={skeleton({ avatar: size }).avatar()} />;
}

/** A control: an action's glyph, a caption's glyph, or the box at the start of a row of a list. */
function SkeletonControl({ size }: { size: "icon" | "caption" | "box" }) {
  return <Box rigid className={skeleton({ control: size }).control()} />;
}

// The widths of the lines of the nth skeleton, so that a column of them does not read as a pattern.
const shares = (n: number, ...widths: number[][]) => widths[n % widths.length] ?? [];

/** A post: the avatar and the author's two lines, three lines of text, and the row of its actions. */
function SkeletonPost({ n = 0 }: { n?: number }) {
  const [name = 0.3, text = 1, more = 0.9, last = 0.5] = shares(
    n,
    [0.3, 1, 0.92, 0.55],
    [0.4, 0.96, 0.7, 0.3],
    [0.25, 1, 1, 0.8],
  );
  return (
    <Stack gap="entry">
      <Row align="center" gap="entry-avatar">
        <SkeletonAvatar size="post" />
        <Stack grow>
          <SkeletonText share={name} />
          <SkeletonText step="caption" share={name * 0.8} />
        </Stack>
      </Row>
      <Stack>
        <SkeletonText share={text} />
        <SkeletonText share={more} />
        <SkeletonText share={last} />
      </Stack>
      <Row gap="feed-tight">
        <SkeletonControl size="icon" />
        <SkeletonControl size="icon" />
        <SkeletonControl size="icon" />
        <SkeletonControl size="icon" />
      </Row>
    </Stack>
  );
}

/** A notification's line: the glyph of its kind, the account's avatar, its sentence and the post it is about. */
function SkeletonNotice({ n = 0 }: { n?: number }) {
  const [sentence = 0.7, excerpt = 0.5] = shares(n, [0.7, 0.5], [0.85, 0.35], [0.6, 0.6]);
  return (
    <Row align="start" gap="entry-caption">
      <Row align="center" rigid className={skeleton({ step: "body" }).line()}>
        <SkeletonControl size="caption" />
      </Row>
      <Row align="center" rigid className={skeleton({ step: "body" }).line()}>
        <SkeletonAvatar size="inline" />
      </Row>
      <Stack grow>
        <SkeletonText share={sentence} />
        <SkeletonText step="caption" share={excerpt} />
      </Stack>
    </Row>
  );
}

/** A row of a list (a voice chat room, an event): the box at its start, its title over its caption. */
function SkeletonRow({ n = 0 }: { n?: number }) {
  const [title = 0.55, caption = 0.35] = shares(n, [0.55, 0.35], [0.75, 0.45], [0.4, 0.3]);
  return (
    <Row align="center" gap="screen-row-gap">
      <SkeletonControl size="box" />
      <Stack grow gap="hair">
        <SkeletonText share={title} />
        <SkeletonText step="caption" share={caption} />
      </Stack>
    </Row>
  );
}

// --- The slot -------------------------------------------------------------------------------------------------------

/** Where the slot stands: in a list column (a timeline), in a section of a screen, in a section of the side column. */
export type PlaceholderPlace = "column" | "section" | "aside";

/**
 * What the reader can do from the empty area: a link to where it is done, or a press. A press that adds to a form
 * takes the `id` the form moves the focus to, the `describedBy` of what its error or limit says, and is `disabled`
 * while the form is sent.
 */
export type PlaceholderAction = { label: string } & (
  | { href: string }
  | {
      onPress: () => void;
      busy?: boolean | undefined;
      id?: string | undefined;
      describedBy?: string | undefined;
      disabled?: boolean | undefined;
    }
);

/** The shape of the content the skeletons stand for: a post, a notification's line, a row of a list. */
export type PlaceholderShape = "post" | "notice" | "row";

/**
 * A way on from an empty area: where it leads (an address, or a press that opens what is no place: the composer), its
 * glyph, its title, and a line that says where it leads.
 */
export type PlaceholderDoor = OpenRowTarget & { icon: IconName; title: string; hint: string };

/** What an empty area says: its glyph, its one sentence, and its main action where it has one. */
export type PlaceholderEmpty = {
  /** The area's own glyph (its place's in the navigation). */
  icon: IconName;
  /** The one sentence, that the area is empty. */
  text: string;
  /** The area's main action, where it has one; none where the area's heading holds it. */
  action?: PlaceholderAction | undefined;
} & (
  | { doors?: undefined; doorsLabel?: undefined }
  | {
      /**
       * In place of the action, the ways on from an area with nothing to read yet, the one to take first first; only
       * those the server offers.
       */
      doors: readonly PlaceholderDoor[];
      /** What the doors are, for assistive technology ("Ways to start"). */
      doorsLabel: string;
    }
);

/** The state the slot shows, with its words and its action, wherever it stands. */
export type PlaceholderState =
  | {
      state: "loading";
      /** What loads, for assistive technology ("Loading posts…"). */
      label: string;
      /** The shape of the content it stands for. */
      shape: PlaceholderShape;
    }
  | ({ state: "empty" } & PlaceholderEmpty)
  | {
      /** Emptied by a filter or a search: its one sentence alone, which says how to see all; no glyph, no action. */
      state: "filtered";
      text: string;
    }
  | {
      state: "failed";
      /** The one sentence, what could not be loaded ("The events could not be loaded."). */
      text: string;
      /** Loads the content again: Try again, a button in the slot's own words. */
      onRetry: () => void;
      /** Try again runs: its button is busy, and the failed state stays until the load ends. */
      retrying?: boolean | undefined;
    };

export type PlaceholderProps = { place: PlaceholderPlace } & PlaceholderState;

/** How many skeletons stand for the content of each place: a screen's first view, or a few lines beside it. */
const counts: Record<PlaceholderPlace, number> = { column: 3, section: 3, aside: 2 };

/** The space between the skeletons, as between the entries they stand for. */
const rhythm: Record<PlaceholderShape, Gap> = { post: "feed", notice: "feed-tight", row: "entry-room" };

const shapes: Record<PlaceholderShape, (props: { n: number }) => ReactNode> = {
  post: SkeletonPost,
  notice: SkeletonNotice,
  row: SkeletonRow,
};

const slot = tv({
  slots: {
    root: "",
    // The glyph on a disc of the raised surface; a failure's knocked out of a disc of the muted text's colour, a shape
    // of its own that stays as quiet as the empty one's. Its colours are the variant's alone: the lite variants do not
    // resolve two background classes, and the stylesheet's order, not the variant, would pick one.
    disc: "rounded-full",
    // Muted, so that it reads as a state and not as content; centred, wrapping between phrases.
    sentence: "text-center text-muted-text [word-break:auto-phrase]",
  },
  variants: {
    failed: { true: { disc: "bg-muted-text text-surface" }, false: { disc: "bg-surface-raised text-muted-text" } },
    place: {
      // In a list column of its own, it keeps a room above and below.
      column: { root: "py-placeholder-room", disc: "size-placeholder-disc", sentence: "text-body" },
      section: { disc: "size-placeholder-disc", sentence: "text-body" },
      // In the side column, no larger than the section's heading: a caption, on a smaller disc.
      aside: { disc: "size-placeholder-box", sentence: "text-caption" },
    },
  },
});

/** The action of an empty area, or Try again: a button a finger's target tall at every pointer. */
function ActionButton({ action }: { action: PlaceholderAction }) {
  return "href" in action ? (
    <LinkButton href={action.href} size="target">
      {action.label}
    </LinkButton>
  ) : (
    <Button
      size="target"
      onPress={action.onPress}
      busy={action.busy ?? false}
      isDisabled={action.disabled ?? false}
      {...(action.id === undefined ? {} : { id: action.id })}
      {...(action.describedBy === undefined ? {} : { "aria-describedby": action.describedBy })}
    >
      {action.label}
    </Button>
  );
}

/**
 * What stands in for a list's or a section's content: that it loads, is empty, is emptied by a filter, or failed. A
 * screen renders it in "loading" from the very start of a load and keeps the same element for the whole load (no key
 * that changes), so that the skeletons' delay runs once; Try again keeps it "failed" with `retrying`.
 */
export function Placeholder(props: PlaceholderProps) {
  const { place } = props;
  const { t } = stringsIn(useReader(undefined).lang);
  if (props.state === "loading") {
    const Shown = shapes[props.shape];
    return (
      // Hidden, also from assistive technology, for the delay, its height kept.
      <Stack role="status" aria-busy="true" gap={rhythm[props.shape]} className="animate-reveal">
        <Spoken>{props.label}</Spoken>
        {Array.from({ length: counts[place] }, (_, n) => (
          <Box key={n} aria-hidden="true">
            <Shown n={n} />
          </Box>
        ))}
      </Stack>
    );
  }
  const failed = props.state === "failed";
  if (props.state === "filtered") {
    const s = slot({ place, failed });
    return (
      <Stack role="status" justify="center" className={s.root()}>
        <p className={s.sentence()}>{props.text}</p>
      </Stack>
    );
  }
  const icon: IconName = failed ? "error" : props.icon;
  const action: PlaceholderAction | undefined = failed
    ? { label: t("placeholder.retry"), onPress: props.onRetry, busy: props.retrying }
    : props.action;
  const s = slot({ place, failed });
  const doors = props.state === "empty" && props.doors !== undefined ? props : undefined;
  return (
    // With doors, only the glyph and the sentence are the live status: a reader who reaches the end of a list is told
    // that it ended, not read every way on.
    <Stack
      role={doors !== undefined ? undefined : failed ? "alert" : "status"}
      justify="center"
      gap={doors === undefined ? "screen-row-gap" : "placeholder-doors-room"}
      className={s.root()}
    >
      <Stack role={doors !== undefined ? "status" : undefined} justify="center" gap="entry">
        <Row rigid align="center" justify="center" className={s.disc()}>
          <Icon name={icon} place={place === "aside" ? "action" : "navigation"} />
        </Row>
        <p className={s.sentence()}>{props.text}</p>
      </Stack>
      {doors !== undefined ? (
        <Stack as="ul" plain full max="placeholder-doors" gap="placeholder-door-gap" aria-label={doors.doorsLabel}>
          {doors.doors.map((d, n) => (
            <li key={d.title}>
              <OpenRow {...d} raised lead={n === 0} />
            </li>
          ))}
        </Stack>
      ) : (
        action !== undefined && <ActionButton action={action} />
      )}
    </Stack>
  );
}
