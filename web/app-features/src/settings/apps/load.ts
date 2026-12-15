// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the routes of Apps read: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { loadApps, oAuthAppQuery, oAuthAppsQuery, type AppData } from "@my/app-data";

/**
 * What the loader of a screen of the reader's app of `id` reads: the app, from the cache when it has it; a read
 * that fails is the screen's to say.
 */
export async function loadOwnApp(data: AppData, id: string): Promise<void> {
  await data.queryClient.query({ ...oAuthAppQuery(data, id), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the two lists, from the cache when it has them. */
export async function loadAppsSettings(data: AppData): Promise<void> {
  await loadApps(data);
}

/**
 * What the loader of the screen reads: the list of the reader's apps, which says whether the server lets users
 * register one, from the cache when it has it; a read that fails is the screen's to say.
 */
export async function loadAppRegister(data: AppData): Promise<void> {
  await data.queryClient.query({ ...oAuthAppsQuery(data), staleTime: Infinity }).catch(() => undefined);
}
