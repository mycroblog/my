// SPDX-License-Identifier: AGPL-3.0-only

// The page of a list that an address's query asks for, which the screen (parts.tsx) and its route's loader both read.

import type { StaffSearch } from "./entries";

/**
 * The names a list keeps its page under in the address's query: its cursor's, and its trail's (the cursors of the pages
 * before, the way back by Previous). A screen's first list keeps them as `cursor` and `trail`; a second list on the same
 * screen under names of its own, so that each keeps its place.
 */
export type PageNames = { readonly cursor: string; readonly trail: string };

/** The names of a screen's first list. */
export const firstList: PageNames = { cursor: "cursor", trail: "trail" };

/** The cursor of the page an address's query asks for, of the list of `of`; the first page without one. */
export const cursorOf = (search: StaffSearch, of: PageNames = firstList): string | undefined =>
  search[of.cursor] === undefined || search[of.cursor] === "" ? undefined : search[of.cursor];
