// SPDX-License-Identifier: AGPL-3.0-only

// Finance in the administration (#3264, ADR-0067, ADR-0068; FR-901–FR-905, FR-917), on the fake API, as what follows
// a press: a cost recorded once or every N weeks, months or years, in its currency with the digits ISO 4217 gives it,
// an amount with more refused before it is sent; a price revised from a date, which the screen says it applies from,
// and one before the first payment refused; a cost ended, its end removed, relabelled, and deleted only once the
// question that says it cannot be undone is answered; the first page (ADR-0067 §25; #4016, #4017): this month's sums,
// Needs attention only for what needs someone (an import that failed, not a month still an estimate), the months and
// years with their state opening their totals, the records with their state; one period's totals: its state, the
// statement, the income by source, the rules and its records, another period in one step, a week, a month or a year
// and the two ways of counting a payment kept in the address; the money movements of a period or of one kind, Clear
// filters only for a kind, and none said; each record's screen saying what it is for and leading back; a billing
// import run now, and the hour's limit said; what is published saved through the instance settings, with the meter's
// target and rail; and the screens closed to a reader without `manage_finance`, the publication to one without
// `manage_settings`. What each
// screen shows at rest is the stories' (finance-admin.stories.tsx); the cache's part is app-data's
// (finance-admin.test.ts).

import { expect, onTestFinished, setSystemTime, test } from "bun:test";
import type { FakeOptions } from "@my/e2e/fake";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

/** Waits until the app has no read on its way. */
const settled = (app: TestApp) =>
  waitFor(() => {
    if (app.data.queryClient.isFetching() > 0) throw new Error("test: the screen's reads are on their way");
  });

/** The fake of the administrator hana, with `options` besides. */
const server = (options: FakeOptions = {}) => fakeApp({ viewer: "hana", ...options });

/** Renders the app on `on` at `at`, and returns once the screen's reads are in. */
async function open(on: ReturnType<typeof server>, at: string) {
  const app = await renderApp(at, { on });
  await main().findByRole("heading", { level: 1 });
  await settled(app);
  return app;
}

const button = (name: string) => main().getByRole("button", { name });
const link = (name: string) => main().getByRole("link", { name });
const textbox = (name: string) => main().getByRole("textbox", { name });
const field = (name: string) => main().getByLabelText(name, { exact: true });

/** Replaces what `element` holds with `value`, as a reader types it. */
async function typeIn(app: TestApp, element: HTMLElement, value: string) {
  await app.user.clear(element);
  await app.user.type(element, value);
}

/** Sets the date field `name` to `date`, as a browser's date picker does. */
const pick = (name: string, date: string) => {
  fireEvent.change(field(name), { target: { value: date } });
};

/** Waits until `element` is marked invalid. */
const marked = (element: () => HTMLElement) =>
  waitFor(() => {
    if (element().getAttribute("aria-invalid") !== "true") throw new Error("test: the field is not marked");
  });

/** What the page's live regions and alerts say, each its words. */
const said = () => [...screen.queryAllByRole("status"), ...screen.queryAllByRole("alert")].map(words);

/** Waits until a live region or an alert says `sentence`. */
const says = (sentence: string) =>
  waitFor(() => {
    if (!said().includes(sentence)) throw new Error(`test: the page says ${JSON.stringify(said())}`);
  });

/** Waits until a live region or an alert says something besides `before`, and returns what it says. */
const saysAnew = (before: readonly string[]) =>
  waitFor(() => {
    const now = said().filter((text) => text !== "" && !before.includes(text));
    if (now.length === 0) throw new Error(`test: the page says ${JSON.stringify(said())}`);
    return now;
  });

/** The rows of the table `name`, each as its head and its cells' words. */
const rows = (name: string) =>
  within(main().getByRole("table", { name }))
    .getAllByRole("row")
    .slice(1)
    .map((row) => [...within(row).queryAllByRole("rowheader"), ...within(row).queryAllByRole("cell")].map(words));

/** Fills the form of a new cost with what every cost has. */
async function describeCost(app: TestApp) {
  await typeIn(app, textbox("Name"), "Object storage");
  await typeIn(app, textbox("Provider"), "Example Cloud");
  await app.user.selectOptions(field("Category"), "storage");
}

// Recording a cost.

test("a cost paid every 2 weeks reaches the server with its cycle, and opens on its screen with its first price", async () => {
  const on = server();
  const recorded = on.fake.script("POST /admin/cost_items");
  const app = await open(on, "/admin/finance/costs/new");

  await describeCost(app);
  await typeIn(app, textbox("Every"), "2");
  await app.user.selectOptions(field("How often"), "weeks");
  pick("First payment on", "2026-01-05");
  expect(textbox("Amount").getAttribute("inputmode")).toBe("decimal");
  await typeIn(app, textbox("Amount"), "12.50");
  await app.user.selectOptions(field("Currency"), "USD");
  await app.user.click(button("Record the cost"));

  const body = (await recorded.arrived()).body;
  expect(body).toMatchObject({
    name: "Object storage",
    provider: "Example Cloud",
    category: "storage",
    schedule: "weeks",
    interval: 2,
    starts_on: "2026-01-05",
    price: { amount: "12.50", currency: "USD" },
  });
  expect(body.ends_on).toBeUndefined();
  expect(await main().findByRole("heading", { level: 2, name: "Object storage" })).toBeDefined();
  expect(app.path()).toMatch(/^\/admin\/finance\/costs\/[^/]+$/);
  expect(rows("Prices")).toEqual([["Jan 5, 2026", "$12.50"]]);
});

for (const [schedule, interval] of [
  ["months", 3],
  ["years", 1],
] as const)
  test(`a cost paid every ${String(interval)} ${schedule} through a last payment is sent with its end`, async () => {
    const on = server();
    const recorded = on.fake.script("POST /admin/cost_items");
    const app = await open(on, "/admin/finance/costs/new");

    await describeCost(app);
    await typeIn(app, textbox("Every"), String(interval));
    await app.user.selectOptions(field("How often"), schedule);
    pick("First payment on", "2026-01-01");
    pick("Last payment on", "2028-01-01");
    await typeIn(app, textbox("Amount"), "1650");
    await app.user.selectOptions(field("Currency"), "JPY");
    await app.user.click(button("Record the cost"));

    expect((await recorded.arrived()).body).toMatchObject({
      schedule,
      interval,
      starts_on: "2026-01-01",
      ends_on: "2028-01-01",
      price: { amount: "1650", currency: "JPY" },
    });
  });

test("a cost paid once is sent as one payment, with no cycle and no end", async () => {
  const on = server();
  const recorded = on.fake.script("POST /admin/cost_items");
  const app = await open(on, "/admin/finance/costs/new");

  await describeCost(app);
  await app.user.selectOptions(field("How often"), "once");
  expect(main().queryAllByRole("textbox", { name: "Every" })).toHaveLength(0);
  expect(main().queryAllByLabelText("Last payment on")).toHaveLength(0);
  pick("Paid on", "2026-02-01");
  await typeIn(app, textbox("Amount"), "5000");
  await app.user.selectOptions(field("Currency"), "JPY");
  await app.user.click(button("Record the cost"));

  const body = (await recorded.arrived()).body;
  expect(body).toMatchObject({ schedule: "once", interval: 1, starts_on: "2026-02-01" });
  expect(body.ends_on).toBeUndefined();
});

for (const [currency, amount, shown] of [
  ["IQD", "12.345", "IQD"],
  ["HUF", "1000.50", "HUF"],
] as const)
  test(`an amount in ${currency} is taken with the digits ISO 4217 gives it, and read back in its currency`, async () => {
    const on = server();
    const recorded = on.fake.script("POST /admin/cost_items");
    const app = await open(on, "/admin/finance/costs/new");

    await describeCost(app);
    pick("First payment on", "2026-01-01");
    await typeIn(app, textbox("Amount"), amount);
    await app.user.selectOptions(field("Currency"), currency);
    await app.user.click(button("Record the cost"));

    expect((await recorded.arrived()).body.price).toEqual({ amount, currency });
    await main().findByRole("heading", { level: 2, name: "Object storage" });
    const [price] = rows("Prices");
    expect(price?.[1]).toContain(shown);
    expect(price?.[1]).toContain(amount === "1000.50" ? "1,000.50" : amount);
  });

for (const [currency, amount] of [
  ["JPY", "1650.5"],
  ["USD", "12.345"],
  ["USD", "1,000"],
] as const)
  test(`${amount} in ${currency} is marked under the amount, and nothing is recorded`, async () => {
    const on = server();
    const recorded = on.fake.script("POST /admin/cost_items");
    const app = await open(on, "/admin/finance/costs/new");

    await describeCost(app);
    pick("First payment on", "2026-01-01");
    await typeIn(app, textbox("Amount"), amount);
    await app.user.selectOptions(field("Currency"), currency);
    await app.user.click(button("Record the cost"));

    await marked(() => textbox("Amount"));
    expect(recorded.seen).toHaveLength(0);
    expect(app.path()).toBe("/admin/finance/costs/new");
  });

// A cost's prices.

test("a price revised from a date is said to apply from that date, and joins the prices before the older ones", async () => {
  const on = server();
  const id = on.fake.financeAdmin.costId("vps");
  const revised = on.fake.script("POST /admin/cost_items/{id}/price_revisions");
  const app = await open(on, `/admin/finance/costs/${id}`);
  expect(textbox("New price in JPY").getAttribute("inputmode")).toBe("decimal");

  pick("Applies from", "2026-12-01");
  await typeIn(app, textbox("New price in JPY"), "4000");
  await app.user.click(button("Revise the price"));

  expect((await revised.arrived()).body).toEqual({
    effective_on: "2026-12-01",
    price: { amount: "4000", currency: "JPY" },
  });
  await says("From Dec 1, 2026, the price is ¥4,000.");
  await waitFor(() => {
    if (rows("Prices").length !== 3) throw new Error("test: the new price is not among the prices");
  });
  expect(rows("Prices")).toEqual([
    ["Dec 1, 2026", "¥4,000"],
    ["Apr 15, 2026", "¥3,630"],
    ["Jan 15, 2025", "¥3,300"],
  ]);
});

test("a price from before the first payment is marked under its date, and the prices stay as they were", async () => {
  const on = server();
  const id = on.fake.financeAdmin.costId("vps");
  const app = await open(on, `/admin/finance/costs/${id}`);

  pick("Applies from", "2024-12-01");
  await typeIn(app, textbox("New price in JPY"), "4000");
  await app.user.click(button("Revise the price"));

  await marked(() => field("Applies from"));
  const { data } = await app.data.api.GET("/admin/cost_items/{id}", { params: { path: { id } } });
  expect(data?.prices).toHaveLength(2);
});

// Ending, relabelling and deleting a cost.

test("a cost ended on a date is sent its last payment, and then offers to move or remove the end", async () => {
  const on = server();
  const id = on.fake.financeAdmin.costId("vps");
  const ended = on.fake.script("PUT /admin/cost_items/{id}/end");
  const app = await open(on, `/admin/finance/costs/${id}`);

  pick("Last payment on", "2027-01-15");
  await app.user.click(button("End on this date"));

  expect((await ended.arrived()).body).toEqual({ ends_on: "2027-01-15" });
  expect(await main().findByRole("button", { name: "Move the end" })).toBeDefined();
  expect(button("Remove the end")).toBeDefined();
});

test("a cost's end removed is sent with no date, and the cost goes on", async () => {
  const on = server();
  const id = on.fake.financeAdmin.costId("domain");
  const ended = on.fake.script("PUT /admin/cost_items/{id}/end");
  const app = await open(on, `/admin/finance/costs/${id}`);

  await app.user.click(button("Remove the end"));
  const question = screen.queryByRole("alertdialog");
  if (question !== null) await app.user.click(within(question).getAllByRole("button").at(-1) ?? question);

  expect((await ended.arrived()).body.ends_on).toBeUndefined();
  expect(await main().findByRole("button", { name: "End on this date" })).toBeDefined();
  const { data } = await app.data.api.GET("/admin/cost_items/{id}", { params: { path: { id } } });
  expect(data?.ends_on).toBeUndefined();
});

test("a cost renamed and given another provider saves its labels alone", async () => {
  const on = server();
  const id = on.fake.financeAdmin.costId("vps");
  const relabelled = on.fake.script("PATCH /admin/cost_items/{id}");
  const app = await open(on, `/admin/finance/costs/${id}`);

  await typeIn(app, textbox("Name"), "VPS Tokyo");
  await typeIn(app, textbox("Provider"), "Sakura Internet");
  await app.user.click(button("Save"));

  expect((await relabelled.arrived()).body).toMatchObject({ name: "VPS Tokyo", provider: "Sakura Internet" });
  expect(await main().findByRole("heading", { level: 2, name: "VPS Tokyo" })).toBeDefined();
});

test("a cost is deleted only once the question that says it cannot be undone is answered", async () => {
  const on = server();
  const id = on.fake.financeAdmin.costId("vps");
  const deleted = on.fake.script("DELETE /admin/cost_items/{id}");
  const app = await open(on, `/admin/finance/costs/${id}`);

  await app.user.click(button("Delete the cost…"));
  const first = within(await screen.findByRole("alertdialog", { name: "Delete VPS?" }));
  expect(words(screen.getByRole("alertdialog"))).toContain("This cannot be undone.");
  await app.user.click(first.getByRole("button", { name: "Cancel" }));
  await waitFor(() => {
    if (screen.queryAllByRole("alertdialog").length > 0) throw new Error("test: the question is still open");
  });
  expect(deleted.seen).toHaveLength(0);

  await app.user.click(button("Delete the cost…"));
  const second = within(await screen.findByRole("alertdialog", { name: "Delete VPS?" }));
  await app.user.click(second.getByRole("button", { name: "Delete" }));

  expect((await deleted.arrived()).url.pathname).toEndWith(`/admin/cost_items/${id}`);
  await app.arrived("/admin/finance/costs");
  await main().findByRole("table", { name: "Costs" });
  await settled(app);
  expect(rows("Costs").map(([head]) => head)).not.toContain("VPSSakura Cloud");
  expect(main().queryAllByRole("link", { name: "VPS" })).toHaveLength(0);
});

// The first page (ADR-0067 §25, #4016, #4017), on 10 December 2026.

/** Moves today to 10 December 2026, midday in UTC, until the test ends; before the fake is made, whose today it is. */
function onTenthOfDecember(): void {
  setSystemTime(new Date("2026-12-10T12:00:00Z"));
  onTestFinished(() => {
    setSystemTime();
  });
}

/** The fake of hana on 10 December 2026, with `options` besides. */
function december(options: FakeOptions = {}) {
  onTenthOfDecember();
  return server(options);
}

/**
 * The links of the list `name`, each its lines (its name, then its state or figures: the words of each part, joined by
 * " | ", as they join with no space on the page) and its address; none where the list is not there.
 */
const linksOf = (name: string) => {
  const list = main().queryByRole("list", { name });
  return list === null
    ? []
    : within(list)
        .getAllByRole("link")
        .map((link) => [lines(link).join(" | "), link.getAttribute("href")]);
};

/** The words of each element of `element` that holds words of its own, in their order. */
const lines = (element: Element) =>
  [...element.querySelectorAll("*")]
    .filter((part) =>
      [...part.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && (n.textContent ?? "").trim() !== ""),
    )
    .map(words);

/** The heads of the rows of the table `name`. */
const headsOf = (name: string) => within(main().getByRole("table", { name })).getAllByRole("rowheader").map(words);

/** The one cell of the row headed `head` in the table `name`, its words. */
const amountIn = (name: string, head: string) =>
  rows(name).find(([h]) => h === head)?.[1] ?? `test: no row ${head} in ${name}`;

test("the first page sums this month's income, costs and balance, a sum of currencies on one line", async () => {
  await open(december(), "/admin/finance");
  expect(main().getByRole("heading", { level: 2, name: "December 2026 so far" })).toBeDefined();
  expect(rows("Totals of December 2026")).toEqual([
    ["Income", "¥5,739"],
    ["Costs", "¥3,743 + US$32.40"],
    ["Balance", "¥1,996 − US$32.40"],
  ]);
});

test("the first page with nothing to attend to has no Needs attention, and opens no period by a button", async () => {
  await open(december(), "/admin/finance");
  expect(main().queryAllByRole("heading", { name: "Needs attention" })).toHaveLength(0);
  expect(linksOf("Needs attention")).toEqual([]);
  expect(main().queryAllByRole("button", { name: /^Open\b/ })).toHaveLength(0);
});

test("a failed import is a row of Needs attention leading to the imports; last month still an estimate is none", async () => {
  await open(december({ financeAdmin: { imports: "failing" }, finance: { lastMonthOpen: true } }), "/admin/finance");
  expect(main().getByRole("heading", { level: 2, name: "Needs attention" })).toBeDefined();
  const needs = linksOf("Needs attention");
  expect(needs.map(([, href]) => href)).toEqual(["/admin/finance/imports"]);
  expect(needs[0]?.[0]).toStartWith("AWS's import failed");
  // Last month is not final, which its row says; it needs no one's attention.
  expect(linksOf("Months and years")[1]?.[0]).toStartWith("November 2026 · Not final");
});

test("last month still an estimate alone needs no attention, and its row says it is not final", async () => {
  await open(december({ finance: { lastMonthOpen: true } }), "/admin/finance");
  expect(linksOf("Needs attention")).toEqual([]);
  expect(linksOf("Months and years")[1]?.[0]).toStartWith("November 2026 · Not final");
});

test("the months and the years each say their state and figures, and open their totals", async () => {
  const app = await open(december(), "/admin/finance");
  const periods = linksOf("Months and years");
  expect(periods.map(([, href]) => href)).toEqual([
    ...["2026-12", "2026-11", "2026-10", "2026-09", "2026-08", "2026-07", "2026", "2025"].map(
      (period) => `/admin/finance/totals?period=${period}`,
    ),
  ]);
  expect(periods.map(([text]) => (text ?? "").split(" | ")[0])).toEqual([
    "December 2026 · So far",
    "November 2026 · Final",
    "October 2026 · Final",
    "September 2026 · Final",
    "August 2026 · Final",
    "July 2026 · Final",
    "2026 · So far",
    "2025 · Final",
  ]);
  expect(periods[1]?.[0]).toBe("November 2026 · Final | Costs ¥3,729 + US$36.45 · Income ¥5,699");

  await app.user.click(
    within(main().getByRole("list", { name: "Months and years" })).getAllByRole("link")[1] as HTMLElement,
  );
  await app.arrived("/admin/finance/totals?period=2026-11");
  expect(await main().findByRole("table", { name: "Totals of November 2026" })).toBeDefined();
});

test("a month with no income writes it as a zero", async () => {
  const on = december();
  // October's income is empty: no movement in it.
  on.fake.script("GET /admin/income_totals", {
    change: (body) => ({
      ...body,
      periods: body.periods.map((p) =>
        p.label === "2026-10" ? { ...p, gross: [], fee: [], net: [], net_by_source: [] } : p,
      ),
    }),
  });
  await open(on, "/admin/finance");
  const october = linksOf("Months and years").find(([text]) => (text ?? "").startsWith("October 2026"));
  expect(october?.[0]).toMatch(/· Income ¥0$/);
  expect(october?.[0]).not.toContain("None");
});

test("the records each lead to their screen with a line of their state", async () => {
  await open(december(), "/admin/finance");
  expect(linksOf("Records")).toEqual([
    ["Costs | What each cost is, how often it is paid, its price", "/admin/finance/costs"],
    ["Income | Each payment, refund and fee, and who paid", "/admin/finance/income"],
    ["Billing imports | Imported daily", "/admin/finance/imports"],
    ["Exchange rates | Nothing needs attention", "/admin/finance/rates"],
    ["What to publish | Costs: Not published · Income: Not published", "/admin/finance/publication"],
  ]);
});

// One period's totals.

/** The choice of period of the totals. */
const periodChoice = () => main().getByRole<HTMLSelectElement>("combobox", { name: "Period" });

/** The radio `name` of the radio group `group`. */
const radio = (group: string, name: string) =>
  within(main().getByRole("radiogroup", { name: group })).getByRole<HTMLInputElement>("radio", { name });

/** Chooses the radio `name` of `group`, by its label as a reader presses it. */
async function choose(app: TestApp, group: string, name: string) {
  await app.user.click(within(main().getByRole("radiogroup", { name: group })).getByText(name, { exact: true }));
}

/** A query parameter of where the app is. */
const param = (app: TestApp, name: string) => new URL(app.path(), "https://test.invalid").searchParams.get(name);

test("a period's totals: its state, the statement with its breakdown, the income by source, the rules, its records", async () => {
  await open(december(), "/admin/finance/totals?period=2026-11");
  expect(main().getByRole("heading", { level: 2, name: "Totals" })).toBeDefined();
  expect(periodChoice().value).toBe("2026-11");
  expect(words(screen.getByRole("main"))).toContain("Final: this period is over and no bill is an estimate.");
  expect(headsOf("Totals of November 2026")).toEqual([
    "Income",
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
    "Total costs",
    "Balance",
  ]);
  expect(headsOf("Income of November 2026 by source")[0]).toBe("Subscriptions");
  expect(main().getByRole("heading", { level: 2, name: "How these numbers are counted" })).toBeDefined();
  expect(linksOf("Records").map(([, href]) => href)).toEqual([
    "/admin/finance/costs?period=2026-11",
    "/admin/finance/income?period=2026-11",
  ]);
  expect(radio("Period", "Month").checked).toBe(true);
  expect(radio("How payments count", "Spread over time").checked).toBe(true);
});

test.each([
  ["this month", "2026-12", {}, "So far"],
  ["last month while AWS's bill is open", "2026-11", { lastMonthOpen: true }, "Not final"],
] as const)("the state of %s is %s", async (_, period, finance, state) => {
  await open(december({ finance }), `/admin/finance/totals?period=${period}`);
  await main().findByRole("table", { name: /^Totals of / });
  const lines = [...main().getAllByRole("paragraph")].map(words);
  expect(lines.some((line) => line.startsWith(state))).toBe(true);
});

test("Previous month and the choice of period open another period in one step, each in the address, and Back returns", async () => {
  const app = await open(december(), "/admin/finance/totals?period=2026-11");
  await app.user.click(main().getByRole("link", { name: "Previous month" }));
  expect(await main().findByRole("table", { name: "Totals of October 2026" })).toBeDefined();
  expect(param(app, "period")).toBe("2026-10");
  await app.user.click(main().getByRole("link", { name: "Next month" }));
  expect(await main().findByRole("table", { name: "Totals of November 2026" })).toBeDefined();
  await app.user.selectOptions(periodChoice(), "2025-06");
  expect(await main().findByRole("table", { name: "Totals of June 2025" })).toBeDefined();
  expect(param(app, "period")).toBe("2025-06");
  await app.back();
  expect(await main().findByRole("table", { name: "Totals of November 2026" })).toBeDefined();
});

test("the period's length asks for the totals by year or week, kept in the address", async () => {
  const on = december();
  const totals = on.fake.script("GET /admin/cost_totals");
  const app = await open(on, "/admin/finance/totals?period=2026-11");
  await choose(app, "Period", "Year");
  expect(await main().findByRole("table", { name: "Totals of 2026" })).toBeDefined();
  expect(param(app, "period")).toBe("2026");
  expect(radio("Period", "Year").checked).toBe(true);
  await choose(app, "Period", "Week");
  await waitFor(() => {
    expect(param(app, "period")).toMatch(/^2026-W\d{2}$/);
  });
  await settled(app);
  expect(radio("Period", "Week").checked).toBe(true);
  const asked = totals.seen.map((request) => request.url.searchParams.get("granularity"));
  for (const granularity of ["month", "year", "week"]) expect(asked).toContain(granularity);
});

test("As paid asks for the totals by the day each payment was made, kept in the address, and Back returns", async () => {
  const on = december();
  const totals = on.fake.script("GET /admin/cost_totals");
  const app = await open(on, "/admin/finance/totals?period=2026-11");
  expect(amountIn("Totals of November 2026", "Income")).toBe("¥5,699");
  await choose(app, "How payments count", "As paid");
  await waitFor(() => {
    expect(param(app, "basis")).toBe("cash");
  });
  await settled(app);
  expect(radio("How payments count", "As paid").checked).toBe(true);
  expect(totals.seen.some((request) => request.url.searchParams.get("basis") === "cash")).toBe(true);
  // A yearly payment of June counts whole in June: November holds the month's subscriptions alone.
  expect(amountIn("Totals of November 2026", "Income")).toBe("¥4,520");
  await app.back();
  await settled(app);
  expect(radio("How payments count", "Spread over time").checked).toBe(true);
});

test("an address counted as paid opens counted as paid", async () => {
  await open(december(), "/admin/finance/totals?period=2026-11&basis=cash");
  expect(radio("How payments count", "As paid").checked).toBe(true);
  expect(amountIn("Totals of November 2026", "Income")).toBe("¥4,520");
});

// The income.

test("a period's money movements are that period's alone, and lead back to its totals", async () => {
  const app = await open(december(), "/admin/finance/income?period=2026-11");
  expect(main().getByRole("heading", { level: 2, name: "Money movements in November 2026" })).toBeDefined();
  const dates = rows("Money movements").map(([head]) => head ?? "");
  expect(dates.length).toBeGreaterThan(0);
  for (const date of dates) expect(date).toMatch(/^Nov \d{1,2}, 2026/);
  expect(main().queryAllByRole("button", { name: "Clear filters" })).toHaveLength(0);
  await app.user.click(main().getByRole("link", { name: "November 2026" }));
  await app.arrived("/admin/finance/totals?period=2026-11");
});

test("a period in which no money moved says so", async () => {
  await open(december(), "/admin/finance/income?period=2024-03");
  expect(words(screen.getByRole("main"))).toContain("No money moved in March 2024.");
  expect(main().queryAllByRole("table", { name: "Money movements" })).toHaveLength(0);
});

test("the movements of one kind come from the address, and Clear filters, offered only then, lists them all", async () => {
  const on = december();
  const movements = on.fake.script("GET /admin/income_movements");
  const app = await open(on, "/admin/finance/income?kind=refund");
  expect(movements.seen.some((request) => request.url.searchParams.get("kind") === "refund")).toBe(true);
  const listed = rows("Money movements");
  expect(listed.length).toBeGreaterThan(0);
  for (const row of listed) expect(row.join(" ")).toContain("Refund");
  await app.user.click(button("Clear filters"));
  await waitFor(() => {
    expect(param(app, "kind")).toBeNull();
  });
  await settled(app);
  expect(main().queryAllByRole("button", { name: "Clear filters" })).toHaveLength(0);
  expect(rows("Money movements").some((row) => !row.join(" ").includes("Refund"))).toBe(true);
});

// The records' screens.

test.each([
  ["costs", "/admin/finance/costs", "Every cost the server pays, how often, and its price today."],
  [
    "income",
    "/admin/finance/income",
    "Each payment, refund and fee, with who paid. Only this screen shows who paid what.",
  ],
  [
    "billing imports",
    "/admin/finance/imports",
    "The costs imported each day from the providers' bills, and whether the last import worked.",
  ],
  [
    "publication",
    "/admin/finance/publication",
    "What everyone sees of the costs and the income, on the Costs and income page and in the funding meter.",
  ],
  ["exchange rates", "/admin/finance/rates", "The rates that convert other currencies for the totals."],
] as const)("the screen of the %s says what it is for, and leads back to the first page", async (_, at, purpose) => {
  const app = await open(december({ financeAdmin: { rates: "native" } }), at);
  expect(main().getByText(purpose, { exact: true })).toBeDefined();
  await app.user.click(link("Costs and income"));
  await app.arrived("/admin/finance");
});

test.each([["costs"], ["income"]] as const)(
  "the %s opened from a period's totals lead back to them",
  async (record) => {
    const app = await open(december(), `/admin/finance/${record}?period=2026-11`);
    await app.user.click(link("November 2026"));
    await app.arrived("/admin/finance/totals?period=2026-11");
  },
);

// The billing imports.

/** What the imports say once Import now is pressed on a fake whose finance is `financeAdmin`. */
async function importNow(financeAdmin: NonNullable<FakeOptions["financeAdmin"]>) {
  const on = server({ financeAdmin });
  const run = on.fake.script("POST /admin/billing_imports/{source}/runs");
  const app = await open(on, "/admin/finance/imports");
  const before = said();
  await app.user.click(button("Import now"));
  expect((await run.arrived()).url.pathname).toEndWith("/admin/billing_imports/aws/runs");
  return saysAnew(before);
}

test("a billing import run now is said to be on its way", async () => {
  const queued = await importNow({});
  expect(queued.join(" ")).not.toMatch(/hour/i);
});

test("an import within the hour of the last is refused, and the refusal says to wait", async () => {
  const refused = await importNow({ importTooSoon: true });
  expect(refused.join(" ")).toMatch(/hour/i);
});

test("a source whose last import failed says why, beside its state", async () => {
  await open(server({ financeAdmin: { imports: "failing" } }), "/admin/finance/imports");
  const page = words(screen.getByRole("main"));
  expect(page).toContain("Failed");
  expect(page).toContain("The credentials may not read the billing data.");
});

// What is published.

test("what is published is saved as the instance settings, with the meter's target and rail, and the instance read again", async () => {
  const on = server({ finance: { meter: "percent" } });
  const saved = on.fake.script("PATCH /admin/settings");
  const app = await open(on, "/admin/finance/publication");
  const instance = on.fake.script("GET /instance");

  await app.user.click(
    within(main().getByRole("radiogroup", { name: "Costs" })).getByRole("radio", { name: /^Totals(?! and)/ }),
  );
  await app.user.click(
    within(main().getByRole("radiogroup", { name: "Income" })).getByRole("radio", { name: /^Totals(?! and)/ }),
  );
  // With both sides published, the meter may show its amounts, and a percentage alone no longer.
  const meter = within(main().getByRole("radiogroup", { name: "Funding meter" })).getAllByRole("radio");
  expect(meter).toHaveLength(2);
  const amounts = meter.find((radio) => !(radio.closest("label")?.textContent ?? "").startsWith("Not shown"));
  if (amounts === undefined) throw new Error("test: the meter offers no amounts");
  await app.user.click(amounts);
  expect(textbox("Monthly target").getAttribute("inputmode")).toBe("decimal");
  await typeIn(app, textbox("Monthly target"), "30000");
  const rail = main().getByRole("checkbox", { name: /^Also show the meter in the side column/ });
  const railBefore = (rail as HTMLInputElement).checked;
  await app.user.click(rail);
  await app.user.click(button("Save"));

  expect((await saved.arrived()).body.values).toMatchObject({
    finance_visibility: "totals",
    income_visibility: "totals",
    funding_meter_visibility: "amounts",
    funding_meter_target_amount: "30000",
    funding_meter_rail: String(!railBefore),
  });
  await waitFor(() => {
    if (instance.seen.length === 0) throw new Error("test: the instance, which holds the meter, is not read again");
  });
});

test("while one side alone is published, the meter offers no way to be shown, and says why", async () => {
  await open(server({ finance: { costs: "totals", meter: "none" } }), "/admin/finance/publication");
  const meter = within(main().getByRole("radiogroup", { name: "Funding meter" }));
  expect(meter.getAllByRole("radio").map(words)).toHaveLength(1);
  expect(words(screen.getByRole("main"))).toContain(
    "While only one of the costs and the income is published, the meter cannot be shown",
  );
});

// Who may.

test("a reader without manage_finance is shown none of the finance", async () => {
  const on = fakeApp({ viewer: "marco" });
  const costs = on.fake.script("GET /admin/cost_items");
  await renderApp("/admin/finance/costs", { on });
  await main().findByRole("heading", { level: 1 });
  expect(words(screen.getByRole("main"))).toContain("This address leads to no screen open to you.");
  expect(main().queryAllByRole("table", { name: "Costs" })).toHaveLength(0);
  expect(main().queryAllByRole("link", { name: "Record a cost" })).toHaveLength(0);
  expect(costs.seen).toHaveLength(0);
});

/** A fake of hana with the permissions `permissions` alone. */
function holding(permissions: ("manage_finance" | "manage_settings")[]) {
  const on = server();
  on.fake.script("GET /accounts/verify_credentials", { change: (account) => ({ ...account, permissions }) });
  return on;
}

test("a holder of manage_finance without manage_settings reads what is published, and is not offered to change it", async () => {
  const on = holding(["manage_finance"]);
  const saved = on.fake.script("PATCH /admin/settings");
  await open(on, "/admin/finance/publication");

  expect(main().queryAllByRole("button", { name: "Save" })).toHaveLength(0);
  expect(main().queryAllByRole("radio")).toHaveLength(0);
  expect(words(screen.getByRole("main"))).toContain(
    "Only an administrator who may change the server's settings changes what is published.",
  );
  expect(saved.seen).toHaveLength(0);
});

test("a holder of manage_settings without manage_finance is told the finance is not open to them", async () => {
  const on = holding(["manage_settings"]);
  const costs = on.fake.script("GET /admin/cost_totals");
  await open(on, "/admin/finance");

  expect(words(screen.getByRole("main"))).toContain("This address leads to no screen open to you.");
  expect(main().queryAllByRole("link", { name: /^Costs/ })).toHaveLength(0);
  expect(costs.seen).toHaveLength(0);
});
