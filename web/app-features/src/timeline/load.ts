// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the timelines' routes read: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import {
  bookmarksQuery,
  favouritesQuery,
  homeTimelineQuery,
  listMembersQuery,
  listQuery,
  listsQuery,
  listTimelineQuery,
  loadHomeStart,
  publicTimelineQuery,
  tagTimelineQuery,
  type AppData,
  type PublicTimelineKind,
} from "@my/app-data";

/** What the route's loader reads: the first page of bookmarks, from the cache unless a write marked it stale. */
export async function loadBookmarks(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...bookmarksQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the first page of favourites, from the cache unless a write marked it stale. */
export async function loadFavourites(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...favouritesQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/**
 * What the route's loader reads: the home timeline's first page, from the cache unless a write marked it stale, and
 * what its ways to start are made of. A failure is left to the column, which shows it with a retry.
 */
export async function loadHomeTimeline(data: AppData): Promise<void> {
  await Promise.all([
    data.queryClient.infiniteQuery({ ...homeTimelineQuery(data), staleTime: Infinity }).catch(() => undefined),
    loadHomeStart(data),
  ]);
}

/** What the members' loader reads: the list and the first page of its members. */
export async function loadListMembers(data: AppData, id: string): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...listQuery(data, id), staleTime: Infinity }),
    data.queryClient.infiniteQuery({ ...listMembersQuery(data, id), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the index's loader reads: the reader's lists, from the cache unless a write marked them stale. */
export async function loadLists(data: AppData): Promise<void> {
  await data.queryClient.query({ ...listsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What a list's loader reads: the list and its first page. */
export async function loadListTimeline(data: AppData, id: string): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...listQuery(data, id), staleTime: Infinity }),
    data.queryClient.infiniteQuery({ ...listTimelineQuery(data, id), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the route's loader reads: the timeline's first page, from the cache unless a write marked it stale. */
export async function loadPublicTimeline(data: AppData, kind: PublicTimelineKind): Promise<void> {
  await data.queryClient
    .infiniteQuery({ ...publicTimelineQuery(data, kind), staleTime: Infinity })
    .catch(() => undefined);
}

/** What the route's loader reads: the hashtag's first page, from the cache unless a write marked it stale. */
export async function loadTagTimeline(data: AppData, hashtag: string): Promise<void> {
  await data.queryClient
    .infiniteQuery({ ...tagTimelineQuery(data, hashtag), staleTime: Infinity })
    .catch(() => undefined);
}
