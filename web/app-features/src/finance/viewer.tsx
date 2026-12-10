// SPDX-License-Identifier: AGPL-3.0-only

// The finance of the server as a holder of `view_finance` reads it, at /finance (ADR-0070 §1, §5; ADR-0067 §16, §25;
// FR-916), a place of the menu for them: one month at the centre and every month under it, as the public page has
// them (month.tsx), with all of it whatever the server publishes: the costs by category and provider, the income and
// the balance, each amount led by its amount converted to the base currency where the server has one (with the way to
// the rates in use, /about/costs/rates); the month's cost items, with their names and their notes only where the
// server's settings show them; and the members of each plan only where they are set to show. Never who paid what. A
// reader the server does not let read it is told so, and nothing else.

import {
  financeRefusal,
  useFinanceCostTotals,
  useFinanceIncomeTotals,
  usePermissions,
  type CostTotalsRules,
  type FinanceCostItemLine,
  type FinanceCostPeriodTotal,
} from "@my/app-data";
import {
  Box,
  FeedNotice,
  FinanceRow,
  FinanceTable,
  ScreenStack,
  ScreenTitle,
  Stack,
  TextLink,
  type FinanceColumn,
} from "@my/design-system";
import type { ReactNode } from "react";
import {
  amountsCell,
  baseOf,
  besideOf,
  convertedWords,
  periodName,
  periodOfAnswer,
  importedProvider,
  PageSection,
  useFinanceStrings,
  useToday,
} from "../finance-totals";
import { monthQueries, MonthsScreen, type MonthPlace } from "./month";

/**
 * The head of /finance: its title, where it is given, and what it is, the server's finances for those allowed to read
 * them beyond what is published; for an administrator of the finances, the way to where they are kept.
 */
function ViewerHead({ title }: { title: string | undefined }) {
  const { t } = useFinanceStrings();
  const manages = usePermissions().includes("manage_finance");
  return (
    <Stack gap="hair">
      {title !== undefined && <ScreenTitle>{title}</ScreenTitle>}
      <Box as="p" text="caption" tone="muted" breaks="phrase">
        {t("finance.viewer.about")}
        {manages && (
          <>
            {" "}
            <TextLink href="/admin/finance">{t("finance.viewer.manage")}</TextLink>
          </>
        )}
      </Box>
    </Stack>
  );
}

/** The finance page of a holder of `view_finance`, at the month of `place`, under `title`, where it is given. */
export function FinanceScreen({ place, title }: { place: MonthPlace; title?: string | undefined }): ReactNode {
  const { t } = useFinanceStrings();
  const today = useToday();
  const { months, years } = monthQueries(today);
  const costs = useFinanceCostTotals(months);
  const income = useFinanceIncomeTotals(months);
  const yearCosts = useFinanceCostTotals(years);
  const yearIncome = useFinanceIncomeTotals(years);
  if (financeRefusal(costs.error) === "forbidden" || financeRefusal(income.error) === "forbidden")
    return (
      <ScreenStack>
        {title !== undefined && <ScreenTitle>{title}</ScreenTitle>}
        <FeedNotice lead>{t("finance.forbidden")}</FeedNotice>
      </ScreenStack>
    );
  const spent = costs.totals;
  return (
    <MonthsScreen
      head={<ViewerHead title={title} />}
      place={place}
      today={today}
      reads={[costs, income, yearCosts, yearIncome]}
      meter={null}
      notices={null}
      data={{
        costs: spent?.periods,
        income: income.totals?.periods,
        yearCosts: yearCosts.totals?.periods,
        yearIncome: yearIncome.totals?.periods,
        balance: true,
        breakdown: true,
        sources: spent?.rules.sources,
        incomeRules: income.totals?.rules,
        plans: income.totals?.plans,
        tips: income.totals?.tips === true,
      }}
      extra={(month) => (
        <CostItems period={spent?.periods.find((p) => p.label === month)} sources={spent?.rules.sources ?? []} />
      )}
    />
  );
}

/**
 * The cost items of `period`, the month shown, where the server shows their names or their notes: an item a
 * row, headed by its name (else its provider), its note under it, its amount in its currency. Nothing where it shows
 * neither, or for a period without items.
 */
function CostItems({
  period,
  sources,
}: {
  period: FinanceCostPeriodTotal | undefined;
  /** The imported providers, whose lines are the period's estimate. */
  sources: CostTotalsRules["sources"];
}): ReactNode {
  const { t, locale } = useFinanceStrings();
  if (period === undefined || period.items.length === 0) return null;
  const named = period.items.some((item) => item.name !== undefined);
  const title = t("finance.items", { period: periodName(t, locale, "month", periodOfAnswer(period)) });
  const columns: FinanceColumn[] = [
    ...(named ? [{ label: t("finance.column.provider") }] : []),
    { label: t("finance.column.category") },
    { label: t("finance.column.amount"), figures: true },
  ];
  const cellsOf = (item: FinanceCostItemLine) => [
    ...(named ? [item.provider] : []),
    t("finance.category", { category: item.category }),
    {
      ...amountsCell(t, locale, [item.amount], item.converted, undefined, besideOf([period])),
      estimated: period.estimated && importedProvider(sources, item.provider),
    },
  ];
  // The server's order, which may repeat a line (one provider, category and amount, without names): the n-th of its kind.
  const seen = new Map<string, number>();
  const keys = period.items.map((item) => {
    const kind = [item.provider, item.category, item.name ?? "", item.amount.currency, item.amount.amount].join(
      "\u0000",
    );
    const n = (seen.get(kind) ?? 0) + 1;
    seen.set(kind, n);
    return `${kind}\u0000${String(n)}`;
  });
  return (
    <PageSection title={title}>
      <FinanceTable
        label={title}
        head={t(named ? "finance.column.item" : "finance.column.provider")}
        columns={columns}
        estimated={period.estimated ? t("finance.estimate") : undefined}
        converted={convertedWords(t, baseOf(period.items.map((item) => item.converted)), false)}
      >
        {period.items.map((item, i) => (
          <FinanceRow key={keys[i]} head={item.name ?? item.provider} caption={item.memo} cells={cellsOf(item)} />
        ))}
      </FinanceTable>
    </PageSection>
  );
}
