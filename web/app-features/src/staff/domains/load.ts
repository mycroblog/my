// SPDX-License-Identifier: AGPL-3.0-only

// What the lists of domains, servers and the audit log show at an address's query, and what their routes' loaders read:
// in a module apart from the screens, whose code loads only when one opens, since the app loads the loaders with the
// page.

import {
  auditActions,
  auditActionTargets,
  auditTargetKinds,
  loadDomainListSubscriptions,
  remoteServerStates,
  type AppData,
  type AuditQuery,
  type RemoteServerQuery,
} from "@my/app-data";
import type { StaffSearch } from "../entries";
import { cursorOf } from "../address";

/** What the list shows at an address's query: the actions in effect, of every domain, unless it says otherwise. */
export function actionQueryOf(search: StaffSearch) {
  const domain = search["domain"]?.trim();
  return {
    domain: domain === undefined || domain === "" ? undefined : domain,
    active: search["active"] !== "all",
    cursor: cursorOf(search),
  };
}

/** What the log shows at an address's query: every operation, unless it names who, what kind, or what. */
export function auditQueryOf(search: StaffSearch): AuditQuery {
  const action = auditActions.find((a) => a === search["action"]);
  const targetKind =
    auditTargetKinds.find((k) => k === search["target_kind"]) ?? (action && auditActionTargets[action]);
  const target = search["target"] === "" ? undefined : search["target"];
  return {
    actor: search["actor"] === "" ? undefined : search["actor"],
    action,
    targetKind,
    target: targetKind === undefined ? undefined : target,
    cursor: cursorOf(search),
  };
}

/** What the list's filter shows besides every server: those with problems, or the unavailable ones. */
const serverFilters = ["troubled", "unavailable"] as const;

type ServerFilter = (typeof serverFilters)[number];

/** The filter an address's query names (`state`); none, every known server. */
export const serverFilterOf = (search: StaffSearch): ServerFilter | undefined =>
  serverFilters.find((f) => f === search["state"]);

/** What the list shows at an address's query: every known server, unless it names a filter. */
export function serverQueryOf(search: StaffSearch): RemoteServerQuery {
  const filter = serverFilterOf(search);
  return {
    ...(filter === "troubled" ? { troubled: true } : {}),
    state: remoteServerStates.find((s) => s === filter),
    cursor: cursorOf(search),
  };
}

/** Reads the page of subscriptions an address's query asks for, for the route's loader. */
export const loadDomainListsScreen = (data: AppData, search: StaffSearch): Promise<void> =>
  loadDomainListSubscriptions(data, cursorOf(search));
