// SPDX-License-Identifier: AGPL-3.0-only

// One month at the centre of the finance screens (ADR-0067 §25, #4014, #4015), three arrangements in grays for the
// decider's pick (`finance-month`), on the fake server of finance.stories.tsx, whose costs run from January 2025 in yen
// and dollars (a quarterly and a yearly cost among them, AWS imported by its billing month):
//
// - report: the funding meter heads the page; the month's choice between the previous and the next month, its three
//   figures, its costs by provider, the plans, how the numbers are counted, then every month a table a year.
// - statement: the month's name, the meter while it is this month, the month as one statement (income, costs by
//   provider, balance); the previous and the next month in words with the choice; every month as one ledger.
// - calendar: the month's name between the previous and the next, its figures, the meter while it is this month, its
//   costs by provider; every month as a calendar of tiles a year, which is the choice of the month.
//
// Each at every level the server may publish: costs and income with the breakdown, converted to a base currency, the
// costs' totals alone, the income alone with its plans, this month's estimate, a server with nothing recorded yet, a
// month before this one opened by its address, and a holder of `view_finance` at /finance.

import { FinanceDesignContext, type FinanceDesign } from "@my/app-features";
import { Options } from "@my/devtools/options";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, type ReactNode } from "react";
import { screen, screenMeta, type Fake } from "./app.samples";

type Finance = NonNullable<NonNullable<Fake["server"]>["finance"]>;

/** Grays only while the arrangement is settled: the whole page. */
function Grays({ children }: { children: ReactNode }) {
  useEffect(() => {
    const root = document.documentElement;
    const before = root.style.filter;
    root.style.filter = "grayscale(1)";
    return () => {
      root.style.filter = before;
    };
  }, []);
  return children;
}

const designs: readonly FinanceDesign[] = ["report", "statement", "calendar"];

const meta = {
  title: "Finance month",
  ...screenMeta,
  render: (args: unknown, context: StoryContext) => (
    <Grays>
      <Options
        id="finance-month"
        variants={Object.fromEntries(
          designs.map((design) => [
            design,
            <FinanceDesignContext key="app" value={design}>
              {screenMeta.render(args, context)}
            </FinanceDesignContext>,
          ]),
        )}
      />
    </Grays>
  ),
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The fake's server with `finance`, and its supporter program where `supporters`. */
const at = (path: string, finance: Finance, supporters = false, more: Omit<Fake, "at" | "server"> = {}) =>
  screen({ at: path, server: { finance, ...(supporters ? { supporters: {} } : {}) }, ...more });

/** The month before this one, as an address names it. */
const lastMonth = (() => {
  const now = new Date();
  const first = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1));
  return `${String(first.getUTCFullYear())}-${String(first.getUTCMonth() + 1).padStart(2, "0")}`;
})();

/** Costs with their breakdown, income, the balance, and the meter with its amounts; no base currency. */
export const Published: Story = {
  parameters: at("/about/costs", { costs: "breakdown", income: "plans", meter: "amounts" }, true),
};
/** The month before this one, opened by its address (`?month=`): no meter in it where the meter is the month's. */
export const LastMonth: Story = {
  parameters: at(`/about/costs?month=${lastMonth}`, { costs: "breakdown", income: "plans", meter: "amounts" }, true),
};
/** Yen the base currency, costs in yen, dollars and euros: each amount converted first, its own currencies under it. */
export const Converted: Story = {
  parameters: at("/about/costs", {
    costs: "breakdown",
    income: "totals",
    meter: "amounts",
    currencies: ["JPY", "USD", "EUR"],
    exchange: { rates: { USD: "152.3", EUR: "163.1" } },
  }),
};
/** The costs' totals alone, a figure a currency: no provider, no income, no balance. */
export const CostsOnly: Story = { parameters: at("/about/costs", { costs: "totals", meter: "none" }) };
/** The income alone, with the members of each plan: no costs, no balance. */
export const IncomeOnly: Story = { parameters: at("/about/costs", { income: "plans", meter: "none" }, true) };
/** This month's AWS bill is not closed: its costs and its balance are estimates, and the meter says so. */
export const Estimated: Story = {
  parameters: at("/about/costs", {
    costs: "breakdown",
    income: "totals",
    estimated: true,
    meter: "amounts",
    meterTarget: "costs",
    currencies: ["USD"],
  }),
};
/** A server that publishes its costs and has recorded none yet: this month alone, with nothing in it. */
export const NothingYet: Story = { parameters: at("/about/costs", { costs: "totals", meter: "none", currencies: [] }) };
/** A holder of `view_finance` at /finance, the items' names shown: all of it, and the month's items. */
export const Viewer: Story = {
  parameters: at("/finance", { viewer: { itemNames: true }, meter: "none" }),
};
