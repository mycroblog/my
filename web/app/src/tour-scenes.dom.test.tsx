// SPDX-License-Identifier: AGPL-3.0-only

// The scenes of the tour for someone who might run a server (#4025), which the documentation site's landing page
// draws at build time from the app's entry for them (scenes.ts): the moderators' queue with the report in hand and the
// audit log, the supporter plans and the supporters listed, the open books, the settings of a server that starts
// small and grows, a bot's source with the post it answers, the product at a glance, and the tiles of what every
// server has from its first start. Each is drawn under the design system's strings alone, with sample content: made-up
// people on a made-up server. How the site renders them to static HTML is the site's test
// (web/docs/src/tour.test.ts), and where each stands at a width the catalog's
// (web/e2e/catalog/specs/layout/tour-scenes.spec.ts).

import { afterEach, expect, test } from "bun:test";
import { I18nProvider } from "@my/design-system";
import { cleanup, isInaccessible, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import {
  BooksScene,
  ExtendScene,
  ModerationScene,
  ProductGlimpse,
  ScaleScene,
  SupportersScene,
  TourTiles,
} from "./scenes";

afterEach(cleanup);

/** Draws `scene` as the documentation site does: under the strings of `locale` and nothing else of the app. */
const draw = (scene: ReactNode, locale = "en"): HTMLElement =>
  render(<I18nProvider locale={locale}>{scene}</I18nProvider>).container;

/** What an element says, its white space folded. */
const words = (element: Element): string => element.textContent.replaceAll(/\s+/g, " ").trim();

/** Whether `first` stands before `second` in the page. */
const before = (first: Element, second: Element): boolean =>
  (first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

/** The made-up places the samples live in: this server, and a remote one. */
const sampleDomains = ["mycroblog.example", "another.example"];

/** Each text of `part` on its own: a handle is one of them, whatever stands beside it. */
function textsOf(part: Node): string[] {
  if (part.nodeType === Node.TEXT_NODE) return [(part.textContent ?? "").trim()].filter((text) => text !== "");
  return [...part.childNodes].flatMap(textsOf);
}

/** The servers of the handles `part` shows in full (`@name@server`), one for each handle. */
const serversNamed = (part: Element): string[] =>
  textsOf(part).flatMap((text) => {
    const server = /^@[\w.-]+@([\w.-]+)$/.exec(text)?.[1];
    return server === undefined ? [] : [server];
  });

test("the moderation scene shows the queue of three reports with their states, the report in hand with what a moderator does next, and the audit log", () => {
  draw(<ModerationScene />);

  const [head, ...reports] = within(screen.getByRole("table", { name: "Reports" })).getAllByRole("row");
  if (head === undefined) throw new Error("test: the queue has no row");
  expect(within(head).getAllByRole("columnheader").map(words)).toContain("State");
  expect(reports).toHaveLength(3);
  const states = ["Assigned to you", "Open", "Open"];
  expect(
    reports.map(
      (report) =>
        within(report)
          .getAllByRole("cell")
          .map(words)
          .filter((cell) => states.includes(cell)).length,
    ),
  ).toEqual([1, 1, 1]);
  expect(reports.map((report) => words(within(report).getAllByRole("cell").at(-1) ?? report))).toEqual(states);
  // Each report names the account it is about and who filed it, and says when.
  for (const report of reports) {
    expect(words(within(report).getByRole("rowheader"))).toMatch(/^@[\w.@]+ ?Reported by @\w+$/);
    expect(within(report).getAllByRole("time")).toHaveLength(1);
  }
  // The report on a member of this server is the one in the moderator's hands.
  expect(reports.map((report) => words(within(report).getByRole("link")))).toEqual([
    "@theo",
    "@quickdeals@another.example",
    "@quickdeals@another.example",
  ]);

  expect(screen.getByRole("button", { name: "Unassign" })).toBeDefined();
  const resolve = screen.getByRole("button", { name: "Resolve" });
  const taken = screen.getByText("Action taken");
  const none = screen.getByText("No action needed");
  expect(before(resolve, taken)).toBe(true);
  expect(before(taken, none)).toBe(true);

  const log = within(screen.getByRole("list", { name: "Audit log" })).getAllByRole("listitem");
  expect(log).toHaveLength(1);
  expect(words(log[0] ?? head)).toEndWith("@hana assigned the report on @theo");
  expect(within(log[0] ?? head).getAllByRole("time")).toHaveLength(1);
});

test("the supporters scene shows the two plans with what each costs, and a supporter listed under each", () => {
  const scene = draw(<SupportersScene />);

  const plans = screen.getByText("Plans");
  const listed = screen.getByText("Supporters");
  expect(before(plans, listed)).toBe(true);
  for (const name of ["Coffee", "A whole loaf"]) {
    // The plan's card under "Plans", then its supporters under "Supporters".
    const [card, ...others] = screen.getAllByText(name);
    if (card === undefined) throw new Error(`test: no plan ${name}`);
    expect(before(plans, card)).toBe(true);
    expect(before(card, listed)).toBe(true);
    expect(others.length).toBeGreaterThan(0);
    const supporters = within(screen.getByRole("list", { name })).getAllByRole("listitem");
    expect(supporters).toHaveLength(1);
    expect(before(listed, supporters[0] ?? card)).toBe(true);
    expect(serversNamed(supporters[0] ?? card)).toEqual(["mycroblog.example"]);
  }
  expect(screen.getAllByRole("listitem")).toHaveLength(2);
  // What a plan costs, by the month.
  expect(words(scene).match(/[¥$€]\s?[\d,.]+ ?\/ month/g)).toHaveLength(2);
});

test("the books scene shows this month's funding at 77 percent, and the month's statement: income, costs by what they are for, their total and the balance", () => {
  draw(<BooksScene />);

  const meter = screen.getByRole("meter");
  expect(meter.getAttribute("aria-valuenow")).toBe("77");
  expect(meter.getAttribute("aria-valuetext")).toBe("77%");
  expect(screen.getByText("77%")).toBeDefined();

  const [head, ...lines] = within(screen.getByRole("table")).getAllByRole("row");
  if (head === undefined) throw new Error("test: the books have no row");
  expect(within(head).getAllByRole("columnheader").map(words)).toEqual(["Item", "Amount"]);
  const read = lines.map((line) => [
    words(within(line).getByRole("rowheader")),
    ...within(line).getAllByRole("cell").map(words),
  ]);
  // Income first, each cost under what it is for, then their total and the balance, a figure a line.
  expect(read.map(([name]) => name)).toEqual([
    "Income",
    "Servers",
    "cloud.example",
    "Storage",
    "cloud.example",
    "Domain",
    "names.example",
    "Total costs",
    "Balance",
  ]);
  for (const [, ...figures] of read) {
    expect(figures).toHaveLength(1);
    for (const figure of figures) expect(figure).toMatch(/^[−-]?¥[\d,]+$/);
  }
  const amount = (name: string) => read.find(([head]) => head === name)?.[1];
  expect(amount("Income")).toBe("¥1,796");
  expect(amount("Total costs")).toBe("¥2,323");
  expect(amount("Balance")).toMatch(/^[−-]¥527$/);
});

/** The settings and commands the scale scene shows, in its order. */
const oneMachine = ["MY_HOST=mycroblog.example", "$ my serve"];
const grown = ["MY_DATABASE=postgres", "MY_ROLE=web"];

test.each(["en", "ja"])(
  "the scale scene shows one machine's settings and commands, then the settings that change as the server grows (%s)",
  (locale) => {
    const said = words(draw(<ScaleScene />, locale));

    const places = [...oneMachine, ...grown].map((line) => said.indexOf(line));
    expect(places.filter((place) => place === -1)).toEqual([]);
    expect(places).toEqual([...places].sort((a, b) => a - b));
    // Postgres comes with growth alone: one machine starts without it.
    expect(said.slice(0, places[2]).toLowerCase()).not.toContain("postgres");
  },
);

test("the scale scene names its two halves: one machine, and as it grows", () => {
  const scene = draw(<ScaleScene />);

  const one = screen.getByText("One machine");
  const grows = screen.getByText("As it grows");
  expect(before(one, grows)).toBe(true);
  const said = words(scene);
  expect(said.indexOf("One machine")).toBeLessThan(said.indexOf(oneMachine[0] ?? ""));
  expect(said.indexOf(oneMachine[1] ?? "")).toBeLessThan(said.indexOf("As it grows"));
  expect(said.indexOf("As it grows")).toBeLessThan(said.indexOf(grown[0] ?? ""));
});

test("the extend scene shows the echo bot's source, a post that mentions the bot, and the bot's reply saying it back", () => {
  const scene = draw(<ExtendScene />);

  const said = words(scene);
  for (const line of [
    'import { Bot } from "@mycroblog/mybot";',
    "bot.onMention(",
    "ctx.reply(ctx.text);",
    "bot.run();",
  ])
    expect(said).toContain(line);

  const [asked, answered, ...others] = screen.getAllByRole("article");
  if (asked === undefined || answered === undefined) throw new Error("test: the scene has no post and reply");
  expect(others).toHaveLength(0);
  expect(within(asked).getByRole("link", { name: "Sam" })).toBeDefined();
  const [mention, ...mentions] = within(asked)
    .getAllByRole("link")
    .filter((link) => words(link) === "@echo");
  if (mention === undefined) throw new Error("test: the post mentions no @echo");
  expect(mentions).toHaveLength(0);
  expect(mention.getAttribute("href")).toBe("/@echo");
  const question = words(mention.closest("p") ?? asked);
  expect(question).toMatch(/^@echo \S/);

  expect(within(answered).getByRole("link", { name: "Echo" })).toBeDefined();
  expect(within(answered).getByText(/^Replying to/)).toBeDefined();
  // An echo: the reply ends with the words it was sent.
  const reply = within(answered)
    .getAllByRole("paragraph")
    .map(words)
    .find((line) => line.endsWith(question));
  expect(reply).toBeDefined();
  expect(serversNamed(scene)).toEqual(["mycroblog.example", "mycroblog.example"]);
});

test("the glimpse shows a post with its reactions and a reply, a voice chat room's line and an event's line", () => {
  draw(<ProductGlimpse />);

  const [post, reply, ...others] = screen.getAllByRole("article");
  if (post === undefined || reply === undefined) throw new Error("test: the glimpse has no post and reply");
  expect(others).toHaveLength(0);
  expect(
    within(within(post).getByRole("group", { name: "Reactions" })).getAllByRole("button").length,
  ).toBeGreaterThanOrEqual(1);
  expect(within(reply).queryByRole("group", { name: "Reactions" })).toBeNull();

  const lines = screen
    .getAllByRole("link")
    .filter((link) => link.closest("article") === null)
    .map((link) => link.getAttribute("href") ?? "");
  expect(lines.filter((href) => href.startsWith("/voice/"))).toHaveLength(1);
  expect(lines.filter((href) => href.startsWith("/events/"))).toHaveLength(1);
  expect(lines).toHaveLength(2);
  // The event's line says when it is.
  const event = screen.getAllByRole("link").find((link) => link.getAttribute("href")?.startsWith("/events/"));
  expect(within(event ?? post).getAllByRole("time")).toHaveLength(1);
});

test("the tiles are polls, content warnings, quotes and articles, each a sample post for the eye alone over its name and one line, and never search or translation", () => {
  draw(<TourTiles heading="More your members can do" />);

  expect(screen.getByRole("heading", { level: 2, name: "More your members can do" })).toBeDefined();
  const tiles = screen.getAllByRole("listitem");
  expect(tiles.map((tile) => words(within(tile).getByRole("heading", { level: 3 })))).toEqual([
    "Polls",
    "Content warnings",
    "Quotes",
    "Articles",
  ]);
  for (const tile of tiles) {
    expect(within(tile).getAllByRole("paragraph")).toHaveLength(1);
    const samples = within(tile).getAllByRole("article", { hidden: true });
    expect(samples).toHaveLength(1);
    expect(samples.filter((sample) => !isInaccessible(sample))).toHaveLength(0);
  }
  expect(screen.queryByRole("heading", { name: /search|translat/i })).toBeNull();
});

test("the tiles are the same four in Japanese", () => {
  draw(<TourTiles heading="できること" />, "ja");

  const names = screen.getAllByRole("listitem").map((tile) => words(within(tile).getByRole("heading", { level: 3 })));
  expect(names).toHaveLength(4);
  expect(names.filter((name) => /検索|翻訳|search|translat/i.test(name))).toEqual([]);
  expect(names.filter((name) => ["Polls", "Content warnings", "Quotes", "Articles"].includes(name))).toEqual([]);
});

test("every scene draws only sample content: the people it names are of the made-up server, or of the remote one", () => {
  const scene = draw(
    <>
      <ModerationScene />
      <SupportersScene />
      <BooksScene />
      <ScaleScene />
      <ExtendScene />
      <ProductGlimpse />
      <TourTiles heading="More" />
    </>,
  );

  const servers = serversNamed(scene);
  expect(servers.length).toBeGreaterThan(5);
  expect(servers.filter((server) => !sampleDomains.includes(server))).toEqual([]);
  expect(new Set(servers)).toEqual(new Set(sampleDomains));
  // A drawing is made in the page, never a file of some server; with no browser it is in the markup itself, which
  // the site's test reads.
  const drawings = [...scene.getElementsByTagName("img")].map((drawing) => drawing.getAttribute("src") ?? "");
  expect(drawings.length).toBeGreaterThan(0);
  expect(drawings.filter((address) => !/^(?:blob|data):/.test(address))).toEqual([]);
});
