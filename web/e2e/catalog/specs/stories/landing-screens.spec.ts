// SPDX-License-Identifier: AGPL-3.0-only

// The stories of the landing page (web/app/src/landing.stories.tsx) each show the state they are named by: a server
// open to anyone, one whose new accounts wait for a moderator, one that takes them with an invite, one closed to them;
// the introduction under a wide picture, beside a picture, and beside a glimpse of posts; a small server, with the
// sections of what it has alone; one that names a contact and has no rules; a name that runs long; and the page in
// Japanese. What the page does on each server is the route tests' (web/app/src/landing-tour.dom.test.tsx,
// landing.dom.test.tsx) and where its parts stand the layout's (specs/layout/landing.spec.ts); this is that the catalog
// shows each state for a review and a shot.

import type { Page } from "@playwright/test";
import { cutShort, linesOf } from "../boxes";
import { expect, minimum, pc, test } from "../test";

const main = (page: Page) => page.getByRole("main");
const bar = (page: Page) => page.getByRole("banner");
const account = (page: Page) => main(page).getByRole("region", { name: "Account", exact: true });

/** The fake server's name. */
const server = "mycroblog demo";

/** The tour of a server that federates and has rules, as the stories' usual server does, under the introduction. */
const usualTour = [
  "Talk with everyone here",
  "Talk out loud",
  "Meet up",
  "Follow friends on other servers",
  "Like an app on your phone",
  "Someone looks after this place",
];

/** The sections of the server with everything on: the tour, its supporters, what it offers besides, the way in. */
const everySection = [...usualTour, "Help keep this server running", "More you can do here", `Join ${server}`];

const closedNote = "This server is not accepting new accounts.";

/** The sections of the page, by their headings in its order. */
const sections = async (page: Page, names: readonly string[]) => {
  await expect(main(page).getByRole("heading", { level: 2 })).toHaveText([...names]);
};

/** The introduction's account part offers the link `name`, with `note` under it or no line at all. */
const offers = async (page: Page, name: string, note?: string) => {
  await expect(account(page).getByRole("link")).toHaveText([name]);
  if (note === undefined) await expect(account(page).getByRole("paragraph")).toHaveCount(0);
  else await expect(account(page).getByRole("paragraph")).toHaveText([note]);
  await expect(bar(page).getByRole("link")).toHaveText(["Sign in", "Join"]);
};

const states: readonly (readonly [string, (page: Page) => Promise<void>])[] = [
  [
    "screens-landing--open",
    async (page) => {
      await offers(page, "Create an account");
      await sections(page, [...usualTour, "More you can do here", `Join ${server}`]);
    },
  ],
  [
    "screens-landing--approval",
    async (page) => {
      await offers(page, "Create an account", "A moderator reviews each new account before it can be used.");
    },
  ],
  [
    "screens-landing--invite",
    async (page) => {
      await offers(
        page,
        "Create an account with an invite",
        "Creating an account takes an invite from someone on this server.",
      );
    },
  ],
  [
    "screens-landing--closed",
    async (page) => {
      // The note where an account would be offered, and again in the band under the server's name, which leads to
      // the timeline a visitor may read; nothing asks to join, and Sign in stands in the bar alone.
      await expect(account(page).getByRole("paragraph")).toHaveText([closedNote]);
      await expect(account(page).getByRole("link")).toHaveCount(0);
      await expect(bar(page).getByRole("link")).toHaveText(["Sign in"]);
      await sections(page, [...usualTour, "More you can do here", server]);
      await expect(main(page).getByText(closedNote, { exact: true })).toHaveCount(2);
      await expect(page.getByRole("link", { name: /^(Create an account|Join)\b.*$/ })).toHaveCount(0);
    },
  ],
  [
    "screens-landing--wide",
    async (page) => {
      await expect(main(page).getByRole("img")).toHaveCount(1);
      await sections(page, everySection);
    },
  ],
  [
    "screens-landing--beside",
    async (page) => {
      await expect(main(page).getByRole("img")).toHaveCount(1);
      await sections(page, everySection);
    },
  ],
  [
    "screens-landing--plain",
    async (page) => {
      await expect(main(page).getByRole("img")).toHaveCount(0);
      await sections(page, everySection);
    },
  ],
  [
    "screens-landing--small",
    async (page) => {
      await sections(page, [
        "Talk with everyone here",
        "Like an app on your phone",
        "More you can do here",
        `Join ${server}`,
      ]);
      await expect(main(page).getByText("members", { exact: true })).toHaveCount(0);
      await expect(page.getByRole("link", { name: /^Read the local timeline\b.*$/ })).toHaveCount(0);
      await expect(
        page
          .getByRole("navigation", { name: "This server", exact: true })
          .getByRole("link", { name: "More about this server", exact: true }),
      ).toBeVisible();
    },
  ],
  [
    "screens-landing--contact-no-rules",
    async (page) => {
      await sections(page, [...usualTour, "More you can do here", `Join ${server}`]);
      await expect(
        main(page).getByText("The moderators of this server read what you report.", { exact: true }),
      ).toBeVisible();
      await expect(main(page).getByText(/^This server has rules of its own\b.*$/)).toHaveCount(0);
      // The contact's card, in the picture.
      await expect(main(page).getByText("Contact", { exact: true })).toBeVisible();
    },
  ],
  [
    "screens-landing--japanese",
    async (page) => {
      await expect(bar(page).getByRole("link")).toHaveText(["ログイン", "参加する"]);
      await expect(main(page).getByRole("heading", { level: 2 })).toHaveText([
        "ここのみんなと話す",
        "声で話す",
        "集まる",
        "ほかのサーバーの友だちもフォロー",
        "ホーム画面からアプリのように",
        "見守っている人がいます",
        "サーバーの運営を支える",
        "ほかにもできること",
        `${server} に参加する`,
      ]);
    },
  ],
];

// One page walks the stories, a step each: a page of its own per story would cost the catalog's run its time limit.
test("each story of the landing page shows its state", async ({ page, open }) => {
  for (const [id, shows] of states)
    await test.step(id, async () => {
      await open(id, { width: pc });
      await shows(page);
    });
});

test("a name that runs long wraps in the introduction and is cut in the bar, at the minimum width", async ({
  page,
  open,
}) => {
  await open("screens-landing--long", { width: minimum });

  const name = main(page).getByRole("heading", { level: 1 });
  await expect(name).toBeVisible();
  await expect.poll(() => linesOf(name)).toBeGreaterThan(1);
  // The bar says the same name once, on one line, cut with an ellipsis.
  const said = bar(page).getByText(/^.{40,}$/);
  await expect(said).toHaveCount(1);
  await expect.poll(() => linesOf(said)).toBe(1);
  await expect.poll(() => cutShort(said)).toBe(true);
});
