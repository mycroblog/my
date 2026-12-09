// SPDX-License-Identifier: AGPL-3.0-only

// Finance in the server's administration (ADR-0067, ADR-0068; FR-901–FR-905, FR-917), on the fake server
// (app.samples.tsx) as its administrator (hana) reads it: five cost items in yen and dollars, among them a VPS whose
// price went up in April and a domain that ends, the monthly subscriptions and yearly ones, tips and a refund as the
// income, and AWS as the billing import. The root of the administration with Finance; the first page, a glance at the
// close of a month (ADR-0067 §25): this month, the months and the records with nothing to attend to, then with an
// import that failed, last month still AWS's estimate and a currency with no rate; loading, failing, and for a reader
// without the permission. One period's totals: this month; last month counted as paid; a year. Each record's screen
// heads with what it is for. The costs: the list, opened from a period, none, loading, failing; a new cost; a cost with
// its two prices, each with the date it applies from; one that ends; an address that names none. The income: its money
// movements, the refunds alone, a period's alone as its totals open them. The billing imports: as they are, one that
// failed and why, none set up. What is published: nothing, everything with the meter's amounts, one side alone (which leaves
// the meter off). The exchange rates (ADR-0067 §24): the first page's warnings of a currency with no rate and of a
// plugin's old rates; the rates entered, from a plugin, old, none, with no base currency, loading, failing; a pair's
// history, from a plugin, an address of none. What follows a press (recording, revising, ending, deleting, saving, importing now) is the route
// tests' and the E2E's.

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, screenMeta, type Fake } from "./app.samples";

type Server = NonNullable<Fake["server"]>;

const meta = {
  title: "Administration/Finance",
  ...screenMeta,
  parameters: { ...screenMeta.parameters, ...screen({ at: "/admin/finance", viewer: "hana" }) },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The screen at `path` as the administrator reads it, the fake's finance as `server` says. */
const at = (path: string, server: Server = {}, more: Omit<Fake, "at" | "server"> = {}) =>
  screen({ at: path, viewer: "hana", server, ...more });

/** The month before today's as a calendar month, `2026-11`. */
const lastMonth = (() => {
  const d = new Date();
  const m = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() - 1, 1));
  return m.toISOString().slice(0, 7);
})();

/** The administration's root, with Finance and Supporters under Funding. */
export const AdminRoot: Story = { parameters: at("/admin") };

/** The first page with nothing to attend to: this month, the months and years with their state, the records. */
export const Finance: Story = { parameters: at("/admin/finance") };
/**
 * The first page while AWS's last import failed, its bill of last month is still an estimate, and the dollar has no
 * rate: one row each, over the months, where last month is Not final.
 */
export const FinanceAttention: Story = {
  parameters: at("/admin/finance", {
    financeAdmin: { imports: "failing", rates: "missing" },
    finance: { lastMonthOpen: true },
  }),
};

/** This month's totals: so far, spread, its costs by provider, its income by source, how they are counted. */
export const Totals: Story = { parameters: at("/admin/finance/totals") };
/** Last month counted as paid, to reconcile with the bills and the statement. */
export const TotalsLastMonthAsPaid: Story = {
  parameters: at(`/admin/finance/totals?period=${lastMonth}&basis=cash`),
};
/** This year's totals. */
export const TotalsYear: Story = { parameters: at(`/admin/finance/totals?period=${lastMonth.slice(0, 4)}`) };
export const TotalsLoading: Story = { parameters: at("/admin/finance/totals", {}, { state: "loading" }) };
export const FinanceLoading: Story = { parameters: at("/admin/finance", {}, { state: "loading" }) };
export const FinanceError: Story = { parameters: at("/admin/finance", {}, { state: "error" }) };
/** Finance's address, for a moderator, whose permissions do not open it. */
export const FinanceNotOpen: Story = { parameters: screen({ at: "/admin/finance", viewer: "marco" }) };

/** The cost items, newest first: each its provider, how often, its price today, and whether it ends. */
export const Costs: Story = { parameters: at("/admin/finance/costs") };
/** The cost items opened from last month's totals: the way back leads to them. */
export const CostsOfPeriod: Story = { parameters: at(`/admin/finance/costs?period=${lastMonth}`) };
/** The cost items' second page, two a page. */
export const CostsSecondPage: Story = { parameters: at("/admin/finance/costs", { staffPage: 2 }, { next: true }) };
/** No cost recorded yet. */
export const CostsEmpty: Story = { parameters: at("/admin/finance/costs", { financeAdmin: { costs: "none" } }) };
export const CostsLoading: Story = { parameters: at("/admin/finance/costs", {}, { state: "loading" }) };
export const CostsError: Story = { parameters: at("/admin/finance/costs", {}, { state: "error" }) };

/** The form of a new cost, monthly from today, in the newest item's currency. */
export const NewCost: Story = { parameters: at("/admin/finance/costs/new") };

/** The VPS: its facts, its two prices, each with the date it applies from, and what changes it. */
export const Cost: Story = { parameters: at("/admin/finance/costs/{cost:vps}") };
/** The domain, paid every year, which ends: its last payment date, Move the end and Remove the end. */
export const CostEnding: Story = { parameters: at("/admin/finance/costs/{cost:domain}") };
/** An address that names no cost item. */
export const CostMissing: Story = { parameters: at("/admin/finance/costs/none") };
export const CostLoading: Story = { parameters: at("/admin/finance/costs/{cost:vps}", {}, { state: "loading" }) };
export const CostError: Story = { parameters: at("/admin/finance/costs/{cost:vps}", {}, { state: "error" }) };

/** The money movements, newest first, each its date, what it is, who paid, its gross, fees and net. */
export const Income: Story = { parameters: at("/admin/finance/income") };
/** The money movements of last month alone, opened from its totals: the way back leads to them. */
export const IncomeOfPeriod: Story = { parameters: at(`/admin/finance/income?period=${lastMonth}`) };
/** The money movements' second page, two a page. */
export const IncomeSecondPage: Story = { parameters: at("/admin/finance/income", { staffPage: 2 }, { next: true }) };
/** The refunds alone among the money movements. */
export const IncomeRefunds: Story = { parameters: at("/admin/finance/income?kind=refund") };
/** No chargeback ever: the filter's notice, with Clear filters. */
export const IncomeNoMatch: Story = { parameters: at("/admin/finance/income?kind=chargeback") };
export const IncomeLoading: Story = { parameters: at("/admin/finance/income", {}, { state: "loading" }) };
export const IncomeError: Story = { parameters: at("/admin/finance/income", {}, { state: "error" }) };

/** AWS: its last import, the requests against their caps, and its billing months, this one an estimate. */
export const Imports: Story = { parameters: at("/admin/finance/imports") };
/** AWS's last import failed: why, and what to do. */
export const ImportsFailing: Story = {
  parameters: at("/admin/finance/imports", { financeAdmin: { imports: "failing" } }),
};
/** No billing source in the configuration. */
export const ImportsNone: Story = { parameters: at("/admin/finance/imports", { financeAdmin: { imports: "none" } }) };
export const ImportsLoading: Story = { parameters: at("/admin/finance/imports", {}, { state: "loading" }) };
export const ImportsError: Story = { parameters: at("/admin/finance/imports", {}, { state: "error" }) };

/** Nothing published, the meter's percentage alone, which both sides private allow. */
export const Publication: Story = { parameters: at("/admin/finance/publication", { finance: { meter: "percent" } }) };
/** Everything published, the meter with its amounts. */
export const PublicationEverything: Story = {
  parameters: at("/admin/finance/publication", { finance: { costs: "breakdown", income: "plans", meter: "amounts" } }),
};
/** The costs' totals alone: the meter cannot be shown, and says why. */
export const PublicationOneSide: Story = {
  parameters: at("/admin/finance/publication", { finance: { costs: "totals", meter: "none" } }),
};
export const PublicationLoading: Story = { parameters: at("/admin/finance/publication", {}, { state: "loading" }) };
export const PublicationError: Story = { parameters: at("/admin/finance/publication", {}, { state: "error" }) };

/**
 * The first page with a currency of the costs with no rate (USD): its row among what needs attention; this month's
 * sums converted, the euro's costs among them, the dollar's after them unconverted, on one line.
 */
export const FinanceMissingRate: Story = {
  parameters: at("/admin/finance", {
    financeAdmin: { rates: "missing" },
    finance: { currencies: ["JPY", "USD", "EUR"] },
  }),
};
/** The first page with a plugin's rates of 5 days ago: the warning that they are old, the totals converted at them. */
export const FinanceStaleRates: Story = { parameters: at("/admin/finance", { financeAdmin: { rates: "stale" } }) };

/** The exchange rates the administrators entered: each with its date, then the form of a new rate. */
export const Rates: Story = { parameters: at("/admin/finance/rates", { financeAdmin: { rates: "native" } }) };
/** A currency of the costs with no rate (USD): its warning at the head, the form starting with it. */
export const RatesMissing: Story = { parameters: at("/admin/finance/rates", { financeAdmin: { rates: "missing" } }) };
/** The rates from a plugin, read only, with its provider. */
export const RatesPlugin: Story = { parameters: at("/admin/finance/rates", { financeAdmin: { rates: "plugin" } }) };
/** The plugin's latest rates, of 5 days ago: the warning that they are old. */
export const RatesStale: Story = { parameters: at("/admin/finance/rates", { financeAdmin: { rates: "stale" } }) };
/** A base currency and no rate yet: the form alone. */
export const RatesEmpty: Story = { parameters: at("/admin/finance/rates", { financeAdmin: { rates: "none" } }) };
/** No base currency: nothing is converted, and the way to the setting. */
export const RatesNoBase: Story = { parameters: at("/admin/finance/rates") };
export const RatesLoading: Story = {
  parameters: at("/admin/finance/rates", { financeAdmin: { rates: "native" } }, { state: "loading" }),
};
export const RatesError: Story = {
  parameters: at("/admin/finance/rates", { financeAdmin: { rates: "native" } }, { state: "error" }),
};

/** USD → JPY: its four rates, the latest in use, and the form of a new rate of USD. */
export const RatePair: Story = {
  parameters: at("/admin/finance/rates/USD-JPY", { financeAdmin: { rates: "native" } }),
};
/** A pair from a plugin: its daily rates, read only. */
export const RatePairPlugin: Story = {
  parameters: at("/admin/finance/rates/USD-JPY", { financeAdmin: { rates: "plugin" } }),
};
/** An address of a pair with no rate recorded. */
export const RatePairMissing: Story = {
  parameters: at("/admin/finance/rates/CHF-JPY", { financeAdmin: { rates: "native" } }),
};
export const RatePairLoading: Story = {
  parameters: at("/admin/finance/rates/USD-JPY", { financeAdmin: { rates: "native" } }, { state: "loading" }),
};
export const RatePairError: Story = {
  parameters: at("/admin/finance/rates/USD-JPY", { financeAdmin: { rates: "native" } }, { state: "error" }),
};
