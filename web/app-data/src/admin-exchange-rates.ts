// SPDX-License-Identifier: AGPL-3.0-only
// The exchange rates as a holder of `manage_finance` keeps them (ADR-0067 §24): the rate of each pair in effect today
// (UTC), with the base currency and where the rates come from (entered by hand, `native`, or a plugin's); the history
// of a pair, the last recorded first, a page at a time; and a rate entered by hand from a date. A rate added reads
// again the rates, the pair's history, every total (which it converts) and the public pages of the rates.
import type { components } from "@mycroblog/mykit";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import type { AppData } from "./app-data";
import { answered, financeTotalsChanged, oneRead, type OneRead } from "./finance-admin";
import { useAppData } from "./provider";
import { pageOf, type StaffPage } from "./staff-reads";

type Schemas = components["schemas"];

/** A recorded exchange rate: one unit of `from` is worth `rate` units of `to` from `effective_on` on. */
export type ExchangeRate = Schemas["ExchangeRate"];
/** The rates in effect today, the base currency, and where the rates come from. */
export type ExchangeRateList = Schemas["ExchangeRateList"];
/** Two currencies of a rate: one unit of `from` in units of `to`. */
export type ExchangeRatePair = Schemas["ExchangeRatePair"];
/** Where the rates come from: entered by the holders of `manage_finance`, or a plugin of the operator's. */
export type ExchangeRateSource = Schemas["ExchangeRateSource"];
/** A rate to record, from `effective_on` (today in UTC where left out). */
export type ExchangeRateDraft = Schemas["ExchangeRateCreateRequest"];

/** Whether `rate` is a rate as the server takes it: a plain decimal above zero, at most 12 digits each side. */
export function rateFits(rate: string): boolean {
  const written = rate.trim();
  return /^\d{1,12}(\.\d{1,12})?$/.test(written) && /[1-9]/.test(written);
}

/** The rates in effect today. */
export function exchangeRatesQuery({ queries }: AppData) {
  return queries.queryOptions("get", "/admin/exchange_rates");
}

/** The page of the history of `pair` after `cursor` (the first without one); every page's key under the pair's. */
export function exchangeRateHistoryQuery({ queries }: AppData, pair: ExchangeRatePair, cursor?: string) {
  return queries.queryOptions("get", "/admin/exchange_rates/{from}/{to}", {
    params: { path: { from: pair.from, to: pair.to }, ...(cursor === undefined ? {} : { query: { cursor } }) },
  });
}

/** The rates in effect today, the base currency, and where the rates come from. */
export function useAdminExchangeRates(): OneRead<ExchangeRateList> {
  return oneRead(useQuery(exchangeRatesQuery(useAppData())));
}

/**
 * The page of the history of `pair` after `cursor`, the last recorded first; the page shown before stays. `invalid`
 * says a code of the pair that is no currency (400).
 */
export function useExchangeRateHistory(pair: ExchangeRatePair, cursor?: string): StaffPage<ExchangeRate> {
  return pageOf(
    useQuery({ ...exchangeRateHistoryQuery(useAppData(), pair, cursor), placeholderData: keepPreviousData }),
  );
}

/** Reads the rates in effect, for a route's loader. */
export async function loadExchangeRates(data: AppData): Promise<void> {
  await data.queryClient.query(exchangeRatesQuery(data)).catch(() => undefined);
}

/** Reads the rates in effect and the page of the history of `pair` after `cursor`, for a route's loader. */
export async function loadExchangeRateHistory(data: AppData, pair: ExchangeRatePair, cursor?: string): Promise<void> {
  await Promise.all([
    loadExchangeRates(data),
    data.queryClient.query(exchangeRateHistoryQuery(data, pair, cursor)).catch(() => undefined),
  ]);
}

/** The paths of what a new rate changes besides the totals: the rates, every pair's history, the public rates. */
const ratePaths = new Set([
  "/admin/exchange_rates",
  "/admin/exchange_rates/{from}/{to}",
  "/instance/exchange_rates",
  "/finance/exchange_rates",
]);

/**
 * Records `draft`, a rate entered by hand, and reads again the rates, the histories, every total and the public rates.
 * Resolves with the rate as the server recorded it; rejects with the server's problem: a 422 naming `from`, `to`,
 * `rate` or `effective_on`, or a 409 while a plugin gives the rates (the rates are then read again, which say so).
 */
export async function addExchangeRate(data: AppData, draft: ExchangeRateDraft): Promise<ExchangeRate> {
  const changed = () => {
    void data.queryClient.invalidateQueries({ predicate: ({ queryKey }) => ratePaths.has(String(queryKey[1])) });
  };
  const answer = await data.api.POST("/admin/exchange_rates", { body: draft }).catch((e: unknown) => {
    if (answered(e, 409)) changed();
    throw e;
  });
  const rate = answer.data;
  if (rate === undefined) throw new Error("app-data: a new exchange rate answered without the rate");
  changed();
  financeTotalsChanged(data);
  return rate;
}

/** Records a rate entered by hand, for a screen. */
export function useAddExchangeRate(): (draft: ExchangeRateDraft) => Promise<ExchangeRate> {
  const data = useAppData();
  return (draft) => addExchangeRate(data, draft);
}

/** The rate of `pair` among the rates in effect `rates`, in the direction it was recorded; undefined for none. */
export const rateInUse = (rates: readonly ExchangeRate[], pair: ExchangeRatePair): ExchangeRate | undefined =>
  rates.find((r) => r.from === pair.from && r.to === pair.to);
