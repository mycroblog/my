// SPDX-License-Identifier: AGPL-3.0-only

// The features' strings of the payment entry: in every locale the catalog translates, each pay.* message its screens
// render, the same as the full catalog's, and no pseudo-locale.

import type { Messages } from "@lingui/core";
import { expect, test } from "bun:test";
import { messages as every } from "./messages-every.gen";
import { messages as pay } from "./messages-pay.gen";

const real = (all: Readonly<Record<string, Messages>>) =>
  Object.keys(all)
    .filter((locale) => locale !== "en" && !["en-XA", "ar-XB"].includes(locale))
    .toSorted();

test("the payment entry reads the features' pay.* messages of every translated locale, and no other", () => {
  expect(Object.keys(pay).toSorted()).toEqual(real(every));
  for (const locale of real(every)) {
    const want = Object.fromEntries(Object.entries(every[locale] ?? {}).filter(([id]) => id.startsWith("pay.")));
    expect(Object.keys(want).length).toBeGreaterThan(0);
    expect(pay[locale]).toEqual(want);
  }
});
