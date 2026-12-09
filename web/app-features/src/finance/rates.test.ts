// SPDX-License-Identifier: AGPL-3.0-only

// How the page of the exchange rates in use writes a rate (ADR-0067 §24, #4000): one unit of a currency in the base
// currency, a rate the server recorded that way as it was recorded, and one turned round from the other direction
// shortened to what a reader can compare. Unit tests, without a DOM.

import { expect, test } from "bun:test";
import { rateToBase } from "@my/app-data";
import { rateText } from "./rates";

test("a rate recorded toward the base currency is written with its digits, two after the point at least", () => {
  expect(rateText("en", "JPY", { rate: "152.3", exact: true })).toBe("¥152.30");
  expect(rateText("en", "USD", { rate: "0.0066", exact: true })).toBe("$0.0066");
  expect(rateText("ja", "JPY", { rate: "152.3", exact: true })).toBe("￥152.30");
});

test("a rate turned round from the other direction is shortened, and stays within a ten-thousandth of it", () => {
  const turned = rateToBase({ from: "JPY", to: "USD", rate: "0.0066" }, "JPY");
  expect(turned.exact).toBe(false);
  const text = rateText("en", "JPY", turned);
  const value = Number(text.replace(/[^\d.]/g, ""));
  expect(text).toStartWith("¥");
  expect(text.length).toBeLessThan(`¥${turned.rate}`.length);
  expect(Math.abs(value - 1 / 0.0066) / (1 / 0.0066)).toBeLessThan(1e-4);
});
