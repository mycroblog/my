// SPDX-License-Identifier: AGPL-3.0-only

// The editor of the navigation's order (#3913) under a mouse: a place dragged by its handle and let go over the lower
// half of another row lands after that row, the divider too, and the editor says where the place is now. Only a
// browser drags: React Aria finds where a drag would drop from the rows' boxes, which no DOM simulation lays out. The
// buttons and the keyboard are web/app/src/navigation-settings.dom.test.tsx's.

import type { Page } from "@playwright/test";
import { expect, test } from "../test";

const story = "design-system-nav-order--order";

/** The editor's list. */
const grid = (page: Page) => page.getByRole("grid", { name: "Order of the navigation", exact: true });

/** The names of the list's rows, in their order, read once: wait for a change with `expect.poll`. */
const rows = (page: Page) =>
  grid(page)
    .getByRole("row")
    .evaluateAll((all) => all.map((row) => row.ariaLabel ?? ""));

/**
 * The names of the list's rows once it has drawn them: the story is drawn before React Aria has built the list's rows
 * (a collection renders its items after the list), so a read right after `open` may find none.
 */
async function drawnRows(page: Page): Promise<string[]> {
  await expect.poll(async () => (await rows(page)).length).toBeGreaterThan(0);
  return rows(page);
}

/** Drags the row of `name` by its handle with the mouse, and lets it go over the lower part of the row of `over`. */
async function drag(page: Page, name: string, over: string): Promise<void> {
  const handle = grid(page).getByRole("button", { name: `Drag ${name}`, exact: true });
  const target = grid(page).getByRole("row", { name: over, exact: true });
  const from = await handle.boundingBox();
  const to = await target.boundingBox();
  if (from === null || to === null) throw new Error(`test: the row of ${name} or of ${over} is not drawn`);
  // The mouse itself, not `dragTo`: the row's content covers the row, which `dragTo` reads as a covered target.
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(to.x + to.width / 2, to.y + to.height * 0.8, { steps: 8 });
  await page.mouse.up();
}

test("a place dragged by its handle with the mouse lands after the row it is let go over, and says where it is", async ({
  page,
  open,
}) => {
  await open(story);
  const before = await drawnRows(page);
  expect(before.slice(0, 4)).toEqual(["Home", "Notifications", "Local", "Federated"]);

  await drag(page, "Home", "Local");

  await expect
    .poll(async () => (await rows(page)).slice(0, 4))
    .toEqual(["Notifications", "Local", "Home", "Federated"]);
  await expect(page.getByRole("status").filter({ hasText: "Home: 3 of 16" })).toHaveCount(1);
});

test("the divider dragged by its handle with the mouse takes the places it passes into the menu", async ({
  page,
  open,
}) => {
  await open(story);
  const before = await drawnRows(page);
  const divider = before.indexOf("From here, in the menu");
  expect(before[divider - 1]).toBe("Profile");

  await drag(page, "From here, in the menu", "Federated");

  await expect
    .poll(async () => {
      const after = await rows(page);
      const at = after.indexOf("From here, in the menu");
      return { before: after[at - 1], profileAfter: after.indexOf("Profile") > at };
    })
    .toEqual({ before: "Federated", profileAfter: true });
});
