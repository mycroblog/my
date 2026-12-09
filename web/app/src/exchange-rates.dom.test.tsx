// SPDX-License-Identifier: AGPL-3.0-only

// The totals converted to a base currency and the exchange rates (ADR-0067 §24; #4000, #4001), on the fake API. The
// page of the rates in use, /about/costs/rates: a visitor reads them where the costs are public, finds no page where
// nothing is, and a holder of `view_finance` reads them still; a plugin's provider links to its page, the
// administrators' rates say who entered them. The converted totals of /about/costs, /finance, /admin/finance and the
// funding meter: the month's total led by the converted amount marked as an estimate, the amounts in their own
// currencies under it, both heard by a screen reader, an amount with no rate added after the converted one; the note
// that they are converted once, with the way to the rates; every month's row the converted sum alone; the
// administrators' sums on one line; and nothing converted with no base currency. The administrators' rates: a rate
// added in `native` mode from today's UTC date by default, the server's refusal of a field marked on it, the rate in
// its pair's history; no form in `plugin` mode; the warnings of a currency with no rate and of a plugin's old rates, a
// row each of the first page's Needs attention, and the rates' record saying so; and the base currency among the
// server's settings. What each screen looks like is the stories'
// (finance.stories.tsx, finance-admin.stories.tsx); the warnings' and the rates' rules are the units'
// (web/app-features/src/staff/finance/rates.test.ts, web/app-data/src/exchange-rates.test.ts).

import { describe, expect, onTestFinished, setSystemTime, test } from "bun:test";
import { createFakeApi, fakeOrigin, type FakeOptions } from "@my/e2e/fake";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

type Money = { amount: string; currency: string };
type Converted = { amount: Money; unconverted: Money[] };

/** Waits until the app has no read on its way. */
const settled = (app: TestApp) =>
  waitFor(() => {
    if (app.data.queryClient.isFetching() > 0) throw new Error("test: the screen's reads are on their way");
  });

/** Renders the app at `at` on `on`, and returns once the screen's reads are in. */
async function open(at: string, on: ReturnType<typeof fakeApp>) {
  const app = await renderApp(at, { on });
  await main().findByRole("heading", { level: 1 });
  await settled(app);
  return app;
}

/**
 * What a screen reader hears of `element`: its text without what is hidden from assistive technology, each run of
 * spaces as one.
 */
function heard(element: Element): string {
  const parts: string[] = [];
  const walk = (node: Node) => {
    if (node instanceof Element && node.getAttribute("aria-hidden") === "true") return;
    if (node.nodeType === Node.TEXT_NODE) parts.push(node.textContent ?? "");
    for (const child of node.childNodes) walk(child);
  };
  walk(element);
  return parts.join("").replaceAll("⁠", "").replace(/\s+/g, " ").trim();
}

/** An amount as the screens write it in en: a negative one with the minus sign (U+2212). */
const written = (m: Money) =>
  new Intl.NumberFormat("en", { style: "currency", currency: m.currency })
    .format(m.amount as `${number}`)
    .replace("-", "−");

/** The figure of an amount, its sign left out: a sum writes the sign between its amounts. */
const unsigned = (m: Money) => written({ ...m, amount: m.amount.replace(/^-/, "") });

/** A date of `YYYY-MM-DD` as the screens write it in en ("Dec 2, 2026"). */
const dated = (date: string) =>
  new Intl.DateTimeFormat("en", { timeZone: "UTC", dateStyle: "medium" }).format(new Date(`${date}T00:00:00Z`));

/** Today's UTC date, `n` days back. */
const daysBack = (n: number) => new Date(Date.now() - n * 86_400_000).toISOString().slice(0, 10);

/** The answer of the fake `on` to `path` of the API, asked past the app: its status and its body, as JSON where 200. */
async function asked(on: ReturnType<typeof fakeApp>, path: string): Promise<{ status: number; body: unknown }> {
  const answer = await on.fake.serve(new Request(`${fakeOrigin}/api/v1${path}`));
  return { status: answer.status, body: answer.status === 200 ? await answer.json() : undefined };
}

/** The month's totals the screen asks for, as the fake answers them at `path` (cost_totals of a reader). */
const thisMonth = () => {
  const today = new Date().toISOString().slice(0, 10);
  return `granularity=month&from=${today.slice(0, 8)}01&to=${today}&basis=amortized`;
};

/** This month as the screens name it ("December 2026"). */
const monthName = () =>
  new Intl.DateTimeFormat("en", { timeZone: "UTC", year: "numeric", month: "long" }).format(new Date());

/** The cell of the row headed `head` in the table `table` of the screen. */
function cellOf(table: string, head: string): HTMLElement {
  const row = within(main().getByRole("table", { name: table }))
    .getAllByRole("row")
    .find((r) => {
      const header = within(r).queryAllByRole("rowheader")[0];
      return header !== undefined && words(header) === head;
    });
  const cell = row === undefined ? undefined : within(row).getAllByRole("cell")[0];
  if (cell === undefined) throw new Error(`test: ${table} has no row headed ${head}`);
  return cell;
}

/** The cells of this month's row among every month (the open month, marked), after its header. */
function thisMonthOfEvery(): HTMLElement[] {
  const year = String(new Date().getUTCFullYear());
  const row = within(main().getByRole("table", { name: year }))
    .getAllByRole("row")
    .find((r) => r.getAttribute("aria-current") === "true");
  if (row === undefined) throw new Error(`test: no month of ${year} is marked`);
  return within(row).getAllByRole("cell");
}

/** The note under the month that its amounts are converted. */
const conversionNote = "Converted to JPY at each day's exchange rate, an estimate.";

/**
 * Says what is wrong with `cell` as a converted amount of `amounts`: what it shows first is the converted amount
 * marked as an estimate (≈, hidden from assistive technology, which hears "About"), the amounts of a currency with no
 * rate after it, then the amounts it converted in their own currencies; a screen reader hears all of them. Nothing
 * when it is right.
 */
function convertedFault(cell: HTMLElement, amounts: readonly Money[], converted: Converted): string | undefined {
  const shown = words(cell);
  const said = heard(cell);
  if (!shown.startsWith(`≈ About ${written(converted.amount)}`))
    return `the cell does not lead with ≈ and ${written(converted.amount)}: ${shown}`;
  if (said.includes("≈")) return `a screen reader hears the ≈ of the estimate: ${said}`;
  if (!said.startsWith(`About ${written(converted.amount)}`))
    return `a screen reader does not hear the converted amount first: ${said}`;
  const [lead = "", originals] = said.split("Converted from");
  if (originals === undefined) return `a screen reader does not hear the original amounts: ${said}`;
  for (const m of converted.unconverted)
    if (!lead.includes(unsigned(m)))
      return `${unsigned(m)}, which has no rate, is not after the converted amount: ${said}`;
  for (const m of amounts)
    if (!converted.unconverted.some((u) => u.currency === m.currency) && !originals.includes(unsigned(m)))
      return `${unsigned(m)} is not among the original amounts: ${said}`;
  return undefined;
}

/** Yen, the base currency, with a rate for the dollar and the euro. */
const toYen = { rates: { USD: "152.3", EUR: "163.1" } };
const threeCurrencies = ["JPY", "USD", "EUR"];

// ---- The page of the exchange rates in use (#4000) ------------------------------------------------------------------

/** The list of today's rates, each item's words. */
const ratesListed = async () =>
  within(await main().findByRole("list", { name: "Today's exchange rates" }))
    .getAllByRole("listitem")
    .map((item) => words(item));

describe("the page of the exchange rates in use", () => {
  test("a signed-out visitor reads each pair's rate, the date it applies from and who entered it, where the costs are public", async () => {
    const on = fakeApp({
      visitor: true,
      finance: { costs: "totals", meter: "none", currencies: threeCurrencies, exchange: toYen },
    });
    const app = await open("/about/costs/rates", on);
    // The administrators entered theirs a week ago.
    const from = dated(daysBack(7));
    expect(await ratesListed()).toEqual([
      `1 EUR = ¥163.10Applies from ${from} · Entered by the administrators`,
      `1 USD = ¥152.30Applies from ${from} · Entered by the administrators`,
    ]);
    expect(app.path()).toBe("/about/costs/rates");
  });

  test("with the costs and the income private, the API answers 404 to a visitor, and the visitor finds no page", async () => {
    const finance = { meter: "none", exchange: toYen } as const;
    const visitor = createFakeApi({ visitor: true, finance });
    const answer = await visitor.serve(new Request(`${fakeOrigin}/api/v1/instance/exchange_rates`));
    expect(answer.status).toBe(404);

    await open("/about/costs/rates", fakeApp({ visitor: true, finance }));
    expect(words(screen.getByRole("main"))).toContain("This page does not exist.");
    expect(main().queryAllByRole("list", { name: "Today's exchange rates" })).toHaveLength(0);
  });

  test("with the costs and the income private, a holder of view_finance reads the rates from the finance's API", async () => {
    const on = fakeApp({ finance: { viewer: {}, meter: "none", exchange: toYen } });
    const publicRead = on.fake.script("GET /instance/exchange_rates");
    const financeRead = on.fake.script("GET /finance/exchange_rates");
    await open("/about/costs/rates", on);

    expect(await ratesListed()).toHaveLength(2);
    expect(publicRead.seen.length).toBeGreaterThan(0);
    expect(financeRead.seen.length).toBeGreaterThan(0);
    const answer = await asked(on, "/finance/exchange_rates");
    expect(answer.status).toBe(200);
    expect(answer.body).toMatchObject({ base_currency: "JPY", rates: [{ from: "EUR" }, { from: "USD" }] });
  });

  test("a reader without view_finance finds no page where nothing is public", async () => {
    await open("/about/costs/rates", fakeApp({ finance: { meter: "none", exchange: toYen } }));
    expect(words(screen.getByRole("main"))).toContain("This page does not exist.");
  });

  test.each([
    [
      "a plugin's provider is a link to its page",
      { name: "Example FX", url: "https://fx.example" },
      "https://fx.example",
    ],
    ["a plugin's provider with no page is its name alone", { name: "Example FX" }, undefined],
  ] as const)("%s", async (_, provider, href) => {
    const on = fakeApp({
      visitor: true,
      finance: { costs: "totals", meter: "none", exchange: { source: "plugin", provider } },
    });
    await open("/about/costs/rates", on);
    const [item] = await ratesListed();
    expect(item).toBe(`1 USD = ¥152.30Applies from ${dated(daysBack(0))} · Example FX`);
    const list = main().getByRole("list", { name: "Today's exchange rates" });
    expect(
      within(list)
        .queryAllByRole("link")
        .map((link) => [words(link), link.getAttribute("href")]),
    ).toEqual(href === undefined ? [] : [["Example FX", href]]);
    expect(words(list)).not.toContain("Entered by the administrators");
  });

  test("a base currency with no rate yet says there is none", async () => {
    await open(
      "/about/costs/rates",
      fakeApp({ visitor: true, finance: { costs: "totals", meter: "none", exchange: { rates: {} } } }),
    );
    expect(main().queryAllByRole("list", { name: "Today's exchange rates" })).toHaveLength(0);
    expect(words(screen.getByRole("main"))).toContain("No exchange rates yet.");
  });
});

// ---- The converted totals (#4001) -----------------------------------------------------------------------------------

type Period = { totals: Money[]; converted?: Converted; breakdown: { amount: Money; converted?: Converted }[] };

/** This month's costs as `path` (a reader's cost_totals) answers them on `on`. */
async function costsOf(on: ReturnType<typeof fakeApp>, path: string): Promise<Period> {
  // The fake answers the specification's CostTotals, whose periods hold what `Period` names.
  const { body } = (await asked(on, `${path}?${thisMonth()}`)) as { body: { periods: Period[] } };
  const latest = body.periods.at(-1);
  if (latest === undefined) throw new Error(`test: ${path} answered no period`);
  return latest;
}

/**
 * What is wrong with the converted totals of this month's costs, which `period` holds: the month's Total costs led by
 * its converted amount, the originals under it; the note that they are converted said once, under the month; and this
 * month's row among every month the converted sum alone, ≈ before it.
 */
function costsFaults(period: Period): string[] {
  const { converted } = period;
  if (converted === undefined) return ["the server converted nothing"];
  const faults = [convertedFault(cellOf(monthName(), "Total costs"), period.totals, converted)];
  const notes = main().queryAllByText(conversionNote);
  if (notes.length !== 1) faults.push(`the note that the amounts are converted is said ${String(notes.length)} times`);
  const [costs] = thisMonthOfEvery();
  const listed = costs === undefined ? "" : words(costs);
  if (!listed.startsWith(`≈ About ${written(converted.amount)}`) || listed.includes("Converted from"))
    faults.push(`this month among every month is not its converted sum alone: ${listed}`);
  return faults.filter((fault) => fault !== undefined);
}

/** The links to the page of the rates in use (the administrators' door to their own screen of the rates left out). */
const ratesLinks = () =>
  main()
    .queryAllByRole("link", { name: "Exchange rates" })
    .map((link) => link.getAttribute("href"))
    .filter((href) => href !== "/admin/finance/rates");

describe("the converted totals", () => {
  test("the public page leads each total with its converted amount, the original amounts after it, both heard", async () => {
    const on = fakeApp({
      visitor: true,
      finance: { costs: "breakdown", income: "totals", meter: "none", currencies: threeCurrencies, exchange: toYen },
    });
    await open("/about/costs", on);
    expect(costsFaults(await costsOf(on, "/instance/cost_totals"))).toEqual([]);
    expect(ratesLinks().length).toBeGreaterThan(0);
    expect(new Set(ratesLinks())).toEqual(new Set(["/about/costs/rates"]));
  });

  test("an amount in a currency with no rate follows the converted amount, unconverted, after a +", async () => {
    const on = fakeApp({
      visitor: true,
      finance: {
        costs: "breakdown",
        income: "totals",
        meter: "none",
        currencies: threeCurrencies,
        exchange: { rates: { USD: "152.3" } },
      },
    });
    await open("/about/costs", on);
    const period = await costsOf(on, "/instance/cost_totals");
    expect(period.converted?.unconverted.map((m) => m.currency)).toEqual(["EUR"]);
    expect(costsFaults(period)).toEqual([]);
    const euro = period.converted?.unconverted[0];
    expect(heard(cellOf(monthName(), "Total costs"))).toStartWith(
      `About ${written(period.converted?.amount ?? { amount: "0", currency: "JPY" })} + ${euro === undefined ? "" : written(euro)}`,
    );
  });

  test("the finance page of a holder of view_finance converts its totals and its items", async () => {
    const on = fakeApp({
      finance: { viewer: { itemNames: true }, meter: "none", currencies: threeCurrencies, exchange: toYen },
    });
    await open("/finance", on);
    expect(costsFaults(await costsOf(on, "/finance/cost_totals"))).toEqual([]);
    expect(new Set(ratesLinks())).toEqual(new Set(["/about/costs/rates"]));
  });

  test("the administrators' first page sums this month's costs converted, on one line, and leads to the rates", async () => {
    const on = fakeApp({ viewer: "hana", finance: { exchange: toYen }, financeAdmin: { rates: "native" } });
    await open("/admin/finance", on);
    const period = await costsOf(on, "/admin/cost_totals");
    const costs = cellOf(`Totals of ${monthName()}`, "Costs");
    expect(words(costs)).toBe(`≈ ${written(period.converted?.amount ?? { amount: "", currency: "JPY" })}`);
    expect(main().getAllByText(conversionNote)).toHaveLength(1);
    expect(ratesLinks()).toEqual(["/about/costs/rates"]);
  });

  test("the funding meter's amounts are in the base currency, marked as an estimate only where converted", async () => {
    const on = fakeApp({
      visitor: true,
      finance: { costs: "totals", income: "totals", meter: "amounts", currencies: threeCurrencies, exchange: toYen },
    });
    await open("/about/costs", on);
    expect(main().getAllByRole("meter", { name: "Share of this month's target reached" })).toHaveLength(1);
    // The fake's target is ¥20,000, set by the operators, and its income in yen: nothing of them is converted.
    const amounts = main().getByText(/^¥[\d,]+ of the ¥20,000 monthly goal$/);
    const next = amounts.nextElementSibling;
    expect(
      next === null
        ? []
        : within(next as HTMLElement)
            .queryAllByRole("link")
            .map((l) => l.getAttribute("href")),
    ).toEqual([]);
  });

  test.each([
    [
      "the public page",
      "/about/costs",
      { visitor: true, finance: { costs: "breakdown", income: "totals", meter: "amounts" } },
      "",
      "Total costs",
    ],
    ["the finance page", "/finance", { finance: { viewer: { itemNames: true }, meter: "none" } }, "", "Total costs"],
    ["the administrators' first page", "/admin/finance", { viewer: "hana" }, "Totals of ", "Costs"],
  ] as const)(
    "with no base currency, %s converts nothing: no estimate, no rates",
    async (_, at, options: FakeOptions, table, head) => {
      await open(at, fakeApp(options));
      const page = words(screen.getByRole("main"));
      expect(page).not.toContain("≈");
      expect(page).not.toContain("Converted from");
      expect(page).not.toContain(conversionNote);
      expect(ratesLinks()).toEqual([]);
      // The costs hold an amount a currency, on one line.
      expect(words(cellOf(`${table}${monthName()}`, head))).toMatch(/^¥[\d,]+ \+ US\$[\d,.]+$/);
    },
  );
});

// ---- The administrators' exchange rates (#4001) ---------------------------------------------------------------------

/** The fake of the administrator hana, whose rates are `rates`, with `options` besides. */
const admin = (rates: NonNullable<NonNullable<FakeOptions["financeAdmin"]>["rates"]>, options: FakeOptions = {}) =>
  fakeApp({ viewer: "hana", financeAdmin: { rates }, ...options });

/** The rates in use as the rates' screen lists them: each link's rate and address. */
const inUse = () =>
  within(main().getByRole("navigation", { name: "Today's exchange rates" }))
    .getAllByRole("link")
    .map((link) => [words(within(link).getByText(/^1 [A-Z]{3} = /)), link.getAttribute("href")]);

/** The rows of the history of a pair, each its header's and its cells' words. */
const history = () =>
  within(main().getByRole("table", { name: "History" }))
    .getAllByRole("row")
    .slice(1)
    .map((row) => [...within(row).getAllByRole("rowheader"), ...within(row).getAllByRole("cell")].map(words));

const rateBox = () => main().getByRole("textbox", { name: /^1 [A-Z]{3} in JPY$/ });
const dateField = () => main().getByLabelText("Applies from", { selector: "input" });
const addButton = () => main().getByRole("button", { name: "Add the rate" });

/** The ids its `aria-describedby` names, as the words of each. */
const describedBy = (field: HTMLElement) =>
  (field.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .flatMap((id) => {
      const part = id === "" ? null : document.getElementById(id);
      return part === null ? [] : [words(part)];
    })
    .join(" ");

describe("the administrators' exchange rates", () => {
  test("in native mode a rate is added from today's UTC date by default, and the rates in use show it", async () => {
    // 12:00 UTC is already the next day at Kiritimati (UTC+14), the reader's zone: the date is the server's, UTC's.
    setSystemTime(new Date("2026-12-09T12:00:00Z"));
    onTestFinished(() => {
      setSystemTime();
    });
    const on = admin("missing", {
      preferences: { time_zone: "Pacific/Kiritimati", time_zone_follows_browser: false },
    });
    const added = on.fake.script("POST /admin/exchange_rates");
    const app = await open("/admin/finance/rates", on);

    // USD, which the costs hold and has no rate, comes first.
    expect(main().getByRole<HTMLSelectElement>("combobox", { name: "Currency" }).value).toBe("USD");
    expect(rateBox().getAttribute("inputmode")).toBe("decimal");
    expect((dateField() as HTMLInputElement).value).toBe("2026-12-09");
    await app.user.type(rateBox(), "150.5");
    await app.user.click(addButton());

    expect((await added.arrived()).body).toEqual({ from: "USD", to: "JPY", rate: "150.5", effective_on: "2026-12-09" });
    await waitFor(() => {
      expect(inUse()).toContainEqual(["1 USD = ¥150.50", "/admin/finance/rates/USD-JPY"]);
    });
    // USD has a rate now: its warning is gone.
    await waitFor(() => {
      expect(main().queryAllByRole("heading", { name: "No exchange rate from USD to JPY" })).toHaveLength(0);
    });
  });

  test("a rate the form cannot take is refused on its field before anything is sent", async () => {
    const on = admin("native");
    const added = on.fake.script("POST /admin/exchange_rates");
    const app = await open("/admin/finance/rates", on);
    await app.user.type(rateBox(), "0");
    await app.user.click(addButton());
    await waitFor(() => {
      expect(rateBox().getAttribute("aria-invalid")).toBe("true");
    });
    expect(describedBy(rateBox())).not.toBe("");
    expect(added.seen).toHaveLength(0);
  });

  test.each([
    ["rate", () => rateBox()],
    ["effective_on", () => dateField()],
  ] as const)("the server's refusal of %s is marked on its field", async (field, element) => {
    const on = admin("native");
    on.fake.script("POST /admin/exchange_rates", {
      fail: {
        type: "about:blank",
        title: "This could not be done.",
        status: 422,
        detail: "This value is not valid. Check what you entered.",
        field,
      },
    });
    const app = await open("/admin/finance/rates", on);
    await app.user.type(rateBox(), "150");
    await app.user.click(addButton());
    await waitFor(() => {
      expect(element().getAttribute("aria-invalid")).toBe("true");
    });
    expect(describedBy(element())).not.toBe("");
  });

  test("a date after today is refused, and said on the date", async () => {
    const on = admin("native");
    const app = await open("/admin/finance/rates", on);
    const before = inUse();
    await app.user.type(rateBox(), "150");
    fireEvent.change(dateField(), { target: { value: "2099-01-01" } });
    await app.user.click(addButton());
    await waitFor(() => {
      expect(dateField().getAttribute("aria-invalid")).toBe("true");
    });
    // Whether the form refused it itself or the server did, the rates in use are as they were.
    await settled(app);
    expect(inUse()).toEqual(before);
  });

  test("a pair's history lists its rates, the last recorded first, and a rate added on it joins the history", async () => {
    const on = admin("native");
    const app = await open("/admin/finance/rates/USD-JPY", on);
    expect(main().getByRole("heading", { level: 2, name: "USD → JPY" })).toBeDefined();
    const before = history();
    expect(before.map((row) => row[0])).toEqual(
      [8, 38, 69, 99].map((n, i) => `${dated(daysBack(n))}${i === 0 ? "In use" : ""}`),
    );
    expect(before.map((row) => row[2])).toEqual(["¥152.30", "¥149.80", "¥147.10", "¥146.55"]);
    // On the pair's own screen the currency is the pair's: the form asks for its rate alone.
    expect(main().queryAllByRole("combobox", { name: "Currency" })).toHaveLength(0);

    const added = on.fake.script("POST /admin/exchange_rates");
    await app.user.type(rateBox(), "151.25");
    fireEvent.change(dateField(), { target: { value: daysBack(3) } });
    await app.user.click(addButton());
    expect((await added.arrived()).body).toEqual({ from: "USD", to: "JPY", rate: "151.25", effective_on: daysBack(3) });
    await waitFor(() => {
      expect(history()[0]?.slice(0, 1)).toEqual([`${dated(daysBack(3))}In use`]);
    });
    expect(history()[0]?.[2]).toBe("¥151.25");
    expect(history()).toHaveLength(5);
  });

  test.each([
    ["the rates' screen", "/admin/finance/rates"],
    ["a pair's history", "/admin/finance/rates/USD-JPY"],
  ] as const)("in plugin mode %s has no form, and names the provider with its page", async (_, at) => {
    await open(at, admin("plugin"));
    expect(main().queryAllByRole("button", { name: "Add the rate" })).toHaveLength(0);
    expect(main().queryAllByRole("textbox")).toHaveLength(0);
    expect(
      main()
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toContain("https://fx.example");
    expect(words(screen.getByRole("main"))).toContain("Example FX");
  });

  test("without a base currency the rates' screen says so, leads to the setting, and offers no form", async () => {
    await open("/admin/finance/rates", fakeApp({ viewer: "hana" }));
    expect(main().getByRole("link", { name: "Server settings" }).getAttribute("href")).toBe("/admin/settings/general");
    expect(main().queryAllByRole("button", { name: "Add the rate" })).toHaveLength(0);
  });
});

// ---- The warnings -------------------------------------------------------------------------------------------------

/** The first page's row of the rates among its records: the words of the line under its name (its state). */
const ratesState = () => {
  const row = within(main().getByRole("list", { name: "Records" })).getByRole("link", { name: /^Exchange rates/ });
  return words(row).replace(/^Exchange rates/, "");
};

/** The rows of the first page's Needs attention, each its words and its address; none where it is not there. */
const attention = () => {
  const list = main().queryByRole("list", { name: "Needs attention" });
  return list === null
    ? []
    : within(list)
        .getAllByRole("listitem")
        .map((item) =>
          within(item)
            .getAllByRole("link")
            .map((link) => [words(link), link.getAttribute("href")]),
        );
};

/** The warnings' headings on the screen. */
const warnings = () =>
  main()
    .queryAllByRole("heading", { level: 3 })
    .map((h) => words(h))
    .filter((h) => /exchange rate/i.test(h));

describe("the warnings of the rates", () => {
  test.each([
    [
      "a currency of the costs with no rate",
      "missing",
      "No exchange rate from USD to JPY",
      "Their amounts stay unconverted until a rate is added.",
    ],
    [
      "a plugin's rates older than 3 days",
      "stale",
      "The exchange rates are more than 3 days old",
      "The totals use the old rates until the plugin gets new ones.",
    ],
  ] as const)(
    "%s is a row of the first page's Needs attention, leading to the rates, and the rates' record says it needs attention",
    async (_, rates, title, more) => {
      // The totals' fake converts the dollar where the rates' fake has a rate of it (ADR-0067 §24: one base, JPY).
      await open("/admin/finance", admin(rates, { finance: { exchange: rates === "missing" ? { rates: {} } : {} } }));
      expect(main().getByRole("heading", { level: 2, name: "Needs attention" })).toBeDefined();
      expect(attention()).toEqual([[[`${title}${more}`, "/admin/finance/rates"]]]);
      expect(ratesState()).toBe("1 needs attention");
    },
  );

  test.each([
    ["missing", "No exchange rate from USD to JPY"],
    ["stale", "The exchange rates are more than 3 days old"],
  ] as const)("the rates' screen warns of %s at its head", async (rates, title) => {
    await open("/admin/finance/rates", admin(rates));
    expect(warnings()).toEqual([title]);
  });

  test.each([["native"], ["plugin"]] as const)(
    "%s rates of every currency, and fresh, need no attention",
    async (rates) => {
      await open("/admin/finance", admin(rates, { finance: { exchange: {} } }));
      expect(attention()).toEqual([]);
      expect(main().queryAllByRole("heading", { name: "Needs attention" })).toHaveLength(0);
      expect(ratesState()).toBe("Nothing needs attention");
    },
  );
});

// ---- The base currency among the server's settings -------------------------------------------------------------------

describe("the base currency setting", () => {
  /** The Base currency select of the general settings, as hana reads it on `options`'s server. */
  async function atGeneral(options: FakeOptions = {}) {
    const on = fakeApp({ viewer: "hana", ...options });
    const patch = on.fake.script("PATCH /admin/settings");
    const app = await renderApp("/admin/settings/general", { on });
    await main().findByRole("button", { name: "Save" });
    await settled(app);
    const section = main().getByRole("heading", { level: 3, name: "Finance" }).closest("section");
    const select = within(section as HTMLElement).getByRole<HTMLSelectElement>("combobox", { name: "Base currency" });
    return { app, patch, select };
  }

  test("is in the Finance section of the general settings, None first, and saves the currency chosen", async () => {
    const { app, patch, select } = await atGeneral();
    expect(select.value).toBe("");
    expect([...select.options][0]?.text).toBe("None: do not convert");
    expect([...select.options].map((o) => o.value)).toContain("JPY");
    await app.user.selectOptions(select, "JPY");
    await app.user.click(main().getByRole("button", { name: "Save" }));
    expect((await patch.arrived()).body.values).toEqual({ finance_base_currency: "JPY" });
  });

  test("shows the base currency the server has, and None saves it empty", async () => {
    const { app, patch, select } = await atGeneral({ financeAdmin: { rates: "native" } });
    expect(select.value).toBe("JPY");
    await app.user.selectOptions(select, "");
    await app.user.click(main().getByRole("button", { name: "Save" }));
    expect((await patch.arrived()).body.values).toEqual({ finance_base_currency: "" });
  });
});
