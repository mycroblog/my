// SPDX-License-Identifier: AGPL-3.0-only

// The exchange rates on the real server (ADR-0067 §24; #4000, #4001): a fresh administrator chooses the base currency
// among the server's settings, adds a rate entered by hand (the server's rates are `native`) on the rates' screen,
// finds it among the rates in use and at the head of its pair's history, and reads it on the page of the rates in use,
// which they may read as a holder of `view_finance` whatever the server publishes. The pair is of the Swiss franc,
// which no other spec reads, and the rate the same on every run, so that a repeat on the same server finds what it
// expects. What the screens show in each state, the converted totals among them, is the stories' and the route tests'
// on the fake (web/app, finance.stories.tsx, finance-admin.stories.tsx, exchange-rates.dom.test.tsx).

import { runMyOn } from "../src/server/demo";
import { expect, test } from "./test";

/** The base currency of the server now (`my instance get`), empty where it was never set. */
function baseOf(envFile: string): string {
  try {
    return runMyOn(envFile, ["instance", "get", "finance_base_currency"]).trim();
  } catch {
    return "";
  }
}

/** Puts back what the test changed of the server's settings, whatever became of the test. */
const restores: (() => unknown)[] = [];
test.afterEach(async () => {
  for (const restore of restores.splice(0).toReversed()) await restore();
});

test("an administrator sets the base currency, adds a rate, and finds it in use, in its history and on the rates' page", async ({
  page,
  signIn,
  fresh,
}) => {
  const envFile = process.env["E2E_DEMO_ENV"];
  if (envFile === undefined) throw new Error("e2e: no demo server");
  const before = baseOf(envFile);
  runMyOn(envFile, ["instance", "set", "finance_base_currency", "-"], "");
  restores.push(() => runMyOn(envFile, ["instance", "set", "finance_base_currency", "-"], before));
  const admin = await fresh.person({ admin: true });
  await signIn(admin);
  const main = page.getByRole("main");

  // The base currency, under Finance among the general settings: none by default, then the yen.
  await page.goto("/admin/settings/general");
  const base = main.getByLabel("Base currency", { exact: true });
  await expect(base).toHaveValue("");
  await base.selectOption("JPY");
  const saved = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/v1/admin/settings" && r.request().method() === "PATCH",
  );
  await main.getByRole("button", { name: "Save", exact: true }).click();
  expect((await saved).status()).toBe(200);

  // A rate of the franc, from today (the form's date by default), on the rates' screen.
  await page.goto("/admin/finance/rates");
  await main.getByLabel("Currency", { exact: true }).selectOption("CHF");
  await main.getByLabel("1 CHF in JPY", { exact: true }).fill("171.25");
  const added = page.waitForResponse(
    (r) => new URL(r.url()).pathname === "/api/v1/admin/exchange_rates" && r.request().method() === "POST",
  );
  await main.getByRole("button", { name: "Add the rate", exact: true }).click();
  expect((await added).status()).toBe(201);
  const inUse = main
    .getByRole("navigation", { name: "Today's exchange rates", exact: true })
    .getByRole("link", { name: "1 CHF = ¥171.25", exact: true });
  await expect(inUse).toBeVisible();

  // Its pair's history, the last recorded first: the rate in use.
  await inUse.click();
  await expect(page).toHaveURL(/\/admin\/finance\/rates\/CHF-JPY$/);
  const current = main
    .getByRole("table", { name: "History", exact: true })
    .getByRole("row")
    .filter({ has: page.getByText("In use", { exact: true }) });
  await expect(current).toHaveCount(1);
  await expect(current).toContainText("¥171.25");

  // The page of the rates in use, which the administrator reads whatever the server publishes.
  await page.goto("/about/costs/rates");
  await expect(
    main
      .getByRole("list", { name: "Today's exchange rates", exact: true })
      .getByRole("listitem")
      .filter({ has: page.getByText("1 CHF = ¥171.25", { exact: true }) }),
  ).toContainText("Entered by the administrators");
});
