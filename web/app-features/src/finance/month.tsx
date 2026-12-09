// SPDX-License-Identifier: AGPL-3.0-only

// One month of the server's costs and income at the centre of the finance screens (ADR-0067 §25): /about/costs for
// everyone, /finance for a holder of `view_finance`. The month the address names (`?month=2026-11`), else the month of
// today: its costs, its income and its balance as far as each is shown, the costs by provider where they are; the
// previous and the next month, and a choice of every month that has figures, each a step that the address keeps, so
// that Back returns and a month can be linked; how these numbers are counted under it; then every month, the latest
// first, with each year's total, each month opening its own. Months alone, and payments spread over what they cover
// alone: no choice of the period nor of how payments count, which stay with the administrators.
//
// Three arrangements are offered for the decider's pick (`FinanceDesignContext`, which a story sets; none keeps the
// screens as they were):
//
// - report: the funding meter first, as the page's answer to whether this month is covered; the month's choice, its
//   three figures, its costs by provider, the plans, the rules, then every month as a table a year, its total last.
// - statement: the month as one statement, its income, its costs by provider and its balance in one table, under the
//   month's name, the meter heading it while it is this month; the previous and the next month after it; every month
//   as one ledger, a year's total after its months.
// - calendar: the month's name between the previous and the next, its three figures, the meter under them while it is
//   this month, its costs by provider; every month as a calendar of tiles a year, which is the choice of the month.

import {
  financePeriodAfter,
  financePeriodOf,
  financeRange,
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
  FigureTiles,
  FinanceRow,
  FinanceSummary,
  FinanceTable,
  GroupHeading,
  IconButton,
  IconLink,
  LinkButton,
  Placeholder,
  Row,
  ScreenStack,
  Select,
  Stack,
  type FinanceCell,
  type FinanceColumn,
  type FinanceSummaryItem,
  Icon,
} from "@my/design-system";
import { createContext, use, type ReactNode } from "react";
import {
  amountsCell,
  baseOf,
  convertedWords,
  CostBreakdown,
  estimatedIn,
  incomeBeside,
  moneyText,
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

/** The arrangements of the month's screens offered for the decider's pick. */
export type FinanceDesign = "report" | "statement" | "calendar";

/** The arrangement a story asks for; none keeps the screens as they were. */
export const FinanceDesignContext = createContext<FinanceDesign | undefined>(undefined);

/** The arrangement a story asks for, if any. */
export const useFinanceDesign = (): FinanceDesign | undefined => use(FinanceDesignContext);

/** Where the screen is: the month its address names, the address of another, and the step to one chosen. */
export type MonthPlace = {
  /** `YYYY-MM`, as the address names it; undefined for this month. */
  readonly month: string | undefined;
  /** The address of the screen at `month`. */
  readonly hrefOf: (month: string) => string;
  /** Opens `month`, as a link to `hrefOf(month)` does. */
  readonly onMonth: (month: string) => void;
};

/** The queries of the months' screens: every month one request reads, and every year. */
export function monthQueries(today: string): {
  months: FinanceQuery;
  years: FinanceQuery;
} {
  const months = financeRange("month", today, 60) ?? {
    granularity: "month",
    from: today,
    to: today,
  };
  const years = financeRange("year", today, 5) ?? {
    granularity: "year",
    from: today,
    to: today,
  };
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
  /** The costs' breakdown by provider is shown. */
  readonly breakdown: boolean;
  /** The imported providers' billing zones, where the breakdown is shown. */
  readonly sources: CostTotalsRules["sources"] | undefined;
  readonly incomeRules: IncomeTotalsRules | undefined;
  /** The members of each plan, where they are shown. */
  readonly plans: readonly IncomePlanCount[] | undefined;
  readonly tips: boolean;
};

const two = (n: number) => String(n).padStart(2, "0");

/** Whether a month's costs or income hold any amount. */
const recorded = (cost: CostPeriodTotal | undefined, got: IncomePeriodTotal | undefined) =>
  (cost?.totals.length ?? 0) > 0 || (got?.net.length ?? 0) > 0;

/** The month of `label` (`YYYY-MM`) as a period; undefined for one that is no month. */
const monthOf = (label: string) => (/^\d{4}-\d{2}$/.test(label) ? financePeriodOf("month", `${label}-01`) : undefined);

/** The label of the month `count` months after the one of `label`. */
const monthAfter = (label: string, count: number) => financePeriodAfter("month", `${label}-01`, count)?.label;

/**
 * The months the screen may open, the latest first: from the last the server answered (today's, unless the server's
 * date is still the day before the reader's) back to the first that has an amount, or the last alone where none has.
 */
function monthsOf(data: MonthsData, current: string): string[] {
  const labels = [...(data.costs ?? []), ...(data.income ?? [])].map((p) => p.label);
  const last = labels.length === 0 ? current : labels.reduce((a, b) => (b > a ? b : a));
  const first = labels
    .filter((label) =>
      recorded(
        data.costs?.find((p) => p.label === label),
        data.income?.find((p) => p.label === label),
      ),
    )
    .reduce<string | undefined>((a, b) => (a === undefined || b < a ? b : a), undefined);
  const months: string[] = [];
  for (let label: string | undefined = last; label !== undefined && label >= (first ?? last);) {
    months.push(label);
    label = monthAfter(label, -1);
  }
  return months;
}

/** The month a screen shows of `months`: the address's where it has it, else the latest. */
const shownOf = (months: readonly string[], asked: string | undefined) =>
  asked !== undefined && months.includes(asked) ? asked : (months[0] ?? "");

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

/** The columns of the costs, income and balance, as far as each is shown. */
function columnsOf(t: T, data: MonthsData): FinanceColumn[] {
  return [
    ...(data.costs === undefined ? [] : [{ label: t("finance.column.costs"), figures: true }]),
    ...(data.income === undefined ? [] : [{ label: t("finance.column.income"), figures: true }]),
    ...(data.balance ? [{ label: t("finance.column.balance"), figures: true }] : []),
  ];
}

/** The cells of a row under `columnsOf`. */
function rowCells(cells: ReturnType<typeof cellsOf>): FinanceCell[] {
  return [cells.costs, cells.income, cells.balance].filter((c) => c !== undefined);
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

/** A month's short name, for a tile: "Nov", "11月". */
const shortMonth = (locale: string, label: string) =>
  dateFormat(locale, "UTC", { month: "short" }).format(new Date(`${label}-01T00:00:00Z`));

// ---- The screen ------------------------------------------------------------------------------------------------------

/**
 * The months' screen in `design`: `data` read (or `reads` still reading), the month of `place`, the funding meter where
 * the server shows one, `notices` where a side is not published, and `extra` for a month (the items of /finance).
 */
export function MonthsScreen({
  design,
  place,
  today,
  data,
  reads,
  meter,
  notices,
  extra,
}: {
  design: FinanceDesign;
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
        {design === "report" && meter}
        <TotalsPlaceholder reads={reads} />
        {notices}
      </ScreenStack>
    );
  const months = monthsOf(data, current);
  const label = shownOf(months, place.month);
  const month: Month = {
    label,
    name: periodName(t, locale, "month", monthOf(label) ?? { startsOn: today, endsOn: today, label }),
    current: label === current,
    cost: data.costs?.find((p) => p.label === label),
    got: data.income?.find((p) => p.label === label),
  };
  const nav: Nav = {
    place,
    months,
    month,
    previous: months[months.indexOf(label) + 1],
    next: months[months.indexOf(label) - 1],
  };
  const rules = (
    <Titled title={t("finance.month.rules")}>
      <Stack gap="hair">
        {rulesList(t, data.sources, data.incomeRules, baseOfData(data) !== undefined, true).map((rule) => (
          <Box key={rule} as="p" text="caption" tone="muted" breaks="phrase">
            {rule}
          </Box>
        ))}
      </Stack>
    </Titled>
  );
  const detail = recorded(month.cost, month.got);
  const plans = <PlanMembers plans={data.plans} tips={data.tips} />;
  const meterHere = month.current ? meter : null;
  if (design === "statement")
    return (
      <ScreenStack>
        <MonthTitle month={month} />
        {meterHere}
        {detail ? <Statement data={data} month={month} /> : <Empty month={month} />}
        {notices}
        <MonthSteps nav={nav} labelled />
        {extra?.(label)}
        {plans}
        {rules}
        <Ledger data={data} nav={nav} />
      </ScreenStack>
    );
  if (design === "calendar")
    return (
      <ScreenStack>
        <MonthSteps nav={nav} titled />
        {detail ? <Figures data={data} month={month} /> : <Empty month={month} />}
        {meterHere}
        {notices}
        {detail && data.breakdown && (
          <CostBreakdown view={{ granularity: "month" }} period={month.cost} sources={data.sources ?? []} />
        )}
        {extra?.(label)}
        {plans}
        {rules}
        <Calendar data={data} nav={nav} />
      </ScreenStack>
    );
  return (
    <ScreenStack>
      {meter}
      <MonthSteps nav={nav} />
      {detail ? <Figures data={data} month={month} /> : <Empty month={month} />}
      {notices}
      {detail && data.breakdown && (
        <CostBreakdown view={{ granularity: "month" }} period={month.cost} sources={data.sources ?? []} />
      )}
      {extra?.(label)}
      {plans}
      {rules}
      <YearTables data={data} nav={nav} />
    </ScreenStack>
  );
}

/** The meter of the screen, under its heading where it heads the page. */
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

/** That a month has nothing recorded. */
function Empty({ month }: { month: Month }) {
  const { t } = useFinanceStrings();
  return (
    <Placeholder place="section" state="empty" icon="costs" text={t("finance.month.empty", { month: month.name })} />
  );
}

/** The ways from the month shown: its place, the months, and its neighbours with figures. */
type Nav = {
  readonly place: MonthPlace;
  readonly months: readonly string[];
  readonly month: Month;
  readonly previous: string | undefined;
  readonly next: string | undefined;
};

/** The month's name, at a title's size, "So far" beside it for this month. */
function MonthTitle({ month }: { month: Month }) {
  const { t } = useFinanceStrings();
  return (
    <Row wrap align="baseline" gapX="entry-caption">
      <Box as="h2" text="title" weight="strong">
        {month.name}
      </Box>
      {month.current && (
        <Box as="span" text="caption" tone="muted">
          {t("finance.so_far")}
        </Box>
      )}
    </Row>
  );
}

/** The choice of every month, by its name. */
function MonthChoice({ nav }: { nav: Nav }) {
  const { t, locale } = useFinanceStrings();
  return (
    <Select
      label={t("finance.month.choose")}
      options={nav.months.map((label) => ({
        value: label,
        label: periodName(t, locale, "month", monthOf(label) ?? { startsOn: "", endsOn: "", label }),
      }))}
      value={nav.month.label}
      onChange={nav.place.onMonth}
    />
  );
}

/** A step to a neighbour month, as a glyph: a link where there is one, disabled where there is none. */
function StepGlyph({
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
    <IconButton icon={icon} label={label} square isDisabled />
  ) : (
    <IconLink href={place.hrefOf(to)} icon={icon} label={label} />
  );
}

/** A step to a neighbour month, in words: a link where there is one, disabled where there is none. */
function StepWords({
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
 * The month's steps: by default, the choice of the month between the previous and the next; `titled`, the month's
 * name between them, the calendar below being the choice; `labelled`, the previous and the next in words with the
 * choice after them.
 */
function MonthSteps({ nav, titled = false, labelled = false }: { nav: Nav; titled?: boolean; labelled?: boolean }) {
  const { t } = useFinanceStrings();
  if (labelled)
    return (
      <Row as="nav" wrap align="center" gap="entry-caption" aria-label={t("finance.month.choose")}>
        <StepWords to={nav.previous} place={nav.place} icon="previous">
          {t("finance.month.previous")}
        </StepWords>
        <StepWords to={nav.next} place={nav.place} icon="onward">
          {t("finance.month.next")}
        </StepWords>
        <MonthChoice nav={nav} />
      </Row>
    );
  return (
    <Row as="nav" align="center" gap="entry-caption" aria-label={t("finance.month.choose")}>
      <StepGlyph to={nav.previous} place={nav.place} icon="previous" label={t("finance.month.previous")} />
      {titled ? (
        <Box grow>
          <MonthTitle month={nav.month} />
        </Box>
      ) : (
        <MonthChoice nav={nav} />
      )}
      <StepGlyph to={nav.next} place={nav.place} icon="onward" label={t("finance.month.next")} />
      {!titled && nav.month.current && (
        <Box as="span" text="caption" tone="muted">
          {t("finance.so_far")}
        </Box>
      )}
    </Row>
  );
}

/** The month's costs, income and balance, a figure each, larger than the text. */
function Figures({ data, month }: { data: MonthsData; month: Month }) {
  const { t, locale } = useFinanceStrings();
  const cells = cellsOf(t, locale, data, month.cost, month.got);
  const items: FinanceSummaryItem[] = [
    ...(cells.costs === undefined ? [] : [{ label: t("finance.column.costs"), cell: cells.costs }]),
    ...(cells.income === undefined ? [] : [{ label: t("finance.column.income"), cell: cells.income }]),
    ...(cells.balance === undefined ? [] : [{ label: t("finance.column.balance"), cell: cells.balance }]),
  ];
  const base = baseOf([month.cost?.converted, month.got?.net_converted, month.got?.balance_converted]);
  return (
    <FinanceSummary
      label={t("finance.month.figures", { month: month.name })}
      items={items}
      estimated={month.cost?.estimated === true ? t("finance.estimate") : undefined}
      converted={convertedWords(t, base)}
    />
  );
}

/**
 * The month as one statement: its income, then its costs by provider and category (or their total alone, where the
 * breakdown is not shown), their total, and the balance last.
 */
function Statement({ data, month }: { data: MonthsData; month: Month }) {
  const { t, locale } = useFinanceStrings();
  const cells = cellsOf(t, locale, data, month.cost, month.got);
  const cost = month.cost;
  const lines = data.breakdown && cost !== undefined ? cost.breakdown : [];
  const imported = (provider: string) =>
    cost?.estimated === true && (data.sources ?? []).some((s) => s.provider.toLowerCase() === provider.toLowerCase());
  const base = baseOf([cost?.converted, month.got?.net_converted, month.got?.balance_converted]);
  const title = t("finance.month.statement", { month: month.name });
  return (
    <FinanceTable
      label={title}
      head={month.name}
      columns={[{ label: t("finance.column.category") }, { label: t("finance.column.amount"), figures: true }]}
      estimated={cost?.estimated === true ? t("finance.estimate") : undefined}
      converted={convertedWords(t, base)}
      total={
        cells.balance === undefined ? undefined : (
          <FinanceRow head={t("finance.column.balance")} cells={["", cells.balance]} />
        )
      }
    >
      {cells.income !== undefined && <FinanceRow head={t("finance.column.income")} cells={["", cells.income]} />}
      {lines.map((line, i) => (
        <FinanceRow
          key={`${line.provider}\u0000${line.category}\u0000${line.amount.currency}`}
          head={line.provider}
          continued={lines[i - 1]?.provider === line.provider}
          cells={[
            t("finance.category", { category: line.category }),
            {
              ...amountsCell(t, locale, [line.amount], line.converted),
              estimated: imported(line.provider),
            },
          ]}
        />
      ))}
      {cells.costs !== undefined && (
        <FinanceRow head={t("finance.column.costs")} cells={["", cells.costs]} sums={lines.length > 0} />
      )}
    </FinanceTable>
  );
}

/** The years of `nav`'s months, the latest first, each with its months. */
function yearsOf(nav: Nav): [string, string[]][] {
  const years = new Map<string, string[]>();
  for (const label of nav.months) {
    const year = label.slice(0, 4);
    years.set(year, [...(years.get(year) ?? []), label]);
  }
  return [...years];
}

/** The row of a month in a list of months: it opens the month, the one shown marked. */
function monthRow(t: T, locale: string, data: MonthsData, nav: Nav, label: string, current: string) {
  const cost = data.costs?.find((p) => p.label === label);
  const got = data.income?.find((p) => p.label === label);
  return (
    <FinanceRow
      key={label}
      head={periodName(t, locale, "month", monthOf(label) ?? { startsOn: "", endsOn: "", label })}
      caption={label === current ? t("finance.so_far") : undefined}
      cells={rowCells(cellsOf(t, locale, data, cost, got))}
      href={nav.place.hrefOf(label)}
      current={label === nav.month.label}
    />
  );
}

/** The row of a year's total. */
function yearRow(t: T, locale: string, data: MonthsData, year: string, sums: boolean) {
  const cost = data.yearCosts?.find((p) => p.label === year);
  const got = data.yearIncome?.find((p) => p.label === year);
  return (
    <FinanceRow
      key={`total-${year}`}
      head={t("finance.month.year_total", { year: yearName(locale, year) })}
      cells={rowCells(cellsOf(t, locale, data, cost, got))}
      sums={sums}
    />
  );
}

/** The label of the month that holds today among `nav`'s, the latest. */
const latestOf = (nav: Nav) => nav.months[0] ?? "";

/** Every month as a table a year, the latest first, the year's total last. */
function YearTables({ data, nav }: { data: MonthsData; nav: Nav }) {
  const { t, locale } = useFinanceStrings();
  const base = baseOfData(data);
  return (
    <Stack gap="entry-room">
      <GroupHeading>{t("finance.month.all")}</GroupHeading>
      {yearsOf(nav).map(([year, labels]) => (
        <FinanceTable
          key={year}
          label={t("finance.month.year", { year: yearName(locale, year) })}
          head={yearName(locale, year)}
          columns={columnsOf(t, data)}
          converted={convertedWords(t, base)}
          total={yearRow(t, locale, data, year, false)}
        >
          {labels.map((label) => monthRow(t, locale, data, nav, label, latestOf(nav)))}
        </FinanceTable>
      ))}
    </Stack>
  );
}

/** Every month as one ledger, the latest first, each year's total after its months. */
function Ledger({ data, nav }: { data: MonthsData; nav: Nav }) {
  const { t, locale } = useFinanceStrings();
  return (
    <Titled title={t("finance.month.all")}>
      <FinanceTable
        label={t("finance.month.all")}
        head={t("finance.period.month")}
        columns={columnsOf(t, data)}
        converted={convertedWords(t, baseOfData(data))}
      >
        {yearsOf(nav).flatMap(([year, labels]) => [
          ...labels.map((label) => monthRow(t, locale, data, nav, label, latestOf(nav))),
          yearRow(t, locale, data, year, true),
        ])}
      </FinanceTable>
    </Titled>
  );
}

/** The figure a month's tile shows: its costs where they are shown, else its income, converted where they are. */
function tileFigure(t: T, locale: string, data: MonthsData, label: string): string {
  const cost = data.costs?.find((p) => p.label === label);
  const got = data.income?.find((p) => p.label === label);
  const pick = (
    amounts: readonly Money[] | undefined,
    converted: { amount: Money; unconverted: readonly Money[] } | undefined,
  ) => {
    if (amounts === undefined || amounts.length === 0) return t("finance.none");
    if (converted === undefined) return amounts.map((m) => moneyText(locale, m)).join(" + ");
    return ["≈ " + moneyText(locale, converted.amount), ...converted.unconverted.map((m) => moneyText(locale, m))].join(
      " + ",
    );
  };
  return data.costs !== undefined ? pick(cost?.totals, cost?.converted) : pick(got?.net, got?.net_converted);
}

/**
 * Every month as a calendar a year, the latest year first: the year's total over its months' tiles, each its month
 * and its costs (else its income), opening it; the month shown a tile on the page, which leads nowhere.
 */
function Calendar({ data, nav }: { data: MonthsData; nav: Nav }) {
  const { t, locale } = useFinanceStrings();
  return (
    <Stack gap="entry-room">
      <GroupHeading>{t("finance.month.all")}</GroupHeading>
      {yearsOf(nav).map(([year, labels]) => {
        const cost = data.yearCosts?.find((p) => p.label === year);
        const got = data.yearIncome?.find((p) => p.label === year);
        const cells = cellsOf(t, locale, data, cost, got);
        const items: FinanceSummaryItem[] = [
          ...(cells.costs === undefined ? [] : [{ label: t("finance.column.costs"), cell: cells.costs }]),
          ...(cells.income === undefined ? [] : [{ label: t("finance.column.income"), cell: cells.income }]),
          ...(cells.balance === undefined ? [] : [{ label: t("finance.column.balance"), cell: cells.balance }]),
        ];
        return (
          <Stack key={year} gap="entry-line">
            <Box as="h3" text="body" weight="strong">
              {yearName(locale, year)}
            </Box>
            <FinanceSummary
              label={t("finance.month.year_total", {
                year: yearName(locale, year),
              })}
              items={items}
            />
            <FigureTiles
              label={t("finance.month.year", { year: yearName(locale, year) })}
              items={labels.map((label) => ({
                figure: tileFigure(t, locale, data, label),
                label: shortMonth(locale, label),
                ...(label === nav.month.label ? {} : { href: nav.place.hrefOf(label) }),
              }))}
            />
          </Stack>
        );
      })}
    </Stack>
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

/** `YYYY-MM` of a valid month, for an address; undefined for any other value. */
export function monthParam(value: unknown): string | undefined {
  if (typeof value !== "string" || !/^\d{4}-\d{2}$/.test(value)) return undefined;
  const m = Number(value.slice(5));
  return m >= 1 && m <= 12 ? `${value.slice(0, 4)}-${two(m)}` : undefined;
}
