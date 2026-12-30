// SPDX-License-Identifier: AGPL-3.0-only

// The home timeline on the app's screen stories: a post's link card is drawn in the size the reader chose (#3199), large
// with its picture over its text, or small with the picture as a square beside it.

import type { Page } from "@playwright/test";
import { boxesAtRest, expectNoSidewaysScroll } from "../boxes";
import { expect, minimum, pc, test } from "../test";

/** The card of the link in Layla's post in the home timeline: the card itself, its picture and its title. */
function linkCard(page: Page) {
  const card = page
    .getByRole("main")
    .getByRole("feed", { name: "Home timeline", exact: true })
    .getByRole("link", {
      name: /^Two speech bubbles over a calm sea .*Why jokes are the hardest thing to translate.*$/,
    });
  return {
    card,
    picture: card.getByRole("img", { name: "Two speech bubbles over a calm sea", exact: true }),
    title: card.getByText("Why jokes are the hardest thing to translate", { exact: true }),
  };
}

// The edges of two boxes a layout rounded to device pixels may differ by less than a pixel.
const slack = 0.75;

/** The widths a card is read at, on one load of its screen: a phone's and a desktop's. */
const widths = [minimum, pc];

test("a reader who chose no size gets a link card with its picture over its text, as wide as the card, at 320 px and 1440 px", async ({
  page,
  open,
}) => {
  await open("screens-timeline--normal", { width: minimum });
  for (const width of widths)
    await test.step(`at ${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const at = await boxesAtRest(linkCard(page));

      expect(at.picture.bottom).toBeLessThanOrEqual(at.title.top + slack);
      expect(Math.abs(at.picture.width - at.card.width)).toBeLessThanOrEqual(slack);
      await expectNoSidewaysScroll(page);
    });
});

test("a reader who chose small cards gets the picture beside the text, at the card's start, at least a square and as tall as the card, at 320 px and 1440 px", async ({
  page,
  open,
}) => {
  await open("screens-timeline--small-cards", { width: minimum });
  for (const width of widths)
    await test.step(`at ${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const at = await boxesAtRest(linkCard(page));

      // Beside: the text begins where the picture ends, and stands within the picture's height or beyond it, not
      // under.
      expect(at.picture.right).toBeLessThanOrEqual(at.title.left + slack);
      expect(at.title.top).toBeLessThan(at.picture.bottom);
      expect(Math.abs(at.picture.left - at.card.left)).toBeLessThanOrEqual(slack);
      // At least a square, and as tall as the card: nothing is left under it.
      expect(at.picture.height).toBeGreaterThanOrEqual(at.picture.width - slack);
      expect(Math.abs(at.picture.top - at.card.top)).toBeLessThanOrEqual(slack);
      expect(Math.abs(at.picture.bottom - at.card.bottom)).toBeLessThanOrEqual(slack);
      // A thumbnail, not the picture of a large card laid on its side.
      expect(at.picture.width).toBeLessThan(at.card.width / 2);
      await expectNoSidewaysScroll(page);
    });
});

/** What the reader is at: the post that has the focus, and the first that starts in view, with its top down the view. */
const reading = (page: Page) =>
  page.evaluate(() => {
    const posts = Array.from(document.querySelectorAll<HTMLElement>("main [data-entry]"));
    const seen = posts.find((post) => post.getBoundingClientRect().top >= 0);
    return {
      focused: posts.indexOf(document.activeElement as HTMLElement),
      focusedKey: (document.activeElement as HTMLElement | null)?.dataset["scrollKey"],
      seenKey: seen?.dataset["scrollKey"],
      top: Math.round(seen?.getBoundingClientRect().top ?? 0),
    };
  });

test("a post sent from the composer gives the focus back to the post that had it and leaves the timeline in place; j goes on from what is in view", async ({
  page,
  open,
}) => {
  await open("screens-timeline--normal", { width: pc });
  await expect(linkCard(page).card).toBeVisible();
  await page.keyboard.press("j");
  await expect.poll(async () => (await reading(page)).focused).toBe(0);

  await page.mouse.move(pc / 2, 400);
  await page.mouse.wheel(0, 1500);
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(1000);
  const before = await reading(page);

  await page.keyboard.press("n");
  const dialog = page.getByRole("dialog", { name: "New post", exact: true });
  await expect(dialog.getByRole("textbox", { name: "Text", exact: true })).toBeFocused();
  await page.keyboard.type("Sent from the keyboard");
  await page.keyboard.press("Control+Enter");
  await expect(dialog).toHaveCount(0);

  // The focus is on the old post again, above the view, and what the reader saw stands where it stood.
  await expect.poll(() => reading(page)).toMatchObject({ focusedKey: before.focusedKey, seenKey: before.seenKey });
  expect(Math.abs((await reading(page)).top - before.top)).toBeLessThan(2);

  await page.keyboard.press("j");
  await expect.poll(async () => (await reading(page)).focusedKey).toBe(before.seenKey);
});
