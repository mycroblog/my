// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of a post's routes read: in a module apart from the screens, whose code loads only when one opens,
// since the app loads the loaders with the page.

import { statusContextQuery, statusQuery, statusReactorsQuery, type AppData } from "@my/app-data";

/**
 * What the route of one emoji's list reads: the post and the first page of who reacted with `emoji`. A failure is
 * left to the screen, which shows it with a retry.
 */
export async function loadReactors(data: AppData, id: string, emoji: string): Promise<void> {
  const { queryClient } = data;
  await Promise.all([
    queryClient.query({ ...statusQuery(data, id), staleTime: Infinity }),
    queryClient.infiniteQuery({ ...statusReactorsQuery(data, id, emoji), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/**
 * What the route's loader reads: the post and its thread, from the cache unless a write marked them stale. A
 * failure is left to the screen, which shows it with a retry.
 */
export async function loadThread(data: AppData, id: string): Promise<void> {
  const { queryClient } = data;
  await Promise.all([
    queryClient.query({ ...statusQuery(data, id), staleTime: Infinity }),
    queryClient.query({ ...statusContextQuery(data, id), staleTime: Infinity }),
  ]).catch(() => undefined);
}
