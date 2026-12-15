// SPDX-License-Identifier: AGPL-3.0-only

// What the loader of the route that finds people reads: in a module apart from the screens, whose code loads only when
// one opens, since the app loads the loaders with the page.

import { suggestionsQuery, type AppData } from "@my/app-data";

/** What the find-people screen's loader reads: the suggestions. A failure is left to the screen. */
export async function loadPeople(data: AppData): Promise<void> {
  await data.queryClient.query({ ...suggestionsQuery(data), staleTime: Infinity }).catch(() => undefined);
}
