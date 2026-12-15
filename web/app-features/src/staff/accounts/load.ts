// SPDX-License-Identifier: AGPL-3.0-only

// What the lists of accounts and sanctions show at an address's query, for their screens and their entries' loaders: in
// a module apart from the screens, whose code loads only when one opens, since the app loads the loaders with the page.

import {
  appealStates,
  hookDecisionModes,
  hookNames,
  hookOutcomes,
  moderatedAccountStates,
  signupBlockKinds,
  type AccountSearch,
  type HookDecisionQuery,
  type ModeratedAppealState,
  type SignupBlockQuery,
} from "@my/app-data";
import type { StaffSearch } from "../entries";
import { cursorOf } from "../address";

/** The state of the appeals the queue shows at an address's query: pending unless it says otherwise. */
export function appealStateOf(search: StaffSearch): ModeratedAppealState | undefined {
  if (search["state"] === "any") return undefined;
  return appealStates.find((s) => s === search["state"]) ?? "pending";
}

/** What the list of decisions shows at an address's query. */
export function decisionQueryOf(search: StaffSearch): HookDecisionQuery {
  return {
    hook: hookNames.find((h) => h === search["hook"]),
    mode: hookDecisionModes.find((m) => m === search["mode"]),
    outcome: hookOutcomes.find((o) => o === search["outcome"]),
    cursor: cursorOf(search),
  };
}

/** What the search's words are matched against. */
export const searchKeys = ["username", "domain", "email", "email_domain", "ip"] as const;

type SearchKey = (typeof searchKeys)[number];

/** What the search finds by at an address's query: a username's start unless it says otherwise. */
export const keyOf = (search: StaffSearch): SearchKey => searchKeys.find((k) => k === search["by"]) ?? "username";

/** What the search asks the server at an address's query. */
export function searchQueryOf(search: StaffSearch): AccountSearch {
  const words = (search["q"] ?? "").trim();
  const key = keyOf(search);
  const origin = search["origin"];
  return {
    ...(words === "" ? {} : { [key]: key === "username" ? words.replace(/^@/, "") : words }),
    origin: origin === "local" || origin === "remote" ? origin : undefined,
    state: moderatedAccountStates.find((s) => s === search["state"]),
    cursor: cursorOf(search),
  };
}

/** What the list shows at an address's query: every kind, those in effect alone, unless it says otherwise. */
export function blockQueryOf(search: StaffSearch): SignupBlockQuery {
  return {
    kind: signupBlockKinds.find((k) => k === search["kind"]),
    active: search["active"] !== "all",
    cursor: cursorOf(search),
  };
}
