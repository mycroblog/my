// SPDX-License-Identifier: AGPL-3.0-only

// What each screenshot of list.ts shows: who looks, what is made for it first (stage.ts), the address it opens, what
// shows once the screen has loaded, and the viewport and the part of a shot that is not the whole desktop. A record by
// the names of list.ts, so that a name without its shot does not type-check.
//
// The shot of a feature is its screen alone, as the app lays it out on a narrow window (`pane`), so that the landing
// page shows it near its own size and it still reads on a phone; the home timeline is also shot whole on the desktop,
// and it and the notifications on a phone with its bar of places.

import { expect, type Browser, type Page } from "@playwright/test";
import type { ShotName } from "./list";
import type { Stage } from "./stage";

export type Shot = {
  /** The person of the scenario who looks at the screen. */
  as: string;
  /** Makes what the screen shows beyond the scenario, and returns the address to open. */
  open: (stage: Stage, browser: Browser) => Promise<string>;
  /** Waits until the screen shows what the shot is of. */
  ready: (page: Page) => Promise<void>;
  /** The viewport, where it is not the desktop's of the configuration. */
  viewport?: { width: number; height: number };
  /**
   * The most height of the top of the viewport that the shot keeps, where it leaves out the rest: it ends above the
   * first part that this line would cut (capture.ts, cleanCut).
   */
  clip?: number;
  /**
   * Whether the page keeps the run's own clock instead of the time of time.ts: the server counts what the page shows
   * in calendar months of the run (the totals of the costs and the income), which moving the times would cut apart.
   */
  ownClock?: true;
};

const heading = (page: Page, name: string) =>
  expect(page.getByRole("main").getByRole("heading", { level: 1, name, exact: true })).toBeVisible();

/** The home timeline with Sam's post of the loaf and Hana's boost of it. */
const homeReady = async (page: Page) => {
  await heading(page, "Home");
  const loaf = "A round loaf of sourdough on a wooden board, seen from above";
  await expect(page.getByRole("feed").getByRole("img", { name: loaf, exact: true })).not.toHaveCount(0);
};

/**
 * A feature's screen alone: the app's layout of a phone, whose top is kept, without the bar of places and the button of
 * a new post at its bottom; a phone's width, so that the landing page shows it near its own size on a phone too.
 */
const pane = { viewport: { width: 360, height: 820 }, clip: 660 } as const;

export const shots: Record<ShotName, Shot> = {
  home: {
    // The top of the desktop, ended above the photo of the loaf, which a cut through it would leave a part of.
    as: "yuki",
    open: () => Promise.resolve("/"),
    ready: homeReady,
    clip: 800,
  },
  // The installed web app on a phone: the width of a common phone, held upright, and about the height of the others.
  "home-phone": {
    as: "yuki",
    open: () => Promise.resolve("/"),
    ready: homeReady,
    viewport: { width: 390, height: 700 },
  },
  // The notifications on the same phone, where the push notifications lead.
  "notifications-phone": {
    as: "yuki",
    open: () => Promise.resolve("/notifications"),
    ready: async (page) => {
      await heading(page, "Notifications");
      await expect(page.getByRole("main").getByRole("link", { name: "#写真", exact: true })).not.toHaveCount(0);
    },
    viewport: { width: 390, height: 700 },
  },
  post: {
    // A window wider than a phone's: the post and its photo as large as the landing page shows a picture.
    ...pane,
    viewport: { width: 420, height: 820 },
    as: "hana",
    open: async (stage) => `/@yuki/status/${(await stage.post("yuki", "今朝の尾根")).id}`,
    ready: async (page) => {
      await expect(page.getByRole("main").getByText(/^@yuki That light! Which trail is this\?$/)).toBeVisible();
    },
  },
  reports: {
    // The four reports and no more: the queue's empty rest below them.
    ...pane,
    clip: 480,
    as: "marco",
    open: async (stage) => {
      await stage.reports();
      return "/moderation/reports";
    },
    ready: async (page) => {
      await heading(page, "Reports");
      await expect(page.getByRole("main").getByRole("table")).toBeVisible();
    },
  },
  supporters: {
    // Taller: on a phone the plans stand one over the other, and the first supporters listed under them stay in.
    viewport: { width: pane.viewport.width, height: 1000 },
    clip: 840,
    as: "ren",
    open: async (stage, browser) => {
      await stage.supporters(browser);
      return "/about/supporters";
    },
    ready: async (page) => {
      await heading(page, "Supporters");
    },
  },
  books: {
    ...pane,
    as: "sam",
    open: async (stage, browser) => {
      await stage.books(browser);
      return "/about/costs";
    },
    ownClock: true,
    ready: async (page) => {
      await heading(page, "Costs and income");
      await expect(page.getByRole("main").getByRole("table")).not.toHaveCount(0);
    },
  },
  events: {
    ...pane,
    as: "yuki",
    open: async (stage) => `/events/${await stage.event()}`,
    ready: async (page) => {
      await heading(page, "Fediverse meetup in Tokyo");
      await expect(page.getByRole("main").getByText("ليلى Layla", { exact: true })).toBeVisible();
    },
  },
  "voice-room": {
    ...pane,
    as: "kai",
    open: async (stage) => `/voice/${await stage.voiceRoom()}`,
    ready: async (page) => {
      await expect(page.getByRole("main").getByRole("button", { name: "Join", exact: true })).toBeVisible();
    },
  },
};
