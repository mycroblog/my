// SPDX-License-Identifier: AGPL-3.0-only

// The stories of a followed account's hidden boosts (#4257), the design's (app-components, profile-boosts.stories.tsx)
// and the profile's screen, each show the state they are named by. What each control does is the feature's test
// (app-features, profile/hidden-boosts.dom.test.tsx).

import type { Page } from "@playwright/test";
import { expect, pc, test } from "../test";

// The text of a line's element ends with its action's.
const hidden =
  /^You hid this account's boosts from your home timeline and lists\. Its own posts still show\.\s*Show boosts$/;
const muted = /^You muted this account\. Its posts stay out of your timelines\.\s*Unmute$/;

const line = (page: Page, words: RegExp) => page.getByText(words);
const showBoosts = (page: Page) => page.getByRole("button", { name: "Show boosts", exact: true });
const boostItems = (page: Page) =>
  page.getByRole("menu", { name: "More", exact: true }).getByRole("menuitem", { name: /^(Hide|Show) boosts$/ });

const states: readonly (readonly [string, (page: Page) => Promise<void>])[] = [
  [
    "app-components-profile-boosts--shown",
    async (page) => {
      await expect(page.getByRole("button", { name: "Following", exact: true })).toBeVisible();
      await expect(line(page, hidden)).toHaveCount(0);
    },
  ],
  [
    "app-components-profile-boosts--shown-menu",
    async (page) => {
      await expect(boostItems(page)).toHaveText(["Hide boosts"]);
    },
  ],
  [
    "app-components-profile-boosts--hidden",
    async (page) => {
      await expect(line(page, hidden)).toBeVisible();
      await expect(showBoosts(page)).toBeVisible();
    },
  ],
  [
    "app-components-profile-boosts--hidden-menu",
    async (page) => {
      await expect(boostItems(page)).toHaveText(["Show boosts"]);
    },
  ],
  [
    "app-components-profile-boosts--hidden-and-muted",
    async (page) => {
      await expect(line(page, muted)).toBeVisible();
      await expect(line(page, hidden)).toHaveCount(0);
      await expect(showBoosts(page)).toHaveCount(0);
    },
  ],
  [
    "app-components-profile-boosts--not-followed-menu",
    async (page) => {
      await expect(
        page.getByRole("menu", { name: "More", exact: true }).getByRole("menuitem", { name: "Mute", exact: true }),
      ).toBeVisible();
      await expect(boostItems(page)).toHaveCount(0);
    },
  ],
  [
    "screens-profile--boosts-hidden",
    async (page) => {
      await expect(line(page, hidden)).toBeVisible();
      await expect(showBoosts(page)).toBeVisible();
    },
  ],
];

test("each story of an account's hidden boosts shows its state", async ({ page, open }) => {
  for (const [id, shows] of states)
    await test.step(id, async () => {
      await open(id, { width: pc });
      await shows(page);
    });
});
