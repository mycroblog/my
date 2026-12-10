// SPDX-License-Identifier: AGPL-3.0-only

// The finance on the real server (#3246, FR-902, FR-903, FR-916, FR-917): a fresh administrator records a monthly cost
// with a provider of its own, and the server publishes its costs' breakdown; a visitor reads at /about/costs, in the
// table of the month the page centres on, the published total costs the API answers for that month and the cost's
// provider among its rows; the administrator tips the server once on the fake payment provider's checkout, which the
// server records as income; and as a holder of `view_finance` reads at /finance the month's total costs and income the
// API answers them, with the item's name among the month's items. What the screens show in each state is the stories'
// and the route tests' on the fake (web/app, finance.stories.tsx, finance.dom.test.tsx).

import { randomUUID } from "node:crypto";
import { ProblemError } from "@mycroblog/mykit";
import type { Page } from "@playwright/test";
import { signIn as apiSignIn } from "../src/seed/sign-in";
import { runMyOn } from "../src/server/demo";
import { expect, test } from "./test";

type Money = { amount: string; currency: string };

/** What the server publishes of its costs now (`my instance get`), `private` where it was never set. */
function visibilityOf(envFile: string): string {
  try {
    return runMyOn(envFile, ["instance", "get", "finance_visibility"]).trim();
  } catch {
    return "private";
  }
}

/** Puts back what the test changed of the server's settings, whatever became of the test, the last change first. */
const restores: (() => unknown)[] = [];
test.afterEach(async () => {
  for (const restore of restores.splice(0).toReversed()) await restore();
});

/** The amounts as the screen writes them, in en. */
const written = (amounts: readonly Money[]) =>
  amounts.map((m) => new Intl.NumberFormat("en", { style: "currency", currency: m.currency }).format(Number(m.amount)));

/** The name of the month labelled `label` (`2026-11`) as its table is named ("November 2026"). */
function monthName(label: string): string {
  const [year = 0, month = 1] = label.split("-").map(Number);
  return new Intl.DateTimeFormat("en", { timeZone: "UTC", year: "numeric", month: "long" }).format(
    Date.UTC(year, month - 1, 1),
  );
}

/**
 * Opens `path` and returns the month it centres on (`2026-12`): the latest month of the totals the page asked `api`
 * (its path, `/api/v1/…/cost_totals`) for, as `get` answers its query, once the page's choice of month holds it.
 */
async function openMonth(
  page: Page,
  path: string,
  api: string,
  get: (query: Record<string, string>) => Promise<{ periods: { label: string }[] } | undefined>,
): Promise<string> {
  const asked = page.waitForRequest((r) => new URL(r.url()).pathname === api);
  await page.goto(path);
  const month = (await get(Object.fromEntries(new URL((await asked).url()).searchParams)))?.periods.at(-1)?.label;
  if (month === undefined) throw new Error(`e2e: the server answered no period to ${api}`);
  await expect(
    page
      .getByRole("main")
      .getByRole("navigation", { name: "Month", exact: true })
      .getByRole("combobox", { name: "Month", exact: true }),
  ).toHaveValue(month);
  return month;
}

/** The query of the totals of the month labelled `label` alone, as the API takes it. */
const monthQuery = (label: string) => ({ granularity: "month" as const, from: `${label}-01`, to: `${label}-01` });

/** The table of the month labelled `label`, named by the month. */
const monthTable = (page: Page, label: string) =>
  page.getByRole("main").getByRole("table", { name: monthName(label), exact: true });

/** The row headed `head` of the table of the month labelled `label`. */
const monthRow = (page: Page, label: string, head: string) =>
  monthTable(page, label)
    .getByRole("row")
    .filter({ has: page.getByRole("rowheader", { name: head, exact: true }) });

/** The one period of the totals `answer`, which the server answered to the query of one month. */
function onlyPeriod<P>(answer: { periods: P[] } | undefined, label: string): P {
  const period = answer?.periods.at(-1);
  if (period === undefined) throw new Error(`e2e: the server answered no period for ${label}`);
  return period;
}

test("a visitor reads the published totals, and a holder of view_finance the finance totals", async ({
  page,
  signIn,
  fresh,
  baseURL,
}) => {
  const envFile = process.env["E2E_DEMO_ENV"];
  if (envFile === undefined || baseURL === undefined) throw new Error("e2e: no demo server");
  const id = randomUUID().slice(0, 8);
  const provider = `E2E Cloud ${id}`;
  const name = `E2E hosting ${id}`;

  // The server publishes its costs' totals and their breakdown while the test runs, and keeps them as it did after it,
  // so that no other spec depends on the order; a fresh administrator records a monthly cost.
  const before = visibilityOf(envFile);
  runMyOn(envFile, ["instance", "set", "finance_visibility", "-"], "breakdown");
  restores.push(() => runMyOn(envFile, ["instance", "set", "finance_visibility", "-"], before));
  await expect
    .poll(
      async () =>
        ((await (await page.request.get("/api/v1/instance")).json()) as Record<string, unknown>)["finance_visibility"],
    )
    .toBe("breakdown");
  const admin = await fresh.person({ admin: true });
  const api = await apiSignIn(baseURL, admin);
  const created = await api.POST("/admin/cost_items", {
    body: {
      schedule: "months",
      interval: 1,
      starts_on: "2025-01-01",
      name,
      provider,
      category: "compute",
      price: { amount: "1200", currency: "JPY" },
    },
  });
  expect(created.error).toBeUndefined();

  // A visitor: the published total costs of the month the page centres on, as the API answers them for that month, and
  // the cost's provider among the month's rows.
  const month = await openMonth(
    page,
    "/about/costs",
    "/api/v1/instance/cost_totals",
    async (q) =>
      (await (await page.request.get(`/api/v1/instance/cost_totals?${new URLSearchParams(q)}`)).json()) as {
        periods: { label: string }[];
      },
  );
  const query = monthQuery(month);
  const published = onlyPeriod(
    (await (await page.request.get(`/api/v1/instance/cost_totals?${new URLSearchParams(query)}`)).json()) as {
      periods: { totals: Money[] }[];
    },
    month,
  );
  expect(published.totals.length).toBeGreaterThan(0);
  for (const figure of written(published.totals))
    await expect(monthRow(page, month, "Total costs")).toContainText(figure);
  await expect(monthTable(page, month).getByRole("rowheader", { name: provider, exact: true })).toBeVisible();

  // The administrator tips the server ¥1,000 on the fake provider's checkout, with the supporter program and the tips
  // on as the supporters' spec has them; the payment the provider books is the server's income.
  await fresh.supporterProgram();
  const tipAmount = { amount: "1000", currency: "JPY" };
  const tip = await api.POST("/supporter/tips", { body: { amount: tipAmount } });
  expect(tip.error).toBeUndefined();
  await signIn(admin);
  await page.goto(tip.data?.redirect_url ?? "");
  await page.getByRole("button", { name: "Pay", exact: true }).click();
  // The return from the checkout reads the tip again until it is paid, as the tip's screen does.
  const tipId = tip.data?.tip_id ?? "";
  await expect
    .poll(async () => (await api.GET("/supporter/tips/{id}", { params: { path: { id: tipId } } })).data?.state, {
      message: "the tip is paid",
    })
    .toBe("paid");
  // The provider books the payment's money among its changes, which the server reads at its reconciliation: the
  // administrator asks for one now, as the server's settings let them. The server takes one an hour: a repeat of this
  // spec on the same server (--repeat-each) is refused with 429, and reads the income an earlier run of the hour booked.
  try {
    const reconciled = await api.POST("/admin/payment_reconciliation/runs");
    expect(reconciled.response.status).toBe(202);
  } catch (e) {
    if (!(e instanceof ProblemError && e.status === 429)) throw e;
  }

  // The administrator, who holds view_finance: the month's total costs the API answers them, and the item by its name
  // among the month's items.
  const viewed = await openMonth(
    page,
    "/finance",
    "/api/v1/finance/cost_totals",
    async (q) =>
      (
        await api.GET("/finance/cost_totals", {
          params: { query: q as { granularity: "month"; from: string; to: string } },
        })
      ).data,
  );
  const own = monthQuery(viewed);
  const finance = onlyPeriod((await api.GET("/finance/cost_totals", { params: { query: own } })).data, viewed);
  expect(finance.totals.length).toBeGreaterThan(0);
  for (const figure of written(finance.totals))
    await expect(monthRow(page, viewed, "Total costs")).toContainText(figure);
  const items = page.getByRole("main").getByRole("table", { name: `${monthName(viewed)} by item`, exact: true });
  await expect(items.getByRole("rowheader", { name, exact: true })).toBeVisible();

  // The income, once the server recorded the tip: the month's net in yen, as the API answers it, in its Income row.
  const incomeNow = async () =>
    onlyPeriod((await api.GET("/finance/income_totals", { params: { query: own } })).data, viewed);
  await expect
    .poll(async () => Number((await incomeNow()).net.find((m) => m.currency === "JPY")?.amount ?? 0), {
      message: "the tip is recorded as income",
    })
    .toBeGreaterThan(0);
  await page.reload();
  const income = await incomeNow();
  for (const figure of written(income.net))
    await expect(monthRow(page, viewed, "Income"), `the Income row shows ${figure}`).toContainText(figure);
});
