// SPDX-License-Identifier: AGPL-3.0-only

// What the loader of the supporters' page reads: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { loadSupporterAccess, supporterPlansQuery, supportersQuery, type AppData } from "@my/app-data";

/** What the page's loader reads: who may subscribe and tip, the plans, and the list's first page. */
export async function loadSupporters(data: AppData): Promise<void> {
  await loadSupporterAccess(data);
  await Promise.all([
    data.queryClient.query({ ...supporterPlansQuery(data), staleTime: Infinity }).catch(() => undefined),
    data.queryClient.infiniteQuery({ ...supportersQuery(data), staleTime: Infinity }).catch(() => undefined),
  ]);
}
