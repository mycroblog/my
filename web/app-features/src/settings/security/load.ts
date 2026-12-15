// SPDX-License-Identifier: AGPL-3.0-only

// What the loader of the routes of Security reads: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { instanceQuery, loadSecurity, type AppData } from "@my/app-data";

/** What the route's loader reads: what the screen shows, and the instance, from the cache when it has them. */
export async function loadSecuritySettings(data: AppData): Promise<void> {
  await Promise.all([
    loadSecurity(data),
    data.queryClient.query({ ...instanceQuery(data), staleTime: Infinity }).catch(() => undefined),
  ]);
}
