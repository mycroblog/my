// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the notifications' routes read: in a module apart from the screens, whose code loads only when
// one opens, since the app loads the loaders with the page.

import {
  followRequestCountQuery,
  followRequestsQuery,
  interactionRequestsQuery,
  notificationMarkerQuery,
  notificationRequestQuery,
  notificationRequestsQuery,
  notificationRequestSummaryQuery,
  notificationSettingsQuery,
  notificationsQuery,
  pushSubscriptionQuery,
  requestNotificationsQuery,
  waitingRequestsQuery,
  type AppData,
} from "@my/app-data";

/**
 * What the screen's route reads: the first page of the requests, from the cache unless a write marked it stale. A
 * failure is left to the screen.
 */
export async function loadFollowRequests(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...followRequestsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the notifications' loader also reads: the count of the follow requests, for the row over them. */
export async function loadFollowRequestCount(data: AppData): Promise<void> {
  await data.queryClient.query({ ...followRequestCountQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the screen of the requests reads: their first page, from the cache unless a write marked it stale. */
export async function loadHeld(data: AppData): Promise<void> {
  await data.queryClient
    .infiniteQuery({ ...notificationRequestsQuery(data), staleTime: Infinity })
    .catch(() => undefined);
}

/** What the screen of an account's held-back notifications reads: its request and its first page. */
export async function loadHeldOf(data: AppData, id: string): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...notificationRequestQuery(data, id), staleTime: Infinity }),
    data.queryClient.infiniteQuery({ ...requestNotificationsQuery(data, id), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/**
 * What the route's loader reads: the first page of all the notifications, the read marker and the count of the
 * requests, from the cache unless a write marked them stale. A failure is left to the screen.
 */
export async function loadNotifications(data: AppData): Promise<void> {
  const { queryClient } = data;
  await Promise.all([
    queryClient.infiniteQuery({ ...notificationsQuery(data, "all"), staleTime: Infinity }),
    queryClient.query({ ...notificationMarkerQuery(data), staleTime: Infinity }),
    queryClient.query({ ...notificationRequestSummaryQuery(data), staleTime: Infinity }),
    loadWaitingCount(data),
    loadFollowRequestCount(data),
  ]).catch(() => undefined);
  // What the prompt to turn Web Push on reads, so that it shows with the screen rather than after it; a failure leaves
  // it out.
  await Promise.all([
    queryClient.query({ ...pushSubscriptionQuery(data), staleTime: Infinity }),
    queryClient.query({ ...notificationSettingsQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/**
 * What the screen's route reads: the first page of the requests, from the cache unless a write marked it stale. A
 * failure is left to the screen.
 */
export async function loadWaitingRequests(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...waitingRequestsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the notifications' loader also reads: the count of what waits, for the row over them. */
export async function loadWaitingCount(data: AppData): Promise<void> {
  await data.queryClient.query({ ...interactionRequestsQuery(data), staleTime: Infinity }).catch(() => undefined);
}
