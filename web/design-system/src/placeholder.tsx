// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder slot (#3985, a draft #3986 finishes): the one place where a list column, a section of a screen and a
// section of the side column show what stands in for their content, in one alignment, size and rhythm everywhere. A
// screen passes the state, its words and its action; it never draws a state.
//
// - Loading: skeletons in the shape of the content (a post, a notification's line, a row of a list), built from the
//   shared parts of a skeleton (a line of text, an avatar, a control), hidden from assistive technology; the slot is a
//   busy status that says what loads.
// - Empty: a glyph (the area's own), one sentence that says only that it is empty (G14), and the area's main action
//   where it has one (ADR-0110 §5); a status.
// - Failed: one sentence and Try again (G18); an alert.
//
// `look` is the draft's: the arrangements the decider picks from (`placeholder-slot`). The build keeps the picked one
// and drops the prop.

import type { ReactNode } from "react";
import { tv } from "tailwind-variants/lite";
import type { AvatarSize } from "./avatar";
import { Button, LinkButton, TextButton, TextLink } from "./button";
import { Icon, type IconName } from "./icons";
import { Box, Row, Spoken, Stack, type Gap } from "./layout";
import { actionJoint } from "./sentence";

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
type PlaceholderPlace = "column" | "section" | "aside";

/**
 * The draft's arrangements of an empty and a failed state, for the decider's pick: `center`, a glyph on a disc over
 * the sentence and the action, centred; `start`, a row of a list, the glyph in a row's box at the start, the sentence
 * and the action beside it; `line`, one line at the start, the glyph before the sentence and the action as words after
 * it.
 */
export type PlaceholderLook = "center" | "start" | "line";

/** What the reader can do from the empty area: a link to where it is done, or a press. */
type PlaceholderAction = { label: string } & ({ href: string } | { onPress: () => void });

type Shape = "post" | "notice" | "row";

export type PlaceholderProps = { place: PlaceholderPlace; look: PlaceholderLook } & (
  | {
      state: "loading";
      /** What loads, for assistive technology ("Loading posts…"). */
      label: string;
      /** The shape of the content it stands for. */
      shape: Shape;
    }
  | {
      state: "empty";
      /** The area's own glyph (its place's in the navigation). */
      icon: IconName;
      /** The one sentence, that the area is empty. */
      text: string;
      /** The area's main action, where it has one. */
      action?: PlaceholderAction | undefined;
    }
  | {
      state: "failed";
      text: string;
      /** Try again. */
      retry: { label: string; onPress: () => void };
    }
);

/** How many skeletons stand for the content of each place: a screen's first view, or a few lines beside it. */
const counts: Record<PlaceholderPlace, number> = { column: 3, section: 3, aside: 2 };

/** The space between the skeletons, as between the entries they stand for. */
const rhythm: Record<Shape, Gap> = { post: "feed", notice: "feed-tight", row: "entry-room" };

const shapes: Record<Shape, (props: { n: number }) => ReactNode> = {
  post: SkeletonPost,
  notice: SkeletonNotice,
  row: SkeletonRow,
};

const slot = tv({
  slots: {
    root: "",
    disc: "size-placeholder-disc rounded-full bg-surface-raised text-muted-text",
    box: "size-placeholder-box rounded-control bg-surface-raised text-muted-text",
    glyph: "text-body text-muted-text",
    sentence: "text-body text-text [word-break:auto-phrase]",
    action: "whitespace-nowrap",
  },
  variants: {
    // Centred under a heading or a column's head, it keeps a room above and below in a column of its own.
    room: { true: { root: "py-placeholder-room" } },
    centered: { true: { sentence: "text-center" } },
  },
});

/** The action of an empty area, or Try again, as a button of its own. */
function ActionButton({ action }: { action: PlaceholderAction }) {
  return "href" in action ? (
    <LinkButton href={action.href}>{action.label}</LinkButton>
  ) : (
    <Button onPress={action.onPress}>{action.label}</Button>
  );
}

/** The same as words after the sentence, a timeline control's height to press. */
function ActionWords({ action }: { action: PlaceholderAction }) {
  return "href" in action ? (
    <TextLink href={action.href}>{action.label}</TextLink>
  ) : (
    <TextButton tall onPress={action.onPress}>
      {action.label}
    </TextButton>
  );
}

/** What stands in for a list's or a section's content: that it loads, is empty, or failed. */
export function Placeholder(props: PlaceholderProps) {
  const { place, look } = props;
  if (props.state === "loading") {
    const Shown = shapes[props.shape];
    return (
      <Stack role="status" aria-busy="true" gap={rhythm[props.shape]}>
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
  const icon: IconName = failed ? "error" : props.icon;
  const action: PlaceholderAction | undefined = failed ? props.retry : props.action;
  const role = failed ? "alert" : "status";
  const s = slot({ room: look === "center" && place === "column", centered: look === "center" });
  if (look === "center")
    return (
      <Stack role={role} justify="center" gap="screen-row-gap" className={s.root()}>
        <Row rigid align="center" justify="center" className={s.disc()}>
          <Icon name={icon} place="navigation" />
        </Row>
        <p className={s.sentence()}>{props.text}</p>
        {action !== undefined && <ActionButton action={action} />}
      </Stack>
    );
  if (look === "start")
    return (
      <Row role={role} align="center" gap="screen-row-gap" className={s.root()}>
        <Row rigid align="center" justify="center" className={s.box()}>
          <Icon name={icon} place="action" />
        </Row>
        <Stack grow justify="start" gap="screen-row-gap">
          <p className={s.sentence()}>{props.text}</p>
          {action !== undefined && <ActionButton action={action} />}
        </Stack>
      </Row>
    );
  return (
    <Row role={role} align="start" gap="entry-caption" className={s.root()}>
      <Row as="span" line rigid align="center" className={s.glyph()}>
        <Icon name={icon} place="action" />
      </Row>
      <p className={s.sentence()}>
        {props.text}
        {action !== undefined && (
          <>
            {actionJoint(props.text)}
            <span className={s.action()}>
              <ActionWords action={action} />
            </span>
          </>
        )}
      </p>
    </Row>
  );
}
