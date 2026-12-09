// SPDX-License-Identifier: AGPL-3.0-only

// What the screens of Finance share (ADR-0067, ADR-0068): their addresses, the way back to the first page, a calendar
// date and a cost item's schedule as the reader's language writes them, today in the reader's zone, and the
// currencies a cost is written in.

import { currencies, type CostItem } from "@my/app-data";
import { BackButton, dateFormat, useLocale, useTimeZone } from "@my/design-system";
import { todayIn } from "../../finance-totals";
import { useStaffStrings, type T } from "../parts";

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

/** The words of the way back to each screen it leads to. */
const backWords = {
  root: "staff_finance.back.root",
  costs: "staff_finance.back.costs",
  rates: "staff_finance.back.rates",
} as const;

/** Back to the first page of Finance, to the costs, or to the exchange rates. */
export function FinanceBack({ to, go }: { to: keyof typeof backWords; go: (href: string) => void }) {
  const { t } = useStaffStrings();
  return (
    <BackButton
      onPress={() => {
        go(financePaths[to]);
      }}
    >
      {t(backWords[to])}
    </BackButton>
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
