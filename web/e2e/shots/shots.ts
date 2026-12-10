// SPDX-License-Identifier: AGPL-3.0-only

// What each screenshot of list.ts shows: who looks, what is made for it first (stage.ts), the address it opens, what
// shows once the screen has loaded, and the part of the shot that is not the whole desktop. A record by the names of
// list.ts, so that a name without its shot does not type-check.

import { expect, type Page } from "@playwright/test";
import type { ShotName } from "./list";
import type { Stage } from "./stage";

export type Shot = {
  /** The person of the scenario who looks at the screen. */
  as: string;
  /** Makes what the screen shows beyond the scenario, and returns the address to open. */
  open: (stage: Stage) => Promise<string>;
  /** Waits until the screen shows what the shot is of. */
  ready: (page: Page) => Promise<void>;
  /**
   * The most height of the top of the viewport that the shot keeps, where it leaves out the rest: it ends above the
   * first part that this line would cut (capture.ts, cleanCut).
   */
  clip?: number;
};

/** The home timeline with Sam's post of the loaf and Hana's boost of it. */
const homeReady = async (page: Page) => {
  await expect(page.getByRole("main").getByRole("heading", { level: 1, name: "Home", exact: true })).toBeVisible();
  const loaf = "A round loaf of sourdough on a wooden board, seen from above";
  await expect(page.getByRole("feed").getByRole("img", { name: loaf, exact: true })).not.toHaveCount(0);
};

export const shots: Record<ShotName, Shot> = {
  home: {
    // The top of the desktop, ended above the photo of the loaf, which a cut through it would leave a part of.
    as: "yuki",
    open: () => Promise.resolve("/"),
    ready: homeReady,
    clip: 800,
  },
};
