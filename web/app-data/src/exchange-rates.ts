// SPDX-License-Identifier: AGPL-3.0-only
// The exchange rates the finance totals are converted at (ADR-0067 §24): while the instance has a base currency, each
// total and breakdown line comes with its amount converted to it (`ConvertedMoney`, an estimate), and the rates in use
// today, one a currency with its effective date and its source, are read by everyone where the costs or the income are
// public (`GET /instance/exchange_rates`), and otherwise by a holder of `view_finance` or `manage_finance`
// (`GET /finance/exchange_rates`). Both answer 404 where nothing is converted (no base currency) and the first also
// where both sides are private. A rate is a decimal string, recorded in either direction of its pair: the page writes
// one unit of the other currency in the base currency, the inverse of a rate recorded from the base currency.
import { ProblemError, type components } from "@mycroblog/mykit";
import { useQuery } from "@tanstack/react-query";
import { viewerQuery } from "./accounts";
import type { AppData } from "./app-data";
import { useAppData } from "./provider";
import { retryingOf } from "./reads";
import { rightsOf } from "./rights";

type Schemas = components["schemas"];

/** An amount converted to the base currency, an estimate, and the amounts of currencies with no rate it leaves out. */
export type ConvertedMoney = Schemas["ConvertedMoney"];
/** The rates in use today and the base currency they convert to. */
export type ExchangeRatesInUse = Schemas["ExchangeRatesInUse"];
/** A rate in use: its pair as recorded, the rate, the date it is in effect from, and where it came from. */
export type ExchangeRateInUse = Schemas["ExchangeRateInUse"];

/** The rates the public totals use (a 404 without a base currency, or where neither side is public). */
export function publicExchangeRatesQuery({ queries }: AppData) {
  return queries.queryOptions("get", "/instance/exchange_rates");
}

/** The rates the totals use, for a holder of `view_finance` or `manage_finance` (a 404 without a base currency). */
export function financeExchangeRatesQuery({ queries }: AppData) {
  return queries.queryOptions("get", "/finance/exchange_rates");
}

const notFound = (error: unknown) => error instanceof ProblemError && error.status === 404;

/**
 * The rates as a page reads them: until the server answered, when they could not be read (with the reader's Try
 * again), when the reader may not read them or nothing is converted (`unavailable`: a 404, or a 403), or the rates.
 */
export type ExchangeRatesRead =
  | { readonly status: "pending" }
  | { readonly status: "error"; readonly retry: () => void; readonly retrying: boolean }
  | { readonly status: "unavailable" }
  | { readonly status: "success"; readonly rates: ExchangeRatesInUse };

type Query = {
  data: ExchangeRatesInUse | undefined;
  status: "pending" | "error" | "success";
  error: unknown;
  isFetching: boolean;
  isFetchedAfterMount: boolean;
  refetch: () => unknown;
};

function readOfQuery(query: Query): ExchangeRatesRead {
  if (notFound(query.error) || (query.error instanceof ProblemError && query.error.status === 403))
    return { status: "unavailable" };
  if (query.data !== undefined) return { status: "success", rates: query.data };
  if (query.status === "error" || retryingOf(query))
    return {
      status: "error",
      retry: () => {
        void query.refetch();
      },
      retrying: retryingOf(query),
    };
  return { status: "pending" };
}

/**
 * The rates in use, for the page of the rates: the public ones; where the server answers that it publishes none and
 * the reader has a session (`signedIn`) with `view_finance` or `manage_finance`, theirs. Without a session nothing but
 * the public ones is read.
 */
export function useExchangeRates(signedIn: boolean): ExchangeRatesRead {
  const data = useAppData();
  const shown = useQuery(publicExchangeRatesQuery(data));
  const unpublished = notFound(shown.error);
  const viewer = useQuery({ ...viewerQuery(data), enabled: signedIn && unpublished });
  const finance = signedIn && viewer.data !== undefined && rightsOf(viewer.data.permissions).finance;
  const theirs = useQuery({ ...financeExchangeRatesQuery(data), enabled: unpublished && finance });
  if (!unpublished) return readOfQuery(shown);
  if (!signedIn) return { status: "unavailable" };
  // The viewer is read to know whether they may read theirs: until then the page loads; a viewer that could not be
  // read leaves the public answer, which is that there is none.
  if (viewer.data === undefined) return viewer.status === "error" ? { status: "unavailable" } : { status: "pending" };
  return finance ? readOfQuery(theirs) : { status: "unavailable" };
}

/**
 * The base currency the public totals and the funding meter are converted to, while the public rates answer (a base
 * currency, and a side public); undefined while they do not, until they answered, and while `enabled` is false.
 */
export function usePublicBaseCurrency(enabled = true): string | undefined {
  return useQuery({ ...publicExchangeRatesQuery(useAppData()), enabled }).data?.base_currency;
}

/**
 * A rate in use as one unit of its other currency in the base currency (`base`): the rate as recorded where it was
 * recorded into the base currency (`exact`), its inverse where it was recorded from it, which the page rounds.
 */
export function rateToBase(
  rate: Pick<ExchangeRateInUse, "from" | "to" | "rate">,
  base: string,
): { readonly currency: string; readonly rate: string; readonly exact: boolean } {
  if (rate.to === base || rate.from !== base) return { currency: rate.from, rate: rate.rate, exact: true };
  return { currency: rate.to, rate: String(1 / Number(rate.rate)), exact: false };
}
