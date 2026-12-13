// SPDX-License-Identifier: AGPL-3.0-only

// The strings that the payment entry renders, in every locale, imported with the page: the features' payment pages
// (messages-pay.gen.ts, the pageStrings of package.json) and the design system's, with no other feature's, so that a
// string added elsewhere in the app does not weigh on the page (ADR-0074 §11).

import { readPayLocales as readDesignSystemLocales } from "@my/design-system/strings-pay";
import { stringsIn } from "./locale";
import { messages } from "./messages-pay.gen";

/** Reads the strings of the payment entry in every locale from now on. */
export const readPayLocales = (): void => {
  stringsIn.add(messages);
  readDesignSystemLocales();
};
