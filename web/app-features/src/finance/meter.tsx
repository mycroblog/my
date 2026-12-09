// SPDX-License-Identifier: AGPL-3.0-only

// The funding meter of this month (ADR-0067 §22, FR-905), as the column beside the timeline shows it and as the page
// of the server's costs and income does: the share of the month's target its income covers, the month and whether it
// is covered, the currency it counts in where the server publishes its amounts (income in another counts for nothing,
// and the share is no balance of the month), and, while the month's costs hold an estimate, that it may change: the
// one place the page says it. The page says more under it: the income and the target where the server publishes the
// amounts, as toward the monthly goal the administrators set where the target is theirs (not the month's costs, which
// the page's figures show), and that the target is the month's costs where it is. Where the server has a base currency (ADR-0067 §24),
// which the page's converted totals name, those amounts are in it, the income converted (an estimate, marked ≈, as the
// target is where it is the month's costs), and a line under them says so and leads to the rates in use.

import type { FundingMeter, Money } from "@my/app-data";
import { Box, dateFormat, Meter, Stack } from "@my/design-system";
import type { ReactNode } from "react";
import { convertedWords, moneyText, useFinanceStrings } from "../finance-totals";

/** A line under the meter. */
function Line({ children }: { children: ReactNode }) {
  return (
    <Box as="p" text="caption" tone="muted" breaks="phrase">
      {children}
    </Box>
  );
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
  const amounts = detail && meter.income !== undefined && meter.target !== undefined;
  // The month of a date of the calendar, which is no moment: read where it is written, in UTC.
  const month = dateFormat(locale, "UTC", { month: "long" }).format(new Date(`${meter.starts_on}T00:00:00Z`));
  const covered = meter.covered ? "yes" : "no";
  const caption =
    meter.target === undefined
      ? t("finance.meter.caption", { covered, month })
      : t("finance.meter.caption_in", { covered, month, currency: meter.target.currency });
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
          {t(meter.target_is_costs === true ? "finance.meter.amounts" : "finance.meter.goal", {
            income: estimate(locale, meter.income, incomeMarked),
            target: estimate(locale, meter.target, targetMarked),
          })}
        </Line>
      )}
      {meter.target_is_costs === true && <Line>{t("finance.meter.target_costs")}</Line>}
      {amounts && base !== undefined && (incomeMarked || targetMarked) && (
        <Line>
          <span aria-hidden="true">≈{"\u00a0"}</span>
          {convertedWords(t, base)?.note}
        </Line>
      )}
    </Stack>
  );
}

/** `money` as the reader's language writes it, marked ≈ where it is `converted`, an estimate. */
const estimate = (locale: string, money: Money, converted: boolean) =>
  `${converted ? "≈\u00a0" : ""}${moneyText(locale, money)}`;
