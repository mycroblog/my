// SPDX-License-Identifier: AGPL-3.0-only

// The stories of the finance screens (web/app/src/finance.stories.tsx) each show the state they are named by, on the
// fake API, each page centred on one month (ADR-0067 §25): the public page where nothing is published, with the funding
// meter alone, with the costs' totals alone, with the breakdown, the income and the balance and the meter against the
// administrators' goal, with the income and its members by plan alone, with an estimate and the meter against the
// month's costs, with the costs' breakdown alone, on the month before this one, with nothing recorded yet, for a
// visitor, loading and failing; and the finance page of a holder of `view_finance` with the settings' defaults, the
// items' names and notes, their notes alone, the members by plan, an estimate, the administrator's, a manager's way to
// the administration, a reader who may
// not read it, a visitor, loading and failing. What the screens do from each state is the app's route tests'
// (web/app/src/finance.dom.test.tsx); this is that the catalog shows each state for a review and a shot.

import type { Page } from "@playwright/test";
import { expect, pc, test } from "../test";

/** The story of the finance screens named `name`. */
const story = (name: string) => `screens-finance--${name}`;

const main = (page: Page) => page.getByRole("main");

const table = (page: Page, name: string | RegExp) =>
  main(page).getByRole("table", { name, exact: typeof name === "string" });

/** The month the page centres on, its table named by the month ("December 2026"). */
const theMonth = (page: Page) => table(page, /^[A-Z][a-z]+ \d{4}$/);

/** The heads of the month's rows. */
const rowsOfTheMonth = (page: Page) => theMonth(page).getByRole("rowheader");

/** The month's items: a month as the table heads it ("November 2026"). */
const itemsOf = /^[A-Z][a-z]+ \d{4} by item$/;

/** The row of the item VPS, its note under its name where it is shown. */
const vps = /^VPS(\s.*)?$/;

/** The rows of the month with the costs' breakdown: each category over its providers. */
const breakdown = [
  "Servers",
  "AWS",
  "Sakura Cloud",
  "Storage",
  "Backblaze",
  "Cloudflare",
  "Domain",
  "Gandi",
  "Email",
  "Postmark",
];

const states: readonly (readonly [string, (page: Page) => Promise<void>])[] = [
  [
    "public-private",
    async (page) => {
      await expect(main(page).getByText(/^This server does not publish its costs or income\.$/)).toBeVisible();
      await expect(main(page).getByRole("table")).toHaveCount(0);
      await expect(main(page).getByRole("meter")).toHaveCount(0);
    },
  ],
  [
    "public-meter-only",
    async (page) => {
      await expect(main(page).getByRole("heading", { name: "This month's funding", exact: true })).toBeVisible();
      await expect(
        main(page).getByRole("meter", { name: "Share of this month's target reached", exact: true }),
      ).toBeVisible();
      await expect(main(page).getByText(/^of [A-Z][a-z]+'s funding target$/)).toBeVisible();
      await expect(main(page).getByRole("table")).toHaveCount(0);
    },
  ],
  [
    "public-totals",
    async (page) => {
      await expect(rowsOfTheMonth(page)).toHaveText(["Costs"]);
      await expect(main(page).getByText(/^This server does not publish its income\.$/)).toBeVisible();
      await expect(main(page).getByText(/^Months are calendar months, with no time zone\.$/)).toBeVisible();
      await expect(
        main(page).getByText(/^AWS bills by calendar month in UTC, and its bills count as billed\.$/),
      ).toHaveCount(0);
    },
  ],
  [
    "public-breakdown",
    async (page) => {
      await expect(main(page).getByRole("heading", { level: 2, name: "Costs and income", exact: true })).toBeVisible();
      await expect(rowsOfTheMonth(page)).toHaveText(["Income", ...breakdown, "Total costs", "Balance"]);
      await expect(
        main(page).getByText(/^AWS bills by calendar month in UTC, and its bills count as billed\.$/),
      ).toBeVisible();
      await expect(main(page).getByText(/^Income through Stripe counts on its date in UTC\.$/)).toBeVisible();
      await expect(main(page).getByText(/^Who paid what is never shown\.$/)).toBeVisible();
      await expect(main(page).getByText(/^¥[\d,]+ of the ¥20,000 monthly goal$/)).toBeVisible();
      await expect(
        main(page).getByText(/^The goal is an amount the administrators set, not this month's costs\.$/),
      ).toBeVisible();
      await expect(main(page).getByRole("heading", { name: "Every month", exact: true })).toBeVisible();
    },
  ],
  [
    "public-income-only",
    async (page) => {
      await expect(rowsOfTheMonth(page)).toHaveText(["Income"]);
      await expect(main(page).getByText(/^This server does not publish its costs\.$/)).toBeVisible();
      await expect(table(page, "Members by plan").getByRole("rowheader")).toHaveText(["Supporter", "Patron"]);
    },
  ],
  [
    "public-estimated",
    async (page) => {
      await expect(theMonth(page).getByRole("row", { name: /^AWS(\s.*)?Estimate(\s.*)?$/ })).toBeVisible();
      await expect(main(page).getByRole("meter")).toBeVisible();
      // The meter, counted in dollars against the month's costs, says once what an estimate means.
      await expect(
        main(page).getByText(/^\$[\d,.]+ of [A-Z][a-z]+'s \$[\d,.]+ costs(This month's costs include an estimate.*)?$/),
      ).toBeVisible();
      await expect(
        main(page).getByText(/^.*This month's costs include an estimate, so this may change\.$/),
      ).toHaveCount(1);
    },
  ],
  [
    "public-costs-breakdown",
    async (page) => {
      await expect(rowsOfTheMonth(page)).toHaveText([...breakdown, "Total costs"]);
      await expect(main(page).getByText(/^This server does not publish its income\.$/)).toBeVisible();
    },
  ],
  [
    "public-last-month",
    async (page) => {
      // A month before this one: Next month leads on, and the month is not the open one.
      const month = main(page).getByRole("navigation", { name: "Month", exact: true });
      await expect(month.getByRole("link", { name: "Next month", exact: true })).toBeVisible();
      await expect(month.getByText("So far", { exact: true })).toHaveCount(0);
      await expect(table(page, "Members by plan")).toBeVisible();
    },
  ],
  [
    "public-nothing-yet",
    async (page) => {
      await expect(main(page).getByText(/^Nothing was recorded for [A-Z][a-z]+ \d{4}\.$/)).toBeVisible();
      await expect(main(page).getByRole("link", { name: "Previous month", exact: true })).toHaveCount(0);
    },
  ],
  [
    "public-visitor",
    async (page) => {
      await expect(rowsOfTheMonth(page)).toHaveText(["Income", ...breakdown, "Total costs", "Balance"]);
    },
  ],
  [
    "public-loading",
    async (page) => {
      // The slot's busy status, named by what loads, in place of the month.
      await expect(
        main(page)
          .getByRole("status")
          .filter({ hasText: /^Loading the totals…$/ }),
      ).toHaveAttribute("aria-busy", "true");
    },
  ],
  [
    "public-error",
    async (page) => {
      await expect(main(page).getByRole("alert")).toHaveText(/^The totals could not be loaded\.\s*Try again$/);
    },
  ],
  [
    "finance",
    async (page) => {
      await expect(main(page).getByRole("heading", { level: 2, name: "Server finances", exact: true })).toBeVisible();
      await expect(rowsOfTheMonth(page)).toHaveText(["Income", ...breakdown, "Total costs", "Balance"]);
      await expect(table(page, itemsOf)).toHaveCount(0);
      await expect(table(page, "Members by plan")).toHaveCount(0);
      await expect(main(page).getByRole("link", { name: "Manage costs and income", exact: true })).toHaveCount(0);
    },
  ],
  [
    "finance-manager",
    async (page) => {
      await expect(main(page).getByRole("link", { name: "Manage costs and income", exact: true })).toHaveAttribute(
        "href",
        "/admin/finance",
      );
    },
  ],
  [
    "finance-names-notes",
    async (page) => {
      const items = table(page, itemsOf);
      await expect(items.getByRole("rowheader", { name: vps })).toBeVisible();
      await expect(items.getByText("2 vCPU, 4 GB, Tokyo zone", { exact: true })).toBeVisible();
      await expect(items.getByRole("columnheader")).toHaveText(["Item", "Provider", "Category", "Amount"]);
    },
  ],
  [
    "finance-notes-only",
    async (page) => {
      const items = table(page, itemsOf);
      await expect(items.getByRole("columnheader")).toHaveText(["Provider", "Category", "Amount"]);
      await expect(items.getByText("2 vCPU, 4 GB, Tokyo zone", { exact: true })).toBeVisible();
      await expect(items.getByRole("rowheader", { name: vps })).toHaveCount(0);
    },
  ],
  [
    "finance-plans",
    async (page) => {
      await expect(table(page, "Members by plan").getByRole("rowheader")).toHaveText(["Supporter", "Patron"]);
      await expect(table(page, "Members by plan").getByRole("cell")).toHaveText(["2 members", "2 members"]);
      await expect(table(page, itemsOf)).toHaveCount(0);
    },
  ],
  [
    "finance-plans-none",
    async (page) => {
      await expect(main(page).getByRole("heading", { name: "Members by plan", exact: true })).toBeVisible();
      await expect(main(page).getByText(/^No plan has members yet\.$/)).toBeVisible();
      await expect(table(page, "Members by plan")).toHaveCount(0);
    },
  ],
  [
    "finance-estimated",
    async (page) => {
      await expect(theMonth(page).getByRole("row", { name: /^AWS(\s.*)?Estimate(\s.*)?$/ })).toBeVisible();
    },
  ],
  [
    "finance-admin",
    async (page) => {
      await expect(table(page, itemsOf).getByRole("rowheader", { name: vps })).toBeVisible();
      await expect(table(page, "Members by plan")).toBeVisible();
    },
  ],
  [
    "finance-forbidden",
    async (page) => {
      await expect(
        main(page).getByText(
          /^Only people allowed to read this server's finances can see this page\. To read them, ask the server's administrators\.$/,
        ),
      ).toBeVisible();
      await expect(main(page).getByRole("table")).toHaveCount(0);
    },
  ],
  [
    "finance-visitor",
    async (page) => {
      await expect(main(page).getByRole("link", { name: "Sign in", exact: true })).toBeVisible();
      await expect(main(page).getByRole("table")).toHaveCount(0);
    },
  ],
  [
    "finance-loading",
    async (page) => {
      // The slot's busy status, named by what loads, in place of the month.
      await expect(
        main(page)
          .getByRole("status")
          .filter({ hasText: /^Loading the totals…$/ }),
      ).toHaveAttribute("aria-busy", "true");
    },
  ],
  [
    "finance-error",
    async (page) => {
      await expect(main(page).getByRole("alert")).toHaveText(/^The totals could not be loaded\.\s*Try again$/);
    },
  ],
];

// One page walks the stories, a step each: a page of its own per story would cost the catalog's run its time limit.
test("each story of the finance screens shows its state", async ({ page, open }) => {
  for (const [name, shows] of states)
    await test.step(name, async () => {
      await open(story(name), { width: pc });
      await shows(page);
    });
});
