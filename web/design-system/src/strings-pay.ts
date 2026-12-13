// SPDX-License-Identifier: AGPL-3.0-only

// The design system's strings that the payment entry renders, in every locale, imported with the page
// (messages-pay.gen.ts, the pageStrings of package.json): the entry loads no module on demand (ADR-0074 §11), and the
// pseudo-locales and en, which the catalog holds already, are not in it.

import { stringsIn } from "./locale";
import { messages } from "./messages-pay.gen";

/** Reads the design system's strings of the payment entry in every locale from now on. */
export const readPayLocales = (): void => {
  stringsIn.add(messages);
};
