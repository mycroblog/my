// SPDX-License-Identifier: AGPL-3.0-only

// The exchange rates the finance totals are converted at, at /about/costs/rates (ADR-0067 §24), which the converted
// totals of /about/costs, /finance and /admin/finance lead to: what the rates are for, then the rates in use today, a
// row a currency, "1 USD = ¥152.30" in the base currency, over the date it applies from and its source, the
// administrators who entered it or the provider that gave it, linked to the provider's page where it is an https
// address. No history, and nothing of a currency that has no rate (the totals show its amounts unconverted). Whether
// the reader may read the rates is the route's: this is the page once the server answered, or while it is asked.

import {
  digitsOf,
  rateToBase,
  type ExchangeRateInUse,
  type ExchangeRatesInUse,
  type ExchangeRatesRead,
} from "@my/app-data";
import {
  Box,
  dateFormat,
  FeedNotice,
  Placeholder,
  RowItem,
  RowList,
  ScreenStack,
  ScreenTitle,
  Stack,
  TextLink,
} from "@my/design-system";
import type { ReactNode } from "react";
import { useFinanceStrings, type T } from "../finance-totals";
import { ReadPlaceholder } from "../read-placeholder";

/**
 * One unit of a currency in `base`, as the reader's language writes an amount of it, the one rule of every screen of
 * the rates ("¥152.30"): an exact rate with all the digits it was recorded with, at least two after the point and at
 * least the currency's own, never rounded to its minor unit; an inverse to six significant digits.
 */
export function rateText(locale: string, base: string, rate: { rate: string; exact: boolean }): string {
  const least = Math.max(2, digitsOf(base));
  const fraction = rate.rate.split(".")[1]?.length ?? 0;
  const format = new Intl.NumberFormat(
    locale,
    rate.exact
      ? {
          style: "currency",
          currency: base,
          minimumFractionDigits: least,
          maximumFractionDigits: Math.max(least, fraction),
        }
      : { style: "currency", currency: base, maximumSignificantDigits: 6 },
  );
  return format.format(rate.rate as `${number}`);
}

/** The provider's page of a rate from a plugin, where it is an https address; the server never fetches it. */
const providerPage = (rate: ExchangeRateInUse): string | undefined => {
  if (rate.provider_url === undefined) return undefined;
  try {
    return new URL(rate.provider_url).protocol === "https:" ? rate.provider_url : undefined;
  } catch {
    return undefined;
  }
};

/** Where a rate came from: the administrators, or the provider, linked to its page where it has one. */
function Source({ t, rate }: { t: T; rate: ExchangeRateInUse }): ReactNode {
  if (rate.source === "native") return t("finance.rates.by_administrators");
  const name = rate.provider_name ?? "";
  const page = providerPage(rate);
  return page === undefined ? (
    <bdi>{name}</bdi>
  ) : (
    <TextLink href={page} external>
      <bdi>{name}</bdi>
    </TextLink>
  );
}

/** The rates in use, a row a currency: one unit of it in the base currency, over the date it applies from and its source. */
function Rates({ rates }: { rates: ExchangeRatesInUse }): ReactNode {
  const { t, locale } = useFinanceStrings();
  const day = dateFormat(locale, "UTC", { dateStyle: "medium" });
  return (
    <RowList label={t("finance.rates.list")}>
      {rates.rates.map((rate) => {
        const shown = rateToBase(rate, rates.base_currency);
        return (
          <RowItem key={`${rate.from}:${rate.to}`}>
            <Stack gap="hair">
              <Box as="p" text="body" numeric>
                {t("finance.rates.rate", {
                  currency: shown.currency,
                  rate: rateText(locale, rates.base_currency, shown),
                })}
              </Box>
              <Box as="p" text="caption" tone="muted" breaks="phrase">
                {t("finance.rates.since", {
                  // A date of the calendar is no moment: read in UTC, where it is written, and held together.
                  date: day.format(new Date(`${rate.effective_on}T00:00:00Z`)).replace(/ /g, " "),
                })}
                {/* The dot held to the date, so that a line that breaks never starts with it. */}
                {" · "}
                <Source t={t} rate={rate} />
              </Box>
            </Stack>
          </RowItem>
        );
      })}
    </RowList>
  );
}

/**
 * The page of the rates as `read`: its title under the way back (`back`, the route's), what the rates are for, and the
 * rates, or that they load, could not be read, or are none yet. Nothing for a reader who may not read them, whom the
 * route shows that the page is not found.
 */
export function ExchangeRatesScreen({ read, back }: { read: ExchangeRatesRead; back: ReactNode }): ReactNode {
  const { t } = useFinanceStrings();
  if (read.status === "unavailable") return null;
  let shown: ReactNode;
  if (read.status === "pending" || read.status === "error")
    shown = (
      <ReadPlaceholder
        status={read.status}
        loading={t("finance.rates.loading")}
        failed={t("finance.rates.failed")}
        retry={read.status === "error" ? read.retry : noRetry}
        retrying={read.status === "error" && read.retrying}
      />
    );
  else if (read.rates.rates.length === 0)
    shown = <Placeholder place="section" state="empty" icon="exchangeRates" text={t("finance.rates.empty")} />;
  else shown = <Rates rates={read.rates} />;
  return (
    <ScreenStack>
      <Stack gap="entry-line">
        <ScreenTitle back={back}>{t("finance.converted.rates")}</ScreenTitle>
        {read.status === "success" && (
          <FeedNotice start>{t("finance.rates.about", { currency: read.rates.base_currency })}</FeedNotice>
        )}
      </Stack>
      {shown}
    </ScreenStack>
  );
}

const noRetry = () => undefined;
