// SPDX-License-Identifier: AGPL-3.0-only

// What a screen's loader returns (ADR-0028 §6): it starts the screen's requests and never waits for them, on the first
// load or after it, so that the screen changes at once. The screen shows what the cache holds, stale or not, while it
// is read again behind it; with nothing cached, it shows its own state of waiting, and fills in as its requests answer.

import type { AppData } from "@my/app-data";
import type { RouterContext } from "./router";

/** Starts `load` for a signed-in reader, without waiting for it. A failure is left to the screen, which shows it. */
export function screenLoad(context: RouterContext, load: (data: AppData) => Promise<void>): void {
  if (context.data !== null) load(context.data).catch(() => undefined);
}
