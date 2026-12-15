// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the announcements' routes read: in a module apart from the screens, whose code loads only when
// one opens, since the app loads the loaders with the page.

import { announcementHistoryQuery, announcementQuery, type AppData } from "@my/app-data";

/** What the list's loader reads: its first page, from the cache unless a write marked it stale. */
export async function loadAnnouncements(data: AppData): Promise<void> {
  await data.queryClient
    .infiniteQuery({ ...announcementHistoryQuery(data), staleTime: Infinity })
    .catch(() => undefined);
}

/** What an announcement's loader reads: the announcement, from the cache unless a write marked it stale. */
export async function loadAnnouncement(data: AppData, id: string): Promise<void> {
  await data.queryClient.query({ ...announcementQuery(data, id), staleTime: Infinity }).catch(() => undefined);
}
