// SPDX-License-Identifier: AGPL-3.0-only

// One period of the server's finance as a holder of `manage_finance` reads it, at /admin/finance/totals (ADR-0067 §4,
// §15, §25): the week, month or year the address names (`?period=2026-11`, `2026-W47`, `2026`), this month where it
// names none, counted spread over the time a payment covers or in the period paid (`?basis=cash`), the tools the
// administrators reconcile with. Its name and whether it is final (so far, an estimate, final); the previous period,
// a choice of every period, the next one, each a step the address keeps; its costs, income and balance; its costs by
// provider; its income by source, the gross and the fees under the net; how these numbers are counted; and the ways
// to its records. A glance, no ledger: the payments one by one stay with the money movements.

import {
  costBases,
  costGranularities,
  financePeriodAfter,
  financePeriodOf,
  useAdminCostTotals,
  useAdminIncomeTotals,
  type AdminIncomePeriodTotal,
  type CostBasis,
  type CostGranularity,
  type CostPeriodTotal,
  type CostTotalsRules,
  type FinancePeriod,
  type IncomeTotalsRules,
  type Money,
} from "@my/app-data";
import {
  Box,
  FeedNotice,
  FinanceRow,
  FinanceTable,
  IconButton,
  OpenRow,
  Row,
  ScreenStack,
  ScreenTitle,
  SegmentChoice,
  Select,
  Stack,
} from "@my/design-system";
import type { ReactNode } from "react";
import {
  amountsCell,
  baseOf,
  convertedWords,
  CostBreakdown,
  importedProvider,
  incomeBeside,
  moneyText,
  periodName,
  Titled,
  TotalsPlaceholder,
  type FinanceView,
  type T,
} from "../../finance-totals";
import type { StaffSearch, StaffUnderProps } from "../entries";
import { useStaffStrings } from "../parts";
import { FinanceBack, financePaths, useTodayDate } from "./parts";

/** How many periods of each length the choice offers, today's the first. */
const reach: Readonly<Record<CostGranularity, number>> = { week: 26, month: 36, year: 10 };

/** The length of the period a label names: `2026`, `2026-11`, `2026-W47`. */
function granularityOf(label: string): CostGranularity | undefined {
  if (/^\d{4}$/.test(label)) return "year";
  if (/^\d{4}-\d{2}$/.test(label)) return "month";
  if (/^\d{4}-W\d{2}$/.test(label)) return "week";
  return undefined;
}

/** The periods of `granularity` the choice offers, the latest (today's) first. */
function periodsBack(granularity: CostGranularity, today: string): FinancePeriod[] {
  const list: FinancePeriod[] = [];
  for (let i = 0; i < reach[granularity]; i += 1) {
    const p = financePeriodAfter(granularity, today, -i);
    if (p !== undefined) list.push(p);
  }
  return list;
}

/** The address of a period's totals, counted as `basis`. */
export const totalsPath = (period: string, basis: CostBasis = "amortized"): string =>
  `${financePaths.totals}?period=${encodeURIComponent(period)}${basis === "cash" ? "&basis=cash" : ""}`;

/** Whether a period is final, an estimate, or under way (today's), as a word goes with its name. */
export type PeriodState = "open" | "estimate" | "final";

export const periodState = (cost: CostPeriodTotal | undefined, current: boolean): PeriodState =>
  current ? "open" : cost?.estimated === true ? "estimate" : "final";

/**
 * Which currencies of `period` come from its estimate: those of the imported providers' lines where the period is one,
 * every currency where no line says which.
 */
function estimateOf(
  period: CostPeriodTotal | undefined,
  sources: CostTotalsRules["sources"] | undefined,
): (currency: string) => boolean {
  if (period?.estimated !== true) return () => false;
  const lines = period.breakdown.filter((line) => importedProvider(sources, line.provider));
  if (lines.length === 0) return () => true;
  const currencies = new Set(lines.map((line) => line.amount.currency));
  return (currency) => currencies.has(currency);
}

/** Amounts in one line, as a row's hint says them: the converted sum where there is one ("≈ ¥9,264"), else each. */
export function amountsLine(
  t: T,
  locale: string,
  amounts: readonly Money[] | undefined,
  converted: { amount: Money; unconverted: readonly Money[] } | undefined,
): string {
  const list = amounts ?? [];
  if (converted !== undefined && list.some((m) => m.currency !== converted.amount.currency)) {
    const base = converted.amount.currency;
    // An estimate only where it converted a currency: the base currency's amount and those with no rate are exact.
    const exact = list.every(
      (m) => m.currency === base || converted.unconverted.some((u) => u.currency === m.currency),
    );
    return [
      `${exact ? "" : "\u2248\u00a0"}${moneyText(locale, converted.amount)}`,
      ...converted.unconverted.map((m) => moneyText(locale, m, base)),
    ].join(" + ");
  }
  if (list.length === 0) return t("finance.none");
  return list.map((m) => moneyText(locale, m, list.length > 1 ? list[0]?.currency : undefined)).join(" + ");
}

/** The sum of a period: its costs, its income (net) and its balance, a line each. */
export function PeriodSum({
  name,
  head = name,
  cost,
  income,
  sources,
}: {
  name: string;
  /** The name of the rows' column; the period's name, unless a heading over the table says it. */
  head?: string;
  cost: CostPeriodTotal | undefined;
  income: AdminIncomePeriodTotal | undefined;
  sources: CostTotalsRules["sources"] | undefined;
}) {
  const { t, locale } = useStaffStrings();
  const marked = estimateOf(cost, sources);
  const net = income?.net_converted === undefined ? incomeBeside(income?.net ?? [], cost?.totals ?? []) : income.net;
  return (
    <FinanceTable
      label={t("staff_finance.totals.sum", { period: name })}
      head={head}
      columns={[{ label: t("finance.column.amount"), figures: true }]}
      estimated={cost?.estimated === true ? t("finance.estimate") : undefined}
      converted={convertedWords(t, baseOf([cost?.converted, income?.net_converted, income?.balance_converted]))}
      total={
        <FinanceRow
          head={t("finance.column.balance")}
          cells={[amountsCell(t, locale, income?.balance, income?.balance_converted, marked)]}
        />
      }
    >
      <FinanceRow
        head={t("finance.column.costs")}
        cells={[amountsCell(t, locale, cost?.totals, cost?.converted, marked)]}
      />
      <FinanceRow head={t("finance.column.income")} cells={[amountsCell(t, locale, net, income?.net_converted)]} />
    </FinanceTable>
  );
}

/** A period's income by source, the net of each; under the total, the gross and the fees it is the net of. */
function IncomeBySource({ name, period }: { name: string; period: AdminIncomePeriodTotal | undefined }): ReactNode {
  const { t, locale } = useStaffStrings();
  if (period === undefined || period.net.length === 0) return null;
  const title = t("staff_finance.totals.income", { period: name });
  return (
    <Titled title={title}>
      <FinanceTable
        label={title}
        head={t("staff_finance.income.column.source")}
        columns={[{ label: t("staff_finance.income.column.net"), figures: true }]}
        converted={convertedWords(
          t,
          baseOf([period.net_converted, ...period.net_by_source.map((line) => line.net_converted)]),
        )}
        total={
          <FinanceRow
            head={t("finance.total")}
            caption={t("staff_finance.totals.gross_fees", {
              gross: amountsLine(t, locale, period.gross, period.gross_converted),
              fees: amountsLine(t, locale, period.fee, period.fee_converted),
            })}
            cells={[amountsCell(t, locale, period.net, period.net_converted)]}
          />
        }
      >
        {period.net_by_source.map((line) => (
          <FinanceRow
            key={line.source}
            head={t("staff_finance.income.source", { source: line.source })}
            cells={[amountsCell(t, locale, line.net, line.net_converted)]}
          />
        ))}
      </FinanceTable>
    </Titled>
  );
}

/** How the numbers of a period are counted, under them: the basis, the periods, the providers' months, the income. */
function Counting({
  basis,
  sources,
  income,
}: {
  basis: CostBasis;
  sources: CostTotalsRules["sources"] | undefined;
  income: IncomeTotalsRules | undefined;
}) {
  const { t } = useStaffStrings();
  const lines = [
    t(basis === "amortized" ? "finance.basis.amortized_about" : "finance.basis.cash_about"),
    t("finance.rules.dates"),
    ...(sources ?? []).map((s) => t("finance.rules.billing", { provider: s.provider, zone: s.time_zone })),
    ...(income?.providers ?? []).map((p) =>
      t("finance.rules.income_zone", { provider: p.provider, zone: p.time_zone }),
    ),
    t("finance.rules.net"),
  ];
  return (
    <Titled title={t("staff_finance.totals.counting")}>
      <Box as="p" text="caption" tone="muted" breaks="phrase">
        {lines.join(" ")}
      </Box>
    </Titled>
  );
}

/** The period, its length and its basis, as the address names them; today's month, spread, where it names none. */
function addressed(search: StaffSearch, today: string) {
  const asked = search["period"] ?? "";
  const granularity = granularityOf(asked) ?? "month";
  const list = periodsBack(granularity, today);
  const period = list.find((p) => p.label === asked) ?? list[0] ?? financePeriodOf("month", today);
  const basis: CostBasis = search["basis"] === "cash" ? "cash" : "amortized";
  return { granularity, list, period, basis };
}

/** The bar of the period: the previous one, the choice of every one, the next one. */
function PeriodBar({
  granularity,
  list,
  period,
  name,
  choose,
}: {
  granularity: CostGranularity;
  list: readonly FinancePeriod[];
  period: FinancePeriod;
  name: (p: FinancePeriod) => string;
  choose: (label: string) => void;
}) {
  const { t } = useStaffStrings();
  const at = list.findIndex((p) => p.label === period.label);
  const older = list[at + 1];
  const newer = at > 0 ? list[at - 1] : undefined;
  return (
    <Row align="center" gap="screen-row-gap">
      <IconButton
        icon="previous"
        label={t("staff_finance.totals.previous", { granularity })}
        isDisabled={older === undefined}
        onPress={() => {
          if (older !== undefined) choose(older.label);
        }}
      />
      <Stack grow>
        <Select
          label={t("finance.period")}
          value={period.label}
          options={list.map((p) => ({ value: p.label, label: name(p) }))}
          onChange={choose}
        />
      </Stack>
      <IconButton
        icon="onward"
        label={t("staff_finance.totals.next", { granularity })}
        isDisabled={newer === undefined}
        onPress={() => {
          if (newer !== undefined) choose(newer.label);
        }}
      />
    </Row>
  );
}

/** One period's totals, at /admin/finance/totals. */
export function FinanceTotalsScreen({ search, onSearch, go }: StaffUnderProps): ReactNode {
  const { t, locale } = useStaffStrings();
  const today = useTodayDate();
  const { granularity, list, period, basis } = addressed(search, today);
  const current = period?.label === list[0]?.label;
  const query = {
    granularity,
    from: period?.startsOn ?? today,
    to: period === undefined || period.endsOn > today ? today : period.endsOn,
    basis,
  };
  const costs = useAdminCostTotals(query);
  const income = useAdminIncomeTotals(query);
  // The view the shared parts of the totals read: this one period.
  const view: FinanceView = {
    granularity,
    basis,
    offset: 0,
    periods: period === undefined ? [] : [period],
    current: list[0]?.label ?? "",
    query,
    changes: 0,
    choose: noop,
    count: noop,
    earlier: noop,
    later: noop,
  };
  const name = (p: FinancePeriod) => periodName(t, locale, granularity, p);
  const shown = period === undefined ? "" : name(period);
  const set = (next: { period?: string | undefined; basis?: CostBasis }) => {
    const b = next.basis ?? basis;
    onSearch({ period: next.period ?? period?.label, ...(b === "cash" ? { basis: "cash" } : {}) });
  };
  const back = <FinanceBack to="root" go={go} />;
  if (costs.forbidden || income.forbidden)
    return (
      <ScreenStack>
        <ScreenTitle back={back}>{t("staff_finance.entry")}</ScreenTitle>
        <FeedNotice lead>{t("staff_finance.forbidden")}</FeedNotice>
      </ScreenStack>
    );
  const spent = costs.value;
  const got = income.value;
  const cost = spent?.periods.find((p) => p.label === period?.label);
  const gotten = got?.periods.find((p) => p.label === period?.label);
  const state = periodState(cost, current);
  return (
    <ScreenStack>
      <ScreenTitle back={back}>{shown}</ScreenTitle>
      <Box as="p" text="caption" tone="muted">
        {t("staff_finance.period.state", { state })}
      </Box>
      {period !== undefined && (
        <PeriodBar
          granularity={granularity}
          list={list}
          period={period}
          name={name}
          choose={(label) => {
            set({ period: label });
          }}
        />
      )}
      <Stack gap="screen-row-gap">
        <SegmentChoice
          label={t("finance.period")}
          shown
          fit
          options={costGranularities.map((value) => ({ value, label: t(`finance.period.${value}`) }))}
          value={granularity}
          onChange={(g) => {
            set({ period: financePeriodOf(g, period?.startsOn ?? today)?.label });
          }}
        />
        <SegmentChoice
          label={t("finance.basis")}
          shown
          fit
          options={costBases.map((value) => ({ value, label: t(`finance.basis.${value}`) }))}
          value={basis}
          onChange={(b) => {
            set({ basis: b });
          }}
        />
      </Stack>
      {spent === undefined || got === undefined ? (
        <TotalsPlaceholder reads={[costs, income]} />
      ) : (
        <>
          <PeriodSum name={shown} cost={cost} income={gotten} sources={spent.rules.sources} />
          <CostBreakdown view={view} period={cost} sources={spent.rules.sources} />
          <IncomeBySource name={shown} period={gotten} />
          <Counting basis={basis} sources={spent.rules.sources} income={got.rules} />
        </>
      )}
      <Stack as="ul" plain gap="placeholder-door-gap" aria-label={t("staff_finance.records")}>
        <li>
          <OpenRow
            href={financePaths.costs}
            icon="costs"
            title={t("staff_finance.costs")}
            hint={t("staff_finance.records.costs")}
            raised
          />
        </li>
        <li>
          <OpenRow
            href={financePaths.income}
            icon="funding"
            title={t("staff_finance.income")}
            hint={t("staff_finance.records.income")}
            raised
          />
        </li>
      </Stack>
    </ScreenStack>
  );
}

const noop = () => undefined;
