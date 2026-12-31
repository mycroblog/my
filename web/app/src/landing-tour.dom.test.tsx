// SPDX-License-Identifier: AGPL-3.0-only

// The tour of the landing page (#4007): under the introduction, one section for each thing a person does on this
// server, each a heading and three lines of text at most beside a picture of the product at work (posts, a voice chat
// room, an event, the fediverse, a phone, the server's rules and contact, its supporter plans). A section for what the
// server does not have is left out, a line about it too, and what a picture says of the server (its rules, its
// contact, its plans, its meter, its counts) is what the server answers, never a sample. A picture is for the eye
// alone: assistive technology reads the text beside it. Where each picture stands at a width is the catalog's
// (web/e2e/catalog/specs/layout/landing.spec.ts).

import { afterEach, beforeEach, expect, test } from "bun:test";
import { cleanup, isInaccessible, screen, within } from "@testing-library/react";
import type { FakeOptions } from "@my/e2e/fake";
import { main, renderApp, words } from "./test/app";
import { fakeApp, instanceOf } from "./test/server";

// The reader asked for reduced motion, as the app says it on the root: the picture of the fediverse then stands
// still. Left to move, its animations are cancelled when the page goes, and happy-dom rejects a cancelled
// animation's `finished` with nothing to take it (a browser marks it handled), which fails the test that runs next.
beforeEach(() => {
  document.documentElement.dataset["motion"] = "reduce";
});
afterEach(() => {
  // The page goes first, so that no part hears the root change back.
  cleanup();
  delete document.documentElement.dataset["motion"];
});

/** A server with everything the tour tells of: it federates both ways, names its contact, and publishes its books. */
const full = {
  visitor: true,
  federation: "both",
  about: { says: "full" },
  push: true,
  search: { posts: true },
  translation: { provider: "answers" },
  supporters: {},
  finance: { costs: "totals", income: "totals", meter: "amounts" },
} as const satisfies FakeOptions;

/** The headings of the page's sections, in the page's order, as assistive technology reads them. */
const sections = () =>
  main()
    .queryAllByRole("heading", { level: 2 })
    .map((heading) => words(heading));

/** The section a heading of the tour heads: a section has no name of its own, so it is found around its heading. */
function section(name: string): HTMLElement {
  const found = main().getByRole("heading", { level: 2, name }).closest<HTMLElement>("section");
  if (found === null) throw new Error(`test: "${name}" heads no section`);
  return found;
}

/** The introduction: the section the server's name heads. */
function introduction(): HTMLElement {
  const found = main().getByRole("heading", { level: 1 }).closest<HTMLElement>("section");
  if (found === null) throw new Error("test: the server's name heads no section");
  return found;
}

/** The lines of text a section gives a reader beside its picture: its paragraphs and its links, as they say them. */
const lines = (part: HTMLElement) =>
  [...within(part).queryAllByRole("paragraph"), ...within(part).queryAllByRole("link")].map((line) => words(line));

/** The sample posts of a picture, which only a query that reads what is hidden finds. */
const posts = (part: HTMLElement) => within(part).getAllByRole("article", { hidden: true });

/** What the picture of each section of the tour is drawn with, in the page's order on a server that has it all. */
const pictures: Readonly<Record<string, (part: HTMLElement) => HTMLElement[]>> = {
  "Talk with everyone here": posts,
  "Talk out loud": (part) => [
    within(part).getByRole("list", { name: "Speakers", hidden: true }),
    within(part).getByRole("list", { name: "Listeners", hidden: true }),
  ],
  "Meet up": (part) => [within(part).getByRole("radiogroup", { name: "Your answer", hidden: true }), ...posts(part)],
  "Follow friends on other servers": (part) => ["Mastodon", "Misskey"].map((name) => within(part).getByText(name)),
  "Like an app on your phone": posts,
  "Someone looks after this place": (part) => ["Mute", "Block…", "Report…"].map((item) => within(part).getByText(item)),
  "Help keep this server running": (part) => [within(part).getByText(/^\d+%$/)],
};

/** The tour of a server that has it all, then what it offers besides, then the way in. */
const everySection = [...Object.keys(pictures), "More you can do here", "Join mycroblog demo"];

test("each section of the tour shows the product at work, for the eye alone, beside three lines of text at most", async () => {
  await renderApp("/", full);

  expect(sections()).toEqual(everySection);
  for (const [name, picture] of Object.entries(pictures)) {
    const part = section(name);
    const drawn = picture(part);
    expect(`${name}: ${String(drawn.length > 0)}`).toBe(`${name}: true`);
    expect(`${name}: ${String(drawn.filter((piece) => !isInaccessible(piece)).length)}`).toBe(`${name}: 0`);
    const said = lines(part);
    expect(`${name}: ${String(said.length >= 1 && said.length <= 3)} (${String(said.length)})`).toBe(
      `${name}: true (${String(said.length)})`,
    );
  }
});

test("each tile of what the server offers besides shows a sample post, over its name and one line", async () => {
  await renderApp("/", full);

  const tiles = within(section("More you can do here")).getAllByRole("listitem");
  expect(tiles.map((tile) => words(within(tile).getByRole("heading", { level: 3 })))).toEqual([
    "Polls",
    "Content warnings",
    "Quotes",
    "Articles",
    "Search",
    "Translation",
  ]);
  for (const tile of tiles) {
    // A sample post is drawn with its author's handle, which no tile's own words hold.
    const authors = within(tile).getAllByText(/^@\w+(?:@[\w.]+)?$/);
    expect(authors.filter((author) => !isInaccessible(author))).toHaveLength(0);
    expect(lines(tile)).toHaveLength(1);
  }
});

test("no sample of a picture reaches assistive technology: the page reads no post, and offers no button and no sample's link", async () => {
  await renderApp("/", full);

  expect(main().queryAllByRole("article")).toHaveLength(0);
  expect(main().queryAllByRole("button")).toHaveLength(0);
  expect(main().queryAllByRole("radio")).toHaveLength(0);
  const offered = main()
    .getAllByRole("link")
    .map((link) => link.getAttribute("href") ?? "");
  expect(offered.filter((href) => href.startsWith("/@"))).toEqual([]);
  expect(new Set(offered)).toEqual(new Set(["/auth/sign_up", "/local", "/about", "/about/costs"]));
});

test("the introduction of a server without a picture stands beside a glimpse of sample posts, for the eye alone", async () => {
  await renderApp("/", full);

  expect(posts(introduction()).filter((post) => !isInaccessible(post))).toHaveLength(0);
  expect(within(introduction()).queryAllByRole("img")).toHaveLength(0);
});

test("the introduction of a server with a picture shows it, with the server's words for it, in place of the glimpse", async () => {
  await renderApp("/", { ...full, thumbnail: true });

  expect(within(introduction()).getByRole("img", { name: "Green hills under a pale sun." })).toBeDefined();
  expect(within(introduction()).queryAllByRole("article", { hidden: true })).toHaveLength(0);
});

test("a small server's page tells only of what it has: posts, the app on a phone, what every server offers, and the way in", async () => {
  await renderApp("/", {
    visitor: true,
    voiceOff: true,
    eventCreators: "permitted",
    publicCounts: false,
    landing: { fediverseExplanation: false },
    timelines: { local: "signed_in", federated: "signed_in" },
    about: { rules: false },
  });

  expect(sections()).toEqual([
    "Talk with everyone here",
    "Like an app on your phone",
    "More you can do here",
    "Join mycroblog demo",
  ]);
  // No count, no timeline to read without an account, and the about page linked from the footer, since no section does.
  expect(main().queryByText("members")).toBeNull();
  expect(screen.queryByRole("navigation", { name: "Without an account" })).toBeNull();
  expect(main().queryByRole("link", { name: /^Read the local timeline/ })).toBeNull();
  expect(
    within(screen.getByRole("navigation", { name: "This server" })).getByRole("link", {
      name: "More about this server",
    }),
  ).toBeDefined();
});

const { supporters: _supporters, ...withoutSupporters } = full;

test.each<[string, FakeOptions, string]>([
  ["voice chat rooms off", { ...full, voiceOff: true }, "Talk out loud"],
  ["events only some may create", { ...full, eventCreators: "permitted" }, "Meet up"],
  [
    "no explanation of the fediverse",
    { ...full, landing: { fediverseExplanation: false } },
    "Follow friends on other servers",
  ],
  ["no federation", { ...full, federation: "off" }, "Follow friends on other servers"],
  ["federation inbound alone", { ...full, federation: "inbound" }, "Follow friends on other servers"],
  ["federation outbound alone", { ...full, federation: "outbound" }, "Follow friends on other servers"],
  ["neither rules nor a contact", { ...full, about: { rules: false } }, "Someone looks after this place"],
  ["no supporter program", withoutSupporters, "Help keep this server running"],
  ["its features not shown", { ...full, landing: { features: false } }, "More you can do here"],
])("a server with %s has every section but the one that tells of it", async (_, options, left) => {
  await renderApp("/", options);

  expect(sections()).toEqual(everySection.filter((name) => name !== left));
});

/** What a server closed to new accounts says where it would offer one. */
const closedNote = "This server is not accepting new accounts.";

test("a server closed to new accounts ends its page under its name, with the note and the timeline a visitor may read", async () => {
  await renderApp("/", { ...full, registrations: "closed" });

  const name = words(main().getByRole("heading", { level: 1 }));
  expect(sections()).toEqual([...Object.keys(pictures), "More you can do here", name]);
  const band = section(name);
  expect(lines(band)).toEqual([closedNote, "Read the local timeline"]);
  expect(within(band).getByRole("link", { name: "Read the local timeline" }).getAttribute("href")).toBe("/local");
  // The note stands where the introduction would offer an account too, and nothing asks to join or to sign in but
  // the bar's Sign in.
  const account = within(screen.getByRole("region", { name: "Account" }));
  expect(account.getByText(closedNote)).toBeDefined();
  expect(account.queryAllByRole("link")).toHaveLength(0);
  expect(screen.queryAllByRole("link", { name: /^(Create an account|Join)/ })).toHaveLength(0);
  expect(screen.getAllByRole("link", { name: "Sign in" })).toHaveLength(1);
  expect(within(screen.getByRole("banner")).getByRole("link", { name: "Sign in" })).toBeDefined();
});

test("a closed server whose timeline visitors may not read ends its page with no band at all", async () => {
  await renderApp("/", {
    ...full,
    registrations: "closed",
    timelines: { local: "signed_in", federated: "signed_in" },
  });

  expect(sections()).toEqual([...Object.keys(pictures), "More you can do here"]);
  expect(main().getAllByText(closedNote)).toHaveLength(1);
  expect(within(screen.getByRole("region", { name: "Account" })).getByText(closedNote)).toBeDefined();
  expect(screen.queryAllByRole("link", { name: /^(Create an account|Join|Read the local timeline)/ })).toHaveLength(0);
});

test("a line about what the server lacks is left out: push notifications, its books, a timeline open to visitors", async () => {
  await renderApp("/", { visitor: true, supporters: {}, timelines: { local: "signed_in", federated: "signed_in" } });

  expect(lines(section("Like an app on your phone"))).toEqual([
    "Add this site to your home screen from the browser. No app store is needed.",
  ]);
  expect(lines(section("Help keep this server running"))).toEqual([
    "Members who want to can pay toward the server's costs with a supporter plan.",
  ]);
  expect(lines(section("Talk with everyone here")).filter((line) => line.includes("local timeline"))).toEqual([]);
});

test("a server that sends push notifications and publishes its books says so, and links its books and its timeline", async () => {
  await renderApp("/", full);

  expect(lines(section("Like an app on your phone"))).toContain(
    "Replies and mentions reach you as push notifications, even while the app is closed.",
  );
  const sustain = section("Help keep this server running");
  expect(lines(sustain)).toContain("This server publishes its costs and its income.");
  expect(
    within(sustain)
      .getByRole("link", { name: /^Costs and income/ })
      .getAttribute("href"),
  ).toBe("/about/costs");
  expect(
    within(section("Talk with everyone here"))
      .getByRole("link", { name: /^Read the local timeline/ })
      .getAttribute("href"),
  ).toBe("/local");
});

/** The reactions a section's picture draws under its post, by their names. */
const reactions = (part: HTMLElement) =>
  within(within(part).getByRole("group", { name: "Reactions", hidden: true }))
    .getAllByRole("button", { hidden: true })
    .map((reaction) => reaction.getAttribute("aria-label") ?? "");

test("a server with custom emoji of its own says so, and its picture reacts with one", async () => {
  await renderApp("/", full);

  const part = section("Talk with everyone here");
  expect(lines(part)).toContain(
    "Post a few words, photos or a poll, and react with emoji, including this server's own.",
  );
  expect(reactions(part).filter((name) => name.startsWith(":"))).toHaveLength(1);
  expect(main().queryAllByAltText(/^:\w+:$/).length).toBeGreaterThan(0);
});

test("a server with no custom emoji claims none: the line tells of emoji alone, and the picture reacts with them", async () => {
  const on = fakeApp(full);
  on.fake.script("GET /custom_emojis", { change: (list) => ({ ...list, items: [] }) });
  await renderApp("/", { on });

  const part = section("Talk with everyone here");
  expect(lines(part)).toContain("Post a few words, photos or a poll, and react to others' posts with emoji.");
  expect(lines(part).filter((line) => line.includes("this server's own"))).toEqual([]);
  expect(reactions(part).filter((name) => name.startsWith(":"))).toEqual([]);
  // No picture of the page draws a custom emoji, by its shortcode.
  expect(main().queryAllByAltText(/^:\w+:$/)).toHaveLength(0);
});

test("the counts beside the introduction are the ones the server answers", async () => {
  const on = fakeApp(full);
  on.fake.script("GET /instance/overview", {
    change: (overview) =>
      overview.counts === undefined
        ? overview
        : { counts: { ...overview.counts, members: 4321, daily_posts: [1, 0, 2, 0, 4, 3, 2] } },
  });
  await renderApp("/", { on });

  const intro = within(introduction());
  expect(intro.getByText("4,321")).toBeDefined();
  expect(intro.getByText("members")).toBeDefined();
  expect(intro.getByText("12")).toBeDefined();
  expect(intro.getByText("public posts in the last 7 days")).toBeDefined();
});

test("a server that keeps its counts to itself shows none", async () => {
  await renderApp("/", { ...full, publicCounts: false });

  expect(main().queryByText("members")).toBeNull();
  expect(main().queryByText("public posts in the last 7 days")).toBeNull();
});

test("the rules in the picture are the server's own, in its order", async () => {
  const on = fakeApp(full);
  on.fake.script("GET /instance", {
    change: (instance) => ({
      ...instance,
      rules: [
        { id: "1", text: "Write alt text for the river photos." },
        { id: "2", text: "No spoilers before Sunday." },
      ],
    }),
  });
  await renderApp("/", { on });

  const part = section("Someone looks after this place");
  const first = within(part).getByText("Write alt text for the river photos.");
  const second = within(part).getByText("No spoilers before Sunday.");
  expect(first.compareDocumentPosition(second) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
  expect(within(part).queryByText("Be kind to each other.")).toBeNull();
  expect(lines(part)).toContain("This server has rules of its own, and its moderators read what you report.");
});

test("a server with a contact and no rules shows the contact, and claims no rules", async () => {
  const options = { ...full, about: { says: "full", rules: false } } as const satisfies FakeOptions;
  const contact = (await instanceOf(options)).contact?.account;
  if (contact === undefined) throw new Error("test: the fake's server names no contact");
  await renderApp("/", options);

  const part = section("Someone looks after this place");
  expect(lines(part)).toEqual([
    "The moderators of this server read what you report.",
    "Mute or block people, and filter out the words you would rather not see.",
    "More about this server →",
  ]);
  // The contact's card, in the picture: the account the server names, under the word for it.
  expect(isInaccessible(within(part).getByText("Contact"))).toBe(true);
  expect(words(part)).toContain(contact.display_name);
  expect(words(part)).toContain(`@${contact.acct}`);
});

test("the plans and the meter in the picture are the server's own", async () => {
  const on = fakeApp(full);
  on.fake.script("GET /instance/supporter_plans", {
    change: (plans) => ({
      ...plans,
      items: plans.items.map((plan, i) => ({ ...plan, name: ["Sprout", "Old oak"][i] ?? plan.name })),
    }),
  });
  on.fake.script("GET /instance", {
    change: (instance) =>
      instance.funding_meter === undefined
        ? instance
        : { ...instance, funding_meter: { ...instance.funding_meter, percent: 41 } },
  });
  await renderApp("/", { on });

  const part = section("Help keep this server running");
  expect(within(part).getByText("Sprout")).toBeDefined();
  expect(within(part).getByText("Old oak")).toBeDefined();
  expect(within(part).queryByText("Supporter")).toBeNull();
  expect(within(part).getByText("41%")).toBeDefined();
});

test("a server without a funding meter shows its plans and no figure", async () => {
  const on = fakeApp(full);
  on.fake.script("GET /instance", {
    change: (instance) =>
      Object.fromEntries(Object.entries(instance).filter(([key]) => key !== "funding_meter")) as typeof instance,
  });
  await renderApp("/", { on });

  const part = section("Help keep this server running");
  expect(within(part).getByText("Supporter")).toBeDefined();
  expect(within(part).queryByText(/%/)).toBeNull();
});
