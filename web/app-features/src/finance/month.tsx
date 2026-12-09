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
  digitsOf,
  financePeriodOf,
  financeRange,
  type ConvertedMoney,
  type CostBreakdownLine,
  type CostPeriodTotal,
  type CostTotalsRules,
  type FinanceQuery,
  type FundingMeter,
  type IncomePeriodTotal,
  type IncomePlanCount,
  type IncomeTotalsRules,
  type Money,
} from "@my/app-data";
import {
  Box,
  Button,
  dateFormat,
  FeedNotice,
  FinanceRow,
  FinanceTable,
  GroupHeading,
  Icon,
  LinkButton,
  Placeholder,
  Row,
  ScreenStack,
  Select,
  Stack,
  type FinanceCell,
  type FinanceColumn,
} from "@my/design-system";
import type { ReactNode } from "react";
import {
  amountsCell,
  baseOf,
  convertedWords,
  estimatedIn,
  importedProvider,
  incomeBeside,
  periodName,
  PlanMembers,
  rulesList,
  Titled,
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

/** The cells of a month's (or a year's) costs, income and balance, as far as each is shown. */
function cellsOf(
  t: T,
  locale: string,
  data: MonthsData,
  cost: CostPeriodTotal | undefined,
  got: IncomePeriodTotal | undefined,
) {
  const marked = estimatedIn(cost, data.sources);
  const netConverted = got?.net_converted;
  // Converted, an income of none is a zero of the base currency, which stands beside a balance below zero.
  const net =
    netConverted === undefined
      ? incomeBeside(got?.net ?? [], cost?.totals ?? [])
      : got !== undefined && got.net.length > 0
        ? got.net
        : [netConverted.amount];
  return {
    costs: data.costs === undefined ? undefined : amountsCell(t, locale, cost?.totals, cost?.converted, marked),
    income: data.income === undefined ? undefined : amountsCell(t, locale, net, netConverted),
    balance: data.balance ? amountsCell(t, locale, got?.balance, got?.balance_converted, marked) : undefined,
  };
}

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

// ---- Sums of the breakdown --------------------------------------------------------------------------------------------

/** An amount in its currency's minor unit, exactly. */
const minorOf = (m: Money): bigint => {
  const digits = digitsOf(m.currency);
  const negative = m.amount.startsWith("-");
  const [whole = "0", fraction = ""] = m.amount.replace(/^-/, "").split(".");
  const minor = BigInt(whole) * 10n ** BigInt(digits) + BigInt(fraction.padEnd(digits, "0").slice(0, digits) || "0");
  return negative ? -minor : minor;
};

/** An amount of `minor` units of `currency`, written as the API writes it. */
const moneyOf = (minor: bigint, currency: string): Money => {
  const digits = digitsOf(currency);
  const sign = minor < 0n ? "-" : "";
  const abs = (minor < 0n ? -minor : minor).toString().padStart(digits + 1, "0");
  const amount = digits === 0 ? abs : `${abs.slice(0, -digits)}.${abs.slice(-digits)}`;
  return { amount: `${sign}${amount}`, currency };
};

/** The sum of `amounts`, a figure a currency, sorted by currency. */
function summed(amounts: readonly Money[]): Money[] {
  const by = new Map<string, bigint>();
  for (const m of amounts) by.set(m.currency, (by.get(m.currency) ?? 0n) + minorOf(m));
  return [...by].toSorted(([a], [b]) => a.localeCompare(b)).map(([currency, minor]) => moneyOf(minor, currency));
}

/** The sum of the lines' converted amounts, where every line has one: a group's estimate, as each line's is. */
function summedConverted(lines: readonly CostBreakdownLine[]): ConvertedMoney | undefined {
  const all = lines.map((line) => line.converted);
  if (all.some((c) => c === undefined)) return undefined;
  const given = all.filter((c) => c !== undefined);
  const [amount] = summed(given.map((c) => c.amount));
  if (amount === undefined) return undefined;
  return { amount, unconverted: summed(given.flatMap((c) => c.unconverted)) };
}

/** The lines of the breakdown by category, in the server's order of the categories' first line. */
function byCategory(lines: readonly CostBreakdownLine[]): [CostBreakdownLine["category"], CostBreakdownLine[]][] {
  const groups = new Map<CostBreakdownLine["category"], CostBreakdownLine[]>();
  for (const line of lines) groups.set(line.category, [...(groups.get(line.category) ?? []), line]);
  return [...groups];
}

// ---- The screen ------------------------------------------------------------------------------------------------------

/**
 * The months' screen: `data` read (or `reads` still reading), at the month of `place`, `meter` heading it where the
 * server shows one, `notices` where a side is not published, and `extra` for a month (the items of /finance).
 */
export function MonthsScreen({
  place,
  today,
  data,
  reads,
  meter,
  notices,
  extra,
}: {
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
      <Titled title={t("finance.month.rules")}>
        <Stack gap="hair">
          {rulesList(t, data.sources, data.incomeRules, baseOfData(data) !== undefined, true).map((rule) => (
            <Box key={rule} as="p" text="caption" tone="muted" breaks="phrase">
              {rule}
            </Box>
          ))}
        </Stack>
      </Titled>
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
    <Titled title={t("finance.meter")}>
      <FundingMeterView meter={meter} detail base={base} converted={converted} />
    </Titled>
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

/** A step to a neighbour month, in words: a link where there is one, disabled where there is none. */
function Step({
  to,
  place,
  icon,
  children,
}: {
  to: string | undefined;
  place: MonthPlace;
  icon: "previous" | "onward";
  children: string;
}) {
  const end = icon === "onward";
  const label = (
    <Row as="span" inline align="center" gap="entry-caption">
      {!end && <Icon name={icon} place="caption" />}
      <span>{children}</span>
      {end && <Icon name={icon} place="caption" />}
    </Row>
  );
  return to === undefined ? (
    <Button size="target" isDisabled>
      {label}
    </Button>
  ) : (
    <LinkButton href={place.hrefOf(to)} size="target">
      {label}
    </LinkButton>
  );
}

/**
 * The month's head: its name at a title's size, "So far" under it while it is this month; then Previous month and
 * Next month in words, and the choice of every month, on a line of their own.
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
    <Stack gap="entry-line">
      <Stack gap="hair">
        <Box as="h2" text="title" weight="strong">
          {month.name}
        </Box>
        {month.current && (
          <Box as="p" text="caption" tone="muted">
            {t("finance.so_far")}
          </Box>
        )}
      </Stack>
      <Row as="nav" wrap align="center" gap="entry-caption" aria-label={t("finance.month.choose")}>
        <Step to={previous} place={place} icon="previous">
          {t("finance.month.previous")}
        </Step>
        <Step to={next} place={place} icon="onward">
          {t("finance.month.next")}
        </Step>
        {/* As wide as the month it shows, beside the steps where they leave it room. */}
        <Box>
          <Select
            label={t("finance.month.choose")}
            options={months.map((label) => ({ value: label, label: periodName(t, locale, "month", monthOf(label)) }))}
            value={month.label}
            onChange={place.onMonth}
          />
        </Box>
      </Row>
    </Stack>
  );
}

/**
 * The month as one statement: its income; its costs by category, each over its providers, where the breakdown is
 * published, then their total; the balance last. A side that is not published has no row.
 */
function Statement({ data, month }: { data: MonthsData; month: Month }) {
  const { t, locale } = useFinanceStrings();
  const cells = cellsOf(t, locale, data, month.cost, month.got);
  const cost = month.cost;
  const lines = data.breakdown && cost !== undefined ? cost.breakdown : [];
  const imported = (line: CostBreakdownLine) =>
    cost?.estimated === true && importedProvider(data.sources, line.provider);
  const base = baseOf([cost?.converted, month.got?.net_converted, month.got?.balance_converted]);
  return (
    <FinanceTable
      label={t("finance.month.statement", { month: month.name })}
      head={t("finance.month.line")}
      columns={[{ label: t("finance.column.amount"), figures: true }]}
      estimated={cost?.estimated === true ? t("finance.estimate") : undefined}
      converted={convertedWords(t, base)}
      total={
        cells.balance === undefined ? undefined : (
          <FinanceRow head={t("finance.column.balance")} cells={[cells.balance]} />
        )
      }
    >
      {cells.income !== undefined && <FinanceRow head={t("finance.column.income")} cells={[cells.income]} />}
      {byCategory(lines).flatMap(([category, group]) => [
        <FinanceRow
          key={category}
          head={t("finance.category", { category })}
          group
          cells={[
            {
              ...amountsCell(t, locale, summed(group.map((line) => line.amount)), summedConverted(group)),
              estimated: group.some(imported),
            },
          ]}
        />,
        ...group.map((line, i) => (
          <FinanceRow
            key={`${category}\u0000${line.provider}\u0000${line.amount.currency}`}
            head={line.provider}
            nested
            continued={group[i - 1]?.provider === line.provider}
            cells={[{ ...amountsCell(t, locale, [line.amount], line.converted), estimated: imported(line) }]}
          />
        )),
      ])}
      {cells.costs !== undefined && (
        <FinanceRow
          head={t(lines.length > 0 ? "finance.month.costs_total" : "finance.column.costs")}
          cells={[cells.costs]}
          sums={lines.length > 0}
        />
      )}
    </FinanceTable>
  );
}

/**
 * Every month, the latest year first: each year under a heading, its totals, then its months, a row each, which
 * open their month; the month shown marked.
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
  const base = baseOfData(data);
  return (
    <Stack gap="entry-room">
      <GroupHeading>{t("finance.month.all")}</GroupHeading>
      {[...years].map(([year, labels]) => {
        const totals = cellsOf(
          t,
          locale,
          data,
          data.yearCosts?.find((p) => p.label === year),
          data.yearIncome?.find((p) => p.label === year),
        );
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
              converted={convertedWords(t, base)}
              inlineHeads
            >
              <FinanceRow head={t("finance.total")} group cells={rowCells(totals)} />
              {labels.map((label) => (
                <FinanceRow
                  key={label}
                  head={shortMonth(locale, label)}
                  caption={label === current ? t("finance.so_far") : undefined}
                  cells={rowCells(
                    cellsOf(
                      t,
                      locale,
                      data,
                      data.costs?.find((p) => p.label === label),
                      data.income?.find((p) => p.label === label),
                    ),
                  )}
                  href={place.hrefOf(label)}
                  current={label === shown}
                />
              ))}
            </FinanceTable>
          </Stack>
        );
      })}
    </Stack>
  );
}

/** The cells of a row of the months, as far as each side is shown. */
const rowCells = (cells: ReturnType<typeof cellsOf>): FinanceCell[] =>
  [cells.costs, cells.income, cells.balance].filter((c) => c !== undefined);
