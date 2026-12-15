// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the events' routes read: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { eventBoardQuery, eventQuery, eventsQuery, type AppData } from "@my/app-data";
import type { EventTab } from "./event";

/**
 * What the page's loader reads: the event, from the cache unless a write marked it stale; on the Board tab, the
 * board's first page too, for a reader of it.
 */
export async function loadEvent(data: AppData, id: string, tab?: EventTab): Promise<void> {
  const event = await data.queryClient.query({ ...eventQuery(data, id), staleTime: Infinity }).catch(() => undefined);
  if (tab !== "board" || event?.viewer.board.readable !== true) return;
  await data.queryClient.infiniteQuery({ ...eventBoardQuery(data, id), staleTime: Infinity }).catch(() => undefined);
}

/** What the list's loader reads: its first page, from the cache unless a write marked it stale. */
export async function loadEvents(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...eventsQuery(data), staleTime: Infinity }).catch(() => undefined);
}
