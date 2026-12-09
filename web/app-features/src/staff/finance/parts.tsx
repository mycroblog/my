// SPDX-License-Identifier: AGPL-3.0-only

// What the screens of Finance share (ADR-0067, ADR-0068): their addresses, the head of a screen (its title with the
// way back to the first page, or to the period it was opened from, and a line on what the screen is for), the rows
// that open a screen, the period an address names, a calendar date and a cost item's schedule as the reader's language
// writes them, today in the reader's zone, and the currencies a cost is written in.

import {
  currencies,
  financePeriodAfter,
  financePeriodOf,
  type CostGranularity,
  type CostItem,
  type FinancePeriod,
  type FinanceQuery,
} from "@my/app-data";
import {
  BackButton,
  Box,
  dateFormat,
  OpenRow,
  ScreenTitle,
  Stack,
  useLocale,
  useTimeZone,
  type IconName,
} from "@my/design-system";
import type { ReactNode } from "react";
import { periodName, todayIn } from "../../finance-totals";
import type { StaffSearch } from "../entries";
import { useStaffStrings, type T } from "../parts";

/** The length of the period a label names: `2026`, `2026-11`, `2026-W47`. */
export function granularityOf(label: string): CostGranularity | undefined {
  if (/^\d{4}$/.test(label)) return "year";
  if (/^\d{4}-(?:0[1-9]|1[0-2])$/.test(label)) return "month";
  if (/^\d{4}-W(?:0[1-9]|[1-4]\d|5[0-3])$/.test(label)) return "week";
  return undefined;
}

/**
 * The months the first page of Finance reads, the latest five and this one, spread over the time a payment covers,
 * whose currencies with no rate the rates' screen names too.
 */
export const firstPageMonths = (today: string): FinanceQuery => ({
  granularity: "month",
  from: financePeriodAfter("month", today, -5)?.startsOn ?? today,
  to: today,
  basis: "amortized",
});

/** The period a label names (`2026`, `2026-11`, `2026-W47`), its first and last days; undefined for any other. */
function periodOfLabel(label: string): FinancePeriod | undefined {
  const granularity = granularityOf(label);
  if (granularity === "year") return financePeriodOf("year", `${label}-01-01`);
  if (granularity === "month") return financePeriodOf("month", `${label}-01`);
  if (granularity !== "week") return undefined;
  // ISO 8601: week 1 holds January 4th, and a week starts on Monday.
  const year = Number(label.slice(0, 4));
  const week = Number(label.slice(6));
  const jan4 = Date.UTC(year, 0, 4);
  const monday = jan4 - ((new Date(jan4).getUTCDay() + 6) % 7) * 86_400_000 + (week - 1) * 7 * 86_400_000;
  const period = financePeriodOf("week", new Date(monday).toISOString().slice(0, 10));
  return period?.label === label ? period : undefined;
}

/** The period the address of a record names (`?period=2026-11`), which it was opened from; undefined where none. */
export const periodOfSearch = (search: StaffSearch): FinancePeriod | undefined => periodOfLabel(search["period"] ?? "");

/** A period's name, as its label names it ("November 2026", "2026"). */
export function usePeriodName(): (period: FinancePeriod) => string {
  const { t, locale } = useStaffStrings();
  return (period) => periodName(t, locale, granularityOf(period.label) ?? "month", period);
}

/** The addresses of the screens of Finance. */
export const financePaths = {
  root: "/admin/finance",
  totals: "/admin/finance/totals",
  costs: "/admin/finance/costs",
  newCost: "/admin/finance/costs/new",
  cost: (id: string) => `/admin/finance/costs/${encodeURIComponent(id)}`,
  income: "/admin/finance/income",
  imports: "/admin/finance/imports",
  publication: "/admin/finance/publication",
  rates: "/admin/finance/rates",
  ratePair: (from: string, to: string) => `/admin/finance/rates/${encodeURIComponent(from)}-${encodeURIComponent(to)}`,
} as const;

/** How the totals of a period count a payment: spread over the time it covers, or on the day it was paid. */
type Basis = "amortized" | "cash";

/** The address of a period's totals, counted as `basis`. */
export const totalsPath = (period: string, basis: Basis = "amortized"): string =>
  `${financePaths.totals}?period=${encodeURIComponent(period)}${basis === "cash" ? "&basis=cash" : ""}`;

/** The address of a record's screen opened from a period's totals, which it leads back to. */
export const fromPeriod = (path: string, period: string | undefined): string =>
  period === undefined ? path : `${path}?period=${encodeURIComponent(period)}`;

/** The words of the way back to each screen it leads to. */
const backWords = {
  root: "staff_finance.back.root",
  costs: "staff_finance.back.costs",
  rates: "staff_finance.back.rates",
} as const;

/**
 * Back to the first page of Finance, to the costs, or to the exchange rates; or, for a record opened from a period's
 * totals (`period`), back to them, named by the period.
 */
export function FinanceBack({
  to,
  go,
  period,
}: {
  to: keyof typeof backWords;
  go: (href: string) => void;
  period?: FinancePeriod | undefined;
}) {
  const { t } = useStaffStrings();
  const name = usePeriodName();
  return (
    <BackButton
      onPress={() => {
        go(period === undefined ? financePaths[to] : totalsPath(period.label));
      }}
    >
      {period === undefined ? t(backWords[to]) : name(period)}
    </BackButton>
  );
}

/**
 * The head of a screen of Finance: its title, with the way back and its `actions`, and under it a line on what the
 * screen is for; `more` under them (what a press said).
 */
export function FinanceHead({
  back,
  actions,
  purpose,
  more,
  children,
}: {
  back: ReactNode;
  actions?: ReactNode;
  purpose: string;
  more?: ReactNode;
  children: string;
}) {
  return (
    <Stack gap="entry-line">
      <Stack gap="hair">
        <ScreenTitle back={back} actions={actions}>
          {children}
        </ScreenTitle>
        <Box as="p" text="caption" tone="muted" breaks="phrase">
          {purpose}
        </Box>
      </Stack>
      {more}
    </Stack>
  );
}

/** A row that opens where something is: its glyph, what it is, a line on it, and where it leads. */
export type Door = { key: string; icon: IconName; title: string; hint: string; href: string };

/** Rows that open what they name, close together, named `label`; `raised`, each a problem to attend to. */
export function Doors({ label, doors, raised = false }: { label: string; doors: readonly Door[]; raised?: boolean }) {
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

/**
 * Writes a calendar date (2026-11-20) as the reader's language does, held together (no-break spaces): a date of the
 * calendar is no moment, so it is read in UTC, where it is written.
 */
export function useDay(): (date: string) => string {
  const { locale } = useLocale();
  const format = dateFormat(locale, "UTC", { dateStyle: "medium" });
  return (date) => format.format(new Date(`${date}T00:00:00Z`)).replace(/ /g, " ");
}

/** Today in the reader's time zone, as a date of the calendar. */
export function useTodayDate(): string {
  return todayIn(useTimeZone());
}

/** How often a cost item is paid, in words: once, or every N weeks, months or years. */
export const scheduleWords = (t: T, item: Pick<CostItem, "schedule" | "interval">): string =>
  t("staff_finance.schedule", { schedule: item.schedule, count: item.interval });

/** The currencies a cost is written in, by their code (JPY), as every price of the staff's screens: those the server takes. */
export function currencyOptions(): { value: string; label: string }[] {
  return currencies.map((code) => ({ value: code, label: code }));
}
