// SPDX-License-Identifier: AGPL-3.0-only
// The landing page as its source writes it (src/content/docs/index.mdx and its translations under i18n, #4025): the
// hero in the frontmatter; the tour, one section for each scene in the story's order, each a title and three lines at
// most beside a scene that exists, the scenes on alternate sides; then the tiles, the documentation's links, the
// closing, and the sponsors and the license. Every picture is drawn by the build from the web app's parts, so the
// page names no image file. The plain-text forms of the site get the words alone (src/landing.ts). What a section's
// markup is belongs to the renderers' tests (src/tour.test.ts).
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { test } from "node:test";
import { mock } from "bun:test";
import { scenes } from "./test/tour";
import { translationLocales } from "./translations";

// src/landing.ts reads the site's pages through Astro's own module, which exists in a build alone: a page it finds
// nothing in stands for it here.
mock.module("astro:content", () => ({ getEntry: () => Promise.resolve(undefined) }));
const { wordsAlone } = await import("./landing");

/** The source of the landing page in `locale`. */
const sourceOf = (locale: string): Promise<string> =>
  readFile(
    new URL(locale === "en" ? "content/docs/index.mdx" : `../i18n/${locale}/index.mdx`, import.meta.url),
    "utf8",
  );

/** A section of the tour as the page writes it. */
type Told = {
  title: string;
  /** The lines of text beside the scene, and the section's link when it has one. */
  lines: string[];
  scene: string | undefined;
  flip: boolean;
};

const quoted = /"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'/g;
const linesProp = /\blines=\{\[([\s\S]*?)\]\}/;

/** The sections of the tour in `source`, in its order. */
function tourOf(source: string): Told[] {
  return [...source.matchAll(/<TourSection\b([\s\S]*?)\/>/g)].map(([, props = ""]) => {
    const lines = [...(linesProp.exec(props)?.[1] ?? "").matchAll(quoted)].map(
      ([, double, single]) => double ?? single ?? "",
    );
    // What is left names the props alone, with every value emptied: a line may say "flip" or "link" too.
    const rest = props.replace(linesProp, "").replaceAll(quoted, '""');
    return {
      title: /\btitle="([^"]*)"/.exec(props.replace(linesProp, ""))?.[1] ?? "",
      lines: /\blink=/.test(rest) ? [...lines, "(a link)"] : lines,
      scene: /\bscene="([^"]*)"/.exec(props.replace(linesProp, ""))?.[1],
      flip: /\bflip\b/.test(rest),
    };
  });
}

/** The parts of the page after its tour, in the page's order, with how many groups of links the documentation has. */
function afterTheTour(source: string): string[] {
  const from = source.lastIndexOf("<TourSection");
  return [...source.slice(Math.max(from, 0)).matchAll(/<(TourTiles|DocGroups|DocLinks|Closing|Colophon)\b/g)].map(
    ([, name = ""]) => name,
  );
}

/** The image files and the images `source` names: none, where the build draws every picture. */
const imagesOf = (source: string): string[] =>
  source.match(/[\w./-]+\.(?:webp|png|jpe?g|gif|avif|svg)\b|<img\b|<Screenshot\b|!\[|\bscreenshot=|^ {2}image:/gm) ??
  [];

/** The shape of the page in `locale`: what a translation shares with the page it translates. */
async function shapeOf(locale: string) {
  const source = await sourceOf(locale);
  const tour = tourOf(source);
  return {
    scenes: tour.map(({ scene }) => scene ?? "(none)"),
    flipped: tour.map(({ flip }) => flip),
    lines: tour.map(({ lines }) => lines.length),
    after: afterTheTour(source),
    images: imagesOf(source),
  };
}

void test("the page's tour is one section for each scene, in the story's order, the scenes on alternate sides", async () => {
  const tour = tourOf(await sourceOf("en"));

  // Talking, what people do together, beyond the server, the phone, keeping the place safe, sustaining it, running
  // it, extending it: every scene the renderers know, each once.
  assert.deepEqual(
    tour.map(({ scene }) => scene),
    scenes,
  );
  assert.deepEqual(
    tour.map(({ flip }) => flip),
    scenes.map((_, at) => at % 2 === 1),
  );
});

void test("each section of the page has a title and three lines of text at most beside its scene", async () => {
  const tour = tourOf(await sourceOf("en"));

  assert.equal(tour.length, scenes.length);
  for (const { title, lines, scene } of tour) {
    assert.notEqual(title.trim(), "", `the section of ${scene ?? "no scene"} has no title`);
    assert.ok(lines.length >= 1 && lines.length <= 3, `${title}: ${String(lines.length)} lines`);
    assert.deepEqual(
      lines.filter((line) => line.trim() === ""),
      [],
    );
  }
});

void test("the page's hero is in its frontmatter: a title, a tagline, and the ways on", async () => {
  const frontmatter = /^---\n([\s\S]*?)\n---\n/.exec(await sourceOf("en"))?.[1] ?? "";
  const hero = /^hero:\n((?: {2}.*\n?)+)/m.exec(frontmatter)?.[1] ?? "";

  assert.match(hero, /^ {2}title: \S/m);
  assert.match(hero, /^ {2}tagline: \S/m);
  assert.match(hero, /^ {2}actions:\n(?: {4}#.*\n)* {4}- text: \S.*\n {6}link: \S/m);
});

void test("after the tour come the tiles, the documentation's four groups of links, the closing, and the sponsors and the license", async () => {
  const source = await sourceOf("en");

  assert.deepEqual(afterTheTour(source), [
    "TourTiles",
    "DocGroups",
    "DocLinks",
    "DocLinks",
    "DocLinks",
    "DocLinks",
    "Closing",
    "Colophon",
  ]);
  const colophon = /<Colophon>([\s\S]*?)<\/Colophon>/.exec(source)?.[1] ?? "";
  assert.match(colophon, /https:\/\/github\.com\/sponsors\/mycroblog\b/);
  assert.match(colophon, /\bAGPL-3\.0-only\b/);
});

void test("the page names no image file: every picture is drawn by the build", async () => {
  assert.deepEqual(imagesOf(await sourceOf("en")), []);
});

for (const locale of translationLocales)
  void test(`the page in ${locale} tells the same tour: the same scenes on the same sides, as many lines, the same parts after it, and no image file`, async () => {
    assert.deepEqual(await shapeOf(locale), await shapeOf("en"));
  });

void test("the plain-text forms of the site are told from its pages by their address", () => {
  assert.deepEqual(
    ["/llms-full.txt", "/llms-small.txt"].filter((pathname) => !wordsAlone(pathname)),
    [],
  );
  assert.deepEqual(
    ["/", "/ja/", "/zh-CN/", "/guide/posting/", "/ja/operations/overview/"].filter((pathname) => wordsAlone(pathname)),
    [],
  );
});
