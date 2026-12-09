// SPDX-License-Identifier: AGPL-3.0-only

// The funding meter of this month (ADR-0067 §22, FR-905), as /about, the column beside the timeline and the page of
// the server's costs and income show it, alike: the share of the month's target its income reaches, and under it what
// the share is of. Where the server publishes the amounts, that is the monthly goal the administrators set, by its
// amount ("of the ¥20,000 monthly goal"), or the month's costs, with the currency they are counted in (income in
// another counts for nothing, and the share is no balance of the month); where it publishes the share alone, which does
// not say which, the month's target. While the month's costs hold an estimate, that it may change: the one place the
// page says it. The page says more under it: the income and the target where the server publishes the amounts, and
// whether the target is the month's costs or the administrators' goal, apart from them. Where the server has a base
// currency (ADR-0067 §24), which the page's converted totals name, those amounts are in it, the income converted (an
// estimate, marked ≈, as the target is where it is the month's costs); the line on ≈ is the month's statement's.

import type { FundingMeter, Money } from "@my/app-data";
import { Box, dateFormat, Meter, Stack } from "@my/design-system";
import type { ReactNode } from "react";
import { moneyText, useFinanceStrings, type T } from "../finance-totals";

/** A line under the meter. */
function Line({ children }: { children: ReactNode }) {
  return (
    <Box as="p" text="caption" tone="muted" breaks="phrase">
      {children}
    </Box>
  );
}

/** What the share is of, under it: the administrators' goal by its amount, the month's costs, or the month's target. */
function captionOf(t: T, locale: string, meter: FundingMeter): string {
  // The month of a date of the calendar, which is no moment: read where it is written, in UTC.
  const month = dateFormat(locale, "UTC", { month: "long" }).format(new Date(`${meter.starts_on}T00:00:00Z`));
  const covered = meter.covered ? "yes" : "no";
  if (meter.target === undefined || meter.target_is_costs === undefined)
    return t("finance.meter.caption_target", { covered, month });
  if (!meter.target_is_costs)
    return t("finance.meter.caption_goal", { covered, target: moneyText(locale, meter.target) });
  return t("finance.meter.caption_in", { covered, month, currency: meter.target.currency });
}

/**
 * The funding meter of `meter`'s month; `detail`, with what the page says under it, its amounts in `base`, the base
 * currency of the page's totals, where they have one. `converted`: whether the month's income, and its costs, held an
 * amount in another currency that was converted, as the page's totals tell; an amount is marked ≈ only where it was
 * (the target only where it is the costs), as a cell of the totals is. Unknown, both count as converted.
 */
export function FundingMeterView({
  meter,
  detail = false,
  base,
  converted,
}: {
  meter: FundingMeter;
  detail?: boolean | undefined;
  base?: string | undefined;
  converted?: { income: boolean; costs: boolean } | undefined;
}) {
  const { t, locale } = useFinanceStrings();
  const caption = captionOf(t, locale, meter);
  const shown = (
    <Meter
      value={meter.percent / 100}
      label={t("finance.meter.label")}
      caption={
        meter.estimated ? (
          // The estimate is a sentence of its own, on its own line under the caption.
          <>
            {caption}
            <br />
            {t("finance.meter.estimated")}
          </>
        ) : (
          caption
        )
      }
    />
  );
  if (!detail) return shown;
  const incomeMarked = base !== undefined && (converted?.income ?? true);
  const targetMarked = base !== undefined && meter.target_is_costs === true && (converted?.costs ?? true);
  return (
    <Stack gap="entry-line">
      {shown}
      {meter.income !== undefined && meter.target !== undefined && (
        <Line>
          {t("finance.meter.amounts", {
            income: estimate(locale, meter.income, incomeMarked),
            target: estimate(locale, meter.target, targetMarked),
          })}
        </Line>
      )}
      {meter.target_is_costs !== undefined && (
        <Line>{t(meter.target_is_costs ? "finance.meter.target_costs" : "finance.meter.target_goal")}</Line>
      )}
    </Stack>
  );
}

/** `money` as the reader's language writes it, marked ≈ where it is `converted`, an estimate. */
const estimate = (locale: string, money: Money, converted: boolean) =>
  `${converted ? "≈ " : ""}${moneyText(locale, money)}`;
