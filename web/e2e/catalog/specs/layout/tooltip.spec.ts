// SPDX-License-Identifier: AGPL-3.0-only

// Where the tooltip that names an icon stands (tooltip.tsx): whole inside the viewport and clear of its icon, at every
// edge and in either direction; over an emoji of the picker; beside the rail, toward the content; and nowhere where the sidebar shows the label.

import type { Locator, Page } from "@playwright/test";
import { boxesAtRest, viewportBox, type Box } from "../boxes";
import { expect, from, minimum, pc, test } from "../test";

/** Rests the pointer on `icon`; it moved on the page before, as a reader's has, or React Aria takes it for no pointer. */
async function rest(page: Page, icon: Locator): Promise<void> {
  await page.mouse.move(0, 0);
  await icon.hover();
}

/** Rests the pointer on `icon` and gives its box and its tooltip's, at rest. */
async function tipOf(page: Page, icon: Locator): Promise<{ icon: Box; tip: Box }> {
  await rest(page, icon);
  const tip = page.getByRole("tooltip");
  await expect(tip).toHaveCount(1);
  await expect(tip).toBeVisible();
  return boxesAtRest({ icon, tip });
}

const apart = (a: Box, b: Box) => a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top;

for (const locale of ["en", "ar-XB"] as const)
  test(`at the edges of the viewport a tooltip is whole and clear of its icon, in ${locale}`, async ({
    page,
    open,
  }) => {
    await open("design-system-tooltip--edges", { locale });
    const icons = [
      page.getByRole("button", { name: "Back to the timeline", exact: true }),
      page.getByRole("button", { name: "Close the conversation", exact: true }),
      page.getByRole("img", { name: "Public, on this server and others", exact: true }),
      page.getByRole("button", { name: "More for this post", exact: true }),
      page.getByRole("button", {
        name: "Bookmark, and find it again among everything you have kept on this server",
        exact: true,
      }),
      page.getByRole("button", { name: "Reply to everyone, 12", exact: true }),
      page.getByRole("button", { name: /^Add to favourites, .+$/ }),
    ];
    const viewport = await viewportBox(page);
    for (const icon of icons) {
      const boxes = await tipOf(page, icon);
      expect(boxes.tip.left).toBeGreaterThanOrEqual(0);
      expect(boxes.tip.top).toBeGreaterThanOrEqual(0);
      expect(boxes.tip.right).toBeLessThanOrEqual(viewport.right);
      expect(boxes.tip.bottom).toBeLessThanOrEqual(viewport.bottom);
      expect(apart(boxes.icon, boxes.tip)).toBe(true);
    }
  });

test("the tooltip of a post's action stands under it, off the post's text", async ({ page, open }) => {
  await open("app-components-post--default", { width: 600 });
  const { icon, tip } = await tipOf(page, page.getByRole("button", { name: "Reply, 1", exact: true }));
  expect(tip.top).toBeGreaterThanOrEqual(icon.bottom);
});

for (const locale of ["en", "ar-XB"] as const)
  test(`a place of the rail is named beside it, toward the content, in ${locale}`, async ({ page, open }) => {
    await open("design-system-shell--home", { locale, width: from.tablet, height: 800 });
    const place = page.getByRole("link", { name: "Home", exact: true });
    const { icon, tip } = await tipOf(page, place);
    if (locale === "en") expect(tip.left).toBeGreaterThanOrEqual(icon.right);
    else expect(tip.right).toBeLessThanOrEqual(icon.left);
    // Beside the middle of the place.
    expect(Math.abs((tip.top + tip.bottom) / 2 - (icon.top + icon.bottom) / 2)).toBeLessThanOrEqual(1);
  });

test("a place of the sidebar, whose label shows, has no tooltip", async ({ page, open }) => {
  await open("design-system-shell--home", { width: pc, height: 800 });
  // The pointer rests on the stream's mark first, so that the next tooltip would show without a wait.
  await rest(page, page.getByRole("img", { name: "Connected", exact: true }));
  await expect(page.getByRole("tooltip")).toHaveText("Connected");
  await page.getByRole("link", { name: "Home", exact: true }).hover();
  await expect(page.getByRole("tooltip")).toHaveCount(0);
});

test("a place of the tab bar is named over the bar", async ({ page, open }) => {
  await open("design-system-shell--home", { width: minimum, height: 640 });
  const { icon, tip } = await tipOf(page, page.getByRole("link", { name: "Home", exact: true }));
  expect(tip.bottom).toBeLessThanOrEqual(icon.top);
  expect(tip.left).toBeGreaterThanOrEqual(0);
});

for (const locale of ["en", "ar-XB"] as const)
  test(`the tooltip of the emoji picker is whole and clear of its emoji, in ${locale}`, async ({ page, open }) => {
    await open("design-system-emoji-picker--popover", { locale });
    const viewport = await viewportBox(page);
    for (const name of ["eyes", ":party:", ":blobwave:", ":blobheart:"]) {
      const { icon, tip } = await tipOf(page, page.getByRole("gridcell", { name, exact: true }));
      expect(tip.left).toBeGreaterThanOrEqual(0);
      expect(tip.top).toBeGreaterThanOrEqual(0);
      expect(tip.right).toBeLessThanOrEqual(viewport.right);
      expect(tip.bottom).toBeLessThanOrEqual(viewport.bottom);
      expect(apart(icon, tip)).toBe(true);
    }
  });

test("the pointer goes through the tooltip of an emoji to the emoji it lies over", async ({ page, open }) => {
  await open("design-system-emoji-picker--popover");
  const { tip } = await tipOf(page, page.getByRole("gridcell", { name: ":blobwave:", exact: true }));
  const { under } = await boxesAtRest({ under: page.getByRole("gridcell", { name: ":mycro:", exact: true }) });
  expect(apart(tip, under)).toBe(false);
  await page.mouse.move(
    (Math.max(tip.left, under.left) + Math.min(tip.right, under.right)) / 2,
    (Math.max(tip.top, under.top) + Math.min(tip.bottom, under.bottom)) / 2,
  );
  await expect(page.getByRole("tooltip")).toHaveText(":mycro:");
});
