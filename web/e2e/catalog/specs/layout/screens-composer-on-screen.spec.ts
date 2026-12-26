// SPDX-License-Identifier: AGPL-3.0-only

// What holds in every state of the composer kept on Home (ADR-0110 §11, #4214), on the app's stories of it: axe finds
// nothing in either scheme, nothing scrolls sideways at any of the frame's widths, and the composer keeps what it holds
// inside it. How it is held, cut and written in is composer-on-screen.spec.ts's. The two are files of their own since
// CI's shards take the tests in the order of the files: these pages are the heaviest, and one shard would get them all.

import type { Page } from "@playwright/test";
import { expectNoComputedViolations } from "../axe";
import { expectNoSidewaysScroll, reachingOut } from "../boxes";
import { expect, from, groupsOf, pc, test } from "../test";

const tall = 800;

/** Returns once the story shows its composer with its tools, and posts under it. */
async function staged(page: Page): Promise<void> {
  const composer = page.getByRole("region", { name: "New post", exact: true });
  await expect(composer.getByRole("textbox", { name: "Text", exact: true })).toBeVisible();
  await expect(composer.getByRole("button")).not.toHaveCount(0);
  await expect(page.getByRole("article")).not.toHaveCount(0);
}

const walked = [
  "at-rest",
  "writing",
  "with-image",
  "four-images",
  "poll",
  "content-warning",
  "post-unsent",
  "further-down-tallest",
  "further-down-discarding",
  "further-down-posted",
];
for (const stories of groupsOf(walked, 3))
  test(`axe finds nothing in the composer on Home in either scheme, and it scrolls nothing sideways and keeps what it holds inside it: ${stories.join(", ")}`, async ({
    page,
    open,
  }) => {
    for (const story of stories)
      await test.step(story, async () => {
        await open(`screens-composer-on-screen--${story}`, { width: pc, height: tall });
        await staged(page);
        await expectNoComputedViolations(page);
        for (const width of [from.tablet, from.desktop, pc, from.tablet - 1, 320]) {
          await page.setViewportSize({ width, height: tall });
          await expectNoSidewaysScroll(page);
        }
        await page.setViewportSize({ width: from.tablet, height: tall });
        await staged(page);
        await expect
          .poll(async () => (await reachingOut(page)).filter((line) => line.includes("composer")))
          .toEqual([]);
      });
  });
