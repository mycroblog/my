// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the finance's routes read, and the query of an address they read by: in a module apart from the
// screens, whose code loads only when one opens, since the app loads the loaders with the page.

import {
  loadAdminSettings,
  loadBillingImports,
  loadCostItem,
  loadCostItems,
  loadExchangeRateHistory,
  loadExchangeRates,
  viewerQuery,
  type AppData,
  type ExchangeRatePair,
} from "@my/app-data";
import type { StaffSearch } from "../entries";
import { cursorOf } from "../address";

/** Reads the cost item of `id`, for the route's loader. */
export const loadCostItemScreen = (data: AppData, id: string): Promise<void> => loadCostItem(data, id);

/** Reads the page of the cost items the address asks for, for the route's loader. */
export const loadCostItemsScreen = (data: AppData, search: StaffSearch): Promise<void> =>
  loadCostItems(data, cursorOf(search));

/** Reads the state of the billing imports, for the route's loader. */
export const loadBillingImportsScreen = (data: AppData): Promise<void> => loadBillingImports(data);

/** Reads what the screen shows, for the route's loader: the settings, for a holder of `manage_settings`. */
export async function loadFinancePublication(data: AppData): Promise<void> {
  const viewer = await data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
  if (viewer?.permissions.includes("manage_settings") === true) await loadAdminSettings(data);
}

/** The two codes of a pair's address (`USD-JPY`), as it writes them, in capitals. */
export const codesOf = (segment: string): ExchangeRatePair => {
  const [from = "", to = ""] = segment.toUpperCase().split("-");
  return { from, to };
};

/** The pair of a pair's address (`USD-JPY`); undefined for an address that is not two codes of three letters. */
export function ratePairOf(segment: string): ExchangeRatePair | undefined {
  return /^[A-Za-z]{3}-[A-Za-z]{3}$/.test(segment) ? codesOf(segment) : undefined;
}

// ---- The rates' screen ------------------------------------------------------------------------------------------------

/** Reads the rates in effect, for the route's loader. */
export const loadExchangeRatesScreen = (data: AppData): Promise<void> => loadExchangeRates(data);

// ---- A pair's history -------------------------------------------------------------------------------------------------

/** Reads the rates in effect and the page of the pair's history the address asks for, for the route's loader. */
export async function loadExchangeRatePairScreen(data: AppData, segment: string, search: StaffSearch): Promise<void> {
  const pair = ratePairOf(segment);
  await (pair === undefined ? loadExchangeRates(data) : loadExchangeRateHistory(data, pair, cursorOf(search)));
}
