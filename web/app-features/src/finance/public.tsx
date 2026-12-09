// SPDX-License-Identifier: AGPL-3.0-only

// The server's costs and income as it publishes them to everyone, at /about/costs (ADR-0067 §8, §17, §22; FR-902,
// FR-903, FR-905, FR-917), signed in or not: this month's funding meter where the server shows it; the totals of the
// costs and of the income per week, month or year, beside each other, and the balance where both are published, a
// figure a currency, led by its amount converted where the server has a base currency (with the way to the rates in
// use); the rules that cut the periods; the latest period's costs by provider where the breakdown is published; the
// members of each plan where they are. Never who paid what; and where a side is not published, the page says so and
// reads nothing of it. A side the server stops publishing while the page is open (its
// totals answered 404) is not published from then on: nothing of what was read stays, and the instance is read again.
// The meter's amounts are in the base currency the totals are converted to, which they name: the page asks nothing more
// for it.

import {
  useFinancePublished,
  useFundingMeter,
  usePublicCostTotals,
  usePublicIncomeTotals,
  type ConvertedMoney,
  type CostTotals,
  type FinancePublished,
  type FundingMeter,
  type Money,
  type IncomeTotals,
  type PublicTotalsRead,
} from "@my/app-data";
import { FeedNotice, Placeholder, ScreenStack, Stack } from "@my/design-system";
import type { ReactNode } from "react";
import { FundingMeterView } from "./meter";
import {
  MeterPart,
  monthQueries,
  MonthsScreen,
  SideNotices,
  useFinanceDesign,
  type FinanceDesign,
  type MonthPlace,
} from "./month";
import {
  baseOf,
  CostBreakdown,
  FinanceChoices,
  FinancePages,
  PlanMembers,
  TotalsPlaceholder,
  Titled,
  TotalsTable,
  useFinanceStrings,
  useFinanceView,
  useToday,
  type FinanceView,
} from "../finance-totals";

/** A period of the totals, by its dates, with the amounts of one side and what the server converted of them. */
type SidePeriod = {
  starts_on: string;
  ends_on: string;
  amounts: readonly Money[];
  converted?: ConvertedMoney | undefined;
};

/**
 * Whether the periods of the totals that overlap the meter's month hold an amount in another currency than `base`
 * that the server converted; true where the totals are not read, so that the meter says no less than it knows.
 */
function convertedIn(periods: readonly SidePeriod[] | undefined, meter: FundingMeter, base: string): boolean {
  if (periods === undefined) return true;
  return periods
    .filter((p) => p.starts_on <= meter.ends_on && p.ends_on >= meter.starts_on)
    .some((p) => {
      const unconverted = new Set((p.converted?.unconverted ?? []).map((m) => m.currency));
      return p.amounts.some((m) => m.currency !== base && !unconverted.has(m.currency));
    });
}

/**
 * The page of the server's published costs and income; at the month of `place` in the arrangement a story asks for
 * (month.tsx), where it asks for one.
 */
export function PublicFinanceScreen({ place }: { place?: MonthPlace | undefined } = {}): ReactNode {
  const design = useFinanceDesign();
  return design === undefined || place === undefined ? (
    <PeriodsScreen />
  ) : (
    <PublicMonthsScreen design={design} place={place} />
  );
}

/** The page of the server's published costs and income, at a month of `place`, in `design`. */
function PublicMonthsScreen({ design, place }: { design: FinanceDesign; place: MonthPlace }): ReactNode {
  const { t } = useFinanceStrings();
  const published = useFinancePublished();
  const meter = useFundingMeter();
  const today = useToday();
  const { months, years } = monthQueries(today);
  const costsOn = published !== undefined && published.costs !== null;
  const incomeOn = published !== undefined && published.income !== null;
  const costs = usePublicCostTotals(months, costsOn);
  const income = usePublicIncomeTotals(months, incomeOn);
  const yearCosts = usePublicCostTotals(years, costsOn);
  const yearIncome = usePublicIncomeTotals(years, incomeOn);
  const base = baseOf([
    ...(costs.totals?.periods ?? []).map((p) => p.converted),
    ...(income.totals?.periods ?? []).map((p) => p.net_converted),
  ]);
  const converted =
    meter === undefined || base === undefined
      ? undefined
      : {
          income: convertedIn(
            income.totals?.periods.map((p) => ({ ...p, amounts: p.net, converted: p.net_converted })),
            meter,
            base,
          ),
          costs: convertedIn(
            costs.totals?.periods.map((p) => ({ ...p, amounts: p.totals, converted: p.converted })),
            meter,
            base,
          ),
        };
  if (published === undefined)
    return <Placeholder place="section" state="loading" shape="row" label={t("finance.loading")} />;
  const meterPart = meter === undefined ? null : <MeterPart meter={meter} base={base} converted={converted} />;
  const costsShown = costsOn && !costs.unpublished && !yearCosts.unpublished;
  const incomeShown = incomeOn && !income.unpublished && !yearIncome.unpublished;
  if (!costsShown && !incomeShown)
    return (
      <ScreenStack>
        {meterPart}
        <Unpublished meter={meter !== undefined} />
      </ScreenStack>
    );
  const reads = [...(costsShown ? [costs, yearCosts] : []), ...(incomeShown ? [income, yearIncome] : [])];
  return (
    <MonthsScreen
      design={design}
      place={place}
      today={today}
      reads={reads}
      meter={meterPart}
      notices={<SideNotices costs={costsShown} income={incomeShown} />}
      data={{
        costs: costsShown ? costs.totals?.periods : undefined,
        income: incomeShown ? income.totals?.periods : undefined,
        yearCosts: costsShown ? yearCosts.totals?.periods : undefined,
        yearIncome: incomeShown ? yearIncome.totals?.periods : undefined,
        balance: costsShown && incomeShown && published.balance,
        breakdown: published.costs === "breakdown",
        sources: published.costs === "breakdown" ? costs.totals?.rules.sources : undefined,
        incomeRules: incomeShown ? income.totals?.rules : undefined,
        plans: incomeShown && published.income === "plans" ? income.totals?.plans : undefined,
        tips: income.totals?.tips === true,
      }}
    />
  );
}

/** The page of the server's published costs and income by week, month or year, as it was. */
function PeriodsScreen(): ReactNode {
  const { t } = useFinanceStrings();
  const published = useFinancePublished();
  const meter = useFundingMeter();
  const view = useFinanceView();
  const costs = usePublicCostTotals(view.query, published !== undefined && published.costs !== null);
  const income = usePublicIncomeTotals(view.query, published !== undefined && published.income !== null);
  // The base currency the totals are converted to, which the meter's amounts are in: none where they carry none.
  const base = baseOf([
    ...(costs.totals?.periods ?? []).map((p) => p.converted),
    ...(income.totals?.periods ?? []).map((p) => p.net_converted),
  ]);
  const converted =
    meter === undefined || base === undefined
      ? undefined
      : {
          income: convertedIn(
            income.totals?.periods.map((p) => ({ ...p, amounts: p.net, converted: p.net_converted })),
            meter,
            base,
          ),
          costs: convertedIn(
            costs.totals?.periods.map((p) => ({ ...p, amounts: p.totals, converted: p.converted })),
            meter,
            base,
          ),
        };
  if (published === undefined)
    return <Placeholder place="section" state="loading" shape="row" label={t("finance.loading")} />;
  return (
    <ScreenStack>
      {meter !== undefined && (
        <Titled title={t("finance.meter")}>
          <FundingMeterView meter={meter} detail base={base} converted={converted} />
        </Titled>
      )}
      {published.any ? (
        <PublishedTotals published={published} meter={meter !== undefined} view={view} costs={costs} income={income} />
      ) : (
        <Unpublished meter={meter !== undefined} />
      )}
    </ScreenStack>
  );
}

/** That nothing is published: the totals, under a meter, or the costs and income. */
function Unpublished({ meter }: { meter: boolean }) {
  const { t } = useFinanceStrings();
  return <FeedNotice lead>{t(meter ? "finance.unpublished_totals" : "finance.unpublished")}</FeedNotice>;
}

/** The totals of what the server publishes, in the reader's window `view`, as `costs` and `income` read them. */
function PublishedTotals({
  published,
  meter,
  view,
  costs,
  income,
}: {
  published: FinancePublished;
  meter: boolean;
  view: FinanceView;
  costs: PublicTotalsRead<CostTotals>;
  income: PublicTotalsRead<IncomeTotals>;
}) {
  const { t } = useFinanceStrings();
  // A side is shown while the instance says it is published and the server has not said since that it is not.
  const costsShown = published.costs !== null && !costs.unpublished;
  const incomeShown = published.income !== null && !income.unpublished;
  if (!costsShown && !incomeShown) return <Unpublished meter={meter} />;
  const reads = [...(costsShown ? [costs] : []), ...(incomeShown ? [income] : [])];
  // What holds its totals stays read: a read again that failed takes nothing away.
  const read = reads.every((r) => r.totals !== undefined);
  // The provider's billing zones, only while the breakdown is published: the totals alone name no provider.
  const sources = published.costs === "breakdown" ? costs.totals?.rules.sources : undefined;
  return (
    <Stack gap="entry-room">
      <FinanceChoices view={view} />
      <Stack gap="entry-line">
        {read ? (
          <TotalsTable
            view={view}
            costs={costsShown ? costs.totals?.periods : undefined}
            income={incomeShown ? income.totals?.periods : undefined}
            balance={costsShown && incomeShown && published.balance}
            sources={sources}
            incomeRules={incomeShown ? income.totals?.rules : undefined}
          />
        ) : (
          <TotalsPlaceholder reads={reads} />
        )}
        {!costsShown && <FeedNotice start>{t("finance.unpublished_costs")}</FeedNotice>}
        {!incomeShown && <FeedNotice start>{t("finance.unpublished_income")}</FeedNotice>}
      </Stack>
      <FinancePages view={view} />
      {read && costsShown && published.costs === "breakdown" && (
        <CostBreakdown view={view} period={costs.totals?.periods.at(-1)} sources={sources ?? []} />
      )}
      {read && incomeShown && published.income === "plans" && (
        <PlanMembers plans={income.totals?.plans} tips={income.totals?.tips === true} />
      )}
    </Stack>
  );
}
