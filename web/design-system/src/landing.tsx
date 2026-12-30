// SPDX-License-Identifier: AGPL-3.0-only

// A server's landing page (ADR-0028 §2), a page of its own outside the app's frame, for a visitor deciding whether to
// join: a bar that keeps the server's mark and the ways in within reach down the whole page; a hero built around the
// server's own picture (a wide one spans the column over the introduction at its own shape, another stands beside
// it, and without one the introduction stands on a raised band beside a glimpse of the place); then a tour, each
// section a heading and two or three lines beside a scene, the scene on the other side each time; tiles of what else
// a member can do; a band that asks to join; and the footer.
//
// A scene stands for a screen and does nothing: the app's own parts at their own size, on cards over a raised stage,
// hidden from assistive technology and from the pointer. A card over another is ringed in the stage's tone, which
// keeps the two apart in dark too, where a shadow does not show. From 48rem the words stand beside their scene, and
// from 60rem what hangs off a scene (a card over another, reactions, a menu) reaches past its edge.
//
// Like the app's frame (shell.tsx), the page reads the viewport, and it carries its surface onto <html>. The app
// gives every word and every picture.

import { figureMotion } from "@my/design-tokens";
import { domAnimation, LazyMotion, m, type TargetAndTransition, type Transition } from "motion/react";
import { Fragment, type HTMLAttributes, type ReactNode } from "react";
import { Link } from "react-aria-components";
import { tv } from "tailwind-variants/lite";
import { Avatar } from "./avatar";
import { usePreviewedLink, wordPress } from "./button";
import { CodeLines, codeRuns } from "./code-text";
import { Faces } from "./faces";
import { Icon, type IconName } from "./icons";
import { curve } from "./modal";
import { useMotionReduced } from "./reduced-motion";

// Where each part of the page stands, and what of its look changes with the viewport.
const lay = tv({
  slots: {
    page: "min-h-[calc(100dvh-var(--safe-top,0px))] [body:has(&)]:m-0",
    bar: "sticky top-[var(--safe-top,0px)] z-10",
    barRow: [
      "mx-auto flex h-landing-bar max-w-[var(--landing-column)] items-center justify-between gap-[0.5rem]",
      "px-landing-edge tablet:px-landing-edge-wide",
    ],
    // The mark keeps one line, whatever the name's length: its picture whole, its name cut at the room's end.
    barMark: "min-w-0 overflow-hidden [&_img]:flex-none [&_span]:truncate",
    barActions: "flex flex-none gap-[0.5rem]",
    column: "mx-auto max-w-[var(--landing-column)] px-landing-edge tablet:px-landing-edge-wide",

    hero: "pt-[0.5rem] pb-[2rem] min-[60rem]:pb-[3rem]",
    heroRow: [
      "mt-[1.75rem] grid gap-[2rem]",
      "min-[60rem]:grid-cols-[minmax(0,1fr)_auto] min-[60rem]:items-end min-[60rem]:gap-[4rem]",
    ],
    heroColumn: "grid gap-[2rem]",
    heroBand: [
      "grid gap-[2rem] overflow-hidden px-[1.25rem] py-[2rem] tablet:px-[2.5rem] tablet:py-[3rem]",
      "min-[60rem]:grid-cols-[minmax(0,6fr)_minmax(0,5fr)] min-[60rem]:items-center min-[60rem]:gap-[3.5rem]",
    ],
    heroBeside: [
      "mt-[1rem] grid items-center gap-[2rem]",
      "min-[48rem]:grid-cols-[minmax(0,6fr)_minmax(0,5fr)] min-[48rem]:gap-[2.5rem] min-[60rem]:gap-[3.5rem]",
    ],
    // On a phone the cards over the first are as wide as it, so that each keeps its words on their lines.
    glimpse: "relative grid w-[min(100%,23rem)] justify-self-center max-tablet:[&>[data-float]]:w-full",
    intro: "min-w-0",
    name: "mt-[0.25rem] tablet:text-[length:var(--landing-name)]",
    summary:
      "mt-[0.75rem] max-w-[36rem] text-[length:var(--landing-lead)] tablet:text-[length:var(--landing-lead-wide)]",
    actions: "mt-[1.5rem] flex flex-wrap items-center gap-[0.5rem]",
    // Two lines as wide as each other: the actions share the first, the one below takes the second whole.
    actionLines: "mt-[1.5rem] grid w-fit max-w-full gap-[0.5rem]",
    actionLine: "flex flex-wrap gap-[0.5rem] [&>*]:flex-auto",
    note: "mt-[0.625rem]",
    facts: "flex flex-wrap items-end gap-x-[2.5rem] gap-y-[1.25rem]",
    fact: "block",

    section: [
      "group/sec grid items-center gap-[1.5rem] py-[2.25rem]",
      "min-[48rem]:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] min-[48rem]:gap-[2rem] min-[48rem]:py-[2.5rem]",
      "min-[60rem]:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] min-[60rem]:gap-[5rem] min-[60rem]:py-[3rem]",
    ],
    sectionFlipped: [
      "group/sec grid items-center gap-[1.5rem] py-[2.25rem]",
      "min-[48rem]:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] min-[48rem]:gap-[2rem] min-[48rem]:py-[2.5rem]",
      "min-[60rem]:grid-cols-[minmax(0,6fr)_minmax(0,5fr)] min-[60rem]:gap-[5rem] min-[60rem]:py-[3rem]",
    ],
    words: "min-w-0",
    wordsFlipped: "min-w-0 min-[48rem]:order-2",
    heading: "min-[60rem]:text-[length:var(--landing-heading)] min-[60rem]:leading-[1.2]",
    lines: "mt-[0.75rem] grid max-w-[30rem] gap-[0.375rem] min-[60rem]:max-w-[27rem]",
    line: "min-[60rem]:text-[length:var(--landing-lead)]",
    link: "mt-[1.125rem]",
    arrow: "inline-block",
    stage: [
      "relative grid min-w-0 place-items-center px-[0.75rem] py-[1.75rem]",
      "min-[48rem]:min-h-[27rem] min-[48rem]:px-[1.25rem] min-[48rem]:py-[2.25rem]",
      "min-[60rem]:min-h-[29rem] min-[60rem]:px-[2rem] min-[60rem]:py-[3rem]",
    ],

    // One column no wider than the scene, whatever its cards hold: on a phone drawn a step smaller, as the tiles'
    // samples are, so that the app's parts have the room they have on its own screens.
    stack: [
      "relative grid w-[min(100%,23rem)] grid-cols-[minmax(0,1fr)] [zoom:var(--landing-sample-scale)]",
      "tablet:[zoom:1]",
    ],
    card: "relative grid w-full content-start gap-[1rem] p-[1rem] [&:not(:first-child)]:mt-[0.75rem]",
    // The plans, under the meter when both stand.
    plans: "relative grid w-full content-start px-[1rem] py-[0.25rem] [&:not(:first-child)]:mt-[0.75rem]",
    // The caption over the plans, as close to the first as a card's caption is to what it holds.
    plansLabel: "mb-[-0.5rem] block pt-[0.75rem]",
    // A plan: its name and its price on one line, what it gives under them.
    plan: "grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-[1rem] py-[0.875rem]",
    planText: "col-span-2 mt-[0.125rem]",
    // A card over the one before it, toward the words where the scene stands beside them, and past the scene's edge
    // with room.
    float: [
      // A card that holds an open menu stands over the one after it.
      "relative z-1 ms-auto me-0 mt-[-0.5rem] w-[min(90%,19rem)] p-[0.75rem] has-[[data-menu]]:z-2",
      "[[data-float]+&]:mt-[0.5rem]",
      "min-[48rem]:group-data-[scene=end]/sec:ms-[-2rem] min-[48rem]:group-data-[scene=end]/sec:me-auto",
      "min-[48rem]:group-data-[scene=start]/sec:me-[-2rem]",
      "min-[60rem]:group-data-[scene=end]/sec:ms-[-7rem] min-[60rem]:group-data-[scene=start]/sec:me-[-7rem]",
    ],
    floatBack: "relative z-1 ms-0 me-auto mt-[-0.5rem] w-[min(90%,19rem)] p-[0.75rem] [[data-float]+&]:mt-[0.5rem]",
    row: "flex items-center gap-[0.5rem]",
    date: "absolute end-[1rem] top-[-0.875rem] z-2 w-[3.5rem] overflow-hidden",
    dateMonth: "block py-[0.125rem]",
    dateDay: "block",
    // Reactions rising beside a room: above its top edge on a phone, clear of its title, up its side with room.
    bubbleFirst:
      "absolute end-[1rem] top-[-1.5rem] z-2 p-[0.4375rem] min-[60rem]:end-[-3rem] min-[60rem]:top-[3.25rem]",
    bubbleSecond:
      "absolute end-[3.5rem] top-[-1.75rem] z-2 p-[0.4375rem] min-[60rem]:end-[-3.75rem] min-[60rem]:top-[6.5rem]",
    bubbleThird:
      "absolute end-[6rem] top-[-1.375rem] z-2 p-[0.4375rem] min-[60rem]:end-[-3.5rem] min-[60rem]:top-[0.25rem]",
    // A menu open under the post it is about, the last thing on its card: it hangs from the card's end corner, past
    // its edges and over the end of the card after it.
    menu: "relative z-2 ms-auto me-[-0.5rem] mt-[-0.25rem] mb-[-5.25rem] grid w-fit p-[0.375rem]",
    menuItem: "flex items-center gap-[0.375rem] py-[0.375rem] ps-[0.375rem] pe-[0.5rem]",
    // Code under the caption of its card, where the card has one.
    code: "min-w-0 [span+&]:mt-[0.375rem]",
    rules: "m-0 grid list-none gap-[0.875rem] p-0",
    rule: "grid grid-cols-[1.75rem_minmax(0,1fr)] items-start gap-[0.625rem] pt-[0.125rem]",
    ruleNumber: "mt-[-0.125rem] grid size-[1.75rem] place-items-center",

    figure: "grid w-[min(100%,25rem)]",
    place: "relative z-1 grid gap-[0.875rem] p-[1rem]",
    placeName: "flex min-w-0 items-center gap-[0.5rem]",
    placeDomain: "truncate",
    crowd: "flex max-w-[20rem] justify-between pt-[0.5rem]",
    crowdWide: "hidden tablet:inline-flex",
    face: "relative inline-flex",
    reactGlyph: "absolute end-[-0.625rem] top-[-0.75rem]",
    neighbors: "grid gap-[0.375rem] px-[0.75rem] py-[0.625rem]",
    neighborsHead: "flex items-center gap-[0.375rem]",
    roads: "relative my-[-0.5rem] grid h-[12.5rem] grid-cols-3",
    road: "w-[1rem] justify-self-center",
    travelling: "truncate",
    others: "relative z-1 grid grid-cols-3 gap-[0.5rem]",
    other: "grid min-w-0 justify-items-center gap-[0.5rem] px-[0.5rem] py-[0.75rem]",

    // On a phone, the notification over the first post; from `tablet`, the app at home on a phone's screen.
    phone: [
      "relative grid w-[min(100%,23rem)] gap-[0.75rem]",
      "tablet:block tablet:w-[15.5rem] tablet:rounded-[2.25rem] tablet:bg-surface-raised-pressed tablet:p-[0.5rem]",
      "tablet:shadow-overlay",
    ],
    phoneScreen: [
      "overflow-hidden rounded-[var(--landing-card)] shadow-overlay",
      "tablet:grid tablet:h-[27rem] tablet:grid-rows-[minmax(0,1fr)_auto] tablet:rounded-[1.75rem] tablet:shadow-none",
    ],
    phoneFeed: [
      "grid gap-[1rem] p-[1rem] tablet:content-start tablet:overflow-hidden tablet:px-[0.875rem] tablet:pt-[7.25rem]",
      "tablet:pb-0 tablet:[zoom:var(--landing-phone-scale)]",
    ],
    phonePost: "min-w-0",
    phonePostMore: "hidden min-w-0 tablet:block",
    phoneTabs: "hidden justify-around px-[0.5rem] pt-[0.625rem] pb-[0.875rem] tablet:flex",
    toast: [
      "-order-1 grid grid-cols-[auto_minmax(0,1fr)] items-center gap-[0.625rem] px-[0.75rem] py-[0.625rem]",
      "shadow-[0_0_0_var(--landing-ring)_var(--color-surface-raised),var(--shadow-overlay)]",
      "tablet:absolute tablet:inset-x-[-2.5rem] tablet:top-[1.25rem] tablet:z-2 tablet:shadow-overlay",
    ],
    toastTitle: "block text-balance",

    more: "grid gap-[1.5rem] py-[2.25rem] min-[60rem]:py-[3rem]",
    tiles: "m-0 flex list-none flex-wrap gap-[1rem] p-0",
    tile: [
      "grid min-w-[min(100%,15rem)] flex-[1_1_19rem] grid-rows-[1fr_auto] gap-[1rem] p-[1rem]",
      "tablet:grid-rows-[minmax(13.5rem,1fr)_auto]",
    ],
    // Four tiles stand two to a row, never three and one.
    tileOfFour: [
      "grid min-w-[min(100%,15rem)] flex-[1_1_40%] grid-rows-[1fr_auto] gap-[1rem] p-[1rem]",
      "tablet:grid-rows-[minmax(13.5rem,1fr)_auto]",
    ],
    tileSample: "w-full self-center p-[0.75rem]",
    tileWords: "tablet:min-h-[5.5rem]",
    tileText: "mt-[0.125rem]",

    join: [
      "mt-[2.25rem] mb-[2rem] grid justify-items-center gap-[0.75rem] px-[1.25rem] py-[3rem]",
      "tablet:px-[2rem] tablet:py-[4.5rem]",
    ],
    joinHeading: "tablet:text-[length:var(--landing-join)]",
    joinText: "max-w-[30rem]",
    joinActions: "mt-[0.75rem] flex flex-wrap items-center justify-center gap-[0.5rem]",
    look: [
      "mt-[1rem] grid justify-items-center gap-[0.25rem]",
      "tablet:flex tablet:flex-wrap tablet:justify-center tablet:gap-x-[1.25rem] tablet:gap-y-[0.25rem]",
    ],
    lookLinks: "flex flex-wrap justify-center gap-x-[1.25rem] gap-y-[0.25rem]",
    footer: "pt-[1.5rem] pb-[2.5rem]",
    // The links as words of one centred line, which breaks evenly where it must.
    footerList: "m-0 list-none p-0 text-center",
    footerItem: "mx-[0.625rem] inline-block",
    // A link's target reaches the minimum around its text (WCAG 2.5.8).
    footerLink: "inline-block py-target-em",
  },
});

/**
 * A place of the page: the element `as` ("div" unless said) where `of` stands, around what it is given. The classes
 * of `className` are its paint.
 */
function Place({
  of,
  as: As = "div",
  className,
  ...rest
}: {
  of: keyof ReturnType<typeof lay>;
  as?:
    | "div"
    | "span"
    | "section"
    | "header"
    | "main"
    | "footer"
    | "nav"
    | "ul"
    | "ol"
    | "li"
    | "p"
    | "h1"
    | "h2"
    | "h3"
    | "a";
  className?: string | undefined;
  /** Where a link (`as="a"`) leads. */
  href?: string | undefined;
} & HTMLAttributes<HTMLElement>) {
  const s = lay();
  return <As {...rest} className={`box-border ${s[of]()}${className === undefined ? "" : ` ${className}`}`} />;
}

// Where what is on the fediverse's roads rests: the post sent out by its author's place, the answer on its way up, and
// the follow out of the way of both.
const resting = tv({
  slots: {
    sent: "absolute start-0 top-[1.75rem] flex max-w-full items-center gap-[0.5rem] py-[0.5rem] ps-[0.5rem] pe-[0.75rem]",
    answered:
      "absolute end-0 top-[5.25rem] flex max-w-full items-center gap-[0.5rem] py-[0.5rem] ps-[0.5rem] pe-[0.75rem]",
    follow: "absolute end-[6%] bottom-[1.5rem] flex items-center gap-[0.375rem] px-[0.5rem] py-[0.375rem]",
  },
});

/** How a place moves: Motion's target and its timing, or nothing where it stands still. */
type Move = { animate: TargetAndTransition; transition: Transition } | undefined;

/** What rests at `of` on a road and moves as `move` says, a span. The classes of `className` are its paint. */
function MovingPlace({
  of,
  move,
  className,
  children,
}: {
  of: keyof ReturnType<typeof resting>;
  move: Move;
  className: string;
  children: ReactNode;
}) {
  const s = resting();
  return (
    <m.span className={`box-border ${s[of]()} ${className}`} {...move}>
      {children}
    </m.span>
  );
}

// Where a picture stands: the server's own as wide as what holds it, at its own shape, and a reaction's on the corner
// of a face.
const pictures = tv({
  slots: {
    banner: "block h-auto w-full",
    picture: "block h-auto w-full",
    reactImage: "absolute end-[-0.5rem] top-[-0.625rem] size-[1.375rem]",
  },
});

/** A picture where `of` stands. */
function PicturePlace({
  of,
  picture,
  className,
}: {
  of: "banner" | "picture" | "reactImage";
  picture: { src: string; width?: number | undefined; height?: number | undefined; alt?: string | undefined };
  className: string;
}) {
  const s = pictures();
  return (
    <img
      className={`${s[of]()} ${className}`}
      src={picture.src}
      width={picture.width}
      height={picture.height}
      alt={picture.alt ?? ""}
    />
  );
}

const ring = "shadow-[0_0_0_var(--landing-ring)_var(--color-surface-raised),var(--shadow-overlay)]";

// A caption of the page keeps the line of the text around it, so that a line of it stands as tall as one of the body's.
const lead = "leading-[var(--text-body--line-height)]";

// Words break between phrases where the language has no spaces (Japanese), never before a small kana or a long-vowel
// mark.
const phrase = "[line-break:strict] [word-break:auto-phrase]";

const look = tv({
  slots: {
    page: "bg-surface font-sans text-body text-text [html:has(&)]:bg-surface",
    bar: "bg-[color-mix(in_srgb,var(--color-surface)_86%,transparent)] backdrop-blur-[14px]",
    band: "rounded-[var(--landing-band)] bg-surface-raised",
    banner: "rounded-[var(--landing-panel)] bg-surface-raised",
    picture: "rounded-[var(--landing-panel)]",
    address: "font-label text-muted-text",
    name: "text-tagline leading-[1.15] font-[800] tracking-[-0.02em] text-balance [overflow-wrap:anywhere]",
    summary: `leading-[1.65] text-pretty ${phrase}`,
    note: `text-caption ${lead} text-muted-text text-balance ${phrase}`,
    factFigure: "text-headline leading-[1.2] font-strong",
    factLabel: `text-caption ${lead} text-muted-text`,

    heading: `text-headline leading-[1.25] font-[800] tracking-[-0.01em] text-balance ${phrase}`,
    line: `text-[1rem] leading-[1.65] text-muted-text text-pretty ${phrase}`,
    link: [
      "rounded-control font-label text-accent-text no-underline underline-offset-[0.15em] outline-hidden",
      "data-focus-visible:shadow-focus",
    ],
    arrow: "rtl:-scale-x-100",

    card: `rounded-[var(--landing-card)] bg-surface shadow-overlay text-pretty ${phrase}`,
    float: `rounded-[var(--landing-card)] bg-surface text-pretty ${phrase} ${ring}`,
    label: `text-caption ${lead} text-muted-text`,
    title: "text-title leading-[1.35] font-strong",
    muted: "text-muted-text",
    date: "rounded-[var(--landing-piece)] bg-surface text-center shadow-overlay",
    dateMonth: "bg-accent text-[0.6875rem] font-strong tracking-[0.06em] text-on-accent uppercase",
    dateDay: "text-[1.375rem] leading-[1.5] font-[800]",
    bubble: `rounded-full bg-surface text-[1.125rem] leading-[1] ${ring}`,
    menu: `rounded-[var(--landing-piece)] bg-surface text-[0.8125rem] font-label ${ring}`,
    rule: "text-[0.9375rem] leading-[1.5]",
    ruleNumber: "rounded-full bg-surface-raised text-caption font-strong",
    plan: "[&+&]:shadow-[0_-1px_0_var(--color-surface-raised)]",
    planName: "text-[1rem] font-strong",
    planText: `text-caption ${lead} text-muted-text`,
    code: "font-mono text-[0.8125rem] leading-[1.6] whitespace-pre-wrap text-text",
    codeValue: "text-accent-text",
    codeMark: "text-muted-text",

    place: "rounded-[var(--landing-panel)] bg-surface shadow-overlay",
    placeName: "text-[1rem] font-strong",
    reactImage: "rounded-[0.375rem] shadow-[0_0_0_2px_var(--color-surface)]",
    reactGlyph: "text-[1.125rem] leading-[1]",
    neighbors: "rounded-[var(--landing-piece)] bg-surface-raised",
    neighborsHead: `text-caption ${lead} font-label text-muted-text`,
    road: [
      "bg-[color:color-mix(in_srgb,var(--color-muted-text)_30%,var(--color-surface-raised))]",
      "bg-[image:repeating-linear-gradient(to_bottom,var(--color-surface-raised)_0_0.5rem,transparent_0.5rem_1.125rem)]",
      "bg-[length:0.125rem_100%] bg-center bg-no-repeat",
    ],
    travelling:
      "rounded-[var(--landing-card)] bg-surface text-[0.875rem] leading-[1.35] whitespace-nowrap shadow-overlay",
    follow: "rounded-full bg-surface shadow-overlay",
    other: "rounded-[1rem] bg-surface-raised-pressed text-[0.8125rem] font-label",

    phoneScreen: `bg-surface text-pretty ${phrase}`,
    phoneTabs: "text-muted-text shadow-bar",
    phoneTab: "text-text",
    toast: `rounded-[1rem] bg-surface text-[0.8125rem] leading-[1.35] text-pretty ${phrase}`,
    toastTitle: `font-strong ${phrase}`,

    tile: "rounded-[var(--landing-panel)] bg-surface-raised",
    tileSample: `rounded-[var(--landing-piece)] bg-surface shadow-overlay text-pretty ${phrase} [zoom:var(--landing-sample-scale)]`,
    tileName: "text-[1rem] font-strong",
    tileText: `text-muted-text text-pretty ${phrase}`,

    join: "rounded-[var(--landing-band)] bg-surface-raised text-center",
    joinHeading: `text-tagline leading-[1.2] font-[800] tracking-[-0.02em] text-balance ${phrase}`,
    joinText: `text-[1rem] text-muted-text text-balance ${phrase}`,
    footer: `text-caption ${lead} text-muted-text text-balance`,
    footerLink: "text-muted-text no-underline underline-offset-[0.15em] hover:underline",
  },
});

/** The server's own picture: its address, its size in pixels where the server says it, and its description. */
export type LandingPicture = {
  src: string;
  width?: number | undefined;
  height?: number | undefined;
  alt?: string | undefined;
};

/**
 * The page: the bar, which stays at the top down the whole page, with the server's `mark` at its start and the ways
 * in (`actions`) at its end; the page's content in one column; and the `footer` under it.
 */
export function LandingFrame({
  mark,
  actions,
  footer,
  children,
}: {
  mark: ReactNode;
  actions: ReactNode;
  footer: ReactNode;
  children: ReactNode;
}) {
  const s = look();
  return (
    <Place of="page" className={s.page()}>
      <Place of="bar" as="header" className={s.bar()}>
        <Place of="barRow">
          <Place of="barMark">{mark}</Place>
          <Place of="barActions">{actions}</Place>
        </Place>
      </Place>
      <Place of="column">
        <main>{children}</main>
        {footer}
      </Place>
    </Place>
  );
}

/** A picture as wide as this many times its height spans the column as the page's banner. */
const wide = 2.2;

/**
 * The hero, in the shape of the server's `picture`: a wide one over the introduction, across the column; another
 * beside the introduction; without one, the introduction on a raised band beside the `glimpse`, a scene of the
 * place, which stands for the screen and does nothing; with neither, the introduction alone. The `facts` stand with
 * the introduction.
 */
export function LandingHero({
  picture,
  intro,
  facts,
  glimpse,
}: {
  picture?: LandingPicture | undefined;
  intro: ReactNode;
  facts?: ReactNode;
  glimpse?: ReactNode;
}) {
  const s = look();
  if (picture === undefined && (glimpse === undefined || glimpse === null || glimpse === false))
    return (
      <Place of="hero" as="section">
        <Place of="heroRow">
          {intro}
          {facts}
        </Place>
      </Place>
    );
  if (picture === undefined)
    return (
      <Place of="hero" as="section">
        <Place of="heroBand" className={s.band()}>
          <Place of="heroColumn">
            {intro}
            {facts}
          </Place>
          <Place of="glimpse" aria-hidden="true" inert>
            {glimpse}
          </Place>
        </Place>
      </Place>
    );
  // A picture whose size the server does not say is taken as a banner.
  if ((picture.width ?? wide) / (picture.height ?? 1) >= wide)
    return (
      <Place of="hero" as="section">
        <PicturePlace of="banner" picture={picture} className={s.banner()} />
        <Place of="heroRow">
          {intro}
          {facts}
        </Place>
      </Place>
    );
  return (
    <Place of="hero" as="section">
      <Place of="heroBeside">
        <Place of="heroColumn">
          {intro}
          {facts}
        </Place>
        <PicturePlace of="picture" picture={picture} className={s.picture()} />
      </Place>
    </Place>
  );
}

/**
 * The introduction: the server's `address` over its `name`, the page's h1, its `summary`, and the way in (a
 * `LandingActions`).
 */
export function LandingIntro({
  address,
  name,
  summary,
  children,
}: {
  address?: string | undefined;
  name: string;
  summary?: string | undefined;
  children?: ReactNode;
}) {
  const s = look();
  return (
    <Place of="intro">
      {address !== undefined && (
        <p className={s.address()} dir="ltr">
          {address}
        </p>
      )}
      <Place of="name" as="h1" className={s.name()} dir="auto">
        {name}
      </Place>
      {summary !== undefined && (
        <Place of="summary" as="p" className={s.summary()} dir="auto">
          {summary}
        </Place>
      )}
      {children}
    </Place>
  );
}

/**
 * The way in: the actions side by side, and the `note` on what an account takes under them. With a `label`, a region
 * of the page under that name; `centered`, in the band that asks to join. An action `below` takes a line of its own
 * under the others, as wide as theirs.
 */
export function LandingActions({
  label,
  note,
  centered = false,
  below,
  children,
}: {
  label?: string | undefined;
  note?: string | undefined;
  centered?: boolean;
  below?: ReactNode;
  children?: ReactNode;
}) {
  const s = look();
  const body = (
    <>
      {below !== undefined ? (
        <Place of="actionLines">
          <Place of="actionLine">{children}</Place>
          {below}
        </Place>
      ) : (
        children !== undefined &&
        children !== null &&
        children !== false && <Place of={centered ? "joinActions" : "actions"}>{children}</Place>
      )}
      {note !== undefined &&
        (centered ? (
          <p className={s.note()}>{note}</p>
        ) : (
          <Place of="note" as="p" className={s.note()}>
            {note}
          </Place>
        ))}
    </>
  );
  return label === undefined ? body : <section aria-label={label}>{body}</section>;
}

/** The server's figures, each large over its label, side by side. */
export function LandingFacts({ items }: { items: readonly { figure: string; label: string }[] }) {
  const s = look();
  if (items.length === 0) return null;
  return (
    <Place of="facts">
      {items.map((item) => (
        <div key={item.label}>
          <Place of="fact" as="span" className={s.factFigure()}>
            {item.figure}
          </Place>
          <span className={s.factLabel()}>{item.label}</span>
        </div>
      ))}
    </Place>
  );
}

/** A link of the page, in the links' color, which leads on (`forward`, with an arrow after its words). */
function PageLink({ href, forward = false, children }: { href: string; forward?: boolean; children: ReactNode }) {
  const s = look();
  const previewed = usePreviewedLink();
  return (
    <Link href={href} className={`${s.link()} ${wordPress}`} render={previewed}>
      {children}
      {forward && (
        <>
          {" "}
          <Place of="arrow" as="span" className={s.arrow()} aria-hidden="true">
            →
          </Place>
        </>
      )}
    </Link>
  );
}

/**
 * A section of the tour: its `heading` and its `lines`, with the `link` that leads on from them, beside its scene
 * (the children), which stands for the screen and does nothing; `flip`, the scene on the other side.
 */
export function LandingSection({
  heading,
  lines,
  link,
  flip = false,
  children,
}: {
  heading: string;
  lines: readonly string[];
  link?: { href: string; label: string } | undefined;
  flip?: boolean;
  children: ReactNode;
}) {
  const s = look();
  return (
    <Place of={flip ? "sectionFlipped" : "section"} as="section" data-scene={flip ? "start" : "end"}>
      <Place of={flip ? "wordsFlipped" : "words"}>
        <Place of="heading" as="h2" className={s.heading()}>
          {heading}
        </Place>
        <Place of="lines">
          {lines.map((line) => (
            <Place key={line} of="line" as="p" className={s.line()}>
              {line}
            </Place>
          ))}
        </Place>
        {link !== undefined && (
          <Place of="link">
            <PageLink href={link.href} forward>
              {link.label}
            </PageLink>
          </Place>
        )}
      </Place>
      <Place of="stage" className={s.band()} aria-hidden="true" inert>
        {children}
      </Place>
    </Place>
  );
}

/** The pieces of a scene, one under another, the later ones over the first. */
export function SceneStack({ children }: { children: ReactNode }) {
  return <Place of="stack">{children}</Place>;
}

/** A card of a scene: a screen's part on the page's surface. With a `label`, a caption over what it holds. */
export function SceneCard({ label, children }: { label?: string | undefined; children: ReactNode }) {
  const s = look();
  return (
    <Place of="card" className={s.card()}>
      {label === undefined ? (
        children
      ) : (
        <div>
          <span className={s.label()}>{label}</span>
          {children}
        </div>
      )}
    </Place>
  );
}

/**
 * A smaller card over the one before it, ringed in the stage's tone: at the end, toward the words where the scene
 * stands beside them; `back`, at the start. With a `label`, a caption over what it holds.
 */
export function SceneFloat({
  back = false,
  label,
  children,
}: {
  back?: boolean;
  label?: string | undefined;
  children: ReactNode;
}) {
  const s = look();
  return (
    <Place of={back ? "floatBack" : "float"} className={s.float()} data-float="">
      {label !== undefined && <span className={s.label()}>{label}</span>}
      {children}
    </Place>
  );
}

/** A day on a card's top corner, as a calendar's leaf: the `month`, short, over the `day`. */
export function SceneDate({ month, day }: { month: string; day: string }) {
  const s = look();
  return (
    <Place of="date" as="span" className={s.date()}>
      <Place of="dateMonth" as="span" className={s.dateMonth()}>
        {month}
      </Place>
      <Place of="dateDay" as="span" className={s.dateDay()}>
        {day}
      </Place>
    </Place>
  );
}

/** The head of a card: a muted `label` over its `title`. */
export function SceneHead({ label, title }: { label: string; title: string }) {
  const s = look();
  return (
    <div>
      <span className={s.label()}>{label}</span>
      <h3 className={s.title()}>{title}</h3>
    </div>
  );
}

/** A line of a card: what stands at its start (faces), then muted words. */
export function SceneLine({ start, children }: { start?: ReactNode; children: ReactNode }) {
  return (
    <Place of="row">
      {start}
      <span className={look().muted()}>{children}</span>
    </Place>
  );
}

/** Three reactions rising beside a card, each an emoji on a disc. */
export function SceneBubbles({ emoji }: { emoji: readonly [string, string, string] }) {
  const s = look();
  return (
    <>
      <Place of="bubbleFirst" as="span" className={s.bubble()}>
        {emoji[0]}
      </Place>
      <Place of="bubbleSecond" as="span" className={s.bubble()}>
        {emoji[1]}
      </Place>
      <Place of="bubbleThird" as="span" className={s.bubble()}>
        {emoji[2]}
      </Place>
    </>
  );
}

/** A menu open under the post before it on a card, each item its glyph and its words, one under another. */
export function SceneMenu({ items }: { items: readonly { icon: IconName; label: string }[] }) {
  const s = look();
  return (
    <Place of="menu" className={s.menu()} data-menu="">
      {items.map((item) => (
        <Place key={item.icon} of="menuItem" as="span">
          <Icon name={item.icon} place="action" />
          {item.label}
        </Place>
      ))}
    </Place>
  );
}

/** The server's rules, each under its number, as `numbers` words them. */
export function SceneRules({ rules, numbers }: { rules: readonly string[]; numbers: readonly string[] }) {
  const s = look();
  return (
    <Place of="rules" as="ol">
      {rules.map((rule, i) => (
        <Place key={i} of="rule" as="li" className={s.rule()}>
          <Place of="ruleNumber" as="span" className={s.ruleNumber()}>
            {numbers[i]}
          </Place>
          <span dir="auto">{rule}</span>
        </Place>
      ))}
    </Place>
  );
}

/**
 * Code on a card, in the code's face and small, each line whole where its card has the room: a setting of the
 * server's (`NAME=value`) with its value in the links' color, a command after a muted `$`, and in a line of source its
 * strings in the links' color. Code is never translated, and reads left to right in every language.
 */
export function SceneCode({ code }: { code: string }) {
  const s = look();
  const draw = (line: string): ReactNode => {
    if (line.startsWith(PROMPT))
      return (
        <>
          <span className={s.codeMark()}>$</span> {codeRuns(line.slice(PROMPT.length))}
        </>
      );
    const setting = SETTING.exec(line);
    if (setting !== null)
      return (
        <>
          {setting[1]}
          <span className={s.codeValue()}>{codeRuns(setting[2] ?? "")}</span>
        </>
      );
    // Every second part is a string, in its quotes.
    return line.split(STRING).map((part, i) =>
      i % 2 === 1 ? (
        <span key={i} className={s.codeValue()}>
          {part}
        </span>
      ) : (
        <Fragment key={i}>{codeRuns(part)}</Fragment>
      ),
    );
  };
  return (
    <Place of="code" className={s.code()} dir="ltr" translate="no">
      <CodeLines code={code} draw={draw} />
    </Place>
  );
}

/**
 * The ways to pay toward the server, each under a line: its `name` and its `price` on one line, its `description`
 * under them. With a `label`, a caption over them.
 */
export function ScenePlans({
  label,
  plans,
}: {
  label?: string | undefined;
  plans: readonly { key: string; name: string; description?: string | undefined; price: ReactNode }[];
}) {
  const s = look();
  return (
    <Place of="plans" className={s.card()}>
      {label !== undefined && (
        <Place of="plansLabel" as="span" className={s.label()}>
          {label}
        </Place>
      )}
      {plans.map((plan) => (
        <Place key={plan.key} of="plan" className={s.plan()}>
          <span className={s.planName()} dir="auto">
            {plan.name}
          </span>
          <span>{plan.price}</span>
          {plan.description !== undefined && (
            <Place of="planText" as="p" className={s.planText()} dir="auto">
              {plan.description}
            </Place>
          )}
        </Place>
      ))}
    </Place>
  );
}

/** What starts a line of code that is a command. */
const PROMPT = "$ ";

/** A setting of the server's as its environment names it, up to its equals sign, and its value. */
const SETTING = /^([A-Z][A-Z0-9_]*=)(.*)$/;

/** A string of a line of source, in its quotes. */
const STRING = /("[^"]*")/;

/** A reaction over a face: the server's own emoji as its picture, or an emoji. */
export type SceneReaction = { src: string } | { emoji: string };

/** A made-up person's face, with a reaction over its corner. */
export function SceneFace({
  name,
  src,
  size = "row",
  reaction,
}: {
  name: string;
  src: string;
  size?: "row" | "post";
  reaction?: SceneReaction | undefined;
}) {
  const s = look();
  return (
    <Place of="face" as="span">
      <Avatar name={name} src={src} size={size} decorative />
      {reaction !== undefined &&
        ("src" in reaction ? (
          <PicturePlace of="reactImage" picture={{ src: reaction.src }} className={s.reactImage()} />
        ) : (
          <Place of="reactGlyph" as="span" className={s.reactGlyph()}>
            {reaction.emoji}
          </Place>
        ))}
    </Place>
  );
}

/**
 * The trip of what travels on a road, without end (figureMotion): it rests where it stands; at its `turn` of the
 * `turns` it goes `by` rem along the road, into the place it reaches, and a new one comes where it stood.
 */
function trip(by: number, turn: number, turns: number): Move {
  const { every, wait, travel, fade, pause, ease } = figureMotion;
  const cycle = every * turns;
  const leave = (every * turn + wait) / cycle;
  const reach = leave + travel / cycle;
  const gone = reach + fade / cycle;
  const back = gone + pause / cycle;
  const here = back + fade / cycle;
  const there = `${by}rem`;
  return {
    animate: {
      y: ["0rem", "0rem", there, there, "0rem", "0rem", "0rem"],
      opacity: [1, 1, 1, 0, 0, 1, 1],
    },
    transition: {
      duration: cycle / 1000,
      times: [0, leave, reach, gone, back, here, 1],
      ease: ["linear", curve(ease), "linear", "linear", "linear", "linear"],
      repeat: Infinity,
    },
  };
}

// How far along its road each post goes, in rem: the one sent out down to the place it reaches, the answer up into
// this one. The follow stands where neither passes.
const trips = { sent: 7.5, answered: -5 };

/**
 * The figure of the fediverse: this server's place (its `name`, its people, the last of whom shows with room, and a
 * post that keeps to the neighbors), the roads that leave it, with what travels on them (a post `sent` out, one
 * `answered` back, and a `follow` from someone elsewhere to someone here), and the other places they lead to, each
 * with its people.
 */
export function FediverseFigure({
  name,
  crowd,
  neighbors,
  sent,
  answered,
  follow,
  others,
}: {
  name: string;
  /** The faces of the people here (`SceneFace`s at a post's size). */
  crowd: readonly ReactNode[];
  neighbors: { label: string; face: ReactNode; text: string };
  sent: { face: ReactNode; text: string };
  answered: { face: ReactNode; text: string };
  follow: { from: ReactNode; to: ReactNode };
  others: readonly { name: string; faces: readonly ReactNode[] }[];
}) {
  const s = look();
  const still = useMotionReduced();
  return (
    <Place of="figure">
      <Place of="place" className={s.place()}>
        <Place of="placeName" className={s.placeName()}>
          <Icon name="home" place="action" />
          <Place of="placeDomain" as="span" dir="ltr">
            {name}
          </Place>
        </Place>
        <Place of="crowd">
          {crowd.map((face, i) =>
            i === crowd.length - 1 && crowd.length > 1 ? (
              <Place key={i} of="crowdWide" as="span">
                {face}
              </Place>
            ) : (
              <Fragment key={i}>{face}</Fragment>
            ),
          )}
        </Place>
        <Place of="neighbors" className={s.neighbors()}>
          <Place of="neighborsHead" as="span" className={s.neighborsHead()}>
            <Icon name="local" place="caption" />
            {neighbors.label}
          </Place>
          <Place of="row" as="span">
            {neighbors.face}
            {neighbors.text}
          </Place>
        </Place>
      </Place>
      <Place of="roads">
        <Place of="road" as="span" className={s.road()} />
        <Place of="road" as="span" className={s.road()} />
        <Place of="road" as="span" className={s.road()} />
        <LazyMotion features={domAnimation} strict>
          <MovingPlace of="sent" move={still ? undefined : trip(trips.sent, 0, 2)} className={s.travelling()}>
            {sent.face}
            <Place of="travelling" as="span">
              {sent.text}
            </Place>
          </MovingPlace>
          <MovingPlace of="follow" move={undefined} className={s.follow()}>
            {follow.from}
            <Icon name="follow" place="action" />
            {follow.to}
          </MovingPlace>
          <MovingPlace of="answered" move={still ? undefined : trip(trips.answered, 1, 2)} className={s.travelling()}>
            {answered.face}
            <Place of="travelling" as="span">
              {answered.text}
            </Place>
          </MovingPlace>
        </LazyMotion>
      </Place>
      <Place of="others">
        {others.map((other) => (
          <Place key={other.name} of="other" className={s.other()}>
            <span>{other.name}</span>
            <Faces>{other.faces}</Faces>
          </Place>
        ))}
      </Place>
    </Place>
  );
}

/**
 * The app on a phone, and a notification coming in (`toast`: a face, its `title` and its `text`): on a phone the
 * notification over the first of the `posts`; from `tablet`, the posts on a phone's screen over the app's bar of
 * places, the notification across its top.
 */
export function ScenePhone({
  posts,
  toast,
}: {
  posts: readonly ReactNode[];
  toast: { face: ReactNode; title: string; text: string };
}) {
  const s = look();
  return (
    <Place of="phone">
      <Place of="phoneScreen" className={s.phoneScreen()}>
        <Place of="phoneFeed">
          {posts.map((post, i) => (
            <Place key={i} of={i === 0 ? "phonePost" : "phonePostMore"}>
              {post}
            </Place>
          ))}
        </Place>
        <Place of="phoneTabs" className={s.phoneTabs()}>
          <span className={s.phoneTab()}>
            <Icon name="home" place="navigation" on />
          </span>
          <Icon name="notifications" place="navigation" />
          <Icon name="search" place="navigation" />
          <Icon name="profile" place="navigation" />
        </Place>
      </Place>
      <Place of="toast" className={s.toast()}>
        {toast.face}
        <span>
          <Place of="toastTitle" as="span" className={s.toastTitle()}>
            {toast.title}
          </Place>
          {toast.text}
        </span>
      </Place>
    </Place>
  );
}

/**
 * What else a member can do here, under `heading`: a tile each, a sample of its screen in miniature, which shows and
 * does nothing, over its name and its sentence.
 */
export function LandingTiles({
  heading,
  items,
}: {
  heading: string;
  items: readonly { key: string; name: string; text: string; sample: ReactNode }[];
}) {
  const s = look();
  if (items.length === 0) return null;
  return (
    <Place of="more" as="section">
      <Place of="heading" as="h2" className={s.heading()}>
        {heading}
      </Place>
      <Place of="tiles" as="ul">
        {items.map((item) => (
          <Place key={item.key} of={items.length === 4 ? "tileOfFour" : "tile"} as="li" className={s.tile()}>
            <Place of="tileSample" className={s.tileSample()} aria-hidden="true" inert>
              {item.sample}
            </Place>
            <Place of="tileWords">
              <h3 className={s.tileName()}>{item.name}</h3>
              <Place of="tileText" as="p" className={s.tileText()}>
                {item.text}
              </Place>
            </Place>
          </Place>
        ))}
      </Place>
    </Place>
  );
}

/**
 * The band that asks to join, at the page's end: its `heading` and its `text`, the way in (a `LandingActions`), and
 * the places a visitor may `look` at first, under their label.
 */
export function LandingJoin({
  heading,
  text,
  look: places,
  children,
}: {
  heading?: string | undefined;
  text?: string | undefined;
  look?: { label: string; links: readonly { href: string; label: string }[] } | undefined;
  children?: ReactNode;
}) {
  const s = look();
  return (
    <Place of="join" as="section" className={s.join()}>
      {heading !== undefined && (
        <Place of="joinHeading" as="h2" className={s.joinHeading()} dir="auto">
          {heading}
        </Place>
      )}
      {text !== undefined && (
        <Place of="joinText" as="p" className={s.joinText()}>
          {text}
        </Place>
      )}
      {children}
      {places !== undefined && places.links.length > 0 && (
        <Place of="look" as="nav" aria-label={places.label}>
          <span className={s.muted()}>{places.label}</span>
          <Place of="lookLinks" as="span">
            {places.links.map((link) => (
              <PageLink key={link.href} href={link.href}>
                {link.label}
              </PageLink>
            ))}
          </Place>
        </Place>
      )}
    </Place>
  );
}

/** The footer: links to the server's documents, its source code and its status page, under a name for assistive technology. */
export function LandingFooter({ label, links }: { label: string; links: readonly { href: string; label: string }[] }) {
  const s = look();
  if (links.length === 0) return null;
  return (
    <Place of="footer" as="footer" className={s.footer()}>
      <nav aria-label={label}>
        <Place of="footerList" as="ul">
          {links.map((link) => (
            <Place key={link.href} of="footerItem" as="li">
              <Place of="footerLink" as="a" className={s.footerLink()} href={link.href}>
                {link.label}
              </Place>
            </Place>
          ))}
        </Place>
      </nav>
    </Place>
  );
}
