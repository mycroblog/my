// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the routes of Apps read: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import {
  loadApps,
  loadOwnAccount,
  oAuthAppQuery,
  oAuthAppsQuery,
  oAuthAppTrustsQuery,
  type AppData,
} from "@my/app-data";

/**
 * What the loader of a screen of the reader's app of `id` reads: the app, from the cache when it has it; a read
 * that fails is the screen's to say.
 */
export async function loadOwnApp(data: AppData, id: string): Promise<void> {
  await data.queryClient.query({ ...oAuthAppQuery(data, id), staleTime: Infinity }).catch(() => undefined);
}

/** What the loader of the screens that show an app's trust policies reads: the app and the policies. */
export async function loadOwnAppTrusts(data: AppData, id: string): Promise<void> {
  await Promise.all([
    loadOwnApp(data, id),
    data.queryClient.query({ ...oAuthAppTrustsQuery(data, id), staleTime: Infinity }).catch(() => undefined),
  ]);
}

/** What the loader of the form of a trust policy reads: the app, the account, and what it confirms with. */
export async function loadAppTrustForm(data: AppData, id: string): Promise<void> {
  await Promise.all([loadOwnApp(data, id), loadOwnAccount(data)]);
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
