// SPDX-License-Identifier: AGPL-3.0-only

// The design system's strings of the payment entry: every message, in every locale the catalog translates, the same
// as the full catalog's, and no pseudo-locale.

import { expect, test } from "bun:test";
import { messages as every } from "./messages-every.gen";
import { messages as pay } from "./messages-pay.gen";

test("the payment entry reads every design system message of every translated locale, and no pseudo-locale", () => {
  const real = Object.keys(every)
    .filter((locale) => locale !== "en" && !["en-XA", "ar-XB"].includes(locale))
    .toSorted();
  expect(Object.keys(pay).toSorted()).toEqual(real);
  for (const locale of real) expect(pay[locale]).toEqual(every[locale]);
});
