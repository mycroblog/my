// SPDX-License-Identifier: AGPL-3.0-only

// The cards of the events, posts and profiles of this server (ADR-0062 §21) in a timeline, on the catalog's stories:
// at a phone's and a desktop's width each stands in its post's column with nothing reaching out, long titles, names and
// handles too; the picture is over the text of a large card and beside that of a small one; and the browser's own
// presses with a modifier and the middle button open the page in a tab of its own, leaving the timeline in place.

import type { Page } from "@playwright/test";
import { boxesAtRest, expectNoSidewaysScroll, reachingOut } from "../boxes";
import { expect, minimum, pc, test } from "../test";

const story = (name: string) => `app-components-page-cards--${name}`;
const slack = 1;

/** The cards of the story, each named by its kind first, or after the words of its picture. */
const cards = (page: Page) => page.getByRole("link", { name: /^(?:.+ )?(?:Event|Post|Article|Profile) .+$/ });
/** The card of the story's post with a picture. */
const pictured = (page: Page) => page.getByRole("link", { name: /^The harbour wall at dawn Post .+$/ });

test("each card stands inside its post at a phone's and a desktop's width, and nothing of it reaches out", async ({
  page,
  open,
}) => {
  for (const [name, count] of [
    ["events", 6],
    ["posts", 7],
    ["articles", 4],
    ["profiles", 3],
    ["long", 7],
  ] as const)
    await test.step(name, async () => {
      await open(story(name), { width: minimum });
      for (const width of [minimum, pc]) {
        await page.setViewportSize({ width, height: 900 });
        await expect(cards(page)).toHaveCount(count);
        await expectNoSidewaysScroll(page);
        await expect.poll(() => reachingOut(page)).toEqual([]);
        // Whether each card stands inside its own post.
        const inside = () =>
          cards(page).evaluateAll((links) =>
            links.map((link) => {
              const post = link.closest("article")?.getBoundingClientRect();
              const card = link.getBoundingClientRect();
              return (
                post !== undefined &&
                card.width > 0 &&
                card.left >= post.left &&
                card.right <= post.right &&
                card.top >= post.top &&
                card.bottom <= post.bottom
              );
            }),
          );
        await expect.poll(inside).toEqual(Array.from({ length: count }, () => true));
      }
    });
});

test("a card's picture is over its text, and beside it for a reader who chose small cards", async ({ page, open }) => {
  await open(story("posts"), { width: minimum });
  const parts = {
    card: pictured(page),
    picture: pictured(page).getByRole("img", { name: "The harbour wall at dawn", exact: true }),
    text: pictured(page).getByText(/^The harbour was empty this morning.+$/),
  };
  for (const width of [minimum, pc]) {
    await page.setViewportSize({ width, height: 900 });
    const at = await boxesAtRest(parts);
    expect(at.picture.bottom).toBeLessThanOrEqual(at.text.top + slack);
    expect(Math.abs(at.picture.width - at.card.width)).toBeLessThanOrEqual(2 * slack);
  }

  await open(story("pictures"), { width: minimum });
  for (const width of [minimum, pc]) {
    await page.setViewportSize({ width, height: 900 });
    const at = await boxesAtRest(parts);
    expect(at.picture.right).toBeLessThanOrEqual(at.text.left + slack);
    expect(at.picture.width).toBeLessThan(at.card.width / 2);
  }
});

test("a click with Ctrl and one of the middle button open the card's page in a tab of its own, and the timeline stays", async ({
  page,
  open,
}) => {
  await open(story("timeline"), { width: pc });
  const before = page.url();
  const event = page.getByRole("link", { name: /^Event Book club: The Left Hand of Darkness .+$/ });
  for (const press of [{ modifiers: ["ControlOrMeta"] }, { button: "middle" }] as const) {
    const opened = page.context().waitForEvent("page");
    await event.click(press.modifiers === undefined ? press : { modifiers: [...press.modifiers] });
    const tab = await opened;
    await expect(tab).toHaveURL(/\/events\/1$/);
    await tab.close();
    expect(page.context().pages()).toHaveLength(1);
    await expect(page).toHaveURL(before);
  }
});
