// SPDX-License-Identifier: AGPL-3.0-only
// The tests of the landing page's renderers (src/tour.tsx, #4025): the hero, a section of the tour, the tiles and the
// closing, each drawn at build time with the web app's own parts, as static HTML. A scene is a picture of the product
// at work for the eye alone: assistive technology reads the heading and the lines beside it, and nothing of it takes
// the focus or a press. A picture is whole in the markup, in every locale of the site: it asks for no file, runs no
// script, and names only made-up people. What each scene of the web app shows is its component test's
// (web/app/src/tour-scenes.dom.test.tsx), and where it stands at a width the catalog's
// (web/e2e/catalog/specs/layout/tour-scenes.spec.ts).
import assert from "node:assert/strict";
import { test } from "node:test";
import { type Element, elementsOf, picturesOf, read, spokenWords, tagged, words } from "./test/markup";
import { locales, renderClosing, renderHero, renderSection, renderTiles, scenes } from "./test/tour";
import type { SceneName } from "./tour";

/** The words beside a scene, as a page gives them. */
const beside = {
  heading: "Keeping the place safe",
  lines: ["Reports come into a queue.", "An audit log is built in."],
} as const;

const hero = {
  title: "A microblog for the fediverse.",
  tagline: "It starts on one machine.",
  actions: [
    { text: "Run a server", href: "/operations/overview/", primary: true },
    { text: "Source on GitHub", href: "https://github.com/mycroblog/my", primary: false },
  ],
};

const closing = {
  heading: "Start a community of your own",
  text: "One binary on one machine is enough to begin.",
  actions: [
    { text: "Run a server", href: "/operations/overview/", primary: true },
    { text: "Source on GitHub", href: "https://github.com/mycroblog/my", primary: false },
  ],
};

/** The one element `html` is, which is a `tag`. */
function only(html: string, tag: string): Element {
  const [first, ...others] = read(html).children;
  if (first === undefined || typeof first === "string" || others.length > 0 || first.tag !== tag)
    throw new Error(`test: the markup is not one <${tag}>: ${html.slice(0, 80)}`);
  return first;
}

/** The texts of the elements of `part` that are a `tag`, as assistive technology reads them. */
const spoken = (part: Element, tag: string): string[] => elementsOf(part, tagged(tag), { spoken: true }).map(words);

/** The links of `part` that assistive technology reads, each as its words and its address. */
const links = (part: Element): { text: string; href: string | undefined }[] =>
  elementsOf(part, tagged("a"), { spoken: true }).map((link) => ({
    text: spokenWords(link),
    href: link.attributes["href"],
  }));

/** The one picture of `part`, which stands kept from assistive technology and from the keyboard and the pointer. */
function pictureOf(part: Element): Element {
  const [picture, ...others] = picturesOf(part);
  if (picture === undefined || others.length > 0)
    throw new Error(`test: ${String(others.length + (picture === undefined ? 0 : 1))} pictures, not one`);
  assert.equal(picture.attributes["aria-hidden"], "true");
  assert.ok("inert" in picture.attributes, "the picture is not inert");
  return picture;
}

/** What in `part` makes a browser fetch a file or run a script: nothing, where every picture is drawn at build time. */
function asksFor(part: Element): string[] {
  const asked: string[] = [];
  for (const element of elementsOf(part, () => true)) {
    if (["script", "link", "iframe", "object", "embed", "video", "audio"].includes(element.tag))
      asked.push(`<${element.tag}>`);
    for (const [name, value] of Object.entries(element.attributes)) {
      const address =
        name === "src" || name === "srcset" || name === "poster" || (name.endsWith("href") && element.tag !== "a");
      if (address && !value.startsWith("data:") && !value.startsWith("#"))
        asked.push(`<${element.tag} ${name}="${value.slice(0, 60)}">`);
      if (name === "style" && /url\((?!["']?(?:data:|#))/.test(value))
        asked.push(`<${element.tag} style="${value.slice(0, 60)}">`);
      if (name.startsWith("on")) asked.push(`<${element.tag} ${name}>`);
    }
  }
  return asked;
}

/** The made-up places the samples live in: this server, and a remote one. */
const sampleServers = new Set(["mycroblog.example", "another.example"]);

/** The made-up places of the samples: the servers, and who bills this one in its open books. */
const sampleDomains = new Set([...sampleServers, "cloud.example", "names.example"]);

/** The handles of `text` on neither sample server, and its `.example` names that are no sample place. */
const strangers = (text: string): string[] =>
  [...text.matchAll(/@[\w.-]+@([\w.-]*\w)|\b([\w-]+\.example)\b/g)]
    .map(([whole, handled, bare]) => ({ whole, domain: handled ?? bare ?? "" }))
    .filter(({ whole, domain }) => !(whole.startsWith("@") ? sampleServers : sampleDomains).has(domain))
    .map(({ whole }) => whole);

/** The ids of messages `text` shows in place of their words. */
const rawMessages = (text: string): string[] => text.match(/\b\w+\.landing_\w+/g) ?? [];

/** Every part of the page a renderer gives, in `locale`, by its name. */
async function everyPart(locale: string): Promise<[string, string][]> {
  const parts: [string, string][] = [];
  for (const scene of scenes) parts.push([scene, await renderSection(locale, { ...beside, flip: false, scene })]);
  parts.push(
    ["hero", await renderHero(locale, hero)],
    ["tiles", await renderTiles(locale, "What else your members can do")],
    ["closing", await renderClosing(locale, closing)],
  );
  return parts;
}

for (const locale of locales)
  void test(`every scene, the hero, the tiles and the closing are drawn whole in ${locale}, with no browser: no file to fetch, no script, no raw message, only made-up people`, async () => {
    // The tests run as the build does, on a server.
    assert.equal("window" in globalThis, false);
    assert.equal("document" in globalThis, false);

    const wrong: string[] = [];
    for (const [name, html] of await everyPart(locale)) {
      const part = read(html);
      const said = words(part);
      if (html.includes("blob:")) wrong.push(`${name}: a blob: address`);
      wrong.push(...asksFor(part).map((asked) => `${name}: asks for ${asked}`));
      wrong.push(...rawMessages(said).map((id) => `${name}: shows the message id ${id}`));
      wrong.push(...strangers(said).map((stranger) => `${name}: names ${stranger}`));
      if (name === "closing") continue;
      const pictures = picturesOf(part);
      if (pictures.length === 0) wrong.push(`${name}: no picture`);
      if (pictures.some((picture) => words(picture) === "")) wrong.push(`${name}: an empty picture`);
    }

    assert.deepEqual(wrong, []);
  });

void test("the samples are made-up people of a made-up server and of a remote one, and their drawings are in the markup itself", async () => {
  const [talk, moderation] = await Promise.all(
    (["talk", "moderation"] as const).map(async (scene) =>
      pictureOf(only(await renderSection("en", { ...beside, flip: false, scene }), "section")),
    ),
  );
  if (talk === undefined || moderation === undefined) throw new Error("test: a scene is not drawn");

  // The people of the server are named without it, those of another one with theirs.
  assert.match(words(talk), /@\w+\b(?!@)/);
  assert.doesNotMatch(words(talk), /@\w+@/);
  assert.match(words(moderation), /@\w+@another\.example\b/);
  const drawings = elementsOf(talk, tagged("img")).map((drawing) => drawing.attributes["src"] ?? "");
  assert.ok(drawings.length > 0, "the scene draws no avatar");
  assert.deepEqual(
    drawings.filter((address) => !address.startsWith("data:")),
    [],
  );
});

void test("a section of the tour is its heading, its lines as paragraphs and its link, beside a scene kept from assistive technology, the keyboard and the pointer", async () => {
  const link = { label: "Moderation guide", href: "/operations/moderation/" };
  const section = only(await renderSection("en", { ...beside, link, flip: false, scene: "moderation" }), "section");

  assert.deepEqual(spoken(section, "h2"), [beside.heading]);
  assert.deepEqual(spoken(section, "p"), [...beside.lines]);
  assert.deepEqual(links(section), [{ text: link.label, href: link.href }]);
  // Nothing else of the section is read: the scene's own headings, tables and buttons are in the picture.
  assert.equal(spokenWords(section), [beside.heading, ...beside.lines, link.label].join(" "));
  assert.deepEqual(elementsOf(section, tagged("button", "table", "article", "img", "input"), { spoken: true }), []);
  const picture = pictureOf(section);
  assert.match(words(picture), /\bReports\b/);
  assert.match(words(picture), /\bAudit log\b/);
});

void test("a section without a link offers none", async () => {
  const section = only(await renderSection("en", { ...beside, flip: false, scene: "talk" }), "section");

  assert.deepEqual(links(section), []);
  assert.equal(spokenWords(section), [beside.heading, ...beside.lines].join(" "));
});

void test("a section says which side its scene stands on: the end, or the start when it is flipped", async () => {
  const sides: (string | undefined)[] = [];
  for (const flip of [false, true])
    sides.push(
      only(await renderSection("en", { ...beside, flip, scene: "voice" }), "section").attributes["data-scene"],
    );

  assert.deepEqual(sides, ["end", "start"]);
});

/** What tells each scene's picture from the others, in English. */
const shows: Readonly<Record<SceneName, (picture: Element) => boolean>> = {
  talk: (picture) => elementsOf(picture, tagged("article")).length >= 2,
  voice: (picture) => /\bRaise hand\b/.test(words(picture)),
  event: (picture) => /\bGoing\b.*\bMaybe\b/.test(words(picture)),
  fediverse: (picture) => /\bMastodon\b.*\bMisskey\b/.test(words(picture)),
  phone: (picture) => elementsOf(picture, tagged("article")).length >= 1,
  moderation: (picture) => /\bReports\b.*\bAudit log\b/.test(words(picture)),
  supporters: (picture) => /\bPlans\b.*\bSupporters\b/.test(words(picture)),
  books: (picture) => /\b77%.*\bTotal costs\b.*\bBalance\b/.test(words(picture)),
  scale: (picture) => /\bMY_HOST=.*\bserve\b/.test(words(picture)),
  extend: (picture) => words(picture).includes('"@mycroblog/mybot"'),
};

void test("each scene is a picture of its own, of the part of the product its name says", async () => {
  const drawn = new Map<SceneName, string>();
  const missing: SceneName[] = [];
  for (const scene of scenes) {
    const picture = pictureOf(only(await renderSection("en", { ...beside, flip: false, scene }), "section"));
    drawn.set(scene, words(picture));
    if (!shows[scene](picture)) missing.push(scene);
  }

  assert.deepEqual(missing, []);
  assert.equal(new Set(drawn.values()).size, scenes.length);
});

void test("a scene is drawn in the reader's language: each one's words in Japanese are not the English ones", async () => {
  const same: SceneName[] = [];
  for (const scene of scenes) {
    const [en, ja] = await Promise.all(
      ["en", "ja"].map(async (locale) =>
        words(pictureOf(only(await renderSection(locale, { ...beside, flip: false, scene }), "section"))),
      ),
    );
    if (en === ja) same.push(scene);
  }

  assert.deepEqual(same, []);
});

for (const locale of locales.filter((locale) => locale !== "en"))
  void test(`a scene's words are the web app's own in the reader's language: the moderators' queue says none of its English ones in ${locale}`, async () => {
    const moderation = words(
      pictureOf(only(await renderSection(locale, { ...beside, flip: false, scene: "moderation" }), "section")),
    );

    assert.doesNotMatch(moderation, /\b(Reports|Audit log|Unassign|Resolve|Assigned to you|Reported by)\b/);
    // The people are the same made-up ones in every language.
    assert.match(moderation, /@theo\b/);
    assert.match(moderation, /@quickdeals@another\.example\b/);
  });

void test("the hero is the title, the tagline and the ways on, beside the product at a glance for the eye alone", async () => {
  const section = only(await renderHero("en", hero), "section");

  assert.deepEqual(spoken(section, "h1"), [hero.title]);
  assert.deepEqual(spoken(section, "p"), [hero.tagline]);
  assert.deepEqual(
    links(section),
    hero.actions.map(({ text, href }) => ({ text, href })),
  );
  assert.equal(spokenWords(section), [hero.title, hero.tagline, ...hero.actions.map(({ text }) => text)].join(" "));
  // A post and its reply, at least, in the glimpse.
  assert.ok(elementsOf(pictureOf(section), tagged("article")).length >= 2);
});

void test("the hero's action below is the last of its ways on", async () => {
  const below = { text: "Try it", href: "https://mycroblog.com/", primary: false };
  const section = only(await renderHero("en", { ...hero, below }), "section");

  assert.deepEqual(
    links(section),
    [...hero.actions, below].map(({ text, href }) => ({ text, href })),
  );
});

/** The tiles under `heading` in `locale`: each one's name, its lines, and its pictures. */
async function tiles(locale: string, heading: string) {
  const section = only(await renderTiles(locale, heading), "section");
  return {
    headings: spoken(section, "h2"),
    tiles: elementsOf(section, tagged("li"), { spoken: true }).map((tile) => ({
      names: spoken(tile, "h3"),
      lines: spoken(tile, "p"),
      pictures: picturesOf(tile),
    })),
  };
}

void test("the tiles are polls, content warnings, quotes and articles, each a sample post for the eye alone over its name and one line", async () => {
  const drawn = await tiles("en", "What else your members can do");

  assert.deepEqual(drawn.headings, ["What else your members can do"]);
  assert.deepEqual(
    drawn.tiles.map(({ names }) => names),
    [["Polls"], ["Content warnings"], ["Quotes"], ["Articles"]],
  );
  for (const { lines, pictures } of drawn.tiles) {
    assert.equal(lines.length, 1);
    assert.equal(pictures.length, 1);
    for (const picture of pictures) {
      assert.ok("inert" in picture.attributes, "the tile's sample is not inert");
      assert.equal(elementsOf(picture, tagged("article")).length, 1);
    }
  }
});

for (const locale of locales)
  void test(`the tiles never tell of search or translation, which a server has only once it is set up for them (${locale})`, async () => {
    const drawn = await tiles(locale, "More");
    const names = drawn.tiles.flatMap((tile) => tile.names);

    assert.equal(names.length, 4);
    assert.deepEqual(
      names.filter((name) =>
        /search|translat|検索|翻訳|搜索|搜尋|翻译|翻譯|busca|buscar|pesquis|tradu|such|übersetz|recherch/i.test(name),
      ),
      [],
    );
  });

void test("the closing is its heading, its line and its ways on, with no picture", async () => {
  const section = only(await renderClosing("en", closing), "section");

  assert.deepEqual(spoken(section, "h2"), [closing.heading]);
  assert.deepEqual(spoken(section, "p"), [closing.text]);
  assert.deepEqual(
    links(section),
    closing.actions.map(({ text, href }) => ({ text, href })),
  );
  assert.deepEqual(picturesOf(section), []);
  assert.equal(words(section), [closing.heading, closing.text, ...closing.actions.map(({ text }) => text)].join(" "));
});
