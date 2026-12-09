// SPDX-License-Identifier: AGPL-3.0-only

// The finance screens (ADR-0067 §4, §8, §17, §22, §25; ADR-0070 §5; FR-902, FR-905, FR-916; #4014, #4015), on the fake
// API, on 10 December 2026: what a story cannot reach, as it follows a press or an address. Each page centres on one
// month, this month unless `?month=` names a published one: Previous month opens the month before in one step, the
// choice of month any published month, each kept in the address so that Back returns, and Every month opens each month
// from its row, the open month marked; there is no choice of week, year or counting. The month is one table: the
// income, each category over its providers, the total costs and the balance, a sum of several currencies on one line
// and a currency with nothing in it left out; what is published decides its rows. The funding meter heads the page;
// the counting rules and the members by plan follow the month. A side the server stops publishing goes; today is the
// reader's date and moves on with it; the rail's meter leads to the public page; and /finance opens its months as
// /about/costs does, with the month's items as the settings allow, and tells a reader who may not read it so. What each
// state looks like is the stories' (finance.stories.tsx); the converted amounts are exchange-rates.dom.test.tsx's.

import { describe, expect, onTestFinished, setSystemTime, test } from "bun:test";
import type { FakeOptions } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { heldRepeatsOf, main, renderApp, words, type AppOptions, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

const published: FakeOptions["finance"] = { costs: "breakdown", income: "totals", meter: "none" };

/** The no-break space a sum of currencies keeps after its sign. */
const nbsp = String.fromCodePoint(0xa0);

/** Moves today to 10 December 2026, midday in UTC, until the test ends; before the fake is made, whose today it is. */
function onTenthOfDecember(): void {
  setSystemTime(new Date("2026-12-10T12:00:00Z"));
  onTestFinished(() => {
    setSystemTime();
  });
}

/** Renders the app at `at` on 10 December 2026, the fake's options `options`. */
async function openAt(at: string, options: AppOptions): Promise<TestApp> {
  onTenthOfDecember();
  return renderApp(at, options);
}

/** The table of the month the page centres on, named by the month ("December 2026"). */
const monthTable = (month: string) => main().findByRole("table", { name: month });

/** The month's row of choices: Previous month, the choice of month, Next month. */
const monthNav = () => main().getByRole("navigation", { name: "Month" });

/** The choice of month. */
const monthChoice = () => within(monthNav()).getByRole<HTMLSelectElement>("combobox", { name: "Month" });

/** The heads of the rows of `table`, the columns' row left out. */
const heads = (table: HTMLElement) =>
  within(table)
    .getAllByRole("rowheader")
    .map((h) => words(h));

/** The row of `table` headed `head`. */
function rowOf(table: HTMLElement, head: string): HTMLElement {
  const row = within(table)
    .getAllByRole("row")
    .find((r) => {
      const header = within(r).queryAllByRole("rowheader")[0];
      return header !== undefined && words(header) === head;
    });
  if (row === undefined) throw new Error(`test: no row of ${table.getAttribute("aria-label") ?? ""} is headed ${head}`);
  return row;
}

/** The cells of `row` after its header, each as its words. */
const cells = (row: HTMLElement) =>
  within(row)
    .getAllByRole("cell")
    .map((c) => words(c));

/** The one cell of the row headed `head` in the month's `table`, as its text is, spaces unfolded. */
const amountOf = (table: HTMLElement, head: string) =>
  (within(rowOf(table, head)).getAllByRole("cell")[0]?.textContent ?? "").trim();

/** The year's table of Every month. */
const yearTable = (year: string) => main().getByRole("table", { name: year });

/** The rows of a year's table after its columns' row: each its head's words, its link's address, and whether marked. */
const yearRows = (table: HTMLElement) =>
  within(table)
    .getAllByRole("row")
    .slice(1)
    .map((row) => {
      const header = within(row).getByRole("rowheader");
      const link = within(header).queryByRole("link");
      return [words(header), link?.getAttribute("href") ?? null, row.getAttribute("aria-current") === "true"];
    });

// ---- One month at the centre (#4014) ---------------------------------------------------------------------------------

describe("the month at the centre", () => {
  test("from December, Previous month opens November in one step, its address naming it, and Back returns", async () => {
    const app = await openAt("/about/costs", { finance: published });
    await monthTable("December 2026");
    expect(monthChoice().value).toBe("2026-12");
    await app.user.click(within(monthNav()).getByRole("link", { name: "Previous month" }));
    await app.arrived("/about/costs?month=2026-11");
    expect(await monthTable("November 2026")).toBeDefined();
    expect(monthChoice().value).toBe("2026-11");
    expect(main().getByRole("heading", { level: 2, name: "November 2026" })).toBeDefined();
    expect(main().queryAllByRole("table", { name: "December 2026" })).toHaveLength(0);
    await app.back();
    expect(app.path()).toBe("/about/costs");
    expect(await monthTable("December 2026")).toBeDefined();
  });

  test("the choice of month offers every published month, the latest first, and opens the one chosen in its address", async () => {
    const app = await openAt("/about/costs", { finance: published });
    await monthTable("December 2026");
    const offered = [...monthChoice().options].map((o) => [o.value, o.text]);
    // The fake's costs and income start in January 2025.
    expect(offered).toHaveLength(24);
    expect(offered[0]).toEqual(["2026-12", "December 2026"]);
    expect(offered.at(-1)).toEqual(["2025-01", "January 2025"]);
    await app.user.selectOptions(monthChoice(), "2025-06");
    await app.arrived("/about/costs?month=2025-06");
    expect(await monthTable("June 2025")).toBeDefined();
    await app.back();
    expect(await monthTable("December 2026")).toBeDefined();
  });

  test("a past month's Next month opens the month after it; this month's says So far and leads nowhere", async () => {
    const app = await openAt("/about/costs?month=2026-10", { finance: published });
    await monthTable("October 2026");
    expect(words(monthNav())).not.toContain("So far");
    await app.user.click(within(monthNav()).getByRole("link", { name: "Next month" }));
    await app.arrived("/about/costs?month=2026-11");
    await app.user.click(within(monthNav()).getByRole("link", { name: "Next month" }));
    await app.arrived("/about/costs?month=2026-12");
    expect(await monthTable("December 2026")).toBeDefined();
    expect(words(monthNav())).toContain("So far");
    expect(within(monthNav()).queryAllByRole("link", { name: "Next month" })).toHaveLength(0);
  });

  test.each([["2031-01"], ["2019-05"], ["2026-13"], ["soon"]])(
    "?month=%s, outside the published months, opens the latest",
    async (month) => {
      await openAt(`/about/costs?month=${month}`, { finance: published });
      expect(await monthTable("December 2026")).toBeDefined();
      expect(monthChoice().value).toBe("2026-12");
    },
  );

  test.each([
    ["/about/costs", { finance: published }],
    ["/finance", { finance: { viewer: { itemNames: true }, meter: "none" } }],
  ] as const)("%s has no choice of week, year or counting", async (at, options: AppOptions) => {
    await openAt(at, options);
    await monthTable("December 2026");
    expect(main().queryAllByRole("radiogroup")).toHaveLength(0);
    expect(main().queryAllByRole("radio")).toHaveLength(0);
    expect(
      main()
        .getAllByRole("combobox")
        .map((box) => box.getAttribute("aria-label")),
    ).toEqual(["Month"]);
    expect(main().queryAllByRole("button", { name: /^(Earlier|Later)\b/ })).toHaveLength(0);
    const page = words(screen.getByRole("main"));
    for (const control of ["Week", "Year", "How payments count", "In the period paid", "As paid", "Spread over time"])
      expect(page).not.toContain(control);
  });
});

// ---- The month's table -----------------------------------------------------------------------------------------------

describe("the month's table", () => {
  test("is the income, each category over its providers, the total costs and the balance", async () => {
    await openAt("/about/costs", { finance: published });
    const table = await monthTable("December 2026");
    expect(heads(table)).toEqual([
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
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((h) => words(h)),
    ).toEqual(["Item", "Amount"]);
  });

  test("a sum of currencies is one line, a no-break space after each sign, and a currency with nothing in it has no part", async () => {
    await openAt("/about/costs", { finance: published });
    const table = await monthTable("December 2026");
    expect(amountOf(table, "Servers")).toBe(`¥3,300 +${nbsp}US$12.40`);
    expect(amountOf(table, "Total costs")).toBe(`¥3,743 +${nbsp}US$32.40`);
    expect(amountOf(table, "Balance")).toBe(`¥1,996 −${nbsp}US$32.40`);
    // The income is in yen alone: no dollar of it, not even a zero.
    expect(amountOf(table, "Income")).toBe("¥5,739");
    expect(amountOf(table, "AWS")).toBe("US$12.40");
  });

  test.each([
    ["the costs' totals alone", { costs: "totals" }, ["Costs"], "This server does not publish its income."],
    ["the income alone", { income: "totals" }, ["Income"], "This server does not publish its costs."],
    ["the costs' totals and the income", { costs: "totals", income: "totals" }, ["Income", "Costs", "Balance"], null],
    [
      "the costs' breakdown alone",
      { costs: "breakdown" },
      [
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
      ],
      "This server does not publish its income.",
    ],
  ] as const)("with %s published, the month holds those rows", async (_, finance, rows, said) => {
    await openAt("/about/costs", { finance: { ...finance, meter: "none" } });
    expect(heads(await monthTable("December 2026"))).toEqual([...rows]);
    const page = words(screen.getByRole("main"));
    if (said !== null) expect(page).toContain(said);
  });

  test("a server that publishes nothing says so, and shows no month", async () => {
    await openAt("/about/costs", { finance: { meter: "none" } });
    expect(await main().findByText("This server does not publish its costs or income.")).toBeDefined();
    expect(main().queryAllByRole("table")).toHaveLength(0);
    expect(main().queryAllByRole("navigation", { name: "Month" })).toHaveLength(0);
  });

  test("a server that has recorded nothing yet shows this month alone, and says nothing was recorded", async () => {
    await openAt("/about/costs", { finance: { costs: "totals", meter: "none", currencies: [] } });
    expect(await main().findByText("Nothing was recorded for December 2026.")).toBeDefined();
    expect([...monthChoice().options].map((o) => o.value)).toEqual(["2026-12"]);
    expect(within(monthNav()).queryAllByRole("link")).toHaveLength(0);
  });

  test("a visitor reads the published month, under the page's title", async () => {
    await openAt("/about/costs", { finance: published, visitor: true });
    expect(heads(await monthTable("December 2026"))).toContain("Total costs");
    expect(main().getByRole("heading", { level: 2, name: "Costs and income" })).toBeDefined();
  });

  test("this month's imported bill, not closed, marks its line and the sums it is in as estimates, and no other month", async () => {
    const app = await openAt("/about/costs", { finance: { ...published, estimated: true } });
    const table = await monthTable("December 2026");
    for (const head of ["AWS", "Servers", "Total costs", "Balance"])
      expect(`${head}: ${amountOf(table, head)}`).toMatch(/Estimate/);
    for (const head of ["Sakura Cloud", "Cloudflare", "Income"])
      expect(`${head}: ${amountOf(table, head)}`).not.toMatch(/Estimate/);
    await app.user.click(within(monthNav()).getByRole("link", { name: "Previous month" }));
    expect(words(await monthTable("November 2026"))).not.toContain("Estimate");
  });
});

// ---- Every month -----------------------------------------------------------------------------------------------------

describe("every month", () => {
  test("is a table a year, the latest first, its total first, then each month leading to it, the open month marked", async () => {
    await openAt("/about/costs", { finance: published });
    await monthTable("December 2026");
    expect(
      main()
        .getAllByRole("heading", { level: 3 })
        .map((h) => words(h))
        .filter((h) => /^\d{4}$/.test(h)),
    ).toEqual(["2026", "2025"]);
    const months = ["Dec", "Nov", "Oct", "Sep", "Aug", "Jul", "Jun", "May", "Apr", "Mar", "Feb", "Jan"];
    const twentySix = yearRows(yearTable("2026"));
    expect(twentySix[0]).toEqual(["Total", null, false]);
    // The open month's head joins its name and "So far" with no space between.
    expect(twentySix[1]).toEqual(["DecSo far", null, true]);
    expect(twentySix.slice(2)).toEqual(
      months.slice(1).map((m, i) => [m, `/about/costs?month=2026-${String(11 - i).padStart(2, "0")}`, false]),
    );
    const twentyFive = yearRows(yearTable("2025"));
    expect(twentyFive[0]).toEqual(["Total", null, false]);
    expect(twentyFive.slice(1).map(([head]) => head)).toEqual(months);
    expect(
      within(yearTable("2026"))
        .getAllByRole("columnheader")
        .map((h) => words(h)),
    ).toEqual(["Month", "Costs", "Income", "Balance"]);
  });

  test("a month's row opens it, which is then the marked row", async () => {
    const app = await openAt("/about/costs", { finance: published });
    await monthTable("December 2026");
    await app.user.click(within(yearTable("2025")).getByRole("link", { name: "Nov" }));
    await app.arrived("/about/costs?month=2025-11");
    expect(await monthTable("November 2025")).toBeDefined();
    expect(yearRows(yearTable("2025"))[2]).toEqual(["Nov", null, true]);
    expect(yearRows(yearTable("2026"))[1]).toEqual(["DecSo far", "/about/costs?month=2026-12", false]);
  });

  test("a month's figures there are the month's own", async () => {
    await openAt("/about/costs?month=2026-11", { finance: published });
    const table = await monthTable("November 2026");
    const [costs, income, balance] = cells(rowOf(yearTable("2026"), "Nov"));
    expect([costs, income, balance]).toEqual([
      words(within(rowOf(table, "Total costs")).getByRole("cell")),
      words(within(rowOf(table, "Income")).getByRole("cell")),
      words(within(rowOf(table, "Balance")).getByRole("cell")),
    ]);
  });
});

// ---- Around the month ------------------------------------------------------------------------------------------------

describe("around the month", () => {
  test("the funding meter heads the page, reading the income against the administrators' goal", async () => {
    await openAt("/about/costs", { finance: { ...published, meter: "amounts" } });
    await monthTable("December 2026");
    const meter = main().getByRole("meter", { name: "Share of this month's target reached" });
    expect(meter.compareDocumentPosition(monthNav()) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const page = words(screen.getByRole("main"));
    expect(page).toContain("¥5,739 of the ¥20,000 monthly goal");
    expect(page).toContain("The goal is an amount the administrators set, not this month's costs.");
  });

  test("a meter whose target is the month's costs reads the income against December's costs", async () => {
    await openAt("/about/costs", {
      finance: { ...published, meter: "amounts", meterTarget: "costs", currencies: ["USD"] },
    });
    await monthTable("December 2026");
    expect(words(screen.getByRole("main"))).toMatch(/\$[\d,.]+ of December's \$[\d,.]+ costs/);
  });

  test("the share alone names December's funding target", async () => {
    await openAt("/about/costs", { finance: { meter: "percent" } });
    expect(await main().findByText(/of December's funding target/)).toBeDefined();
  });

  test.each([
    ["the costs' totals", "totals", false],
    ["the costs' breakdown", "breakdown", true],
  ] as const)(
    "with %s published, the rules are said under the month, the providers' only with the breakdown",
    async (_, costs, said) => {
      await openAt("/about/costs", { finance: { costs, meter: "none" } });
      await monthTable("December 2026");
      expect(main().getByRole("heading", { level: 2, name: "How these numbers are counted" })).toBeDefined();
      const page = words(screen.getByRole("main"));
      expect(page).toContain("Months are calendar months, with no time zone.");
      expect(page).toContain("Each currency is counted on its own and never converted.");
      expect(page.includes("AWS bills by calendar month in UTC")).toBe(said);
    },
  );

  test("with the members of each plan published, they follow the month", async () => {
    await openAt("/about/costs", { finance: { income: "plans", meter: "none" }, supporters: {} });
    const plans = await main().findByRole("table", { name: "Members by plan" });
    expect(heads(plans)).toEqual(["Supporter", "Patron"]);
  });

  test.each([
    ["costs", "GET /instance/cost_totals", "This server does not publish its costs.", "Total costs"],
    ["income", "GET /instance/income_totals", "This server does not publish its income.", "Income"],
  ] as const)(
    "%s the server stopped publishing after the instance was read go, with no Try again, and the instance is read again",
    async (_, route, said, gone) => {
      onTenthOfDecember();
      const on = fakeApp({ finance: published });
      // The instance says the side is published; its totals answer that they are not. At rest the page reads the
      // instance once.
      on.fake.script(route, { fail: 404 });
      const instance = on.fake.script("GET /instance");
      await renderApp("/about/costs", { on });
      expect(await main().findByText(said)).toBeDefined();
      await waitFor(() => {
        expect(instance.seen.length).toBeGreaterThan(1);
      });
      expect(main().queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
      expect(heads(await monthTable("December 2026"))).not.toContain(gone);
    },
  );

  test("the funding meter in the column beside the timeline leads to the public page", async () => {
    await openAt("/", { finance: { ...published, meter: "amounts" } });
    const around = await screen.findByRole("complementary");
    const heading = await within(around).findByRole("link", { name: "Funding" });
    expect(heading.getAttribute("href")).toBe("/about/costs");
  });

  test("the costs page, which heads with the funding meter, leaves it out of the column beside it", async () => {
    await openAt("/about/costs", { finance: { ...published, meter: "amounts" } });
    expect(await main().findByText("This month's funding")).toBeDefined();
    const around = await screen.findByRole("complementary");
    expect(within(around).queryAllByRole("link", { name: "Funding" })).toHaveLength(0);
  });
});

// ---- Today -----------------------------------------------------------------------------------------------------------

describe("today", () => {
  test("is the reader's date in their time zone, and moves on when the date changes while the page is open", async () => {
    // In UTC it is December already; in Los Angeles still the last evening of November.
    setSystemTime(new Date("2026-12-01T03:00:00Z"));
    onTestFinished(() => {
      setSystemTime();
    });
    // The page looks at the date once a minute: the test takes the minute's look.
    const minute = heldRepeatsOf(60_000);
    await renderApp("/about/costs", {
      finance: published,
      preferences: { time_zone: "America/Los_Angeles", time_zone_follows_browser: false },
    });
    expect(await monthTable("November 2026")).toBeDefined();
    expect(words(monthNav())).toContain("So far");
    // It turns midnight in Los Angeles: the page's next look at the date shows December.
    setSystemTime(new Date("2026-12-01T09:00:00Z"));
    expect(minute.tick()).toBeGreaterThan(0);
    expect(await monthTable("December 2026")).toBeDefined();
  });
});

// ---- /finance (#4015) ------------------------------------------------------------------------------------------------

describe("the finance page", () => {
  test("tells a reader who may not read it so", async () => {
    await openAt("/finance", { finance: { meter: "none" } });
    expect(
      await main().findByText(
        "Only people allowed to read this server's finances can see this page. To read them, ask the server's administrators.",
      ),
    ).toBeDefined();
    expect(main().queryAllByRole("table")).toHaveLength(0);
  });

  test("shows a holder of view_finance the month, which nothing publishes, and no items where the settings hide them", async () => {
    await openAt("/finance", { finance: { viewer: {}, meter: "none" } });
    const shown = heads(await monthTable("December 2026"));
    for (const head of ["Income", "AWS", "Total costs", "Balance"]) expect(shown).toContain(head);
    expect(main().queryAllByRole("table", { name: / by item$/ })).toHaveLength(0);
  });

  test("is titled Server finances, says it shows more than is published, and offers no management to a reader", async () => {
    await openAt("/finance", { finance: { viewer: {}, meter: "none" } });
    await monthTable("December 2026");
    expect(main().getByRole("heading", { level: 2, name: "Server finances" })).toBeDefined();
    expect(words(screen.getByRole("main"))).toContain(
      "Only people allowed to read the server's finances see this page, with more than is published.",
    );
    expect(main().queryAllByRole("link", { name: "Manage costs and income" })).toHaveLength(0);
  });

  test("leads a holder of manage_finance to the administration of costs and income", async () => {
    await openAt("/finance", { viewer: "hana", finance: { meter: "none" } });
    await monthTable("December 2026");
    expect(main().getByRole("link", { name: "Manage costs and income" }).getAttribute("href")).toBe("/admin/finance");
  });

  test("opens any month as /about/costs does, with the month's items where the settings show them", async () => {
    const app = await openAt("/finance", { finance: { viewer: { itemNames: true, itemMemos: true }, meter: "none" } });
    const items = await main().findByRole("table", { name: "December 2026 by item" });
    // The note follows the name with no space between.
    expect(heads(items)).toContain("VPS2 vCPU, 4 GB, Tokyo zone");
    await app.user.click(within(monthNav()).getByRole("link", { name: "Previous month" }));
    await app.arrived("/finance?month=2026-11");
    expect(await main().findByRole("table", { name: "November 2026 by item" })).toBeDefined();
    await app.user.selectOptions(monthChoice(), "2025-06");
    await app.arrived("/finance?month=2025-06");
    expect(await main().findByRole("table", { name: "June 2025 by item" })).toBeDefined();
    await app.user.click(within(yearTable("2026")).getByRole("link", { name: "Mar" }));
    await app.arrived("/finance?month=2026-03");
    expect(await monthTable("March 2026")).toBeDefined();
    await app.back();
    expect(await monthTable("June 2025")).toBeDefined();
  });
});
