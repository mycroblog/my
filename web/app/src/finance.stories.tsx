// SPDX-License-Identifier: AGPL-3.0-only

// The finance screens (ADR-0067 §8, §17, §22, §25, ADR-0070 §5; FR-902, FR-903, FR-905, FR-916, FR-917), on the fake
// server (app.samples.tsx), whose costs are in yen and dollars (a quarterly and a yearly cost among them, AWS imported
// by its billing month) and whose income holds yearly payments, tips and a refund. Each page centres on one month, this
// month unless the address names another, with every month under it. The page everyone reads, at /about/costs: where
// the server publishes nothing; the funding meter alone; the costs' totals alone; their breakdown alone; the breakdown
// and the income beside them with the balance, and the meter's amounts; the month before this one; the income alone
// with the members of each plan; an estimate in this month's costs; nothing recorded yet; a visitor; loading and
// failing. The page of a holder of `view_finance`, at /finance: the settings' defaults; the items' names and notes;
// their notes alone; the members of each plan; an estimate; the administrator, who sees every item; a reader who may
// not read it; a visitor; loading and failing. Where the server has a base currency (ADR-0067 §24), both pages again
// with their amounts converted to yen, and with a currency that has no rate. The page of the exchange rates in use, at
// /about/costs/rates: entered by the administrators, from a plugin's provider, none yet, read by a holder of
// `view_finance` where nothing is public, not found by a visitor there, loading and failing. The funding meter stands
// in the column beside the timeline too, wherever the server shows it; the steps between months are the route tests'
// (finance.dom.test.tsx).

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, screenMeta, type Fake } from "./app.samples";

type Finance = NonNullable<NonNullable<Fake["server"]>["finance"]>;
type More = Omit<Fake, "at" | "server"> & { supporters?: boolean; at?: string };

const meta = {
  title: "Finance",
  ...screenMeta,
  parameters: { ...screenMeta.parameters, ...screen({ at: "/about/costs" }) },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The fake's server with `finance`, and its supporter program where `supporters` (the members of its plans). */
const serverOf = (finance: Finance, { supporters = false, at: _at, ...more }: More) => ({
  server: { finance, ...(supporters ? { supporters: {} } : {}) },
  ...more,
});

const publicAt = (finance: Finance, more: More = {}) =>
  screen({ at: `/about/costs${more.at === undefined ? "" : `?month=${more.at}`}`, ...serverOf(finance, more) });

/** The month before this one, as the address names it. */
const lastMonth = (() => {
  const now = new Date();
  const first = new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1, 1));
  return `${String(first.getUTCFullYear())}-${String(first.getUTCMonth() + 1).padStart(2, "0")}`;
})();

/** The server publishes neither its costs nor its income, nor a meter: the page says so alone. */
export const PublicPrivate: Story = { parameters: publicAt({ meter: "none" }) };
/** Neither side published, the meter's share alone: this month's funding, then that the totals are not published. */
export const PublicMeterOnly: Story = { parameters: publicAt({ meter: "percent" }) };
/** The costs' totals alone, by month, a figure a currency, the rules under them; the income is not published. */
export const PublicTotals: Story = { parameters: publicAt({ costs: "totals", meter: "none" }) };
/**
 * The costs with their breakdown and the income beside them, the balance, the month's costs by provider (a yearly and
 * a quarterly cost spread over their periods, AWS by its billing month), and the meter with its amounts against the
 * administrators' goal of ¥20,000, which the line under the share names.
 */
export const PublicBreakdown: Story = {
  parameters: publicAt({ costs: "breakdown", income: "totals", meter: "amounts" }),
};
/** The income alone, with the members of each plan and the tips it holds; the costs are not published. */
export const PublicIncomeOnly: Story = {
  parameters: publicAt({ income: "plans", meter: "none" }, { supporters: true }),
};
/**
 * A server that pays in dollars alone, whose target is the month's costs: this month's AWS bill is not closed, so its
 * costs, its balance and its line are estimates, and the meter, counted in dollars, says so.
 */
export const PublicEstimated: Story = {
  parameters: publicAt({
    costs: "breakdown",
    income: "totals",
    estimated: true,
    meter: "amounts",
    meterTarget: "costs",
    currencies: ["USD"],
  }),
};
/** The costs with their breakdown alone: the month's costs by category, each over its providers; no income. */
export const PublicCostsBreakdown: Story = { parameters: publicAt({ costs: "breakdown", meter: "none" }) };
/** The month before this one, opened by its address (`?month=`): marked among every month, Next month leading back. */
export const PublicLastMonth: Story = {
  parameters: publicAt({ costs: "breakdown", income: "plans", meter: "amounts" }, { supporters: true, at: lastMonth }),
};
/** A server that publishes its costs and has recorded none yet: this month alone, with nothing in it. */
export const PublicNothingYet: Story = { parameters: publicAt({ costs: "totals", meter: "none", currencies: [] }) };
/** A visitor reads the page as anyone does. */
export const PublicVisitor: Story = {
  parameters: publicAt({ costs: "breakdown", income: "totals", meter: "amounts" }, { signedOut: true }),
};
export const PublicLoading: Story = {
  parameters: publicAt({ costs: "breakdown", income: "totals", meter: "none" }, { state: "loading" }),
};
export const PublicError: Story = {
  parameters: publicAt({ costs: "breakdown", income: "totals", meter: "none" }, { state: "error" }),
};

const financeAt = (finance: Finance, more: More = {}) => screen({ at: "/finance", ...serverOf(finance, more) });

/** A holder of `view_finance` with the settings' defaults: the totals, the balance, the breakdown; no items. */
export const Finance: Story = { parameters: financeAt({ viewer: {}, meter: "none" }) };
/** An administrator who may manage the finances reads it: the way to Admin > Costs and income ends its line. */
export const FinanceManager: Story = { parameters: financeAt({ viewer: {}, meter: "none" }, { viewer: "hana" }) };
/** The settings show the items' names and notes: the month's items, each its name, its provider, its note. */
export const FinanceNamesNotes: Story = {
  parameters: financeAt({ viewer: { itemNames: true, itemMemos: true }, meter: "none" }),
};
/** The settings show the notes alone: the items headed by their provider, a note under those that have one. */
export const FinanceNotesOnly: Story = { parameters: financeAt({ viewer: { itemMemos: true }, meter: "none" }) };
/** The settings show the members of each plan: a row a plan, its headcount. */
export const FinancePlans: Story = {
  parameters: financeAt({ viewer: { income: "plans" }, meter: "none" }, { supporters: true }),
};
/** The settings show the members of each plan, and no plan has members: one line says so. */
export const FinancePlansNone: Story = { parameters: financeAt({ viewer: { income: "plans" }, meter: "none" }) };
/** This month's AWS bill is not closed: its figures are estimates. */
export const FinanceEstimated: Story = { parameters: financeAt({ viewer: {}, estimated: true, meter: "none" }) };
/** The administrator, who holds `manage_finance`: every item's name and note, and the members of each plan. */
export const FinanceAdmin: Story = { parameters: financeAt({ meter: "none" }, { viewer: "hana", supporters: true }) };
/** A reader who may not read the server's finances: the page says so alone. */
export const FinanceForbidden: Story = { parameters: financeAt({ meter: "none" }) };
/** A visitor is asked to sign in. */
export const FinanceVisitor: Story = { parameters: financeAt({ meter: "none" }, { signedOut: true }) };
export const FinanceLoading: Story = { parameters: financeAt({ viewer: {}, meter: "none" }, { state: "loading" }) };
export const FinanceError: Story = { parameters: financeAt({ viewer: {}, meter: "none" }, { state: "error" }) };

// ---- Converted to a base currency ----------------------------------------------------------------------------------

/** Yen, the base currency, with a rate for the dollar and the euro. */
const toYen = { rates: { USD: "152.3", EUR: "163.1" } };

/** Costs in yen, dollars and euros. */
const threeCurrencies = ["JPY", "USD", "EUR"] as const;

/**
 * The base currency is yen: each total, balance and breakdown line led by its amount converted (≈), its own currencies
 * under it, the yen alone as they are, the line under each table leading to the rates; the meter's amounts in yen,
 * the income converted.
 */
export const PublicConverted: Story = {
  parameters: publicAt({
    costs: "breakdown",
    income: "totals",
    meter: "amounts",
    currencies: threeCurrencies,
    exchange: toYen,
  }),
};
/**
 * The euro has no rate: its amounts follow the converted ones, unconverted, after a "+"; the meter still shows, its
 * target the costs converted without them.
 */
export const PublicMissingRate: Story = {
  parameters: publicAt({
    costs: "breakdown",
    income: "totals",
    meter: "amounts",
    currencies: threeCurrencies,
    exchange: { rates: { USD: "152.3" } },
  }),
};
/** A holder of `view_finance` with the items' names: the totals, the breakdown and each item converted. */
export const FinanceConverted: Story = {
  parameters: financeAt({
    viewer: { itemNames: true },
    meter: "none",
    currencies: threeCurrencies,
    exchange: toYen,
  }),
};

// ---- The exchange rates in use ---------------------------------------------------------------------------------------

const ratesAt = (finance: Finance, more: More = {}) => screen({ at: "/about/costs/rates", ...serverOf(finance, more) });

/** The rates the administrators entered, each with the date it applies from. */
export const Rates: Story = {
  parameters: ratesAt({ costs: "totals", meter: "none", currencies: threeCurrencies, exchange: toYen }),
};
/** The rates a plugin gives, from today, its provider linked to its page. */
export const RatesPlugin: Story = {
  parameters: ratesAt({
    costs: "totals",
    meter: "none",
    currencies: threeCurrencies,
    exchange: { ...toYen, source: "plugin" },
  }),
};
/** A plugin whose provider gives no page: its name alone. */
export const RatesPluginUnlinked: Story = {
  parameters: ratesAt({
    costs: "totals",
    meter: "none",
    exchange: { source: "plugin", provider: { name: "Example FX" } },
  }),
};
/** A base currency, and no rate yet. */
export const RatesEmpty: Story = {
  parameters: ratesAt({ costs: "totals", meter: "none", exchange: { rates: {} } }),
};
/** A visitor reads them as anyone does. */
export const RatesVisitor: Story = {
  parameters: ratesAt({ costs: "totals", meter: "none", exchange: toYen }, { signedOut: true }),
};
/** Nothing is public: a holder of `view_finance` reads them still, from /finance. */
export const RatesPrivate: Story = {
  parameters: ratesAt({ viewer: {}, meter: "none", exchange: toYen }),
};
/** Nothing is public, and the visitor finds no page. */
export const RatesNotFound: Story = {
  parameters: ratesAt({ meter: "none", exchange: toYen }, { signedOut: true }),
};
export const RatesLoading: Story = {
  parameters: ratesAt({ costs: "totals", meter: "none", exchange: toYen }, { state: "loading" }),
};
export const RatesError: Story = {
  parameters: ratesAt({ costs: "totals", meter: "none", exchange: toYen }, { state: "error" }),
};
