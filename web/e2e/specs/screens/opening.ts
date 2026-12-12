// SPDX-License-Identifier: AGPL-3.0-only

// The page of an app whose server has not said yet whether the browser has a session (#4072): why nothing shows, and a
// button that asks anew. It stands alone, with no screen of the app around it.

import type { Locator, Page } from "@playwright/test";

/** The button's words in each language of the specs. */
const tryAgain = { en: "Try again", ja: "もう一度試す" } as const;

export class Opening {
  readonly page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  /** The button that asks the server anew, in `language`. */
  tryAgain(language: keyof typeof tryAgain = "en"): Locator {
    return this.page.getByRole("button", { name: tryAgain[language], exact: true });
  }
}
