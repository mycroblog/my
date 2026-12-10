// SPDX-License-Identifier: AGPL-3.0-only

// The stories of the tour's scenes (web/app/src/tour-scenes.stories.tsx) each show the scene they are named by, as
// the documentation site's landing page draws it (#4025): the moderators' queue, the supporter plans, the open books,
// the settings of a server that grows, the echo bot, the product at a glance, the four tiles, and all of them in
// Japanese. What each scene holds is the component test's (web/app/src/tour-scenes.dom.test.tsx) and where it stands
// the layout's (specs/layout/tour-scenes.spec.ts); this is that the catalog shows each for a review and a shot.

import type { Page } from "@playwright/test";
import { expect, pc, test } from "../test";

const main = (page: Page) => page.getByRole("main");

/** The headings of the page's sections, in its order. */
const sections = async (page: Page, names: readonly string[]) => {
  await expect(main(page).getByRole("heading", { level: 2 })).toHaveText([...names]);
};

/** The scene draws each of `words` once, where a reader sees it. */
const draws = async (page: Page, words: readonly string[]) => {
  for (const word of words) await expect(main(page).getByText(word, { exact: true })).toBeVisible();
};

/** The scene draws none of `words`. */
const drawsNone = async (page: Page, words: readonly string[]) => {
  for (const word of words) await expect(main(page).getByText(word, { exact: true })).toHaveCount(0);
};

/** The sample posts of the page's scenes, which assistive technology does not read. */
const posts = (page: Page) => main(page).getByRole("article", { includeHidden: true });

const tiles = ["Polls", "Content warnings", "Quotes", "Articles"];

const states: readonly (readonly [string, (page: Page) => Promise<void>])[] = [
  [
    "moderation",
    async (page) => {
      await sections(page, ["Moderation"]);
      await draws(page, ["Reports", "Assigned to you", "Unassign", "Resolve", "Action taken", "No action needed"]);
      await draws(page, ["Audit log"]);
      await expect(main(page).getByRole("row", { includeHidden: true })).toHaveCount(4);
      // The scene is for the eye alone: its table and its buttons are not read.
      await expect(main(page).getByRole("table")).toHaveCount(0);
      await expect(main(page).getByRole("button")).toHaveCount(0);
    },
  ],
  [
    "supporters",
    async (page) => {
      await sections(page, ["Supporters"]);
      await draws(page, ["Plans"]);
      // Each plan's card, and its name again over its supporters.
      for (const plan of ["Coffee", "A whole loaf"])
        await expect(main(page).getByText(plan, { exact: true })).toHaveCount(2);
      await expect(main(page).getByRole("listitem", { includeHidden: true })).toHaveCount(2);
    },
  ],
  [
    "books",
    async (page) => {
      await sections(page, ["Open books"]);
      await draws(page, ["77%", "Income", "Total costs", "Balance"]);
      await expect(main(page).getByRole("meter", { includeHidden: true })).toHaveAttribute("aria-valuenow", "77");
      // The statement's head, its income, three costs each over who billed it, their total and the balance.
      await expect(main(page).getByRole("row", { includeHidden: true })).toHaveCount(10);
    },
  ],
  [
    "scale",
    async (page) => {
      await sections(page, ["Start small, scale out"]);
      await draws(page, [
        "One machine",
        "MY_HOST=mycroblog.example",
        "As it grows",
        "MY_DATABASE=postgres",
        "MY_ROLE=web",
      ]);
    },
  ],
  [
    "extend",
    async (page) => {
      await sections(page, ["Extend it"]);
      await draws(page, ["ctx.reply(ctx.text);", "Echo"]);
      await expect(posts(page)).toHaveCount(2);
    },
  ],
  [
    "glimpse",
    async (page) => {
      await expect(main(page).getByRole("heading", { level: 1 })).toHaveText("A microblog for the fediverse.");
      await expect(main(page).getByRole("link")).toHaveText(["mycroblog"]);
      // A post and its reply; the room's line and the event's line lead to their pages.
      await expect(posts(page)).toHaveCount(2);
      await expect(main(page).getByRole("link", { includeHidden: true, name: /^.*\bin the room\b.*$/ })).toHaveCount(1);
      await expect(main(page).getByRole("link", { includeHidden: true, name: /^.*\bgoing\b.*$/ })).toHaveCount(1);
    },
  ],
  [
    "tiles",
    async (page) => {
      await sections(page, ["And everything else a microblog needs"]);
      await expect(main(page).getByRole("heading", { level: 3 })).toHaveText(tiles);
      await expect(posts(page)).toHaveCount(4);
    },
  ],
  [
    "japanese",
    async (page) => {
      await expect(main(page).getByRole("heading", { level: 1 })).toHaveText("フェディバースのためのマイクロブログ。");
      await sections(page, [
        "モデレーション",
        "サポーター",
        "会計を公開",
        "小さく始めて、大きく育てる",
        "拡張する",
        "マイクロブログに必要なものはほかにも",
      ]);
      // The scenes' own words are the catalog's, in Japanese; a setting and a line of code read the same.
      await drawsNone(page, [
        "Reports",
        "Audit log",
        "Unassign",
        "Plans",
        "Total costs",
        "One machine",
        "As it grows",
        ...tiles,
      ]);
      await draws(page, ["MY_DATABASE=postgres", "ctx.reply(ctx.text);", "77%"]);
      await expect(main(page).getByRole("heading", { level: 3 })).toHaveCount(4);
    },
  ],
];

// One page walks the stories, a step each: a page of its own per story would cost the catalog's run its time limit.
test("each story of the tour's scenes shows its scene", async ({ page, open }) => {
  for (const [name, shows] of states)
    await test.step(name, async () => {
      await open(`screens-landing-tour-scenes--${name}`, { width: pc });
      await shows(page);
    });
});
