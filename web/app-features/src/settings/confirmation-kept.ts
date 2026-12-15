// SPDX-License-Identifier: AGPL-3.0-only

// What the tab keeps of a screen's form while the reader confirms at a login provider (confirmation.tsx): where, and
// forgetting it, which signing out does on any screen.

import type { ConfirmedOperation } from "@my/app-data";
import { forgetTabValues } from "@my/platform";

/** What starts the key of every value the tab keeps for a confirmation. */
const keptPrefix = "my.confirmation.";

/**
 * Where the tab keeps the value of a screen's form across a provider's page, for `operation` (`kept` of
 * `useConfirmation`): a key of the tab's session storage.
 */
export const confirmationKeptKey = (operation: ConfirmedOperation): string => `${keptPrefix}${operation}.kept`;

/**
 * Forgets what this tab kept of every screen's form across a provider's page: what the reader entered goes with the
 * session they entered it in.
 */
export function forgetConfirmationKept(): void {
  forgetTabValues(keptPrefix);
}
