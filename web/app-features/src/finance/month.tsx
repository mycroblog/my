// SPDX-License-Identifier: AGPL-3.0-only

// One month of the server's costs and income at the centre of the finance screens (ADR-0067 §25): /about/costs for
// everyone, /finance for a holder of `view_finance`. The page answers in the order a reader asks: whether this month
// is covered (the funding meter, where the server shows one); then the month the address names (`?month=2026-11`, else
// the month of today), its name with "So far" while it is this month, Previous month and Next month in words and the
// choice of every month that has figures, each a step that the address keeps, so that Back returns and a month can be
// linked; the month as one statement a reader who keeps no accounts can follow (its income, its costs by category
// with each provider under its category, their total, and the balance), as far as each is published; the members of
// each plan; how these numbers are counted; then every month, each year under a heading with its totals before its
// months, each month opening its own. Months alone, and payments spread over what they cover alone: the choice of the
// period and of how payments count stays with the administrators.

import {
  financePeriodOf,
  financeRange,
  type CostPeriodTotal,
  type CostTotalsRules,
  type FinanceQuery,
  type FundingMeter,
  type IncomePeriodTotal,
  type IncomePlanCount,
  type IncomeTotalsRules,
} from "@my/app-data";
import {
  Box,
  dateFormat,
  FeedNotice,
  FinanceRow,
  FinanceTable,
  IconButton,
  IconLink,
  Placeholder,
  Row,
  ScreenStack,
  Select,
  Spoken,
  Stack,
  type FinanceCell,
  type FinanceColumn,
} from "@my/design-system";
import type { ReactNode } from "react";
import {
  amountsCell,
  baseOf,
  besideOf,
  convertedWords,
  zeroCurrencyOf,
  PageSection,
  periodCells,
  periodName,
  PeriodStatement,
  PlanMembers,
  rulesList,
  sumOnly,
  TotalsPlaceholder,
  useFinanceStrings,
  type SideRead,
  type T,
} from "../finance-totals";
import { FundingMeterView } from "./meter";

/** Where the screen is: the month its address names, and the address of another. */
export type MonthPlace = {
  /** `YYYY-MM`, as the address names it; undefined for this month. */
  readonly month: string | undefined;
  /** The address of the screen at `month`. */
  readonly hrefOf: (month: string) => string;
  /** Opens `month`, as a link to `hrefOf(month)` does. */
  readonly onMonth: (month: string) => void;
};

/** The queries of the months' screens: every month one request reads, and every year. */
export function monthQueries(today: string): { months: FinanceQuery; years: FinanceQuery } {
  const months = financeRange("month", today, 60) ?? { granularity: "month", from: today, to: today };
  const years = financeRange("year", today, 5) ?? { granularity: "year", from: today, to: today };
  return { months, years };
}

/** What a months' screen shows, read: each side undefined where it is not shown. */
export type MonthsData = {
  readonly costs: readonly CostPeriodTotal[] | undefined;
  readonly income: readonly IncomePeriodTotal[] | undefined;
  readonly yearCosts: readonly CostPeriodTotal[] | undefined;
  readonly yearIncome: readonly IncomePeriodTotal[] | undefined;
  /** The balance is shown (both sides are). */
  readonly balance: boolean;
  /** The costs' breakdown by provider and category is shown. */
  readonly breakdown: boolean;
  /** The imported providers' billing zones, where the breakdown is shown. */
  readonly sources: CostTotalsRules["sources"] | undefined;
  readonly incomeRules: IncomeTotalsRules | undefined;
  /** The members of each plan, where they are shown. */
  readonly plans: readonly IncomePlanCount[] | undefined;
  readonly tips: boolean;
};

/** `YYYY-MM` of a valid month, for an address; undefined for any other value. */
export function monthParam(value: unknown): string | undefined {
  if (typeof value !== "string" || !/^\d{4}-\d{2}$/.test(value)) return undefined;
  const m = Number(value.slice(5));
  return m >= 1 && m <= 12 ? value : undefined;
}

/** Whether a month's costs or income hold any amount. */
const recorded = (cost: CostPeriodTotal | undefined, got: IncomePeriodTotal | undefined) =>
  (cost?.totals.length ?? 0) > 0 || (got?.net.length ?? 0) > 0;

/** The month of `label` (`YYYY-MM`) as a period. */
const monthOf = (label: string) =>
  financePeriodOf("month", `${label}-01`) ?? { startsOn: `${label}-01`, endsOn: `${label}-01`, label };

/**
 * The months the screen may open, the latest first: from the last the server answered (today's, unless the server's
 * date is still the day before the reader's) back to the first that has an amount, or the last alone where none has.
 */
function monthsOf(data: MonthsData, current: string): string[] {
  const labels = [...new Set([...(data.costs ?? []), ...(data.income ?? [])].map((p) => p.label))].toSorted((a, b) =>
    b.localeCompare(a),
  );
  const with_ = labels.filter((label) =>
    recorded(
      data.costs?.find((p) => p.label === label),
      data.income?.find((p) => p.label === label),
    ),
  );
  const first = with_.at(-1);
  if (labels.length === 0) return [current];
  return first === undefined ? labels.slice(0, 1) : labels.filter((label) => label >= first);
}

/** The figures of one month, a side undefined where it is not shown. */
type Month = {
  readonly label: string;
  readonly name: string;
  readonly current: boolean;
  readonly cost: CostPeriodTotal | undefined;
  readonly got: IncomePeriodTotal | undefined;
};

/**
 * The cells of a year's row or a month's in the list of every month, as far as each side is shown: converted, the sum
 * alone, the amounts in their own currencies left to the month's statement, which the row opens.
 */
function rowCells(
  t: T,
  locale: string,
  data: MonthsData,
  cost: CostPeriodTotal | undefined,
  got: IncomePeriodTotal | undefined,
): FinanceCell[] {
  const cells = periodCells(t, locale, cost, got, data.sources, amountsCell, besideOfData(data), zeroOfData(data));
  return [
    ...(data.costs === undefined ? [] : [cells.costs]),
    ...(data.income === undefined ? [] : [cells.income]),
    ...(data.balance ? [cells.balance] : []),
  ].map(sumOnly);
}

/** The currency a side of nothing of `data` is a zero of (`zeroCurrencyOf`). */
const zeroOfData = (data: MonthsData) =>
  zeroCurrencyOf([...(data.costs ?? []), ...(data.income ?? []), ...(data.yearCosts ?? [])]);

/** The currency every unconverted amount of `data` is written beside (`besideOf`). */
const besideOfData = (data: MonthsData) => besideOf([...(data.costs ?? []), ...(data.yearCosts ?? [])]);

/** The base currency the amounts of `data` are converted to, if any. */
const baseOfData = (data: MonthsData) =>
  baseOf([
    ...(data.costs ?? []).map((p) => p.converted),
    ...(data.income ?? []).flatMap((p) => [p.net_converted, p.balance_converted]),
  ]);

/** A year as the reader's language writes it: "2026", "2026年". */
const yearName = (locale: string, year: string) =>
  dateFormat(locale, "UTC", { year: "numeric" }).format(new Date(`${year}-01-01T00:00:00Z`));

/** A month's name under its year's heading: "Nov", "11月". */
const shortMonth = (locale: string, label: string) =>
  dateFormat(locale, "UTC", { month: "short" }).format(new Date(`${label}-01T00:00:00Z`));

// ---- The screen ------------------------------------------------------------------------------------------------------

/**
 * The months' screen: `head` (its title, and what the screen is) over it, `data` read (or `reads` still reading), at
 * the month of `place`, `meter` heading it where the server shows one, `notices` where a side is not published, and
 * `extra` for a month (the items of /finance).
 */
export function MonthsScreen({
  head,
  place,
  today,
  data,
  reads,
  meter,
  notices,
  extra,
}: {
  head?: ReactNode;
  place: MonthPlace;
  today: string;
  data: MonthsData;
  reads: readonly SideRead[];
  meter: ReactNode;
  notices: ReactNode;
  extra?: ((month: string) => ReactNode) | undefined;
}): ReactNode {
  const { t, locale } = useFinanceStrings();
  const current = financePeriodOf("month", today)?.label ?? "";
  const read = (data.costs !== undefined || data.income !== undefined) && reads.every((r) => r.status === "success");
  if (!read)
    return (
      <ScreenStack>
        {head}
        {meter}
        <TotalsPlaceholder reads={reads} />
        {notices}
      </ScreenStack>
    );
  const months = monthsOf(data, current);
  const label = place.month !== undefined && months.includes(place.month) ? place.month : (months[0] ?? current);
  const at = months.indexOf(label);
  const month: Month = {
    label,
    name: periodName(t, locale, "month", monthOf(label)),
    current: label === current,
    cost: data.costs?.find((p) => p.label === label),
    got: data.income?.find((p) => p.label === label),
  };
  return (
    <ScreenStack>
      {head}
      {meter}
      <Stack gap="entry-line">
        <MonthHead
          month={month}
          months={months}
          place={place}
          previous={months[at + 1]}
          next={at > 0 ? months[at - 1] : undefined}
        />
        {recorded(month.cost, month.got) ? (
          <Statement data={data} month={month} />
        ) : (
          <Placeholder
            place="section"
            state="empty"
            icon="costs"
            text={t("finance.month.empty", { month: month.name })}
          />
        )}
        {notices}
      </Stack>
      {extra?.(label)}
      <PlanMembers plans={data.plans} tips={data.tips} />
      <PageSection title={t("finance.month.rules")}>
        <Stack gap="hair">
          {rulesList(t, data.sources, data.incomeRules, baseOfData(data) !== undefined, true).map((rule) => (
            <Box key={rule} as="p" text="caption" tone="muted" breaks="phrase">
              {rule}
            </Box>
          ))}
        </Stack>
      </PageSection>
      <Years data={data} months={months} place={place} shown={label} current={current} />
    </ScreenStack>
  );
}

/** The funding meter of this month, under its heading, at the head of the screen. */
export function MeterPart({
  meter,
  base,
  converted,
}: {
  meter: FundingMeter;
  base: string | undefined;
  converted: { income: boolean; costs: boolean } | undefined;
}) {
  const { t } = useFinanceStrings();
  return (
    <PageSection title={t("finance.meter")}>
      <FundingMeterView meter={meter} detail base={base} converted={converted} />
    </PageSection>
  );
}

/** Notices of the sides not published, under the month. */
export function SideNotices({ costs, income }: { costs: boolean; income: boolean }) {
  const { t } = useFinanceStrings();
  return (
    <>
      {!costs && <FeedNotice start>{t("finance.unpublished_costs")}</FeedNotice>}
      {!income && <FeedNotice start>{t("finance.unpublished_income")}</FeedNotice>}
    </>
  );
}

/** A step to a neighbour month, its glyph named by `label`: a link where there is one, disabled where there is none. */
function Step({
  to,
  place,
  icon,
  label,
}: {
  to: string | undefined;
  place: MonthPlace;
  icon: "previous" | "onward";
  label: string;
}) {
  return to === undefined ? (
    <IconButton icon={icon} label={label} isDisabled />
  ) : (
    <IconLink href={place.hrefOf(to)} icon={icon} label={label} />
  );
}

/**
 * The month's head on one line as wide as it needs: Previous month, the choice of every month, which shows the
 * month's name and so is its heading (the heading itself is spoken alone), Next month; "So far" after them while it is
 * this month.
 */
function MonthHead({
  month,
  months,
  place,
  previous,
  next,
}: {
  month: Month;
  months: readonly string[];
  place: MonthPlace;
  previous: string | undefined;
  next: string | undefined;
}) {
  const { t, locale } = useFinanceStrings();
  return (
    <Stack>
      <Spoken as="h2">{month.name}</Spoken>
      <Row as="nav" align="center" gap="entry-caption" aria-label={t("finance.month.choose")}>
        <Step to={previous} place={place} icon="previous" label={t("finance.month.previous")} />
        {/* As wide as the month it shows. */}
        <Box>
          <Select
            label={t("finance.month.choose")}
            options={months.map((label) => ({ value: label, label: periodName(t, locale, "month", monthOf(label)) }))}
            value={month.label}
            onChange={place.onMonth}
          />
        </Box>
        <Step to={next} place={place} icon="onward" label={t("finance.month.next")} />
        {month.current && (
          <Box as="span" text="caption" tone="muted" nowrap>
            {t("finance.so_far")}
          </Box>
        )}
      </Row>
    </Stack>
  );
}

/**
 * The month as one statement: its income; its costs by category, each over its providers, where the breakdown is
 * published, then their total; the balance last. A side that is not published has no row. Under it, once for the
 * page, what ≈ means, where anything of the page is converted.
 */
function Statement({ data, month }: { data: MonthsData; month: Month }) {
  const { t } = useFinanceStrings();
  return (
    <PeriodStatement
      label={t("finance.month.statement", { month: month.name })}
      cost={month.cost}
      got={month.got}
      sources={data.sources}
      costs={data.costs !== undefined}
      income={data.income !== undefined}
      balance={data.balance}
      breakdown={data.breakdown}
      beside={besideOfData(data)}
      converted={convertedWords(t, baseOfData(data))}
    />
  );
}

/**
 * Every month, the latest year first: each year under a heading, its totals, then its months, a row each, which
 * open their month; the month shown marked. Converted, a row has its sums alone: the amounts in their own currencies
 * are the month's statement's, and so is the line on ≈.
 */
function Years({
  data,
  months,
  place,
  shown,
  current,
}: {
  data: MonthsData;
  months: readonly string[];
  place: MonthPlace;
  shown: string;
  current: string;
}) {
  const { t, locale } = useFinanceStrings();
  const years = new Map<string, string[]>();
  for (const label of months) years.set(label.slice(0, 4), [...(years.get(label.slice(0, 4)) ?? []), label]);
  const columns: FinanceColumn[] = [
    ...(data.costs === undefined ? [] : [{ label: t("finance.column.costs"), figures: true }]),
    ...(data.income === undefined ? [] : [{ label: t("finance.column.income"), figures: true }]),
    ...(data.balance ? [{ label: t("finance.column.balance"), figures: true }] : []),
  ];
  const converted = convertedWords(t, baseOfData(data), false);
  return (
    <PageSection title={t("finance.month.all")} headed>
      {[...years].map(([year, labels]) => {
        const name = yearName(locale, year);
        return (
          <Stack key={year} gap="entry-line">
            <Box as="h3" text="title" weight="strong">
              {name}
            </Box>
            <FinanceTable
              label={t("finance.month.year", { year: name })}
              head={t("finance.period.month")}
              columns={columns}
              converted={converted}
              inlineHeads
              dense
            >
              <FinanceRow
                head={t("finance.total")}
                group
                cells={rowCells(
                  t,
                  locale,
                  data,
                  data.yearCosts?.find((p) => p.label === year),
                  data.yearIncome?.find((p) => p.label === year),
                )}
              />
              {labels.map((label) => (
                <FinanceRow
                  key={label}
                  head={shortMonth(locale, label)}
                  caption={label === current ? t("finance.so_far") : undefined}
                  cells={rowCells(
                    t,
                    locale,
                    data,
                    data.costs?.find((p) => p.label === label),
                    data.income?.find((p) => p.label === label),
                  )}
                  href={place.hrefOf(label)}
                  current={label === shown}
                />
              ))}
            </FinanceTable>
          </Stack>
        );
      })}
    </PageSection>
  );
}
