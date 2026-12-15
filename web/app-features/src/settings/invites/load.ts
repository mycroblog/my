// SPDX-License-Identifier: AGPL-3.0-only

// What the loader of the route of Invites reads: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { loadOwnInvites, type AppData } from "@my/app-data";

/** What the loader of a screen of the Invites reads: the first page of the list, from the cache when it has it. */
export async function loadInvitesSettings(data: AppData): Promise<void> {
  await loadOwnInvites(data);
}
