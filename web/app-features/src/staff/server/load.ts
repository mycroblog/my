// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the routes of announcements, emoji and webhooks read, and what their lists show at an address's
// query: in a module apart from the screens, whose code loads only when one opens, since the app loads the loaders with
// the page.

import {
  announcementFilters,
  emojiRequestStates,
  loadAdminAnnouncements,
  loadAdminEmojiRequests,
  loadAdminEmojis,
  loadAdminWebhooks,
  type AdminAnnouncementQuery,
  type AdminEmojiQuery,
  type AppData,
  type CustomEmojiRequestState,
} from "@my/app-data";
import type { StaffSearch } from "../entries";
import { cursorOf } from "../address";

/** What the list shows at an address's query: every announcement unless it names a state. */
export function announcementQueryOf(search: StaffSearch): AdminAnnouncementQuery {
  return { state: announcementFilters.find((f) => f === search["state"]), cursor: cursorOf(search) };
}

/** Reads what the list shows at `search`, for the route's loader. */
export const loadAnnouncementsScreen = (data: AppData, search: StaffSearch): Promise<void> =>
  loadAdminAnnouncements(data, announcementQueryOf(search));

/** The state of the requests an address's query shows; the pending ones where it names none. */
export const requestStateOf = (search: StaffSearch): CustomEmojiRequestState =>
  emojiRequestStates.find((s) => s === search["state"]) ?? "pending";

/** Reads the page of requests an address's query asks for, for the route's loader. */
export const loadEmojiRequestsScreen = (data: AppData, search: StaffSearch): Promise<void> =>
  loadAdminEmojiRequests(data, requestStateOf(search), cursorOf(search));

/** What the list shows at an address's query: every emoji unless it names an origin or a shortcode, and a page. */
export function emojiQueryOf(search: StaffSearch): AdminEmojiQuery {
  const { origin, shortcode } = search;
  return {
    origin: origin === "local" || origin === "remote" ? origin : undefined,
    shortcode: shortcode === undefined || shortcode === "" ? undefined : shortcode,
    cursor: cursorOf(search),
  };
}

/** Reads what the list shows at `search`, and the pending requests its tab counts, for the route's loader. */
export async function loadEmojiScreen(data: AppData, search: StaffSearch): Promise<void> {
  await Promise.all([loadAdminEmojis(data, emojiQueryOf(search)), loadAdminEmojiRequests(data, "pending")]);
}

/** Reads the webhooks, for the entry's loader. */
export const loadWebhooksScreen = (data: AppData): Promise<void> => loadAdminWebhooks(data);
