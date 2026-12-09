// SPDX-License-Identifier: AGPL-3.0-only

// The finance table (#3244), as assistive technology gets it: a table named by its label, whose first row names the
// columns and whose every other row is headed by its period or its provider, its cells in the columns' order, a figure
// a currency and the word of an estimate read in its cell, the bars hidden, each in the cell of the figure it draws and
// none for a figure in two currencies; the total last. How it stands at a width
// is its stories' (Finance), and how Chromium reads it cell by cell is the catalog's (web/e2e/catalog).

import { expect, test } from "bun:test";
import { render, screen, within } from "@testing-library/react";
import { SegmentChoice } from "./choice";
import { FinanceRow, FinanceTable } from "./finance";

const flow = [
  { label: "Costs", figures: true },
  { label: "Income", figures: true },
  { label: "Balance", figures: true },
] as const;

test("the totals are a table: the columns' names first, then a row a period headed by it", () => {
  render(
    <FinanceTable label="Totals by month" head="Month" columns={flow} estimated="Estimate">
      <FinanceRow
        head="November 2026"
        caption="So far"
        cells={[
          { figures: ["¥12,300", "US$45.67"], estimated: true, share: 0.8 },
          { figures: ["¥9,840"], share: 0.6 },
          { figures: ["−¥2,460"] },
        ]}
      />
      <FinanceRow
        head="October 2026"
        cells={[{ figures: ["¥14,950"] }, { figures: ["¥18,400"] }, { figures: ["¥3,450"] }]}
      />
    </FinanceTable>,
  );

  const table = screen.getByRole("table", { name: "Totals by month" });
  const [head, ...rows] = within(table).getAllByRole("row");
  expect(
    within(head as HTMLElement)
      .getAllByRole("columnheader")
      .map((c) => c.textContent),
  ).toEqual(["Month", "Costs", "Income", "Balance"]);
  expect(rows.map((row) => within(row).getByRole("rowheader").textContent)).toEqual([
    "November 2026So far",
    "October 2026",
  ]);
  expect(
    within(rows[0] as HTMLElement)
      .getAllByRole("cell")
      .map((c) => c.textContent),
  ).toEqual(["¥12,300 EstimateUS$45.67 Estimate", "¥9,840", "−¥2,460"]);
  // The bars draw what the figures say, and assistive technology hears the figures alone.
  for (const bar of table.querySelectorAll('[aria-hidden="true"]')) expect(bar.textContent).toBe("");
});

/**
 * The cells of the table named `name` that hold a bar, each as its words and the length of the bar's fill: a bar is
 * what is hidden from assistive technology and holds a fill as long as its share, unlike an estimate's glyph.
 */
const cellsWithBars = (name: string) =>
  within(screen.getByRole("table", { name }))
    .getAllByRole("cell")
    .flatMap((cell) =>
      [...cell.querySelectorAll('[aria-hidden="true"]')].flatMap((hidden) => {
        const fill = hidden.firstElementChild;
        return fill instanceof HTMLElement && fill.style.inlineSize !== ""
          ? [`${cell.textContent} · ${fill.style.inlineSize}`]
          : [];
      }),
    );

test("every figure a bar draws is read in the bar's cell, and a figure in two currencies draws no bar", () => {
  render(
    <FinanceTable label="Totals by year" head="Year" columns={flow} estimated="Estimate">
      <FinanceRow
        head="2026"
        cells={[
          { figures: ["¥131,400", "US$512.30"], estimated: true, share: 0.9 },
          { figures: ["¥118,080"], share: 0.8 },
          { figures: ["−¥13,320", "US$416.30"], share: 0.1 },
        ]}
      />
      <FinanceRow
        head="2025"
        cells={[{ figures: ["¥142,800"], share: 1 }, { figures: ["¥96,000"] }, { figures: ["−¥46,800"] }]}
      />
    </FinanceTable>,
  );

  // A bar of yen and dollars together would add a sum no table cell says: the currencies are never converted.
  expect(cellsWithBars("Totals by year")).toEqual(["¥118,080 · 80%", "¥142,800 · 100%"]);
});

test("a breakdown's total is its last row, its cells in the columns' order", () => {
  render(
    <FinanceTable
      label="Costs by provider"
      head="Provider"
      columns={[{ label: "Category" }, { label: "Amount", figures: true }]}
      estimated="Estimate"
      total={<FinanceRow head="Total" cells={["", { figures: ["¥10,650"] }]} />}
    >
      <FinanceRow head="Sakura" cells={["Servers", { figures: ["¥10,650"] }]} />
    </FinanceTable>,
  );

  const rows = within(screen.getByRole("table", { name: "Costs by provider" })).getAllByRole("row");
  expect(rows.map((row) => row.textContent)).toEqual([
    "ProviderCategoryAmount",
    "SakuraServers¥10,650",
    "Total¥10,650",
  ]);
});

test("a provider's next category keeps its provider as its row's header, and an estimate is read on its figure alone", () => {
  render(
    <FinanceTable
      label="Costs by provider"
      head="Provider"
      columns={[{ label: "Category" }, { label: "Amount", figures: true }]}
      estimated="Estimate"
      about="Calendar months, by date."
    >
      <FinanceRow head="AWS" cells={["Servers", { figures: ["US$38.20"] }]} />
      <FinanceRow
        head="AWS"
        continued
        cells={["Storage", { figures: ["¥100", { shown: "US$7.47", estimated: true }] }]}
      />
    </FinanceTable>,
  );

  const table = screen.getByRole("table", { name: "Costs by provider", description: "Calendar months, by date." });
  const rows = within(table).getAllByRole("row");
  expect(rows.map((row) => within(row).queryByRole("rowheader")?.textContent ?? null)).toEqual([null, "AWS", "AWS"]);
  expect(
    within(rows[2] as HTMLElement)
      .getAllByRole("cell")
      .map((c) => c.textContent),
  ).toEqual(["Storage", "¥100US$7.47 Estimate"]);
});

test("a cell of figures in two currencies draws no bar, whatever its share", () => {
  render(
    <FinanceTable label="Totals" head="Month" columns={[{ label: "Costs", figures: true }]}>
      <FinanceRow head="November 2026" cells={[{ figures: ["¥12,300", "US$45.67"], share: 0.5 }]} />
      <FinanceRow head="October 2026" cells={[{ figures: ["¥14,950"], share: 1 }]} />
    </FinanceTable>,
  );

  const rows = within(screen.getByRole("table", { name: "Totals" })).getAllByRole("row");
  expect(rows.map((row) => row.querySelectorAll('span[aria-hidden="true"]').length)).toEqual([0, 0, 1]);
});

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
  return parts.join("").replace(/\s+/g, " ").trim();
}

/** The totals of October converted to yen (ADR-0067 §24): a cost in euros has no rate. */
function ConvertedOctober() {
  return (
    <FinanceTable
      label="Totals by month"
      head="Month"
      columns={flow}
      estimated="Estimate"
      converted={{
        about: "About",
        from: "From",
        note: (
          <>
            Converted to JPY. <a href="/about/costs/rates">Exchange rates</a>
          </>
        ),
      }}
    >
      <FinanceRow
        head="October 2026"
        cells={[
          {
            converted: { shown: "¥18,000", unconverted: ["€12.00"] },
            figures: ["¥11,450", "US$44.10", "€12.00"],
            estimated: true,
          },
          { figures: ["¥19,400"] },
          { converted: { shown: "¥1,400", unconverted: ["−€12.00"] }, figures: ["¥7,950", "−US$44.10", "−€12.00"] },
        ]}
      />
    </FinanceTable>
  );
}

test("a converted cell leads with its converted amount as an estimate, then the amounts it was converted from, all heard", () => {
  render(<ConvertedOctober />);
  const [costs, income, balance] = within(screen.getByRole("table", { name: "Totals by month" })).getAllByRole("cell");
  // The eye sees ≈; a screen reader hears "About" in its place, and every amount of the cell.
  expect(costs?.textContent).toStartWith("≈");
  // Whether a space parts the two lines is the CSS's, which no simulation loads.
  const said = [costs, income, balance].map((cell) => (cell === undefined ? "" : heard(cell)));
  expect(said[0]).toMatch(/^About ¥18,000 \+ €12\.00 Estimate\s*From ¥11,450 \+ US\$44\.10 \+ €12\.00$/);
  expect(said[1]).toBe("¥19,400");
  expect(said[2]).toMatch(/^About ¥1,400 − €12\.00\s*From ¥7,950 − US\$44\.10 − €12\.00$/);
});

test("a converted table leads to the rates in use from its line", () => {
  render(<ConvertedOctober />);
  expect(screen.getByRole("link", { name: "Exchange rates" }).getAttribute("href")).toBe("/about/costs/rates");
  expect(document.body.textContent).toContain("Converted to JPY.");
});

test("a choice whose name is shown is named by those words, which stand over its segments", () => {
  render(
    <SegmentChoice
      label="How payments count"
      shown
      fit
      options={[
        { value: "amortized", label: "Spread over their cycle" },
        { value: "cash", label: "In the period paid" },
      ]}
      value="amortized"
      onChange={() => undefined}
    />,
  );
  const group = screen.getByRole("radiogroup", { name: "How payments count" });
  expect(group.getAttribute("aria-label")).toBeNull();
  expect(group.firstElementChild?.textContent).toBe("How payments count");
  expect(within(group).getAllByRole("radio")).toHaveLength(2);
});
