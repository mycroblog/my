// SPDX-License-Identifier: AGPL-3.0-only

// The frame's mark (FrameMark in shell.tsx) with a server's own logo in place of the built-in wordmark: the logo is
// drawn as the wordmark is, at the mark's height and as wide as its ratio makes it, inside the place the mark has (the
// rail from `tablet`, the sidebar from `desktop`); where that place is narrower, it shrinks whole, keeping its ratio.
// On a phone the frame shows no mark. The stories: `home` (the built-in wordmark), `wide-logo` (1160 by 668, ratio
// 1.74, a light and a dark version) and `long-logo` (four times as wide as it is tall, wider than the rail).

import { setTheme } from "../axe";
import { atRest, boxesAtRest, type Box } from "../boxes";
import type { Locator, Page } from "@playwright/test";
import { expect, from, minimum, pc, test } from "../test";

/** The mark (a link named by the stories' server), the navigation that holds it, and the image it shows. */
const partsOf = (page: Page) => {
  const navigation = page.getByRole("navigation", { name: "Main", exact: true });
  const mark = navigation.getByRole("link", { name: "my.example", exact: true });
  // The images are decorative, one per scheme: the scheme's own is the one shown, the other hidden from every reader.
  const image = mark.getByRole("presentation");
  return { navigation, mark, image };
};

/** How far two lengths may be apart and still be the same: the rounding of a layout to device pixels. */
const pixel = 1;

const ratioOf = (box: Box) => box.width / box.height;

/**
 * The box of what an image paints, in the viewport: its element's box, or less of it where the image is fitted into it
 * (`object-fit`) at its own ratio, placed by `object-position`. A box wider than the picture it fits is not a wider
 * picture.
 */
const paintedOf = (image: Locator): Promise<Box> =>
  image.evaluate((element) => {
    const img = element as HTMLImageElement;
    const box = img.getBoundingClientRect();
    const style = getComputedStyle(img);
    const [natural, wide, tall] = [img.naturalWidth / img.naturalHeight, box.width, box.height];
    let [width, height] = [wide, tall];
    const fitted = style.objectFit === "contain" || style.objectFit === "scale-down" || style.objectFit === "cover";
    if (fitted && natural > 0) {
      const byWidth = style.objectFit === "cover" ? wide / natural >= tall : wide / natural <= tall;
      [width, height] = byWidth ? [wide, wide / natural] : [tall * natural, tall];
    }
    const [x, y] = style.objectPosition.split(" ").map((part) => (part.endsWith("%") ? parseFloat(part) / 100 : 0.5));
    const left = box.left + (wide - width) * (x ?? 0.5);
    const top = box.top + (tall - height) * (y ?? 0.5);
    return { left, top, right: left + width, bottom: top + height, width, height };
  });

/** What the image paints once two reads in a row agree. */
const paintedAtRest = (image: Locator): Promise<Box> => atRest(() => paintedOf(image));

/** Where `inner` reaches past `outer`, by side, within the rounding of a layout; empty when it is inside. */
const past = (inner: Box, outer: Box): string[] =>
  [
    inner.left < outer.left - 0.75 ? `left by ${String(outer.left - inner.left)}` : "",
    inner.right > outer.right + 0.75 ? `right by ${String(inner.right - outer.right)}` : "",
    inner.top < outer.top - 0.75 ? `top by ${String(outer.top - inner.top)}` : "",
    inner.bottom > outer.bottom + 0.75 ? `bottom by ${String(inner.bottom - outer.bottom)}` : "",
  ].filter((side) => side !== "");

const widths = [
  ["tablet", from.tablet],
  ["PC", pc],
] as const;

test("a wide logo is drawn at the built-in mark's height, as wide as its ratio of 1.74, at tablet and PC widths", async ({
  page,
  open,
}) => {
  const { navigation, mark, image } = partsOf(page);

  // The built-in wordmark's height at each width.
  await open("design-system-shell--home", { width: pc });
  const builtIn: Record<string, number> = {};
  for (const [name, width] of widths) {
    await page.setViewportSize({ width, height: 640 });
    await expect(image).toHaveCount(1);
    builtIn[name] = (await paintedAtRest(image)).height;
  }

  await open("design-system-shell--wide-logo", { width: pc });
  for (const [name, width] of widths)
    await test.step(name, async () => {
      await page.setViewportSize({ width, height: 640 });
      await expect(image).toHaveCount(1);
      const boxes = await boxesAtRest({ navigation, mark, image });
      const painted = await paintedAtRest(image);
      const height = builtIn[name] ?? 0;
      expect(height).toBeGreaterThan(0);
      expect({ name, height: painted.height, off: Math.abs(painted.height - height) <= pixel }).toEqual({
        name,
        height: painted.height,
        off: true,
      });
      expect(ratioOf(painted)).toBeCloseTo(1160 / 668, 1);
      expect({ name, past: past(painted, boxes.image) }).toEqual({ name, past: [] });
      expect({ name, past: past(boxes.image, boxes.mark) }).toEqual({ name, past: [] });
      expect({ name, past: past(boxes.image, boxes.navigation) }).toEqual({ name, past: [] });
    });
});

test("in the dark scheme the frame shows the dark version of the logo, at the same size as the light one", async ({
  page,
  open,
}) => {
  const { image } = partsOf(page);
  const shown = async () => {
    await expect(image).toHaveCount(1);
    return atRest(async () => ({
      src: await image.evaluate((element) => (element as HTMLImageElement).currentSrc),
      box: await paintedOf(image),
    }));
  };

  await open("design-system-shell--wide-logo", { width: pc });
  await setTheme(page, "light");
  const light = await shown();
  await setTheme(page, "dark");
  const dark = await shown();

  expect(light.src).not.toBe("");
  expect(dark.src).not.toBe("");
  expect(dark.src).not.toBe(light.src);
  expect(Math.abs(dark.box.height - light.box.height)).toBeLessThanOrEqual(pixel);
  expect(Math.abs(dark.box.width - light.box.width)).toBeLessThanOrEqual(pixel);
});

test("a logo wider than the rail shrinks whole to fit it, keeping its ratio of 4, and stays inside the sidebar", async ({
  page,
  open,
}) => {
  const { navigation, mark, image } = partsOf(page);

  await open("design-system-shell--long-logo", { width: from.tablet });

  await test.step("tablet: inside the mark and the rail, its ratio kept", async () => {
    await expect(image).toHaveCount(1);
    const boxes = await boxesAtRest({ navigation, mark, image });
    const painted = await paintedAtRest(image);
    expect(painted.width).toBeGreaterThan(0);
    // Nothing of it is cut off by its own box, the mark's or the rail's.
    expect(past(painted, boxes.image)).toEqual([]);
    expect(past(boxes.image, boxes.mark)).toEqual([]);
    expect(past(boxes.image, boxes.navigation)).toEqual([]);
    expect(ratioOf(painted)).toBeCloseTo(4, 1);
  });

  await test.step("PC: inside the sidebar, its ratio kept", async () => {
    await page.setViewportSize({ width: pc, height: 640 });
    await expect(image).toHaveCount(1);
    const boxes = await boxesAtRest({ navigation, mark, image });
    const painted = await paintedAtRest(image);
    expect(past(painted, boxes.image)).toEqual([]);
    expect(past(boxes.image, boxes.mark)).toEqual([]);
    expect(past(boxes.image, boxes.navigation)).toEqual([]);
    expect(ratioOf(painted)).toBeCloseTo(4, 1);
  });
});

test("on a phone the frame shows no mark, with a server's logo or without", async ({ page, open }) => {
  const { mark } = partsOf(page);
  for (const id of ["design-system-shell--home", "design-system-shell--wide-logo", "design-system-shell--long-logo"])
    await test.step(id, async () => {
      await open(id, { width: minimum });
      await expect(mark).toBeHidden();
      await page.setViewportSize({ width: from.tablet - 1, height: 640 });
      await expect(mark).toBeHidden();
    });
});
