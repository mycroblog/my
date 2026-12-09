// SPDX-License-Identifier: AGPL-3.0-only

// One period of the server's finance as a holder of `manage_finance` reads it, at /admin/finance/totals (ADR-0067 §4,
// §15, §25): the week, month or year the address names (`?period=2026-11`, `2026-W47`, `2026`), this month where it
// names none, counted spread over the time a payment covers or as paid (`?basis=cash`), the tools the administrators
// reconcile with. Under the screen's title, the previous period, the choice of every period, which shows its
// name, and the next one, on a line as wide as it needs, each a step the address keeps, and whether it is final (so
// far, an estimate, final); the period's length and how payments count, quiet
// choices that weigh less than the figures; the period as the statement /about/costs shows a month (its income, its
// costs by category over their providers, their total, the balance), each sum on one line; its income by source, the
// gross and the fees beside the net; how these numbers are counted; and the ways to its records, which keep the
// period. A glance, no ledger: the payments one by one stay with the money movements.

import {
  costBases,
  costGranularities,
  financePeriodAfter,
  financePeriodOf,
  useAdminCostTotals,
  useAdminIncomeTotals,
  type AdminIncomePeriodTotal,
  type ConvertedMoney,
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
  IconLink,
  Row,
  ScreenStack,
  ScreenTitle,
  SegmentChoice,
  Select,
  Stack,
  type FinanceConverted,
} from "@my/design-system";
import type { ReactNode } from "react";
import {
  amountsLine,
  baseOf,
  convertedAny,
  convertedWords,
  lineCell,
  periodName,
  PeriodStatement,
  Titled,
  TotalsPlaceholder,
  type IncomeSide,
  type T,
} from "../../finance-totals";
import type { StaffSearch, StaffUnderProps } from "../entries";
import { useStaffStrings } from "../parts";
import { Doors, FinanceBack, financePaths, fromPeriod, granularityOf, totalsPath, useTodayDate } from "./parts";

/** How many periods of each length the choice offers, today's the first. */
const reach: Readonly<Record<CostGranularity, number>> = { week: 26, month: 36, year: 10 };

/** The periods of `granularity` the choice offers, the latest (today's) first. */
function periodsBack(granularity: CostGranularity, today: string): FinancePeriod[] {
  const list: FinancePeriod[] = [];
  for (let i = 0; i < reach[granularity]; i += 1) {
    const p = financePeriodAfter(granularity, today, -i);
    if (p !== undefined) list.push(p);
  }
  return list;
}

/** Whether a period is final, an estimate, or under way (today's), as a word goes with its name. */
export type PeriodState = "open" | "estimate" | "final";

export const periodState = (cost: CostPeriodTotal | undefined, current: boolean): PeriodState =>
  current ? "open" : cost?.estimated === true ? "estimate" : "final";

/**
 * The words of ≈ for a table of sums on one line, and the line under it, only where the server converted any of
 * `sums`: an amount of a currency with no rate stays as it is, and says nothing of a rate.
 */
function lineConverted(
  t: T,
  sums: readonly (readonly [readonly Money[] | undefined, ConvertedMoney | undefined])[],
): FinanceConverted | undefined {
  if (!sums.some(([amounts, converted]) => convertedAny(amounts, converted))) return undefined;
  return convertedWords(t, baseOf(sums.map(([, converted]) => converted)));
}

/**
 * A period's statement as the administrators read it: the statement of /about/costs, every side shown, each sum on
 * one line ("¥3,743 + US$32.40"); `breakdown`, its costs by category over their providers.
 */
export function PeriodSum({
  name,
  cost,
  got,
  sources,
  breakdown = true,
}: {
  name: string;
  cost: CostPeriodTotal | undefined;
  got: IncomeSide | undefined;
  sources: CostTotalsRules["sources"] | undefined;
  breakdown?: boolean;
}) {
  const { t } = useStaffStrings();
  const lines = breakdown ? (cost?.breakdown ?? []) : [];
  return (
    <PeriodStatement
      label={t("staff_finance.totals.sum", { period: name })}
      cost={cost}
      got={got}
      sources={sources}
      breakdown={breakdown}
      cell={lineCell}
      converted={lineConverted(t, [
        [cost?.totals, cost?.converted],
        [got?.net, got?.net_converted],
        [got?.balance, got?.balance_converted],
        ...lines.map((line) => [[line.amount], line.converted] as const),
      ])}
    />
  );
}

/** A period's income by source, the net of each; beside the total, the gross and the fees it is the net of. */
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
        converted={lineConverted(t, [
          [period.net, period.net_converted],
          ...period.net_by_source.map((line) => [line.net, line.net_converted] as const),
        ])}
        total={
          <FinanceRow
            head={t("finance.total")}
            caption={t("staff_finance.totals.gross_fees", {
              gross: amountsLine(t, locale, period.gross, period.gross_converted),
              fees: amountsLine(t, locale, period.fee, period.fee_converted),
            })}
            cells={[lineCell(t, locale, period.net, period.net_converted)]}
          />
        }
      >
        {period.net_by_source.map((line) => (
          <FinanceRow
            key={line.source}
            head={t("staff_finance.income.source", { source: line.source })}
            cells={[lineCell(t, locale, line.net, line.net_converted)]}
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

/** A step to a neighbour period, its glyph named by `label`: a link to its address, disabled where there is none. */
function Step({
  to,
  basis,
  icon,
  label,
}: {
  to: FinancePeriod | undefined;
  basis: CostBasis;
  icon: "previous" | "onward";
  label: string;
}) {
  return to === undefined ? (
    <IconButton icon={icon} label={label} isDisabled />
  ) : (
    <IconLink href={totalsPath(to.label, basis)} icon={icon} label={label} />
  );
}

/**
 * The bar of the period, as wide as it needs: the previous one, the choice of every one, the next one; the steps links
 * to their periods, as the months of /about/costs are.
 */
function PeriodBar({
  granularity,
  basis,
  list,
  period,
  name,
  choose,
}: {
  granularity: CostGranularity;
  basis: CostBasis;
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
    <Row align="center" gap="entry-caption">
      <Step to={older} basis={basis} icon="previous" label={t("staff_finance.totals.previous", { granularity })} />
      {/* As wide as the period it shows. */}
      <Box>
        <Select
          label={t("finance.period")}
          value={period.label}
          options={list.map((p) => ({ value: p.label, label: name(p) }))}
          onChange={choose}
        />
      </Box>
      <Step to={newer} basis={basis} icon="onward" label={t("staff_finance.totals.next", { granularity })} />
    </Row>
  );
}

/** One period's totals, at /admin/finance/totals. */
export function FinanceTotalsScreen({ search, onSearch }: StaffUnderProps): ReactNode {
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
  const name = (p: FinancePeriod) => periodName(t, locale, granularity, p);
  const shown = period === undefined ? "" : name(period);
  const set = (next: { period?: string | undefined; basis?: CostBasis }) => {
    const b = next.basis ?? basis;
    onSearch({ period: next.period ?? period?.label, ...(b === "cash" ? { basis: "cash" } : {}) });
  };
  const back = <FinanceBack to="root" />;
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
      <ScreenTitle back={back}>{t("staff_finance.totals")}</ScreenTitle>
      <Stack gap="screen-head-room">
        {period !== undefined && (
          <Stack gap="hair">
            <PeriodBar
              granularity={granularity}
              basis={basis}
              list={list}
              period={period}
              name={name}
              choose={(label) => {
                set({ period: label });
              }}
            />
            <Box as="p" text="caption" tone="muted">
              {t("staff_finance.period.state", { state })}
            </Box>
          </Stack>
        )}
        <SegmentChoice
          label={t("finance.period")}
          shown
          fit
          quiet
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
          quiet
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
          <PeriodSum name={shown} cost={cost} got={gotten} sources={spent.rules.sources} />
          <IncomeBySource name={shown} period={gotten} />
          <Counting basis={basis} sources={spent.rules.sources} income={got.rules} />
        </>
      )}
      <Titled title={t("staff_finance.records")}>
        <Doors
          label={t("staff_finance.records")}
          doors={[
            {
              key: "costs",
              icon: "costs",
              title: t("staff_finance.costs"),
              hint: t("staff_finance.records.costs"),
              href: fromPeriod(financePaths.costs, period?.label),
            },
            {
              key: "income",
              icon: "funding",
              title: t("staff_finance.income"),
              hint: t("staff_finance.records.income"),
              href: fromPeriod(financePaths.income, period?.label),
            },
          ]}
        />
      </Titled>
    </ScreenStack>
  );
}
