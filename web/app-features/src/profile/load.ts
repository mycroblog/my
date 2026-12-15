// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the profiles' routes read: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { accountFollowsQuery, loadAccount, viewerQuery, type AppData, type FollowsList } from "@my/app-data";

/**
 * What the route of an account's list reads: the account of the handle, then the list's first page with the
 * reader's relationships with its accounts, and the reader's own account. A failure is left to the screen.
 */
export async function loadFollows(data: AppData, acct: string, list: FollowsList): Promise<void> {
  await Promise.all([
    loadAccount(data, acct).then((account) =>
      data.queryClient.infiniteQuery({ ...accountFollowsQuery(data, account.id, list), staleTime: Infinity }),
    ),
    data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/**
 * What the route's loader reads: the account of the handle, at once from a copy a post carries, and the viewer's
 * own, from the cache unless a write marked them stale. A failure is left to the screen.
 */
export async function loadProfile(data: AppData, acct: string): Promise<void> {
  await Promise.all([
    loadAccount(data, acct),
    data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the loader of the navigation's profile reads: the viewer's own account, then its profile. */
export async function loadOwnProfile(data: AppData): Promise<void> {
  const viewer = await data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
  if (viewer !== undefined) await loadProfile(data, viewer.acct);
}
