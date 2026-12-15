// SPDX-License-Identifier: AGPL-3.0-only

// What the queue of reports shows at an address's query, for its screen and its entry's loader: in a module apart from
// the screens, whose code loads only when one opens, since the app loads the loaders with the page.

import { reportCategories, type ReportQueueQuery } from "@my/app-data";
import type { StaffSearch } from "../entries";
import { cursorOf } from "../address";

/** What the queue shows at an address's query: the open reports, the newest first, unless it says otherwise. */
export function queueOf(search: StaffSearch): ReportQueueQuery {
  const { state, category, assignee, order } = search;
  return {
    state: state === "any" ? undefined : state === "resolved" ? "resolved" : "open",
    category: reportCategories.find((c) => c === category),
    assignee: assignee === "me" || assignee === "none" ? assignee : undefined,
    order: order === "oldest" ? "oldest" : "newest",
    cursor: cursorOf(search),
  };
}
