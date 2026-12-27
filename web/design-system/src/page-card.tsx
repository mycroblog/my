// SPDX-License-Identifier: AGPL-3.0-only

// The card of a page of this server that a post links to (ADR-0062 §21): an event, a post, an article, a profile. It
// stands where a link card stands and is of its family (card.tsx): one link on the raised surface, a muted line of
// what the page is over what it is called, strong, over what it says, and who made it at the end. It opens in the app.
// What it is comes first and who wrote it last, the other way around from a quoted post (Embed), which a preview must
// not pass for. An event that was cancelled or ended says so beside what it is, and its title is muted. A content
// warning stands in the place of the text, after the glyph of what is hidden; a sensitive picture that is kept back is
// a line that says so: the card opens neither, the page does. Its words are the screen's: every label comes in a prop.

import type { ReactNode } from "react";
import { Link } from "react-aria-components";
import { tv } from "tailwind-variants/lite";
import { AuthorLine, CardFrame, useTitleLines, type CardPicture } from "./card";
import type { EventState } from "./event";
import { Icon } from "./icons";
import { Box, Row, Stack } from "./layout";
import { stringsIn, useReader } from "./locale";

export type PageCardProps = CardPicture & {
  /** The page in the app. */
  href: string;
  /** What the page is ("Event"), in the reader's language, as every label here. */
  kind: ReactNode;
  /** The event was cancelled, or it ended. */
  state?: EventState | undefined;
  /** What stands before the first lines: a profile's avatar. */
  lead?: ReactNode;
  /** What the page is called, on two lines at most; none for a post, whose text leads. */
  title?: ReactNode;
  /** Under the title: an account's handle, on one line. */
  handle?: string | undefined;
  /** A content warning, in place of the title and the text, on two lines at most. */
  warning?: ReactNode;
  /** The start of what it says, on the lines the title leaves of three; empty for none. */
  text?: string | undefined;
  /** When an event is: an `EventTime`. */
  time?: ReactNode;
  /** Says that sensitive media are kept back, where there is no picture to cover. */
  withheld?: string | undefined;
  /**
   * Who made it, as shown. `name` is what a screen reader reads after "by" in its place, for one that does not say so
   * itself; `spoken` the whole of what it reads instead, for one who is not an author (an event's organizer).
   */
  author?: { shown: ReactNode; name?: string | undefined; spoken?: string | undefined } | undefined;
  /** The language of the title, the warning and the text, when it is known. */
  lang?: string | undefined;
};

const page = tv({
  slots: {
    kind: "text-caption text-muted-text",
    state: "font-label text-text",
    title: "text-body font-label [word-break:auto-phrase]",
    caption: "text-caption text-muted-text",
    // A post's own text is what its card says first, so it is a text's size and color; under a title it is muted.
    text: "",
    time: "text-caption",
  },
  variants: {
    titled: { true: { text: "text-caption text-muted-text" }, false: { text: "text-body" } },
    over: { true: { title: "text-muted-text", time: "text-muted-text" } },
  },
});

/** A line that says what is kept back, after the glyph of what is hidden. */
function Hidden({ lines, className, children }: { lines: 1 | 2; className: string; children: ReactNode }) {
  return (
    <Row as="span" align="start" gap="entry-caption" className={className}>
      <Row as="span" line rigid align="center">
        <Icon name="hidden" place="caption" />
      </Row>
      <Box as="span" lines={lines} dir="auto">
        {children}
      </Box>
    </Row>
  );
}

export function PageCard({
  href,
  kind,
  state,
  lead,
  title,
  handle,
  warning,
  text = "",
  time,
  withheld,
  author,
  lang,
  ...picture
}: PageCardProps) {
  const { t } = stringsIn(useReader(undefined).lang);
  const [titleRef, titleLines] = useTitleLines();
  const s = page({ titled: title !== undefined, over: state !== undefined });
  const head = (
    <>
      <Row as="span" wrap align="center" gapX="entry-caption" className={s.kind()}>
        <span>{kind}</span>
        {state !== undefined && (
          <Row as="span" rigid align="center" gap="hair" className={s.state()}>
            <Icon name={state.kind === "canceled" ? "eventCancelled" : "eventEnded"} place="caption" />
            <span>{state.label}</span>
          </Row>
        )}
      </Row>{" "}
      {title !== undefined &&
        (lead === undefined ? (
          <Box as={<span ref={titleRef} />} lines={2} className={s.title()} lang={lang} dir="auto">
            {title}
          </Box>
        ) : (
          // Beside the avatar, a name and a handle stay at its side, whichever way they read, and are cut at their own end.
          <Row as="span" className={s.title()} lang={lang}>
            <Box as="bdi" lines={1}>
              {title}
            </Box>
          </Row>
        ))}{" "}
      {handle !== undefined && (
        <Row as="span" className={s.caption()}>
          <Box as="bdi" lines={1} dir="ltr">
            {handle}
          </Box>
        </Row>
      )}
    </>
  );
  return (
    <CardFrame {...picture} link={<Link href={href} />}>
      {lead === undefined ? (
        head
      ) : (
        <Row as="span" align="center" gap="screen-row-gap">
          {lead}
          <Stack as="span" grow gap="hair">
            {head}
          </Stack>
        </Row>
      )}{" "}
      {warning !== undefined && (
        <Box as="span" display="block" lang={lang}>
          <Hidden lines={2} className={s.title()}>
            {warning}
          </Hidden>
        </Box>
      )}
      {text !== "" && (
        <Box
          as="span"
          lines={title === undefined ? 3 : lead !== undefined || titleLines === 1 ? 2 : 1}
          spaceAbove={lead === undefined ? undefined : "embed-gap"}
          className={s.text()}
          lang={lang}
          dir="auto"
        >
          {text}
        </Box>
      )}{" "}
      {time !== undefined && <span className={s.time()}>{time}</span>}
      {withheld !== undefined && (
        <Hidden lines={1} className={s.caption()}>
          {withheld}
        </Hidden>
      )}{" "}
      {author !== undefined &&
        (author.name === undefined ? (
          <Box as="span" className={s.caption()} dir="auto">
            {author.shown}
          </Box>
        ) : (
          <>
            <AuthorLine className={s.caption()}>{author.shown}</AuthorLine>
            <span className="sr-only">{author.spoken ?? t("card.author", { name: author.name })}</span>
          </>
        ))}
    </CardFrame>
  );
}
