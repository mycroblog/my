// SPDX-License-Identifier: AGPL-3.0-only

// The finance of the server as a holder of `manage_finance` keeps it, at /admin/finance (ADR-0067 §7, §16, §24, §25;
// ADR-0068 §9; FR-902, FR-903, FR-917): a glance at the close of a month. This month's costs, income and balance so
// far, with the way to its totals; what needs attention, one problem a row, each leading where it is settled (an import
// that failed, or none for days; a provider's month that is still an estimate once it is over; a currency with no
// rate; rates a plugin has not renewed), only while there is one; the months, each with whether it is final and its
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
import {
  Box,
  dateFormat,
  FeedNotice,
  LinkButton,
  OpenRow,
  Row,
  ScreenStack,
  ScreenTitle,
  Stack,
  type IconName,
} from "@my/design-system";
import type { ReactNode } from "react";
import { periodName, periodOfAnswer, Titled, TotalsPlaceholder, type T } from "../../finance-totals";
import { useMoment, useStaffStrings } from "../parts";
import { financePaths, useTodayDate } from "./parts";
import { useRateWarnings, type RateWarning } from "./rates";
import { amountsLine, PeriodSum, periodState, totalsPath } from "./totals";

/** How long the daily import may go without a success before it is late: a missed day and some. */
const lateAfter = 2 * 24 * 60 * 60 * 1000;

/** A row that opens where something is: its glyph, what it is, a line on it, and where it leads. */
type Door = { key: string; icon: IconName; title: string; hint: string; href: string };

/** Rows that open what they name, close together, named `label`. */
function Rows({ label, doors, raised = false }: { label: string; doors: readonly Door[]; raised?: boolean }) {
  return (
    <Stack as="ul" plain gap="placeholder-door-gap" aria-label={label}>
      {doors.map((d) => (
        <li key={d.key}>
          <OpenRow href={d.href} icon={d.icon} title={d.title} hint={d.hint} raised={raised} />
        </li>
      ))}
    </Stack>
  );
}

/** The problems of the billing imports: one failed, one late, a month over that is still an estimate. */
function importNeeds(
  t: T,
  locale: string,
  moment: (iso: string) => string,
  sources: readonly BillingImport[],
  thisMonth: string,
  now: number,
): Door[] {
  const month = (label: string) =>
    dateFormat(locale, "UTC", { year: "numeric", month: "long" }).format(new Date(`${label}-01T00:00:00Z`));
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
    for (const m of s.months)
      if (m.kind === "estimate" && m.month < thisMonth)
        needs.push({
          key: `${s.source}-${m.month}`,
          icon: "estimate",
          title: t("staff_finance.attention.estimate", { provider: s.provider, month: month(m.month) }),
          hint: t("staff_finance.attention.estimate.about", { provider: s.provider }),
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

/** The totals of a length of period: the costs' periods and the income's. */
type Answered = { costs: readonly CostPeriodTotal[]; income: readonly AdminIncomePeriodTotal[] };

/**
 * The months and the years, the latest first, each its name with whether it is final, and its figures, counted spread
 * over the time a payment covers, which the line over them says; each opens its totals.
 */
function Periods({ months, years, current }: { months: Answered; years: Answered; current: string }) {
  const { t, locale } = useStaffStrings();
  const door = (granularity: "month" | "year", cost: CostPeriodTotal, income: Answered["income"]): Door => {
    const got = income.find((p) => p.label === cost.label);
    return {
      key: cost.label,
      icon: granularity === "month" ? "schedule" : "history",
      title: t("staff_finance.period.named", {
        period: periodName(t, locale, granularity, periodOfAnswer(cost)),
        state: periodState(cost, cost.label === current || cost.label === current.slice(0, 4)),
      }),
      hint: t("staff_finance.period.figures", {
        costs: amountsLine(t, locale, cost.totals, cost.converted),
        income: amountsLine(t, locale, got?.net, got?.net_converted),
      }),
      href: totalsPath(cost.label),
    };
  };
  return (
    <Titled title={t("staff_finance.months")}>
      <Box as="p" text="caption" tone="muted" breaks="phrase">
        {t("staff_finance.months.counted")}
      </Box>
      <Rows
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
  const monthQuery: FinanceQuery = {
    granularity: "month",
    from: financePeriodAfter("month", today, -5)?.startsOn ?? today,
    to: today,
    basis: "amortized",
  };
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
  const needs = [...importNeeds(t, locale, moment, sources, monthLabel, Date.now()), ...rateNeeds(t, locale, warnings)];
  const failed = sources.some((s) => s.last_run?.outcome === "failed");
  const waiting = needs.some((n) => n.icon === "estimate");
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
            head=""
            cost={spent.periods.find((p) => p.label === monthLabel)}
            income={got.periods.find((p) => p.label === monthLabel)}
            sources={spent.rules.sources}
          />
          <Row>
            <LinkButton href={totalsPath(monthLabel)} kind="secondary">
              {t("staff_finance.open_period", { period: monthName })}
            </LinkButton>
          </Row>
        </Titled>
      )}
      {needs.length > 0 && (
        <Titled title={t("staff_finance.attention")}>
          <Rows label={t("staff_finance.attention")} doors={needs} raised />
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
        <Rows label={t("staff_finance.records")} doors={records} />
      </Titled>
    </ScreenStack>
  );
}
