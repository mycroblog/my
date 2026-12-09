// SPDX-License-Identifier: AGPL-3.0-only

// The design of a server's landing page at / (#4007), as a prototype in a story: the page a visitor deciding whether
// to join sees. A bar that keeps the server's mark and joining in reach; a hero built around the server's own picture
// (a wide one spans the page as its banner, another stands beside the introduction, and without one a scene of the
// place stands there); then a tour in the order of the visitor's story, each section a few words beside a scene: the
// app's own parts, at their own size, on cards over a raised stage, drawing made-up people and posts, never the
// members'. What the operator published (rules, plans, the meter, the contact) is the server's own.

import {
  AccountLine,
  Post,
  type PostAccount,
  type PostStatus,
} from "@my/app-components";
import { useInstance, useInstanceCounts, useSupporterPlans, type Instance } from "@my/app-data";
import { FundingMeterView } from "@my/app-features";
import {
  AnswerChoice,
  Avatar,
  Faces,
  Icon,
  LinkButton,
  Money,
  ParticipantGrid,
  ParticipantTile,
  PlaceLine,
  PlaceList,
  RoomTitle,
  ServerMark,
  useLocale,
} from "@my/design-system";
import { fakeHost } from "@my/e2e/fake";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { VisitorPart, type Fake } from "./app.samples";
import { useStrings } from "./locale";
import { accountOffer, landingFeatures } from "./shell/landing";
import { useLandingSamples } from "./shell/landing-samples";
import { pageServer, wordmark } from "./shell/pages";
import { signInPath, signUpPath } from "./sign-in";

const css = `
.lp { box-sizing: border-box; min-height: 100dvh; background: var(--color-surface); color: var(--color-text);
  font-family: var(--font-sans); font-size: var(--text-body); line-height: var(--text-body--line-height); }
.lp *, .lp *::before, .lp *::after { box-sizing: border-box; }
:where(.lp) :where(h1, h2, h3, p, ol) { margin: 0; }
.lp-wrap { max-width: 70rem; margin-inline: auto; padding-inline: 1.25rem; }
.lp-muted { color: var(--color-muted-text); }

/* The bar: the server's mark, and the ways in, in reach down the whole page. */
.lp-bar { position: sticky; top: 0; z-index: 10;
  background: color-mix(in srgb, var(--color-surface) 86%, transparent); backdrop-filter: blur(14px); }
.lp-bar .lp-wrap { display: flex; align-items: center; justify-content: space-between; gap: 1rem; height: 3.75rem; }
.lp-bar-mark { min-width: 0; overflow: hidden; }
.lp-bar-actions { display: flex; gap: 0.5rem; flex: none; }

/* The hero. */
.lp-hero { padding-block: 0.5rem 2rem; }
.lp-banner { display: block; width: 100%; height: auto; border-radius: 1.25rem; background: var(--color-surface-raised); }
.lp-hero-row { display: grid; gap: 2rem; margin-top: 1.75rem; }
.lp-eyebrow { font-weight: 600; color: var(--color-muted-text); }
.lp-name { font-size: var(--text-tagline); line-height: 1.15; font-weight: 800; letter-spacing: -0.02em;
  margin-top: 0.25rem; overflow-wrap: anywhere; text-wrap: balance; }
.lp-summary { font-size: 1.0625rem; line-height: 1.65; max-width: 36rem; margin-top: 0.75rem; text-wrap: pretty; }
.lp-actions { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 1.5rem; align-items: center; }
.lp-note { color: var(--color-muted-text); font-size: var(--text-caption); margin-top: 0.625rem; text-wrap: balance; }
.lp-facts { display: flex; flex-wrap: wrap; gap: 1.25rem 2.5rem; align-items: end; }
.lp-fact b { display: block; font-size: var(--text-headline); line-height: 1.2; font-weight: 700; }
.lp-fact span { color: var(--color-muted-text); font-size: var(--text-caption); }
/* Without a picture of the server's own: the introduction on a raised band, beside a glimpse of the place. */
.lp-plain { background: var(--color-surface-raised); border-radius: 1.5rem; padding: 2rem 1.25rem; display: grid;
  gap: 2rem; overflow: hidden; }
.lp-plain .lp-hero-row, .lp-beside .lp-hero-row { margin-top: 0; }
.lp-glimpse { justify-self: center; }
/* A picture that is not wide stands beside the introduction, in its own shape. */
.lp-beside { display: grid; gap: 2rem; margin-top: 1rem; align-items: center; }
.lp-pic { display: block; width: 100%; height: auto; border-radius: 1.25rem; }

/* A section of the tour: its words beside its scene. */
.lp-sec { padding-block: 2.25rem; display: grid; gap: 1.5rem; align-items: center; }
.lp-words h2 { font-size: var(--text-headline); line-height: 1.25; font-weight: 800; letter-spacing: -0.01em;
  text-wrap: balance; }
.lp-lines { margin-top: 0.75rem; display: grid; gap: 0.375rem; max-width: 30rem; }
.lp-lines p { font-size: 1rem; line-height: 1.65; color: var(--color-muted-text); text-wrap: pretty; }
.lp-link { display: inline-block; margin-top: 1.125rem; font-weight: 600; color: var(--color-accent-text);
  text-decoration: none; }
.lp-stage { position: relative; background: var(--color-surface-raised); border-radius: 1.5rem;
  padding: 1.75rem 1rem; display: grid; place-items: center; }
.lp-card { position: relative; width: 100%; background: var(--color-surface); border-radius: 0.875rem;
  box-shadow: var(--shadow-overlay); padding: 1rem; display: grid; gap: 1rem; align-content: start; }
/* A card over another: a ring of the stage's tone keeps the two apart, in dark too, where a shadow does not show. */
.lp-float { position: relative; z-index: 1; margin-top: -0.75rem; margin-inline: auto 0; width: min(90%, 17.5rem);
  background: var(--color-surface); border-radius: 0.875rem; padding: 0.75rem;
  box-shadow: 0 0 0 0.1875rem var(--color-surface-raised), var(--shadow-overlay); }
.lp-float-back { margin-inline: 0 auto; }
.lp-stack { position: relative; width: min(100%, 23rem); display: grid; }
.lp-label { font-size: var(--text-caption); color: var(--color-muted-text); }
.lp-title { font-size: var(--text-title); line-height: 1.35; font-weight: 700; }
.lp-row { display: flex; align-items: center; gap: 0.5rem; }
.lp-datetile { position: absolute; z-index: 2; top: -0.875rem; inset-inline-end: 1rem; width: 3.5rem;
  background: var(--color-surface); border-radius: 0.75rem; box-shadow: var(--shadow-overlay); text-align: center;
  overflow: hidden; }
.lp-datetile i { display: block; font-style: normal; font-size: 0.6875rem; font-weight: 700; letter-spacing: 0.06em;
  background: var(--color-accent); color: var(--color-on-accent); padding-block: 0.125rem; }
.lp-datetile b { display: block; font-size: 1.375rem; line-height: 1.5; font-weight: 800; }
/* Reactions rising beside a room: on a phone over its top edge, with room beside it up its side. */
.lp-bubble { position: absolute; z-index: 2; background: var(--color-surface); border-radius: 999px;
  box-shadow: 0 0 0 0.1875rem var(--color-surface-raised), var(--shadow-overlay); font-size: 1.125rem;
  line-height: 1; padding: 0.4375rem; top: -1.125rem; }
.lp-b1 { inset-inline-end: 1rem; }
.lp-b2 { inset-inline-end: 3.5rem; top: -1.5rem; }
.lp-b3 { inset-inline-end: 6rem; top: -0.875rem; }
.lp-menu { position: relative; z-index: 1; margin-top: -0.75rem; margin-inline: 0 auto; background: var(--color-surface);
  border-radius: 0.75rem; box-shadow: 0 0 0 0.1875rem var(--color-surface-raised), var(--shadow-overlay);
  padding: 0.375rem; display: flex; font-weight: 600; }
.lp-menu + .lp-float { margin-top: 0.5rem; }
.lp-float + .lp-float { margin-top: 0.5rem; }
.lp-menu span { display: flex; align-items: center; gap: 0.5rem; padding: 0.375rem 0.75rem 0.375rem 0.5rem; }
.lp-rules { padding: 0; list-style: none; display: grid; gap: 0.875rem; counter-reset: r; }
.lp-rules li { display: grid; grid-template-columns: 1.75rem minmax(0, 1fr); gap: 0.625rem; align-items: start;
  font-size: 0.9375rem; line-height: 1.5; padding-top: 0.125rem; }
.lp-rules li::before { counter-increment: r; content: counter(r); display: grid; place-items: center;
  width: 1.75rem; height: 1.75rem; border-radius: 999px; background: var(--color-surface-raised);
  font-weight: 700; font-size: var(--text-caption); margin-top: -0.125rem; }
.lp-plans { margin-top: 0.75rem; gap: 0; padding-block: 0.25rem; }
.lp-plan { display: flex; align-items: center; justify-content: space-between; gap: 1rem; padding-block: 0.875rem; }
.lp-plan + .lp-plan { box-shadow: 0 -1px 0 var(--color-surface-raised); }
.lp-plan b { font-size: 1rem; }
.lp-plan p { color: var(--color-muted-text); font-size: var(--text-caption); margin-top: 0.125rem; }
.lp-plan > :last-child { flex: none; }

/* The fediverse: this server's place and its people, the roads, and the other places. */
.lp-fedi { width: min(100%, 25rem); display: grid; }
.lp-place { position: relative; z-index: 1; background: var(--color-surface); border-radius: 1.25rem;
  box-shadow: var(--shadow-overlay); padding: 1rem; display: grid; gap: 0.875rem; }
.lp-place-name { font-weight: 700; font-size: 1rem; display: flex; align-items: center; gap: 0.5rem; min-width: 0; }
.lp-place-name span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.lp-crowd { display: flex; justify-content: space-between; max-width: 20rem; padding-top: 0.5rem; }
.lp-wide { display: none; }
.lp-who { position: relative; display: inline-flex; }
.lp-who img.lp-react { position: absolute; top: -0.625rem; inset-inline-end: -0.5rem; width: 1.375rem;
  height: 1.375rem; border-radius: 0.375rem; box-shadow: 0 0 0 2px var(--color-surface); }
.lp-who span.lp-react { position: absolute; top: -0.75rem; inset-inline-end: -0.625rem; font-size: 1.125rem;
  line-height: 1; }
.lp-neighbors { background: var(--color-surface-raised); border-radius: 0.75rem; padding: 0.625rem 0.75rem;
  display: grid; gap: 0.375rem; }
.lp-neighbors b { display: flex; align-items: center; gap: 0.375rem; font-size: var(--text-caption);
  font-weight: 600; color: var(--color-muted-text); }
.lp-roads { position: relative; height: 12.5rem; margin-block: -0.5rem; display: grid;
  grid-template-columns: repeat(3, 1fr); }
.lp-roads i { justify-self: center; width: 1rem;
  background: color-mix(in srgb, var(--color-muted-text) 30%, var(--color-surface-raised))
  repeating-linear-gradient(to bottom, var(--color-surface-raised) 0 0.5rem, transparent 0.5rem 1.125rem)
  center / 0.125rem 100% no-repeat; }
.lp-road-item { position: absolute; background: var(--color-surface); border-radius: 0.875rem;
  box-shadow: var(--shadow-overlay); padding: 0.5rem 0.75rem 0.5rem 0.5rem; display: flex; gap: 0.5rem;
  align-items: center; font-size: 0.875rem; line-height: 1.35; white-space: nowrap; }
.lp-road-item.lp-pill { padding: 0.375rem 0.5rem; gap: 0.375rem; border-radius: 999px; }
.lp-others { position: relative; z-index: 1; display: grid; grid-template-columns: repeat(3, 1fr); gap: 0.5rem; }
.lp-other { background: var(--color-surface-raised-hover); border-radius: 1rem; padding: 0.75rem 0.5rem;
  display: grid; gap: 0.5rem; justify-items: center; font-weight: 600; font-size: 0.8125rem; }

/* The phone: on a phone, the notification over the posts; with room, the app at home on a phone's screen. */
.lp-phone { position: relative; width: min(100%, 23rem); display: grid; gap: 0.75rem; }
.lp-phone-screen { background: var(--color-surface); border-radius: 0.875rem; box-shadow: var(--shadow-overlay);
  overflow: hidden; }
.lp-phone-feed { padding: 1rem; display: grid; gap: 1rem; }
.lp-phone-feed > :nth-child(n + 2), .lp-phone-tabs { display: none; }
.lp-phone-tabs { justify-content: space-around; padding: 0.625rem 0.5rem 0.875rem; box-shadow: var(--shadow-bar);
  color: var(--color-muted-text); }
.lp-phone-tabs .on { color: var(--color-text); }
.lp-toast { order: -1; background: var(--color-surface); border-radius: 1rem;
  box-shadow: 0 0 0 0.1875rem var(--color-surface-raised), var(--shadow-overlay); padding: 0.625rem 0.75rem;
  display: grid; grid-template-columns: auto minmax(0, 1fr); gap: 0.625rem; align-items: center;
  font-size: 0.8125rem; line-height: 1.35; }
.lp-toast b { display: block; }

/* More of what a member can do here. */
.lp-more { padding-block: 2.25rem; display: grid; gap: 1.5rem; }
.lp-more h2 { font-size: var(--text-headline); line-height: 1.25; font-weight: 800; letter-spacing: -0.01em; }
.lp-tiles { display: flex; flex-wrap: wrap; gap: 1rem; }
.lp-tiles:has(> :nth-child(4):last-child) .lp-tile { flex-basis: 40%; }
.lp-tile { flex: 1 1 19rem; min-width: min(100%, 15rem); background: var(--color-surface-raised);
  border-radius: 1.25rem; padding: 1rem; display: grid; grid-template-rows: 1fr auto; gap: 1rem; }
.lp-tile-sample { background: var(--color-surface); border-radius: 0.75rem; box-shadow: var(--shadow-overlay);
  padding: 0.75rem; zoom: 0.9; align-self: center; justify-self: center; width: min(100%, 24rem); }
.lp-tile-words { min-height: 4.25rem; }
.lp-tile h3 { font-size: 1rem; font-weight: 700; }
.lp-tile p { color: var(--color-muted-text); margin-top: 0.125rem; }

/* Joining, at the end. */
.lp-join { margin-block: 2.25rem 2rem; background: var(--color-surface-raised); border-radius: 1.5rem;
  padding: 3rem 1.25rem; display: grid; justify-items: center; text-align: center; gap: 0.75rem; }
.lp-join h2 { font-size: var(--text-tagline); line-height: 1.2; font-weight: 800; letter-spacing: -0.02em;
  text-wrap: balance; }
.lp-join p { font-size: 1rem; color: var(--color-muted-text); max-width: 30rem; }
.lp-join .lp-actions { margin-top: 0.75rem; justify-content: center; }
.lp-join .lp-note { font-size: var(--text-caption); margin-top: 0; }
.lp-look { margin-top: 1rem; display: grid; gap: 0.25rem; justify-items: center; }
.lp-look > span:last-child { display: flex; flex-wrap: wrap; gap: 0.25rem 1.25rem; justify-content: center; }
.lp-look a { color: var(--color-accent-text); font-weight: 600; text-decoration: none; }
.lp-footer { padding-block: 1.5rem 2.5rem; font-size: var(--text-caption); color: var(--color-muted-text);
  display: flex; gap: 1.25rem; flex-wrap: wrap; justify-content: center; }

@media (min-width: 40rem) {
  .lp-wrap { padding-inline: 2rem; }
  .lp-name { font-size: 2.75rem; }
  .lp-summary { font-size: 1.125rem; }
  .lp-plain { padding: 3rem 2.5rem; }
  .lp-join { padding: 4.5rem 2rem; }
  .lp-join h2 { font-size: 2.25rem; }
  .lp-wide { display: inline-flex; }
  .lp-tile { grid-template-rows: minmax(13.5rem, 1fr) auto; }
  .lp-look { display: flex; flex-wrap: wrap; gap: 0.25rem 1.25rem; justify-content: center; }
  /* The app at home on a phone's screen. */
  .lp-phone { width: 15.5rem; display: block; border-radius: 2.25rem; padding: 0.5rem;
    background: var(--color-surface-raised-pressed); box-shadow: var(--shadow-overlay); }
  .lp-phone-screen { border-radius: 1.75rem; box-shadow: none; height: 27rem; display: grid;
    grid-template-rows: minmax(0, 1fr) auto; }
  .lp-phone-feed { zoom: 0.82; padding: 6.25rem 0.875rem 0; align-content: start; overflow: hidden; }
  .lp-phone-feed > :nth-child(n + 2) { display: block; }
  .lp-phone-tabs { display: flex; }
  .lp-toast { position: absolute; z-index: 2; top: 1.25rem; inset-inline: -1.5rem; box-shadow: var(--shadow-overlay); }
}
/* From here the words stand beside their scene, the scene on the other side each time. */
@media (min-width: 48rem) {
  .lp-beside { grid-template-columns: minmax(0, 6fr) minmax(0, 5fr); gap: 2.5rem; }
  .lp-sec { grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); gap: 2rem; padding-block: 2.5rem; }
  .lp-sec.lp-flip { grid-template-columns: minmax(0, 7fr) minmax(0, 5fr); }
  .lp-sec.lp-flip .lp-words { order: 2; }
  .lp-stage { padding: 2.25rem 1.25rem; min-height: 27rem; }
  .lp-sec .lp-float { margin-inline: -2rem auto; }
  .lp-sec.lp-flip .lp-float { margin-inline: auto -2rem; }
}
@media (min-width: 60rem) {
  .lp-hero { padding-block: 0.5rem 3rem; }
  .lp-hero-row { grid-template-columns: minmax(0, 1fr) auto; align-items: end; gap: 4rem; }
  .lp-plain, .lp-beside { grid-template-columns: minmax(0, 6fr) minmax(0, 5fr); align-items: center; gap: 3.5rem; }
  .lp-plain .lp-hero-row, .lp-beside .lp-hero-row { grid-template-columns: minmax(0, 1fr); gap: 2rem; }
  .lp-sec { grid-template-columns: minmax(0, 5fr) minmax(0, 6fr); gap: 5rem; padding-block: 3rem; }
  .lp-sec.lp-flip { grid-template-columns: minmax(0, 6fr) minmax(0, 5fr); }
  .lp-words h2, .lp-more h2 { font-size: 2rem; line-height: 1.2; }
  .lp-lines { max-width: 27rem; }
  .lp-lines p { font-size: 1.0625rem; }
  .lp-stage { padding: 3rem 2rem; min-height: 29rem; }
  .lp-sec .lp-float { margin-inline: -7rem auto; }
  .lp-sec.lp-flip .lp-float { margin-inline: auto -7rem; }
  .lp-bubble { top: auto; }
  .lp-b1 { top: 3.25rem; inset-inline-end: -3rem; }
  .lp-b2 { top: 6.5rem; inset-inline-end: -3.75rem; }
  .lp-b3 { top: 0.25rem; inset-inline-end: -3.5rem; }
  .lp-menu { position: absolute; z-index: 2; margin: 0; display: grid; inset-inline-end: -3rem; top: -1.25rem; }
  .lp-menu + .lp-float { margin-top: -0.75rem; }
  .lp-rules { padding-inline-end: 4.5rem; }
  .lp-more { padding-block: 3rem; }
}
`;

type RGB = readonly [number, number, number];
const hex = (c: RGB) => `#${c.map((v) => v.toString(16).padStart(2, "0")).join("")}`;
const pale = (c: RGB): RGB => [
  Math.round(c[0] + (255 - c[0]) * 0.6),
  Math.round(c[1] + (255 - c[1]) * 0.6),
  Math.round(c[2] + (255 - c[2]) * 0.6),
];
const svgURL = (body: string, w: number, h: number) =>
  `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}">${body}</svg>`)}`;

/** A made-up person's portrait: a figure in white on a gradient of their colour. */
const portrait = (c: RGB) =>
  svgURL(
    `<defs><linearGradient id="g" x2="0" y2="1"><stop offset="0" stop-color="${hex(pale(c))}"/><stop offset="1" stop-color="${hex(c)}"/></linearGradient></defs><rect width="256" height="256" fill="url(#g)"/><circle cx="128" cy="104" r="52" fill="#fff"/><circle cx="128" cy="250" r="96" fill="#fff"/>`,
    256,
    256,
  );

/** A ridge at dawn: a sky, a sun, three ridges darkening toward the front. */
const dawn = (() => {
  const wave = (y: number, a: number, period: number, phase: number, color: string) => {
    const pts: string[] = [];
    for (let x = 0; x <= 640; x += 8)
      pts.push(`${x} ${(y + a * Math.sin((2 * Math.PI * x) / period + phase)).toFixed(1)}`);
    return `<path d="M${pts.join(" L")} V400 H0Z" fill="${color}"/>`;
  };
  return svgURL(
    `<defs><linearGradient id="g" x2="0" y2="1"><stop offset="0" stop-color="#f6c7a1"/><stop offset="1" stop-color="#fbe6cf"/></linearGradient></defs><rect width="640" height="400" fill="url(#g)"/><circle cx="448" cy="150" r="48" fill="#fff4e0"/>${wave(230, 34, 420, 0.6, "#c98f7b")}${wave(290, 22, 300, 2.1, "#9a6a63")}${wave(345, 14, 520, 4, "#5d4448")}`,
    640,
    400,
  );
})();

/** The sample server's own emoji: a sparkle. */
const sparkle = svgURL(
  `<defs><linearGradient id="g" x2="0" y2="1"><stop offset="0" stop-color="#7a5cff"/><stop offset="1" stop-color="#4cc38a"/></linearGradient></defs><rect width="64" height="64" rx="12" fill="url(#g)"/><circle cx="32" cy="32" r="14" fill="#ffd34d"/><circle cx="50" cy="14" r="5" fill="#ffecaa"/><circle cx="14" cy="50" r="4" fill="#ffecaa"/>`,
  64,
  64,
);

const colours: Record<string, RGB> = {
  hana: [214, 92, 120],
  marco: [64, 120, 200],
  yuki: [90, 170, 210],
  sam: [230, 150, 60],
  layla: [120, 90, 190],
  ren: [70, 160, 110],
  mio: [240, 130, 90],
  far1: [52, 140, 140],
  far2: [160, 120, 70],
  far3: [110, 130, 170],
  far4: [180, 100, 150],
};
const face = (who: string) => portrait(colours[who] ?? [150, 150, 150]);

function person(username: string, name: string, domain: string): PostAccount {
  return {
    id: `sample-${username}`,
    username,
    acct: username,
    domain,
    display_name: name,
    emojis: [],
    avatar: { small: { url: face(username) } },
  };
}

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

function post(id: string, account: PostAccount, text: string, ago: number, more: Partial<PostStatus> = {}): PostStatus {
  return {
    id: `sample-${id}`,
    account,
    content: `<p>${text}</p>`,
    spoiler_text: "",
    visibility: "public",
    language: "en",
    created_at: new Date(Date.now() - ago).toISOString(),
    media_attachments: [],
    mentions: [],
    emojis: [],
    replies_count: 0,
    boosts_count: 0,
    favourites_count: 0,
    reactions: [],
    ...more,
  };
}

function usePeople(domain: string) {
  return {
    hana: person("hana", "Hana", domain),
    marco: person("marco", "Marco", domain),
    yuki: person("yuki", "Yuki", domain),
    sam: person("sam", "Sam", domain),
    layla: person("layla", "Layla", domain),
    ren: person("ren", "Ren", domain),
    mio: person("mio", "Mio", domain),
  };
}

/** The scene's parts stand for the screen, and do nothing. */
function Scene({ children }: { children: ReactNode }) {
  return (
    <div className="lp-stage" aria-hidden="true" inert>
      {children}
    </div>
  );
}

function Words({ heading, lines, link }: { heading: string; lines: readonly string[]; link?: string | undefined }) {
  return (
    <div className="lp-words">
      <h2>{heading}</h2>
      <div className="lp-lines">
        {lines.map((line) => (
          <p key={line}>{line}</p>
        ))}
      </div>
      {link !== undefined && (
        <a className="lp-link" href="#">
          {link} →
        </a>
      )}
    </div>
  );
}

/** A made-up person's face at a row's size, with a reaction over it. */
function Who({ who, react, size = "row" }: { who: string; react?: ReactNode; size?: "row" | "post" }) {
  return (
    <span className="lp-who">
      <Avatar name={who} src={face(who)} size={size} decorative />
      {react}
    </span>
  );
}

/** Posts: a photo with the server's own emoji under it, and a reply coming in. */
function TalkScene({ domain }: { domain: string }) {
  const p = usePeople(domain);
  const ridge = post("ridge", p.yuki, "The ridge this morning. Worth getting up at three for.", 25 * minute, {
    media_attachments: [
      {
        id: "m1",
        type: "image",
        url: dawn,
        preview_url: dawn,
        description: "A ridge at dawn",
        meta: { width: 640, height: 400 },
      },
    ],
    replies_count: 4,
    boosts_count: 2,
    favourites_count: 11,
    reactions: [
      {
        name: "sparkle",
        shortcode: "sparkle",
        emoji: { shortcode: "sparkle", url: sparkle, static_url: sparkle },
        count: 6,
      },
      { name: "🎉", count: 3 },
    ],
  });
  const reply = post("reply", p.sam, "That light! Which trail is this?", 12 * minute);
  return (
    <Scene>
      <div className="lp-stack">
        <div className="lp-card">
          <Post status={ridge} />
        </div>
        <div className="lp-float">
          <Post status={reply} review />
        </div>
      </div>
    </Scene>
  );
}

/** A voice room: who speaks, who listens, and the way in. */
function VoiceScene() {
  return (
    <Scene>
      <div className="lp-stack">
        <div className="lp-card">
          <RoomTitle icon="📻" name="Saturday night radio" count={{ shown: "7", label: "7 in the room" }} />
          <ParticipantGrid label="Speakers" size="stage">
            <ParticipantTile name="Hana" src={face("hana")} size="stage" role="Host" speaking="Speaking" />
            <ParticipantTile name="Sam" src={face("sam")} size="stage" />
            <ParticipantTile name="Layla" src={face("layla")} size="stage" />
          </ParticipantGrid>
          <ParticipantGrid label="Listeners" size="listener">
            <ParticipantTile name="Marco" src={face("marco")} size="listener" hand="Hand raised" />
            <ParticipantTile name="Ren" src={face("ren")} size="listener" />
            <ParticipantTile name="Mio" src={face("mio")} size="listener" />
            <ParticipantTile name="Yuki" src={face("yuki")} size="listener" />
          </ParticipantGrid>
          <LinkButton href="#" kind="primary">
            Join
          </LinkButton>
        </div>
        <span className="lp-bubble lp-b1">👏</span>
        <span className="lp-bubble lp-b2">😂</span>
        <span className="lp-bubble lp-b3">🎉</span>
      </div>
    </Scene>
  );
}

/** An event: when and where, the answer, who goes, and a word on its board. */
function EventScene({ domain }: { domain: string }) {
  const p = usePeople(domain);
  const { locale } = useLocale();
  const when = new Date(Date.now() + 3 * day);
  const month = new Intl.DateTimeFormat(locale, { month: "short" }).format(when);
  const date = new Intl.DateTimeFormat(locale, { weekday: "short", month: "short", day: "numeric" }).format(when);
  const board = post("board", p.mio, "I'll bring a thermos of chai for everyone.", 3 * hour);
  return (
    <Scene>
      <div className="lp-stack">
        <div className="lp-card">
          <span className="lp-datetile">
            <i>{month.toUpperCase()}</i>
            <b>{when.getDate()}</b>
          </span>
          <div>
            <span className="lp-label">{date} · 9:00 – 11:00 AM</span>
            <h3 className="lp-title">Morning walk by the river</h3>
          </div>
          <PlaceList label="Where">
            <PlaceLine kind="physical" label="In person" name="Riverside park, east gate" />
            <PlaceLine kind="voice" label="Voice chat room" note="Opens when the event starts" />
          </PlaceList>
          <AnswerChoice
            label="Your answer"
            names={{ yes: "Going", maybe: "Maybe", no: "Not going" }}
            value="yes"
            onChange={() => undefined}
          />
          <div className="lp-row">
            <Faces>
              {[p.ren, p.hana, p.sam, p.mio].map((a) => (
                <Avatar key={a.id} name={a.display_name} src={a.avatar?.small.url} size="row" decorative />
              ))}
            </Faces>
            <span className="lp-muted">12 going</span>
          </div>
        </div>
        <div className="lp-float">
          <Post status={board} review />
        </div>
      </div>
    </Scene>
  );
}

/** The fediverse: this server's place and its people, the roads, and the places they lead to. */
function FediScene({ instance }: { instance: Instance }) {
  const emoji = <img className="lp-react" src={sparkle} alt="" />;
  return (
    <Scene>
      <div className="lp-fedi">
        <div className="lp-place">
          <div className="lp-place-name">
            <Icon name="home" place="action" />
            <span>{instance.domain}</span>
          </div>
          <div className="lp-crowd">
            <Who who="hana" size="post" />
            <Who who="yuki" size="post" react={emoji} />
            <Who who="sam" size="post" />
            <Who who="layla" size="post" react={<span className="lp-react">🎉</span>} />
            <Who who="ren" size="post" />
            <span className="lp-wide">
              <Who who="mio" size="post" />
            </span>
          </div>
          <div className="lp-neighbors">
            <b>
              <Icon name="local" place="caption" />
              Neighbors
            </b>
            <span className="lp-row">
              <Who who="hana" />
              The meetup starts at ten.
            </span>
          </div>
        </div>
        <div className="lp-roads">
          <i />
          <i />
          <i />
          <span className="lp-road-item" style={{ top: "1.75rem", insetInlineStart: "0" }}>
            <Who who="sam" />
            Which loaf should I bake?
          </span>
          <span className="lp-road-item" style={{ top: "5.25rem", insetInlineEnd: "0" }}>
            <Who who="far2" />
            Rye. Always rye.
          </span>
          <span className="lp-road-item lp-pill" style={{ bottom: "1.5rem", insetInlineStart: "18%" }}>
            <Who who="far3" />
            <Icon name="follow" place="action" />
            <Who who="yuki" />
          </span>
        </div>
        <div className="lp-others">
          {(
            [
              ["Mastodon", "far1", "far2"],
              ["Misskey", "far3", "far4"],
              ["GoToSocial", "far4", "far1"],
            ] as const
          ).map(([name, a, b]) => (
            <div key={name} className="lp-other">
              <span>{name}</span>
              <Faces>{[<Who key="a" who={a} />, <Who key="b" who={b} />]}</Faces>
            </div>
          ))}
        </div>
      </div>
    </Scene>
  );
}

/** The phone: the app at home on it, and a notification coming in. */
function PhoneScene({ domain }: { domain: string }) {
  const p = usePeople(domain);
  const tea = post("tea", p.layla, "New tin of oolong. The kettle is on if anyone is around.", 8 * minute, {
    replies_count: 2,
    favourites_count: 5,
    reactions: [{ name: "🍵", count: 3 }],
  });
  const walk = post("walk", p.ren, "River is high after the rain. Bring boots on Saturday.", 31 * minute, {
    favourites_count: 4,
  });
  const late = post("late", p.mio, "Anyone else still up? The moon is ridiculous tonight.", 52 * minute, {
    replies_count: 1,
    favourites_count: 7,
  });
  return (
    <Scene>
      <div className="lp-phone">
        <div className="lp-phone-screen">
          <div className="lp-phone-feed">
            <Post status={tea} />
            <Post status={walk} />
            <Post status={late} />
          </div>
          <div className="lp-phone-tabs">
            <span className="on">
              <Icon name="home" place="navigation" on />
            </span>
            <Icon name="notifications" place="navigation" />
            <Icon name="search" place="navigation" />
            <Icon name="profile" place="navigation" />
          </div>
        </div>
        <div className="lp-toast">
          <Who who="hana" size="post" />
          <span>
            <b>Hana replied to you</b>
            See you Saturday! I saved you a seat.
          </span>
        </div>
      </div>
    </Scene>
  );
}

/** The server's own rules, and who answers for it. */
function RulesScene({ instance }: { instance: Instance }) {
  const contact = instance.contact?.account;
  return (
    <Scene>
      <div className="lp-stack">
        <div className="lp-card">
          <ol className="lp-rules">
            {instance.rules.slice(0, 5).map((rule) => (
              <li key={rule.id}>
                <span>{rule.text}</span>
              </li>
            ))}
          </ol>
        </div>
        <div className="lp-menu">
          <span>
            <Icon name="mute" place="action" />
            Mute
          </span>
          <span>
            <Icon name="block" place="action" />
            Block
          </span>
          <span>
            <Icon name="report" place="action" />
            Report
          </span>
        </div>
        {contact !== undefined && (
          <div className="lp-float">
            <span className="lp-label">Run by</span>
            <AccountLine account={contact} />
          </div>
        )}
      </div>
    </Scene>
  );
}

/** How the server is paid for: this month's meter, and the plans. */
function SustainScene({ instance }: { instance: Instance }) {
  const { locale } = useLocale();
  const t = useStrings();
  const { plans } = useSupporterPlans(instance.supporters_enabled);
  const money = (amount: string, currency: string) =>
    new Intl.NumberFormat(locale, { style: "currency", currency, maximumFractionDigits: 0 }).format(Number(amount));
  return (
    <Scene>
      <div className="lp-stack">
        {instance.funding_meter !== undefined && (
          <div className="lp-card">
            <FundingMeterView meter={instance.funding_meter} />
          </div>
        )}
        {plans !== undefined && plans.length > 0 && (
          <div className="lp-card lp-plans">
            {plans.slice(0, 3).map((plan) => (
              <div key={plan.id} className="lp-plan">
                <div>
                  <b>{plan.name}</b>
                  {plan.description !== undefined && <p>{plan.description}</p>}
                </div>
                <Money
                  amount={money(plan.monthly_price.amount, plan.monthly_price.currency)}
                  per={t("app.landing_sample_month")}
                  size="headline"
                />
              </div>
            ))}
          </div>
        )}
      </div>
    </Scene>
  );
}

/** A glimpse of the place, where the server has no picture of its own: people talking. */
function Glimpse({ instance }: { instance: Instance }) {
  const p = usePeople(instance.domain);
  const bread = post("bread", p.sam, "First loaf from the new starter. The crumb is finally open!", 40 * minute, {
    replies_count: 3,
    favourites_count: 9,
    reactions: [
      { name: "😋", count: 4 },
      {
        name: "sparkle",
        shortcode: "sparkle",
        emoji: { shortcode: "sparkle", url: sparkle, static_url: sparkle },
        count: 2,
      },
    ],
  });
  const answer = post("answer", p.hana, "Save me a slice. I'll bring the jam.", 22 * minute);
  const late = post("late", p.mio, "Anyone else still up? The moon is ridiculous tonight.", 6 * minute);
  return (
    <div className="lp-stack lp-glimpse" aria-hidden="true" inert>
      <div className="lp-card">
        <Post status={bread} />
      </div>
      <div className="lp-float">
        <Post status={answer} review />
      </div>
      <div className="lp-float lp-float-back">
        <Post status={late} review />
      </div>
    </div>
  );
}

function Counts() {
  const t = useStrings();
  const { locale } = useLocale();
  const counts = useInstanceCounts();
  if (counts === undefined) return null;
  const number = new Intl.NumberFormat(locale);
  const week = counts.daily_posts.reduce((a, b) => a + b, 0);
  return (
    <>
      <div className="lp-fact">
        <b>{number.format(counts.members)}</b>
        <span>{t("app.landing_members", { count: counts.members })}</span>
      </div>
      <div className="lp-fact">
        <b>{number.format(week)}</b>
        <span>posts this week</span>
      </div>
    </>
  );
}

/** The way in the registration mode offers, and the line on what it takes. */
function Actions({ instance }: { instance: Instance }) {
  const t = useStrings();
  const offer = accountOffer(instance.registrations.mode);
  return (
    <>
      <div className="lp-actions">
        <LinkButton href={offer.signUp === undefined ? signInPath : signUpPath} kind="primary">
          {t(offer.signUp ?? "app.sign_in_action")}
        </LinkButton>
      </div>
      {offer.note !== undefined && <p className="lp-note">{t(offer.note)}</p>}
    </>
  );
}

/** The introduction: the address, the name, the operator's summary, the way in. */
function Intro({ instance }: { instance: Instance }) {
  return (
    <div>
      <p className="lp-eyebrow">{instance.domain}</p>
      <h1 className="lp-name">{instance.name}</h1>
      {instance.short_description !== undefined && <p className="lp-summary">{instance.short_description}</p>}
      <Actions instance={instance} />
    </div>
  );
}

function Facts() {
  return (
    <div className="lp-facts">
      <Counts />
    </div>
  );
}

/** The hero: around the server's picture when it has one, in the shape the picture has. */
function Hero({ instance, square = false }: { instance: Instance; square?: boolean }) {
  const picture = square && instance.thumbnail !== undefined ? { ...instance.thumbnail, url: dawn, width: 640, height: 400 } : instance.thumbnail;
  const wide = picture !== undefined && (picture.width ?? 3) / (picture.height ?? 1) >= 2.2;
  if (picture === undefined)
    return (
      <div className="lp-plain">
        <div className="lp-hero-row">
          <Intro instance={instance} />
          <Facts />
        </div>
        <Glimpse instance={instance} />
      </div>
    );
  if (wide)
    return (
      <>
        <img className="lp-banner" src={picture.url} width={picture.width} height={picture.height} alt="" />
        <div className="lp-hero-row">
          <Intro instance={instance} />
          <Facts />
        </div>
      </>
    );
  return (
    <div className="lp-beside">
      <div className="lp-hero-row">
        <Intro instance={instance} />
        <Facts />
      </div>
      <img className="lp-pic" src={picture.url} width={picture.width} height={picture.height} alt="" />
    </div>
  );
}

type Section = { key: string; words: ReactNode; scene: ReactNode };

function useSections(instance: Instance): Section[] {
  const voice = instance.voice_enabled;
  const events = instance.event_creators === "everyone";
  const sustained = instance.funding_meter !== undefined || instance.supporters_enabled || instance.tips_enabled;
  const all: (Section | false)[] = [
    {
      key: "talk",
      words: (
        <Words
          heading="Talk with everyone here"
          lines={[
            "Post what is on your mind, with photos and polls, and react with the emoji this server made its own.",
            "Your home shows the people you follow, newest first.",
          ]}
          link={instance.timelines.local === "everyone" ? "Read what people are posting" : undefined}
        />
      ),
      scene: <TalkScene domain={instance.domain} />,
    },
    voice && {
      key: "voice",
      words: (
        <Words
          heading="Talk out loud"
          lines={[
            "Drop into a voice room and talk, or just listen.",
            "Raise a hand when you have something to say.",
          ]}
        />
      ),
      scene: <VoiceScene />,
    },
    events && {
      key: "events",
      words: (
        <Words
          heading="Meet up"
          lines={[
            "Plan an event, settle the date together, and see who is going.",
            "An organizer can keep the address for the people they let in.",
          ]}
        />
      ),
      scene: <EventScene domain={instance.domain} />,
    },
    instance.landing_fediverse_explanation && {
      key: "fediverse",
      words: (
        <Words
          heading="Friends elsewhere are one follow away"
          lines={[
            `${instance.domain} is part of the fediverse. Follow and talk with people on Mastodon, Misskey and other servers, and they with you.`,
            "A post for neighbors keeps to the people here and your own followers.",
          ]}
        />
      ),
      scene: <FediScene instance={instance} />,
    },
    {
      key: "phone",
      words: (
        <Words
          heading="At home on your phone"
          lines={[
            "Add it to your home screen from the browser. There is nothing to get from a store.",
            "Replies and mentions reach you as push notifications, even with the app closed.",
          ]}
        />
      ),
      scene: <PhoneScene domain={instance.domain} />,
    },
    (instance.rules.length > 0 || instance.contact?.account !== undefined) && {
      key: "rules",
      words: (
        <Words
          heading="Someone looks after this place"
          lines={[
            "Everyone here agreed to these rules, and the moderators act on reports.",
            "Mute, block and filter what you would rather not see.",
          ]}
          link="About this server"
        />
      ),
      scene: <RulesScene instance={instance} />,
    },
    sustained && {
      key: "sustain",
      words: (
        <Words
          heading="Kept running by its people"
          lines={[
            "Members who can chip in toward what the server costs.",
            "The books are open: what it costs, and what came in.",
          ]}
          link="See the costs and income"
        />
      ),
      scene: <SustainScene instance={instance} />,
    },
  ];
  return all.filter((s): s is Section => s !== false);
}

/** More of what a member can do here: a tile each, its sample over its words. */
function More({ instance }: { instance: Instance }) {
  const t = useStrings();
  const p = usePeople(instance.domain);
  const samples = useLandingSamples(instance.domain);
  const shown = new Set(["voice", "events", "supporters"]);
  const features = landingFeatures(instance).filter((f) => !shown.has(f.key));
  const poll = post("poll", p.marco, "Next book for the club?", 2 * hour, {
    poll: {
      id: "sample-poll",
      expired: false,
      multiple: false,
      votes_count: 19,
      voters_count: 19,
      options: [
        { title: "The Dispossessed", votes_count: 11 },
        { title: "Piranesi", votes_count: 8 },
      ],
      voted: true,
      own_votes: [0],
    },
  });
  const warned = post("cw", p.layla, "The ending, though.", 4 * hour, { spoiler_text: "Spoilers for the finale" });
  const quoted = post("quoted", p.ren, "Trail report: the east path is open again.", 6 * hour);
  const quote = post("quote", p.hana, "Saturday is on, then.", 5 * hour, {
    quote: { state: "accepted", quoted_status: quoted },
  } as Partial<PostStatus>);
  const tiles = [
    { key: "polls", name: "Polls", text: "Ask, and let people vote.", sample: <Post status={poll} review /> },
    {
      key: "cw",
      name: "Content warnings",
      text: "Fold a post behind a word on what is in it.",
      sample: <Post status={warned} review />,
    },
    { key: "quotes", name: "Quotes", text: "Pass a post on with a word of your own.", sample: <Post status={quote} review /> },
    ...features.map((f) => ({ key: f.key, name: t(f.name), text: t(f.text), sample: samples[f.key] })),
  ];
  return (
    <section className="lp-more">
      <h2>And the small things</h2>
      <div className="lp-tiles">
        {tiles.map((tile) => (
          <div key={tile.key} className="lp-tile">
            <div className="lp-tile-sample" aria-hidden="true" inert>
              {tile.sample}
            </div>
            <div className="lp-tile-words">
              <h3>{tile.name}</h3>
              <p>{tile.text}</p>
            </div>
          </div>
        ))}
      </div>
    </section>
  );
}

function Page({ square = false }: { square?: boolean }) {
  const t = useStrings();
  const instance = useInstance();
  if (instance === undefined) return null;
  return <Landing instance={instance} signIn={t("app.sign_in_action")} square={square} />;
}

function Landing({ instance, signIn, square }: { instance: Instance; signIn: string; square: boolean }) {
  const t = useStrings();
  const server = pageServer(instance, fakeHost);
  const offer = accountOffer(instance.registrations.mode);
  const sections = useSections(instance);
  return (
    <div className="lp">
      <style>{css}</style>
      <header className="lp-bar">
        <div className="lp-wrap">
          <div className="lp-bar-mark">
            <ServerMark server={server} wordmark={wordmark} size="line" />
          </div>
          <div className="lp-bar-actions">
            <LinkButton href={signInPath} kind={offer.signUp === undefined ? "primary" : "secondary"}>
              {signIn}
            </LinkButton>
            {offer.signUp !== undefined && (
              <LinkButton href={signUpPath} kind="primary">
                Join
              </LinkButton>
            )}
          </div>
        </div>
      </header>
      <main className="lp-wrap">
        <section className="lp-hero">
          <Hero instance={instance} square={square} />
        </section>
        {sections.map((s, i) => (
          <section key={s.key} className={i % 2 === 1 ? "lp-sec lp-flip" : "lp-sec"}>
            {s.words}
            {s.scene}
          </section>
        ))}
        <More instance={instance} />
        <section className="lp-join">
          <h2>{`Join ${instance.name}`}</h2>
          <p>Pick a name, and say hello.</p>
          <Actions instance={instance} />
          {instance.timelines.local === "everyone" && (
            <div className="lp-look">
              <span className="lp-muted">Or look around first:</span>
              <span>
                <a href="#">the local timeline</a>
                <a href="#">search</a>
              </span>
            </div>
          )}
        </section>
        <footer className="lp-footer">
          {instance.terms_url !== undefined && <span>{t("app.footer_terms")}</span>}
          {instance.privacy_policy_url !== undefined && <span>{t("app.footer_privacy")}</span>}
          <span>{t("app.landing_source")}</span>
        </footer>
      </main>
    </div>
  );
}

type Args = { server?: Fake["server"]; square?: boolean };

const full: Fake["server"] = {
  thumbnail: true,
  logo: true,
  registrations: "approval",
  about: { says: "full" },
  supporters: {},
  finance: { costs: "totals", income: "totals", meter: "amounts" },
};

const meta = {
  title: "Landing/Proto",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  args: { server: full },
  render: ({ server, square }: Args, { id }) => (
    <VisitorPart key={id} server={server}>
      <Page square={square ?? false} />
    </VisitorPart>
  ),
} satisfies Meta<Args>;
export default meta;

type Story = StoryObj<typeof meta>;

/** A server with everything, and a wide picture of its own. */
export const Full: Story = {};
/** The same server without a picture: the hero's glimpse stands in. */
export const Plain: Story = { args: { server: { ...full, thumbnail: false, logo: false } } };
/** A small server: open to anyone, no rooms, events, supporters or meter. */
export const Small: Story = {
  args: { server: { registrations: "open", voiceOff: true, eventCreators: "permitted" } },
};
/** A server whose picture is not wide: it stands beside the introduction. */
export const Beside: Story = { args: { square: true } };
