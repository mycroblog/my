// SPDX-License-Identifier: AGPL-3.0-only

// The server's costs and income as it publishes them to everyone, at /about/costs (ADR-0067 §8, §17, §22, §25; FR-902,
// FR-903, FR-905, FR-917), signed in or not: this month's funding meter where the server shows it, then one month at
// the centre and every month under it (month.tsx), as far as each side is published, each amount led by its amount
// converted where the server has a base currency (with the way to the rates in use); the costs by category and
// provider where the breakdown is published; the members of each plan where they are. Never who paid what; and where a
// side is not published, the page says so and reads nothing of it. A side the server stops publishing while the page
// is open (its totals answered 404) is not published from then on: nothing of what was read stays, and the instance is
// read again. The meter's amounts are in the base currency the totals are converted to, which they name: the page asks
// nothing more for it.

import {
  useFinancePublished,
  useFundingMeter,
  usePublicCostTotals,
  usePublicIncomeTotals,
  type ConvertedMoney,
  type FundingMeter,
  type Money,
} from "@my/app-data";
import { FeedNotice, Placeholder, ScreenStack, ScreenTitle } from "@my/design-system";
import type { ReactNode } from "react";
import { baseOf, useFinanceStrings, useToday } from "../finance-totals";
import { MeterPart, monthQueries, MonthsScreen, SideNotices, type MonthPlace } from "./month";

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

/** The page of the server's published costs and income, at the month of `place`, under `title`, where it is given. */
export function PublicFinanceScreen({ place, title }: { place: MonthPlace; title?: string | undefined }): ReactNode {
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
  const head = title === undefined ? null : <ScreenTitle>{title}</ScreenTitle>;
  if (published === undefined)
    return (
      <ScreenStack>
        {head}
        <Placeholder place="section" state="loading" shape="row" label={t("finance.loading")} />
      </ScreenStack>
    );
  const meterPart = meter === undefined ? null : <MeterPart meter={meter} base={base} converted={converted} />;
  // A side is shown while the instance says it is published and the server has not said since that it is not.
  const costsShown = costsOn && !costs.unpublished && !yearCosts.unpublished;
  const incomeShown = incomeOn && !income.unpublished && !yearIncome.unpublished;
  if (!costsShown && !incomeShown)
    return (
      <ScreenStack>
        {head}
        {meterPart}
        <FeedNotice lead>{t(meter === undefined ? "finance.unpublished" : "finance.unpublished_totals")}</FeedNotice>
      </ScreenStack>
    );
  return (
    <MonthsScreen
      head={head}
      place={place}
      today={today}
      reads={[...(costsShown ? [costs, yearCosts] : []), ...(incomeShown ? [income, yearIncome] : [])]}
      meter={meterPart}
      notices={<SideNotices costs={costsShown} income={incomeShown} />}
      data={{
        costs: costsShown ? costs.totals?.periods : undefined,
        income: incomeShown ? income.totals?.periods : undefined,
        yearCosts: costsShown ? yearCosts.totals?.periods : undefined,
        yearIncome: incomeShown ? yearIncome.totals?.periods : undefined,
        balance: costsShown && incomeShown && published.balance,
        breakdown: published.costs === "breakdown",
        // The provider's billing zones, only while the breakdown is published: the totals alone name no provider.
        sources: published.costs === "breakdown" ? costs.totals?.rules.sources : undefined,
        incomeRules: incomeShown ? income.totals?.rules : undefined,
        plans: incomeShown && published.income === "plans" ? income.totals?.plans : undefined,
        tips: income.totals?.tips === true,
      }}
    />
  );
}
