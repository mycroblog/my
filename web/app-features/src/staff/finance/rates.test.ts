// SPDX-License-Identifier: AGPL-3.0-only

// What the administrators' screens of the exchange rates compute before they draw (ADR-0067 §24, #4001): the
// warnings, of the currencies the totals hold with no rate and, from a plugin, of rates more than 3 days old; the pair
// an address names; a rate written in the currency it is worth. Unit tests, without a DOM; what the screens show of
// them is the route tests' (web/app/src/exchange-rates.dom.test.tsx).

import { expect, test } from "bun:test";
import type { ExchangeRate, ExchangeRateList } from "@my/app-data";
import { rateText } from "../../finance/rates";
import { rateWarningsOf } from "./rates";
import { ratePairOf } from "./load";

/** A rate of one `from` in `rate` yen, in effect from `on`, entered or from the plugin of Example FX. */
const rate = (from: string, value: string, on: string, source: ExchangeRate["source"] = "native"): ExchangeRate => ({
  id: `${from}-${on}`,
  from,
  to: "JPY",
  rate: value,
  effective_on: on,
  source,
  ...(source === "plugin" ? { provider_name: "Example FX", provider_url: "https://fx.example" } : {}),
  recorded_at: `${on}T09:00:00Z`,
});

/** The rates in use of a server whose base currency is yen. */
const listOf = (source: ExchangeRate["source"], rates: readonly ExchangeRate[]): ExchangeRateList => ({
  base_currency: "JPY",
  source,
  rates: [...rates],
});

const today = "2026-12-09";

test("a currency the totals hold with no rate is one warning, naming every such currency and the base", () => {
  const list = listOf("native", [rate("EUR", "163.1", "2026-11-15")]);
  const missing = [
    { from: "GBP", to: "JPY" },
    { from: "USD", to: "JPY" },
  ];
  expect(rateWarningsOf(list, missing, today)).toEqual([
    { kind: "missing", currencies: ["GBP", "USD"], base: "JPY", source: "native", provider: undefined },
  ]);
  expect(rateWarningsOf(list, [], today)).toEqual([]);
});

test("a plugin's latest rate more than 3 days old warns, with its date and provider; 3 days is not too old", () => {
  const plugin = (on: string) =>
    listOf("plugin", [rate("EUR", "162.95", "2026-11-20", "plugin"), rate("USD", "151.84", on, "plugin")]);
  expect(rateWarningsOf(plugin("2026-12-06"), [], today)).toEqual([]);
  expect(rateWarningsOf(plugin("2026-12-05"), [], today)).toEqual([
    { kind: "stale", on: "2026-12-05", provider: "Example FX" },
  ]);
});

test("the administrators' own rates are never old, however long ago they were entered", () => {
  expect(rateWarningsOf(listOf("native", [rate("USD", "146.55", "2025-01-01")]), [], today)).toEqual([]);
});

test("a plugin's old rates and a missing currency are two warnings, the missing one first", () => {
  const list = listOf("plugin", [rate("USD", "151.84", "2026-12-01", "plugin")]);
  expect(rateWarningsOf(list, [{ from: "CHF", to: "JPY" }], today).map((w) => w.kind)).toEqual(["missing", "stale"]);
});

test("no rates read yet warn of nothing", () => {
  expect(rateWarningsOf(undefined, [{ from: "USD", to: "JPY" }], today)).toEqual([]);
});

test("an address names a pair as its two codes joined by a hyphen, in capitals", () => {
  expect(ratePairOf("USD-JPY")).toEqual({ from: "USD", to: "JPY" });
  expect(ratePairOf("usd-jpy")).toEqual({ from: "USD", to: "JPY" });
  for (const segment of ["USDJPY", "US-JPY", "USD-JPY-EUR", "", "USD-"]) expect(ratePairOf(segment)).toBeUndefined();
});

test("a rate is written in the currency it is worth, its decimals kept", () => {
  expect(rateText("en", "JPY", { rate: "152.3", exact: true })).toBe("¥152.30");
  expect(rateText("en", "USD", { rate: "0.0066", exact: true })).toBe("$0.0066");
  expect(rateText("en", "USD", { rate: "1.123456789012", exact: true })).toContain("1.123456789012");
});
