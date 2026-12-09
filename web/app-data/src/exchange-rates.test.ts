// SPDX-License-Identifier: AGPL-3.0-only

// The exchange rates as data (ADR-0067 §24; #4000, #4001): a rate turned toward the base currency, the inverse where
// it was recorded the other way; which rate a form takes before it is sent, as the API's decimal string allows
// (api/spec/components/schemas/ExchangeRateValue.yaml); the rate in use of a pair; and what a rate added reads again,
// so that no view of the rates or of the totals converted at them shows the figures of before.

import { expect, test } from "bun:test";
import { addExchangeRate, rateFits, rateInUse, rateToBase, type ExchangeRate } from "./index";
import { fakeData } from "./test/data";

test("a rate recorded toward the base currency is used as it is, and one recorded from it is turned round", () => {
  expect(rateToBase({ from: "USD", to: "JPY", rate: "152.3" }, "JPY")).toEqual({
    currency: "USD",
    rate: "152.3",
    exact: true,
  });
  const turned = rateToBase({ from: "JPY", to: "EUR", rate: "0.008" }, "JPY");
  expect(turned.currency).toBe("EUR");
  expect(turned.exact).toBe(false);
  expect(Number(turned.rate)).toBeCloseTo(125, 9);
});

test("a form takes a decimal above zero of at most 12 digits before the point and 12 after it", () => {
  for (const fits of ["150", "0.0067", "123456789012", "1.123456789012", "000.5"])
    expect([fits, rateFits(fits)]).toEqual([fits, true]);
  for (const refused of ["0", "0.000", "-1", "1.", ".5", "1e3", "1,000", "abc", "", "1234567890123", "1.1234567890123"])
    expect([refused, rateFits(refused)]).toEqual([refused, false]);
});

/** A rate of one `from` in `to`, recorded by the administrators. */
const rate = (from: string, to: string, value: string, on: string): ExchangeRate => ({
  id: `${from}-${to}-${on}`,
  from,
  to,
  rate: value,
  effective_on: on,
  source: "native",
  recorded_at: `${on}T09:00:00Z`,
});

test("the rate in use of a pair is its own direction's, never its inverse's", () => {
  const rates = [rate("EUR", "JPY", "163.1", "2026-11-15"), rate("USD", "JPY", "152.3", "2026-12-01")];
  expect(rateInUse(rates, { from: "USD", to: "JPY" })?.rate).toBe("152.3");
  expect(rateInUse(rates, { from: "JPY", to: "USD" })).toBeUndefined();
  expect(rateInUse(rates, { from: "GBP", to: "JPY" })).toBeUndefined();
});

type Data = ReturnType<typeof fakeData>["data"];

/** The reads that a new rate changes: the rates of every reader, and the totals converted at them. */
const ratesViews = [
  "/admin/exchange_rates",
  "/instance/exchange_rates",
  "/finance/exchange_rates",
  "/admin/cost_totals",
  "/admin/income_totals",
  "/finance/cost_totals",
  "/finance/income_totals",
  "/instance/cost_totals",
  "/instance/income_totals",
] as const;

/** Puts a read of each of `paths` in the cache, and tells which of them a write marked stale. */
function seeded(data: Data, paths: readonly string[]) {
  for (const path of paths) data.queryClient.setQueryData(["get", path, {}], { seeded: path });
  return () => paths.filter((path) => data.queryClient.getQueryState(["get", path, {}])?.isInvalidated === true);
}

test("a rate added is recorded, and every view of the rates and of the converted totals is read again", async () => {
  const { data } = fakeData({ viewer: "hana", financeAdmin: { rates: "native" } });
  const stale = seeded(data, ratesViews);
  const added = await addExchangeRate(data, { from: "GBP", to: "JPY", rate: "191.4", effective_on: "2026-12-01" });
  expect(added).toMatchObject({ from: "GBP", to: "JPY", rate: "191.4", effective_on: "2026-12-01", source: "native" });
  expect(stale()).toEqual([...ratesViews]);
});
