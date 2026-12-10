// SPDX-License-Identifier: AGPL-3.0-only

// What the finance screens compute from the API's answer before they draw it: today in the reader's zone, whether a
// line is an imported provider's however an operator spelled it, how an amount is written, and the base currency of
// the totals. Unit tests, without a DOM.

import { expect, test } from "bun:test";
import { baseOf, importedProvider, moneyText, todayIn } from "./finance-totals";

test("today is the date of the reader's zone, ahead of UTC's east of it", () => {
  const at = new Date("2026-11-30T16:00:00Z");
  expect(todayIn("UTC", at)).toBe("2026-11-30");
  expect(todayIn("Asia/Tokyo", at)).toBe("2026-12-01");
});

test("a line is an imported provider's in any spelling the server groups with it (NFKC, lower case)", () => {
  const sources = [{ source: "aws" as const, provider: "AWS", time_zone: "UTC" }];
  expect(importedProvider(sources, "aws")).toBe(true);
  expect(importedProvider(sources, "ＡＷＳ")).toBe(true);
  expect(importedProvider(sources, "Sakura Cloud")).toBe(false);
});

test("an amount is written with its currency's digits as the server keeps them, not Intl's", () => {
  // Intl (CLDR) writes the Iraqi dinar and the Hungarian forint with no decimals; ISO 4217 gives them 3 and 2.
  expect(moneyText("en", { amount: "12.345", currency: "IQD" })).toContain("12.345");
  expect(moneyText("en", { amount: "1000.50", currency: "HUF" })).toContain("1,000.50");
  expect(moneyText("en", { amount: "1650", currency: "JPY" })).toBe("¥1,650");
});

test("the base currency of the totals is that of the first amount converted, and none where nothing is", () => {
  const yen = { amount: { amount: "19150", currency: "JPY" }, unconverted: [] };
  expect(baseOf([undefined, yen])).toBe("JPY");
  expect(baseOf([undefined, undefined])).toBeUndefined();
  expect(baseOf([])).toBeUndefined();
});

test("a negative amount is written with the minus sign, not the hyphen-minus", () => {
  expect(moneyText("en", { amount: "-1650", currency: "JPY" })).toBe("\u2212¥1,650");
  expect(moneyText("ja", { amount: "-1650", currency: "JPY" })).toBe("\u2212￥1,650");
});
