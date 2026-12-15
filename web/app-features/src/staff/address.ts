// SPDX-License-Identifier: AGPL-3.0-only

// The page of a list that an address's query asks for, which the list (parts.tsx) and its route's loader both read.

import type { StaffSearch } from "./entries";

/**
 * The cursor of the page an address's query asks for, under the name `of` gives it (a screen's first list's where left
 * out); the first page without one.
 */
export const cursorOf = (
  search: StaffSearch,
  of: { readonly cursor: string } = { cursor: "cursor" },
): string | undefined => (search[of.cursor] === undefined || search[of.cursor] === "" ? undefined : search[of.cursor]);
