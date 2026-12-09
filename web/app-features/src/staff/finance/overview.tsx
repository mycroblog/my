// SPDX-License-Identifier: AGPL-3.0-only

// The finance of the server as a holder of `manage_finance` keeps it, at /admin/finance (ADR-0067 §7, §16, §24, §25;
// ADR-0068 §9; FR-902, FR-903, FR-917): a glance at the close of a month. This month's income, costs and balance so
// far, each sum on one line; what needs attention, one problem a row, each leading where it is settled (an import
// that failed, or none for days; a currency with no rate; rates a plugin has not renewed), only while there is one: a
// month still an estimate needs nothing, and the months say it; the months, each with whether it is final and its
// figures, and the years, each opening its totals; then the records, each with a line of its state.

import {
  financePeriodAfter,
  useAdminCostTotals,
  useAdminIncomeTotals,
  useBillingImports,
  useInstance,
  type AdminIncomePeriodTotal,
  type BillingImport,
  type CostPeriodTotal,
  type FinanceQuery,
} from "@my/app-data";
import { Box, FeedNotice, type FinanceFigures, ScreenStack, ScreenTitle } from "@my/design-system";
import type { ReactNode } from "react";
import {
  lineCell,
  periodCells,
  periodName,
  periodOfAnswer,
  Titled,
  TotalsPlaceholder,
  zeroCurrencyOf,
  type T,
} from "../../finance-totals";
import { useMoment, useStaffStrings } from "../parts";
import { Doors, financePaths, firstPageMonths, totalsPath, useTodayDate, type Door } from "./parts";
import { useRateWarnings, type RateWarning } from "./rates";
import { PeriodSum, periodState } from "./totals";

/** How long the daily import may go without a success before it is late: a missed day and some. */
const lateAfter = 2 * 24 * 60 * 60 * 1000;

/** The problems of the billing imports: one failed, one late. */
function importNeeds(t: T, moment: (iso: string) => string, sources: readonly BillingImport[], now: number): Door[] {
  return sources.flatMap((s) => {
    const needs: Door[] = [];
    if (s.last_run?.outcome === "failed")
      needs.push({
        key: `${s.source}-failed`,
        icon: "error",
        title: t("staff_finance.attention.import_failed", { provider: s.provider }),
        hint: t("staff_finance.imports.failed_at", { at: moment(s.last_run.occurred_at) }),
        href: financePaths.imports,
      });
    else if (s.last_success_at !== undefined && now - Date.parse(s.last_success_at) > lateAfter)
      needs.push({
        key: `${s.source}-late`,
        icon: "time",
        title: t("staff_finance.attention.import_late", { provider: s.provider }),
        hint: t("staff_finance.imports.last_success", { at: moment(s.last_success_at) }),
        href: financePaths.imports,
      });
    return needs;
  });
}

/** The problems of the exchange rates: a currency with no rate, a plugin's rates gone old. */
function rateNeeds(t: T, locale: string, warnings: readonly RateWarning[]): Door[] {
  const list = (codes: readonly string[]) => new Intl.ListFormat(locale, { type: "conjunction" }).format(codes);
  return warnings.map((w) =>
    w.kind === "missing"
      ? {
          key: "rates-missing",
          icon: "caution",
          title: t("staff_finance.rates.missing", {
            count: w.currencies.length,
            currencies: list(w.currencies),
            base: w.base,
          }),
          hint: t("staff_finance.attention.rates_missing.about"),
          href: financePaths.rates,
        }
      : {
          key: "rates-stale",
          icon: "caution",
          title: t("staff_finance.rates.stale"),
          hint: t("staff_finance.attention.rates_stale.about"),
          href: financePaths.rates,
        },
  );
}

/** The words of a cell of one line (`lineCell`). */
const lineOf = (cell: FinanceFigures): string => {
  const figure = cell.figures[0];
  return figure === undefined ? "" : typeof figure === "string" ? figure : figure.shown;
};

/** The totals of a length of period: the costs' periods and the income's. */
type Answered = { costs: readonly CostPeriodTotal[]; income: readonly AdminIncomePeriodTotal[] };

/**
 * The months and the years, the latest first, each its name with whether it is final, and its figures, counted spread
 * over the time a payment covers, which the line over them says; each opens its totals.
 */
function Periods({ months, years, current }: { months: Answered; years: Answered; current: string }) {
  const { t, locale } = useStaffStrings();
  const zero = zeroCurrencyOf([...months.costs, ...months.income, ...years.costs]);
  const door = (granularity: "month" | "year", cost: CostPeriodTotal, income: Answered["income"]): Door => {
    const got = income.find((p) => p.label === cost.label);
    const cells = periodCells(t, locale, cost, got, undefined, lineCell, undefined, zero);
    return {
      key: cost.label,
      icon: granularity === "month" ? "schedule" : "history",
      title: t("staff_finance.period.named", {
        period: periodName(t, locale, granularity, periodOfAnswer(cost)),
        state: periodState(cost, cost.label === current || cost.label === current.slice(0, 4)),
      }),
      // The sums as the period's statement writes them: an income of nothing is a zero, as there.
      hint: t("staff_finance.period.figures", {
        costs: lineOf(cells.costs),
        income: lineOf(cells.income),
      }),
      href: totalsPath(cost.label),
    };
  };
  return (
    <Titled title={t("staff_finance.months")}>
      <Box as="p" text="caption" tone="muted" breaks="phrase">
        {t("staff_finance.months.counted")}
      </Box>
      <Doors
        label={t("staff_finance.months")}
        doors={[
          ...months.costs.toReversed().map((p) => door("month", p, months.income)),
          ...years.costs.toReversed().map((p) => door("year", p, years.income)),
        ]}
      />
    </Titled>
  );
}

/** The first page of Finance. */
export function FinanceAdminScreen(): ReactNode {
  const { t, locale } = useStaffStrings();
  const moment = useMoment();
  const today = useTodayDate();
  const thisMonth = financePeriodAfter("month", today, 0);
  const monthQuery = firstPageMonths(today);
  const yearQuery: FinanceQuery = {
    granularity: "year",
    from: financePeriodAfter("year", today, -1)?.startsOn ?? today,
    to: today,
    basis: "amortized",
  };
  const costs = useAdminCostTotals(monthQuery);
  const income = useAdminIncomeTotals(monthQuery);
  const yearCosts = useAdminCostTotals(yearQuery);
  const yearIncome = useAdminIncomeTotals(yearQuery);
  const imports = useBillingImports();
  const instance = useInstance();
  const warnings = useRateWarnings([...(costs.value?.missing_rates ?? []), ...(income.value?.missing_rates ?? [])]);
  const title = <ScreenTitle>{t("staff_finance.entry")}</ScreenTitle>;
  if (costs.forbidden || income.forbidden)
    return (
      <ScreenStack>
        {title}
        <FeedNotice lead>{t("staff_finance.forbidden")}</FeedNotice>
      </ScreenStack>
    );
  const spent = costs.value;
  const got = income.value;
  const monthLabel = thisMonth?.label ?? "";
  const monthName = thisMonth === undefined ? "" : periodName(t, locale, "month", thisMonth);
  const sources = imports.value ?? [];
  const needs = [...importNeeds(t, moment, sources, Date.now()), ...rateNeeds(t, locale, warnings)];
  const failed = sources.some((s) => s.last_run?.outcome === "failed");
  const waiting = sources.some((s) => s.months.some((m) => m.kind === "estimate" && m.month < monthLabel));
  const records: Door[] = [
    {
      key: "costs",
      icon: "costs",
      title: t("staff_finance.costs"),
      hint: t("staff_finance.records.costs"),
      href: financePaths.costs,
    },
    {
      key: "income",
      icon: "funding",
      title: t("staff_finance.income"),
      hint: t("staff_finance.records.income"),
      href: financePaths.income,
    },
    {
      key: "imports",
      icon: "update",
      title: t("staff_finance.imports"),
      hint: t("staff_finance.records.imports", {
        state: sources.length === 0 ? "none" : failed ? "failed" : waiting ? "estimate" : "ok",
      }),
      href: financePaths.imports,
    },
    {
      key: "rates",
      icon: "exchangeRates",
      title: t("staff_finance.rates"),
      hint: t("staff_finance.records.rates", { count: warnings.length }),
      href: financePaths.rates,
    },
    {
      key: "publication",
      icon: "public",
      title: t("staff_finance.publication"),
      hint:
        instance === undefined
          ? ""
          : t("staff_finance.records.publication", {
              costs: t("staff_finance.publication.costs.option", { value: instance.finance_visibility }),
              income: t("staff_finance.publication.income.option", { value: instance.income_visibility }),
            }),
      href: financePaths.publication,
    },
  ];
  return (
    <ScreenStack>
      {title}
      {spent === undefined || got === undefined ? (
        <TotalsPlaceholder reads={[costs, income]} />
      ) : (
        <Titled title={t("staff_finance.this_month", { month: monthName })}>
          <PeriodSum
            name={monthName}
            cost={spent.periods.find((p) => p.label === monthLabel)}
            got={got.periods.find((p) => p.label === monthLabel)}
            sources={spent.rules.sources}
            breakdown={false}
          />
        </Titled>
      )}
      {needs.length > 0 && (
        <Titled title={t("staff_finance.attention")}>
          <Doors label={t("staff_finance.attention")} doors={needs} raised />
        </Titled>
      )}
      {spent !== undefined && got !== undefined && (
        <Periods
          months={{ costs: spent.periods, income: got.periods }}
          years={{ costs: yearCosts.value?.periods ?? [], income: yearIncome.value?.periods ?? [] }}
          current={monthLabel}
        />
      )}
      <Titled title={t("staff_finance.records")}>
        <Doors label={t("staff_finance.records")} doors={records} />
      </Titled>
    </ScreenStack>
  );
}
