// SPDX-License-Identifier: AGPL-3.0-only

// The top of the display under a bar of the system's (an installed app on iOS drawn under its status bar, #4328), which
// the browser tells by the safe area's top inset (`--safe-top`, styles.css): the page starts under it and nothing of
// what scrolls shows through it, the composer kept on Home and the sidebar are held under it, and the composer's
// screen on a phone keeps its head clear of it. With no inset, nothing moves.

import type { Locator, Page } from "@playwright/test";
import { boxOf } from "../boxes";
import { expect, pc, test } from "../test";

const inset = 59;
const home = "screens-timeline--normal";

/** Has the browser keep `top` px at the display's top for the system. */
async function barOver(page: Page, top: number): Promise<void> {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Emulation.setSafeAreaInsetsOverride", { insets: { top } });
}

const topOf = async (box: Locator) => Math.round((await boxOf(box)).top);
const scrollTo = (page: Page, top: number) =>
  page.evaluate((y) => {
    window.scrollTo({ top: y, behavior: "instant" });
  }, top);
/** Whether the point `y` px down the middle of the page is on an article. */
const postAt = (page: Page, y: number) =>
  page.evaluate((at) => {
    const strip = getComputedStyle(document.body, "::before");
    if (at < Number.parseFloat(strip.height) && strip.backgroundColor !== "rgba(0, 0, 0, 0)") return false;
    return document.elementFromPoint(innerWidth / 2, at)?.closest("article") !== null;
  }, y);

test("on a phone the timeline starts under the system's bar, and passes under a strip of its surface", async ({
  page,
  open,
}) => {
  await open(home, { width: 390, height: 800 });
  const main = page.getByRole("main");
  const announced = page.getByRole("link", { name: "2 unread announcements", exact: true });
  await expect.poll(() => topOf(main)).toBe(0);
  const before = await topOf(announced);

  await barOver(page, inset);
  await expect.poll(() => topOf(main)).toBe(inset);
  await expect.poll(() => topOf(announced)).toBe(before + inset);

  await scrollTo(page, 600);
  await expect.poll(() => postAt(page, inset + 20)).toBe(true);
  await expect.poll(() => postAt(page, inset - 5)).toBe(false);
});

test("on a phone the composer's screen keeps its head clear of the system's bar", async ({ page, open }) => {
  await open(home, { width: 390, height: 800 });
  await barOver(page, inset);
  await page.getByRole("button", { name: "New post", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect.poll(() => topOf(dialog)).toBe(0);
  const title = dialog.getByRole("heading", { name: "New post", exact: true });
  await expect.poll(() => topOf(title)).toBeGreaterThanOrEqual(inset);
});

test("the sidebar is held under the system's bar as the page scrolls", async ({ page, open }) => {
  await open(home, { width: pc, height: 1000 });
  const side = page.getByRole("navigation", { name: "Main", exact: true });
  await barOver(page, inset);
  await expect.poll(() => topOf(side)).toBe(inset);
  await scrollTo(page, 600);
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(200);
  await expect.poll(() => topOf(side)).toBe(inset);
});

test("the composer kept on Home is held under the system's bar", async ({ page, open }) => {
  await open("screens-composer-on-screen--at-rest", { width: pc, height: 800 });
  const composer = page.getByRole("region", { name: "New post", exact: true });
  await scrollTo(page, 600);
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(200);
  // Held at the viewport's top, a little of its own surface over it.
  await expect.poll(() => topOf(composer)).toBeLessThan(inset);
  const held = await topOf(composer);
  await barOver(page, inset);
  await expect.poll(() => topOf(composer)).toBe(held + inset);
});
