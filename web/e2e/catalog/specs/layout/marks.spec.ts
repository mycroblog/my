// SPDX-License-Identifier: AGPL-3.0-only

// Combining marks in what people write (`design-system-stacked-marks--timeline`, marks.stories.tsx): a post that
// stacks sixty marks above and below each letter of its display name and its text paints nothing outside its own
// article, over the posts around it, at a phone's, a tablet's and a PC's width; a post in scripts whose marks stack by
// right (Vietnamese, Thai, Devanagari, Tibetan, Arabic) shows its name and its text uncut; and a long name cut short
// keeps its ellipsis. What a glyph paints past its box no box of the page tells, so each is told by the pixels: a
// screenshot of the same page, once as it is and once with one thing changed.

import type { Locator, Page } from "@playwright/test";
import { boxesAtRest, cutShort, type Box } from "../boxes";
import { expect, from, minimum, pc, test } from "../test";

/** The story's marks: U+0346 stacks above its letter, U+0316 below it. */
const stacked = (text: string, count: number): string =>
  Array.from(text, (letter) => (letter === " " ? letter : letter + "͆".repeat(count) + "̖".repeat(count))).join("");

const widths = [
  ["a phone", minimum],
  ["a tablet", from.tablet],
  ["a PC", pc],
] as const;

/** A rectangle of the viewport a screenshot is taken of, in CSS px. */
type Region = { side: string; x: number; y: number; width: number; height: number };

type Size = { width: number; height: number };

/** Lays the story out at `width` in a viewport tall enough to show all of it, and returns the viewport's size. */
async function showAll(page: Page, width: number): Promise<Size> {
  await page.setViewportSize({ width, height: 640 });
  const height = await page.evaluate(() => Math.ceil(document.documentElement.scrollHeight));
  await page.setViewportSize({ width, height });
  return { width, height };
}

/** The parts of the viewport around `box`: above it, below it, and beside it on each side; none that is empty. */
const around = (box: Box, viewport: Size): Region[] => {
  const top = Math.floor(box.top);
  const bottom = Math.ceil(box.bottom);
  const left = Math.floor(box.left);
  const right = Math.ceil(box.right);
  return [
    { side: "above", x: 0, y: 0, width: viewport.width, height: top },
    { side: "below", x: 0, y: bottom, width: viewport.width, height: viewport.height - bottom },
    { side: "before", x: 0, y: top, width: left, height: bottom - top },
    { side: "after", x: right, y: top, width: viewport.width - right, height: bottom - top },
  ].filter((region) => region.width > 0 && region.height > 0);
};

const shoot = (page: Page, { x, y, width, height }: Omit<Region, "side">): Promise<Buffer> =>
  page.screenshot({ clip: { x, y, width, height }, animations: "disabled", caret: "hide" });

/** Hides what `article` holds, or shows it again, without moving anything: its own surface stays. */
const hideInside = (article: Locator, hide: boolean): Promise<void> =>
  article.evaluate((element, hidden) => {
    for (const child of element.children) (child as HTMLElement).style.visibility = hidden ? "hidden" : "";
  }, hide);

/**
 * The sides around `article` whose pixels change when what it holds is hidden: those it paints over. Empty when
 * everything it paints stays inside its box.
 */
async function paintedAround(page: Page, article: Locator, viewport: Size): Promise<string[]> {
  const { box } = await boxesAtRest({ box: article });
  const regions = around(box, viewport);
  const shown = await Promise.all(regions.map((region) => shoot(page, region)));
  await hideInside(article, true);
  const hidden = await Promise.all(regions.map((region) => shoot(page, region)));
  await hideInside(article, false);
  return regions.filter((_, i) => hidden[i] === undefined || !shown[i]?.equals(hidden[i])).map(({ side }) => side);
}

/**
 * Takes every clip inside `article` 1000 px away from its box, or puts it back: a box with `overflow: clip` then keeps
 * all its overflow, and a text it cuts short with an ellipsis is cut where it was.
 */
const unclipInside = (article: Locator, unclip: boolean): Promise<void> =>
  article.evaluate((element, unclipped) => {
    for (const el of [element, ...element.querySelectorAll("*")]) {
      if (!(el instanceof HTMLElement)) continue;
      if (!unclipped) el.style.removeProperty("overflow-clip-margin");
      else {
        const style = getComputedStyle(el);
        if (style.overflowX === "clip" || style.overflowY === "clip")
          el.style.setProperty("overflow-clip-margin", "1000px", "important");
      }
    }
  }, unclip);

/**
 * Hides the boxes inside `article` that clip with `overflow: hidden` (its avatar, its icons, its handle), or shows
 * them again. The test never unclips them, and Chromium paints the avatar's rounded edge again, a few pixels off by a
 * shade, once an unclipped name's paint reaches over it under load: they are left out of both screenshots.
 */
const hideHidden = (article: Locator, hide: boolean): Promise<void> =>
  article.evaluate((element, hidden) => {
    for (const el of [element, ...element.querySelectorAll("*")]) {
      if (!(el instanceof HTMLElement || el instanceof SVGElement)) continue;
      const style = getComputedStyle(el);
      if (style.overflowX === "hidden" || style.overflowY === "hidden") el.style.visibility = hidden ? "hidden" : "";
    }
  }, hide);

/** Whether the page paints the same with every clip inside `article` taken away, but for what clips by hiding. */
async function paintsTheSameUnclipped(page: Page, article: Locator, viewport: Size): Promise<boolean> {
  const whole = { x: 0, y: 0, ...viewport };
  await hideHidden(article, true);
  const clipped = await shoot(page, whole);
  await unclipInside(article, true);
  const unclipped = await shoot(page, whole);
  await unclipInside(article, false);
  await hideHidden(article, false);
  return clipped.equals(unclipped);
}

test("stacked combining marks paint nothing outside their post, and marks that stack by right show uncut, at a phone's, a tablet's and a PC's width", async ({
  page,
  open,
}) => {
  const heavy = page.getByRole("article", { name: stacked("Zed", 60), exact: true });
  const scripts = page.getByRole("article", { name: "Nguyễn Thị Ẩn Ỗ ปู่ชื่น क्षत्रि بِسْمِ", exact: true });
  await open("design-system-stacked-marks--timeline");
  await expect(page.getByRole("article")).toHaveCount(4);
  await expect(heavy).toHaveCount(1);
  await expect(scripts).toHaveCount(1);

  for (const [name, width] of widths) {
    const viewport = await showAll(page, width);

    await test.step(`on ${name}, the post of stacked marks paints over nothing around its article`, async () => {
      await expect.poll(() => paintedAround(page, heavy, viewport)).toEqual([]);
    });

    await test.step(`on ${name}, the post in scripts paints the same with every clip inside it taken away`, async () => {
      await expect.poll(() => paintsTheSameUnclipped(page, scripts, viewport)).toBe(true);
    });
  }
});

test("a long display name cut short still ends with a painted ellipsis", async ({ page, open }) => {
  const name = "Bartholomew-Maximilian-Featherstonehaugh-Cholmondeley-Warner";
  const entry = page.getByRole("article", { name, exact: true });
  const text = entry.getByRole("link", { name, exact: true }).getByText(name, { exact: true });
  /** Cuts the name bare where it is cut, or with what its boxes say again. */
  const bare = (cut: boolean) =>
    text.evaluate((element, bared) => {
      for (let el: HTMLElement | null = element as HTMLElement; el !== null; el = el.parentElement)
        if (bared) el.style.setProperty("text-overflow", "clip", "important");
        else el.style.removeProperty("text-overflow");
    }, cut);
  await open("design-system-layout-parts--entry-parts");
  await expect.poll(() => cutShort(text)).toBe(true);
  // The ellipsis is painted: the name draws otherwise once it is cut bare.
  await expect
    .poll(async () => {
      const { box } = await boxesAtRest({ box: entry });
      const region = { x: box.left, y: box.top, width: box.width, height: box.height };
      const withEllipsis = await shoot(page, region);
      await bare(true);
      const cutBare = await shoot(page, region);
      await bare(false);
      return withEllipsis.equals(cutBare);
    })
    .toBe(false);
});
