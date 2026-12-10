// SPDX-License-Identifier: AGPL-3.0-only

// What the finance screens share, /finance and /about/costs of the finance feature and the administrators'
// /admin/finance of the staff's (ADR-0067 §4, §5, §10, §17, §20, §25; FR-902, FR-917): a period as one statement
// (its income, its costs by category over their providers, their total, the balance), the rules that cut the
// periods, and the members of each plan. A cell holds a figure a currency, and no line for a currency with nothing in
// it. Where the server has a base currency (ADR-0067 §24) it gives each amount converted too: a cell leads with that
// estimate (≈) and the amounts of a currency with no rate after it, on one line where there is room, the amounts it
// converted under it, the base currency's first, and one table of the screen says what ≈ means and leads to the rates
// in use; an amount in the base currency alone shows as it is, and amounts of currencies with no rate (with the base
// currency's) add up on one line, with no ≈. The administrators read each sum on one line ("≈ ¥9,491 + US$32.40").
// Next to a base currency, a currency whose symbol several write ("$", "¥") is written with its country's letters
// ("US$"). Amounts and periods are written here with `Intl` in the reader's locale; a calendar date is no moment, so
// it is read where it is written, in UTC.

import { ratesPagePath } from "@my/app-components";
import {
  currencies,
  digitsOf,
  type CostBreakdownLine,
  type CostGranularity,
  type CostPeriodTotal,
  type CostTotalsRules,
  type ConvertedMoney,
  type FinancePeriod,
  type IncomePeriodTotal,
  type IncomePlanCount,
  type IncomeTotalsRules,
  type Money,
} from "@my/app-data";
import {
  Box,
  dateFormat,
  FinanceRow,
  FinanceTable,
  GroupHeading,
  Placeholder,
  Stack,
  useLocale,
  useTimeZone,
  wallTime,
  TextLink,
  type FinanceConverted,
  type FinanceFigures,
} from "@my/design-system";
import { useEffect, useState, type ReactNode } from "react";
import { stringsIn } from "./locale";
import { ReadPlaceholder } from "./read-placeholder";

export type T = ReturnType<typeof stringsIn>["t"];

/** The strings of the finance screens, in the reader's locale, and the locale. */
export function useFinanceStrings(): { t: T; locale: string } {
  const { locale } = useLocale();
  return { t: stringsIn(locale).t, locale };
}

const two = (n: number) => String(n).padStart(2, "0");

/** Today in `timeZone`, as a date of the calendar: what cuts "this month" (ADR-0067 §5). */
export function todayIn(timeZone: string | undefined, now: Date = new Date()): string {
  const wall = wallTime(now, timeZone);
  return `${String(wall.year).padStart(4, "0")}-${two(wall.month)}-${two(wall.day)}`;
}

/** How often the screen looks whether the date changed in the reader's zone. */
const dayCheck = 60_000;

/** Today in the reader's time zone, which follows the zone and turns at the date's change while the screen is open. */
export function useToday(): string {
  const timeZone = useTimeZone();
  const [today, setToday] = useState(() => ({ timeZone, date: todayIn(timeZone) }));
  useEffect(() => {
    const look = () => {
      const date = todayIn(timeZone);
      setToday((was) => (was.timeZone === timeZone && was.date === date ? was : { timeZone, date }));
    };
    look();
    const timer = setInterval(look, dayCheck);
    return () => {
      clearInterval(timer);
    };
  }, [timeZone]);
  return today.date;
}

/** A date of the calendar as an instant at its UTC midnight, to format in UTC. */
const instantOf = (date: string) => new Date(`${date}T00:00:00Z`);

/**
 * `money` as `format` writes it, with the typeset minus sign (U+2212) where Intl writes a hyphen-minus (en, ja), and
 * `symbol` for the currency's where it is given.
 */
function typeset(format: Intl.NumberFormat, money: Money, symbol?: string): string {
  return format
    .formatToParts(money.amount as `${number}`)
    .map((part) =>
      part.type === "minusSign" ? "\u2212" : part.type === "currency" && symbol !== undefined ? symbol : part.value,
    )
    .join("");
}

/** The symbol `locale` writes `currency` with, as `display` asks. */
const symbolIn = (locale: string, currency: string, display: "symbol" | "narrowSymbol") =>
  new Intl.NumberFormat(locale, { style: "currency", currency, currencyDisplay: display })
    .formatToParts(0)
    .find((part) => part.type === "currency")?.value ?? currency;

/** Of each locale, the narrow symbols that more than one currency writes ("$", "¥"). */
const sharedSymbols = new Map<string, ReadonlySet<string>>();

function sharedIn(locale: string): ReadonlySet<string> {
  const known = sharedSymbols.get(locale);
  if (known !== undefined) return known;
  const seen = new Set<string>();
  const shared = new Set<string>();
  for (const currency of currencies) {
    const symbol = symbolIn(locale, currency, "narrowSymbol");
    if (seen.has(symbol)) shared.add(symbol);
    seen.add(symbol);
  }
  sharedSymbols.set(locale, shared);
  return shared;
}

/**
 * The symbol of `currency` beside amounts of another: where the reader's language writes it with a symbol several
 * currencies write ("$"), that symbol after its country's letters ("US$"); undefined where its own says which it is
 * ("€", "CA$", "$US").
 */
function symbolBeside(locale: string, currency: string): string | undefined {
  const symbol = symbolIn(locale, currency, "symbol");
  return symbol === symbolIn(locale, currency, "narrowSymbol") && sharedIn(locale).has(symbol)
    ? `${currency.slice(0, 2)}${symbol}`
    : undefined;
}

/**
 * An amount in its currency, as the reader's language writes it; beside amounts in the base currency `base`, an
 * amount of another currency with a symbol that says which it is ("US$32.40" beside yen).
 */
export function moneyText(locale: string, money: Money, base?: string): string {
  // The digits the server keeps for the currency (ISO 4217), which Intl's own (CLDR) do not always match.
  const digits = digitsOf(money.currency);
  const format = new Intl.NumberFormat(locale, {
    style: "currency",
    currency: money.currency,
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  });
  const symbol = base === undefined || base === money.currency ? undefined : symbolBeside(locale, money.currency);
  return typeset(format, money, symbol);
}

/** The period of a period of the totals as the API gives it. */
export const periodOfAnswer = (p: { label: string; starts_on: string; ends_on: string }): FinancePeriod => ({
  label: p.label,
  startsOn: p.starts_on,
  endsOn: p.ends_on,
});

/** The name of `period` in the reader's language: "November 2026", "2026", "Week 47, 2026". */
export function periodName(t: T, locale: string, granularity: CostGranularity, period: FinancePeriod): string {
  if (granularity === "week") {
    const [year = "", week = ""] = period.label.split("-W");
    return t("finance.week_label", { week: Number(week), year: Number(year) });
  }
  const options: Intl.DateTimeFormatOptions =
    granularity === "month" ? { year: "numeric", month: "long" } : { year: "numeric" };
  return dateFormat(locale, "UTC", options).format(instantOf(period.startsOn));
}

/** The line under a period's name: a week's dates, and "So far" for the period of today. */
/**
 * Whether two spellings name one provider, as the server groups them (ADR-0067 §20): in NFKC and lower case, so that a
 * spelling an operator typed (`aws`) that wins over the import's (`AWS`) still names the imported provider.
 */
const grouped = (provider: string) => provider.normalize("NFKC").toLowerCase();

/** Whether `provider` is one of the imported providers of `sources`. */
const importedBy = (sources: CostTotalsRules["sources"] | undefined, provider: string) =>
  (sources ?? []).some((source) => grouped(source.provider) === grouped(provider));

/** Whether an amount of a currency of a period comes from its estimate. */
export type Estimated = (currency: string) => boolean;

const notEstimated: Estimated = () => false;

/**
 * Which currencies of `period` come from its estimate: where the period is one, those of the lines of the imported
 * providers (`sources`, whose open billing month the estimate is), or every currency where no breakdown says which.
 */
function estimatedIn(period: CostPeriodTotal | undefined, sources: CostTotalsRules["sources"] | undefined): Estimated {
  if (period?.estimated !== true) return notEstimated;
  const lines = period.breakdown.filter((line) => importedBy(sources, line.provider));
  if (lines.length === 0) return () => true;
  const currencies = new Set(lines.map((line) => line.amount.currency));
  return (currency) => currencies.has(currency);
}

/**
 * The currency a page's unconverted amounts are written beside (`moneyText`'s `base`), so that "US$" reads the same in
 * every table of it: the first held currency of the first of `periods` that holds several and was not converted;
 * undefined where none does.
 */
export function besideOf(periods: readonly (Pick<CostPeriodTotal, "totals" | "converted"> | undefined)[]) {
  for (const p of periods) {
    const held = heldAmounts(p?.totals ?? []);
    if (p?.converted === undefined && held.length > 1) return held[0]?.currency;
  }
  return undefined;
}

/**
 * A cell of `amounts` that the server also converted to the base currency (`converted`, while it has one): led by the
 * converted amount, an estimate, with the amounts of a currency with no rate after it, then the amounts it converted
 * in their own currencies under it, the base currency's first; marked an estimate where one of them is. Amounts of no
 * other currency than the base one show as they are, or None; amounts of several currencies, none converted, on one
 * line (`lineCell`), each written beside `beside` where it is given.
 */
export function amountsCell(
  t: T,
  locale: string,
  amounts: readonly Money[] | undefined,
  converted: ConvertedMoney | undefined,
  estimated: Estimated = notEstimated,
  beside?: string,
): FinanceFigures {
  const list = heldAmounts(amounts ?? []);
  if (converted === undefined || list.every((m) => m.currency === converted.amount.currency))
    return lineCell(t, locale, list, undefined, estimated, beside);
  const base = converted.amount.currency;
  // The amounts it converted, the base currency's among them: those of a currency with no rate stand in the sum.
  const rated = list
    .filter((m) => !converted.unconverted.some((u) => u.currency === m.currency))
    .toSorted((a, b) => Number(b.currency === base) - Number(a.currency === base));
  const exact = rated.every((m) => m.currency === base);
  return {
    figures: exact ? [] : rated.map((m) => moneyText(locale, m, base)),
    converted: {
      ...(rated.length === 0 ? {} : { shown: moneyText(locale, converted.amount) }),
      unconverted: converted.unconverted.filter((m) => !isZero(m)).map((m) => moneyText(locale, m, base)),
      ...(exact ? { exact } : {}),
    },
    estimated: list.some((m) => estimated(m.currency)),
  };
}

/** Whether an amount is zero, in whichever way the API writes it ("0", "0.00", "-0"). */
const isZero = (m: Money) => /^-?0*(?:\.0*)?$/.test(m.amount);

/**
 * The amounts that hold something: a currency with nothing in it has no line, unless every one has nothing, where the
 * first stands alone as the period's zero.
 */
function heldAmounts(amounts: readonly Money[]): Money[] {
  const held = amounts.filter((m) => !isZero(m));
  return held.length > 0 || amounts.length === 0 ? held : amounts.slice(0, 1);
}

/**
 * A period's income beside its costs: what it holds, or, where it holds nothing, a zero of the first currency of the
 * costs, so that a balance below zero never stands beside an empty income.
 */
function incomeOf(net: readonly Money[], costs: readonly Money[]): Money[] {
  const held = heldAmounts(net);
  if (held.length > 0) return held;
  const first = costs[0];
  return first === undefined ? [] : [{ amount: "0", currency: first.currency }];
}

/** Whether the server converted any of `amounts`: one in a currency other than the base one, with a rate. */
export function convertedAny(amounts: readonly Money[] | undefined, converted: ConvertedMoney | undefined): boolean {
  if (converted === undefined) return false;
  const base = converted.amount.currency;
  return heldAmounts(amounts ?? []).some(
    (m) => m.currency !== base && !converted.unconverted.some((u) => u.currency === m.currency),
  );
}

/**
 * A sign of a negative amount as `Intl` formats it, after the marks of direction a right-to-left language sets before
 * it ("‏‎−413.10 US$"), which the amount keeps.
 */
const negative = /^([‎‏؜]*)[−-]/u;

/**
 * Amounts in one line, as an administrator's sum reads: the converted sum where the server converted any of them,
 * marked ≈ ("≈ ¥9,264"), with those of a currency with no rate after it; else each, the first's currency leading; a
 * currency with nothing in it left out; "+" before a positive amount and "−" before a negative one ("¥1,996 − US$32.40");
 * an amount alone written beside `beside`, where it is given, as its page's others are.
 */
export function amountsLine(
  t: T,
  locale: string,
  amounts: readonly Money[] | undefined,
  converted: ConvertedMoney | undefined,
  beside?: string,
): string {
  const list = heldAmounts(amounts ?? []);
  if (list.length === 0) return t("finance.none");
  const parts =
    converted !== undefined && list.some((m) => m.currency !== converted.amount.currency)
      ? [
          ...(list.some((m) => !converted.unconverted.some((u) => u.currency === m.currency))
            ? [moneyText(locale, converted.amount)]
            : []),
          ...converted.unconverted
            .filter((m) => !isZero(m))
            .map((m) => moneyText(locale, m, converted.amount.currency)),
        ]
      : list.map((m) => moneyText(locale, m, list.length > 1 ? list[0]?.currency : beside));
  // A sign stays with its amount: where the line has no room, it breaks before a sign alone.
  const line = parts
    .map((part, i) => (i === 0 ? part : negative.test(part) ? `− ${part.replace(negative, "$1")}` : `+ ${part}`))
    .join(" ");
  return convertedAny(list, converted) ? `≈ ${line}` : line;
}

/** A cell of `amounts` on one line (`amountsLine`), marked an estimate where one of them is. */
export function lineCell(
  t: T,
  locale: string,
  amounts: readonly Money[] | undefined,
  converted: ConvertedMoney | undefined,
  estimated: Estimated = notEstimated,
  beside?: string,
): FinanceFigures {
  return {
    figures: [
      {
        shown: amountsLine(t, locale, amounts, converted, beside),
        estimated: heldAmounts(amounts ?? []).some((m) => estimated(m.currency)),
      },
    ],
  };
}

/**
 * A cell of converted amounts with their sum alone, the amounts in their own currencies left out: for a list of
 * periods, each of which opens the one table that shows them.
 */
export const sumOnly = (cell: FinanceFigures): FinanceFigures =>
  cell.converted === undefined ? cell : { ...cell, figures: [] };

/**
 * The base currency of the first of `converted` that the server gave; undefined where it gave none. A list, never
 * spread arguments, which the production build's React Compiler stops on in a component.
 */
export const baseOf = (converted: readonly (ConvertedMoney | undefined)[]): string | undefined =>
  converted.find((c) => c !== undefined)?.amount.currency;

/**
 * The words of a table whose amounts are converted to `base`: what ≈ is read as, what leads the amounts in their own
 * currencies, and the line under the table, which leads to the rates in use, unless `note` is false (another table of
 * the screen says it once); none where nothing is converted.
 */
export function convertedWords(t: T, base: string | undefined, note = true): FinanceConverted | undefined {
  if (base === undefined) return undefined;
  const words = { about: t("finance.converted.about"), from: t("finance.converted.from") };
  if (!note) return words;
  return {
    ...words,
    note: (
      <>
        {t("finance.converted.note", { currency: base })}{" "}
        <TextLink href={ratesPagePath}>{t("finance.converted.rates")}</TextLink>
      </>
    ),
  };
}

/** What the screen read of one side. */
export type SideRead = {
  readonly status: "pending" | "error" | "success";
  readonly refetch: () => void;
  readonly retrying: boolean;
};

/**
 * In the totals' place until every side of them is read: their skeletons, or that they could not be read, Try again
 * reading again the sides that failed.
 */
export function TotalsPlaceholder({ reads }: { reads: readonly SideRead[] }): ReactNode {
  const { t } = useFinanceStrings();
  return (
    <ReadPlaceholder
      status={reads.some((r) => r.status === "error") ? "error" : "pending"}
      loading={t("finance.loading")}
      failed={t("finance.failed")}
      retry={() => {
        for (const r of reads) if (r.status === "error") r.refetch();
      }}
      retrying={reads.some((r) => r.retrying)}
    />
  );
}

// ---- The totals -------------------------------------------------------------------------------------------------------

/**
 * The rules of `rulesOf`, a sentence each; `spread`, for a screen that counts payments one way alone (spread over
 * time, ADR-0067 §25), which says it among them, where no choice says it.
 */
export function rulesList(
  t: T,
  sources: CostTotalsRules["sources"] | undefined,
  income: IncomeTotalsRules | undefined,
  converted: boolean,
  spread = false,
): string[] {
  return [
    t(spread ? "finance.rules.months" : "finance.rules.dates"),
    ...(spread ? [t("finance.basis.amortized_about")] : []),
    ...(converted ? [] : [t("finance.rules.currencies")]),
    ...(sources ?? []).map((s) => t("finance.rules.billing", { provider: s.provider, zone: s.time_zone })),
    ...(income === undefined
      ? []
      : [
          ...income.providers.map((p) => t("finance.rules.income_zone", { provider: p.provider, zone: p.time_zone })),
          t("finance.rules.net"),
          t("finance.rules.payers"),
        ]),
  ];
}

// ---- A period's costs -------------------------------------------------------------------------------------------------

/** A heading over what it heads, close under it. */
export function Titled({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Stack gap="entry-line">
      <GroupHeading>{title}</GroupHeading>
      {children}
    </Stack>
  );
}

/**
 * A section of a page of the server's finance, under a heading at a title's size, as strong as the headings within it
 * (a year's): close over what it heads, or (`headed`, for parts under headings of their own) a part's room apart, so
 * that its heading does not read as the first part's.
 */
export function PageSection({
  title,
  headed = false,
  children,
}: {
  title: string;
  headed?: boolean;
  children: ReactNode;
}) {
  return (
    <Stack gap={headed ? "entry-room" : "entry-line"}>
      <Box as="h2" text="title" weight="strong">
        {title}
      </Box>
      {children}
    </Stack>
  );
}

/** Whether `provider` is an imported provider's, for a screen's item lines. */
export const importedProvider = importedBy;

/**
 * How many members each supporter plan has now, a row a plan with its headcount, and whether the income holds tips;
 * one line where no plan has members; nothing of what each paid.
 */
export function PlanMembers({
  plans,
  tips,
}: {
  plans: readonly IncomePlanCount[] | undefined;
  tips: boolean;
}): ReactNode {
  const { t } = useFinanceStrings();
  if (plans === undefined) return null;
  return (
    <PageSection title={t("finance.plans")}>
      {plans.length === 0 ? (
        <Placeholder place="section" state="empty" icon="members" text={t("finance.plans_none")} />
      ) : (
        <FinanceTable
          label={t("finance.plans")}
          head={t("finance.column.plan")}
          columns={[{ label: t("finance.column.members"), figures: true }]}
        >
          {plans.map((plan) => (
            <FinanceRow
              key={plan.plan_id}
              head={plan.name}
              cells={[{ figures: [t("finance.members", { count: plan.members })] }]}
            />
          ))}
        </FinanceTable>
      )}
      {tips && (
        // A line under the table: a fact of the income, not a state of the plans.
        <Box as="p" text="caption" tone="muted" breaks="phrase">
          {t("finance.tips")}
        </Box>
      )}
    </PageSection>
  );
}

// ---- A period's statement ---------------------------------------------------------------------------------------------

/** An amount in its currency's minor unit, exactly. */
const minorOf = (m: Money): bigint => {
  const digits = digitsOf(m.currency);
  const minus = m.amount.startsWith("-");
  const [whole = "0", fraction = ""] = m.amount.replace(/^-/, "").split(".");
  const minor = BigInt(whole) * 10n ** BigInt(digits) + BigInt(fraction.padEnd(digits, "0").slice(0, digits) || "0");
  return minus ? -minor : minor;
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

/** How a statement writes a sum: `amountsCell` (converted, its own currencies under it) or `lineCell` (one line). */
export type CellOf = (
  t: T,
  locale: string,
  amounts: readonly Money[] | undefined,
  converted: ConvertedMoney | undefined,
  estimated?: Estimated,
  beside?: string,
) => FinanceFigures;

/** A period's income, as a statement reads it: the net and the balance against the costs, each maybe converted. */
export type IncomeSide = Pick<IncomePeriodTotal, "net" | "net_converted" | "balance" | "balance_converted">;

/**
 * The first currency of `periods`' amounts, a page's, in which a side of nothing is written as zero (`periodCells`);
 * undefined where none has one.
 */
export function zeroCurrencyOf(
  periods: readonly (Partial<Pick<CostPeriodTotal, "totals">> & Partial<Pick<IncomeSide, "net">>)[],
): string | undefined {
  for (const p of periods) {
    const currency = (p.totals ?? p.net ?? [])[0]?.currency;
    if (currency !== undefined) return currency;
  }
  return undefined;
}

/**
 * The cells of a period's costs, income and balance, written by `cell`, unconverted amounts beside `beside`, a side of
 * nothing a zero of `zero` where it is given: income in a currency of none left out.
 */
export function periodCells(
  t: T,
  locale: string,
  cost: CostPeriodTotal | undefined,
  got: IncomeSide | undefined,
  sources: CostTotalsRules["sources"] | undefined,
  cell: CellOf = amountsCell,
  beside = besideOf([cost]),
  zero?: string,
) {
  const marked = estimatedIn(cost, sources);
  // A side of nothing is a zero of `zero`, the page's currency, where it is given, as every screen writes it.
  const or0 = (amounts: readonly Money[] | undefined): readonly Money[] | undefined =>
    zero === undefined || heldAmounts(amounts ?? []).length > 0 ? amounts : [{ amount: "0", currency: zero }];
  const netConverted = got?.net_converted;
  // Converted, an income of nothing is a zero of the base currency, which stands beside a balance below zero.
  const net =
    netConverted === undefined
      ? incomeOf(got?.net ?? [], cost?.totals ?? [])
      : heldAmounts(got?.net ?? []).length > 0
        ? (got?.net ?? [])
        : [netConverted.amount];
  return {
    costs: cell(t, locale, or0(cost?.totals), cost?.converted, marked, beside),
    income: cell(t, locale, or0(net), netConverted, notEstimated, beside),
    balance: cell(t, locale, or0(got?.balance), got?.balance_converted, marked, beside),
  };
}

/**
 * One period as a statement a reader who keeps no accounts can follow, as /about/costs, /finance and the
 * administrators' totals show it: its income; its costs by category, each over its providers (set in), where
 * `breakdown`; their total under a rule; the balance last, under a rule. A side not shown (`income`, `costs` or
 * `balance` false) has no row. `cell` writes each sum, `converted` the words of ≈ and the line under the table.
 */
export function PeriodStatement({
  label,
  cost,
  got,
  sources,
  costs = true,
  income = true,
  balance = true,
  breakdown = true,
  cell = amountsCell,
  beside = besideOf([cost]),
  converted,
}: {
  label: string;
  cost: CostPeriodTotal | undefined;
  got: IncomeSide | undefined;
  sources: CostTotalsRules["sources"] | undefined;
  costs?: boolean;
  income?: boolean;
  balance?: boolean;
  breakdown?: boolean;
  cell?: CellOf;
  /** The currency its unconverted amounts are written beside, where its page's are (`besideOf`). */
  beside?: string | undefined;
  converted: FinanceConverted | undefined;
}) {
  const { t, locale } = useFinanceStrings();
  const cells = periodCells(t, locale, cost, got, sources, cell, beside);
  const lines = breakdown && costs && cost !== undefined ? cost.breakdown : [];
  const imported = (line: CostBreakdownLine) => cost?.estimated === true && importedBy(sources, line.provider);
  return (
    <FinanceTable
      label={label}
      head={t("finance.month.line")}
      columns={[{ label: t("finance.column.amount"), figures: true }]}
      estimated={costs && cost?.estimated === true ? t("finance.estimate") : undefined}
      converted={converted}
      total={balance ? <FinanceRow head={t("finance.column.balance")} cells={[cells.balance]} /> : undefined}
    >
      {income && <FinanceRow head={t("finance.column.income")} cells={[cells.income]} />}
      {byCategory(lines).flatMap(([category, group]) => [
        <FinanceRow
          key={category}
          head={t("finance.category", { category })}
          group
          cells={[
            {
              ...cell(
                t,
                locale,
                summed(group.map((line) => line.amount)),
                summedConverted(group),
                notEstimated,
                beside,
              ),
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
            cells={[
              { ...cell(t, locale, [line.amount], line.converted, notEstimated, beside), estimated: imported(line) },
            ]}
          />
        )),
      ])}
      {costs && (
        <FinanceRow
          head={t(lines.length > 0 ? "finance.month.costs_total" : "finance.column.costs")}
          cells={[cells.costs]}
          sums={lines.length > 0}
        />
      )}
    </FinanceTable>
  );
}
