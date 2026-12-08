// SPDX-License-Identifier: AGPL-3.0-only

// The share page at /share, which another site's share button opens to hand the reader a post: the composer filled
// from its query, then a bare page that says how the composer was left (Posted, Saved, Not posted yet).

import type { Locator, Page } from "@playwright/test";
import { Composer } from "./composer";

export class Share {
  readonly page: Page;

  constructor(page: Page) {
    this.page = page;
  }

  /** Opens the share page with `query`, as a share button's link does. */
  async open(query: Record<string, string>): Promise<void> {
    await this.page.goto(`/share?${new URLSearchParams(query).toString()}`);
  }

  /** The composer the page opens: a new post, a reply or a quote. */
  composer(kind: "New post" | "Reply" | "Quote" = "New post"): Composer {
    return new Composer(this.page.getByRole("dialog", { name: kind, exact: true }));
  }

  /** The page's heading once the composer was left. */
  heading(name: "Posted" | "Saved" | "Not posted yet"): Locator {
    return this.page.getByRole("heading", { name, exact: true });
  }

  /** A button of the page once the composer was left. */
  button(name: "Close window" | "Go to Home" | "Back to your post"): Locator {
    return this.page.getByRole("button", { name, exact: true });
  }
}
