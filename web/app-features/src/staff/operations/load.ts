// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the operations' routes read, and what their lists show at an address's query: in a module apart
// from the screens, whose code loads only when one opens, since the app loads the loaders with the page.

import {
  errorGroupSources,
  errorGroupStates,
  jobStates,
  loadAdminJob,
  loadAdminLinkCard,
  loadAdminJobs,
  loadAdminQueue,
  loadAdminSettings,
  loadErrorGroup,
  loadErrorGroups,
  loadLinkCardRules,
  loadUXMeasurements,
  uxWindows,
  viewerQuery,
  type AdminJobQuery,
  type AppData,
  type ErrorGroupQuery,
} from "@my/app-data";
import type { StaffSearch } from "../entries";
import { cursorOf } from "../address";

/** What the list shows at an address's query: the open groups of both sources, unless it says otherwise. */
export function errorQueryOf(search: StaffSearch): ErrorGroupQuery {
  const { state, source } = search;
  return {
    state: state === "any" ? undefined : (errorGroupStates.find((s) => s === state) ?? "open"),
    source: errorGroupSources.find((s) => s === source),
    cursor: cursorOf(search),
  };
}

/** Reads what the list shows at `search`, for the entry's loader. */
export const loadErrorList = (data: AppData, search: StaffSearch): Promise<void> =>
  loadErrorGroups(data, errorQueryOf(search));

/** Reads the group of `id`, for the route's loader. */
export const loadError = (data: AppData, id: string): Promise<void> => loadErrorGroup(data, id);

/** What the list of jobs shows at an address's query: the pending jobs of every type, unless it says otherwise. */
export function jobQueryOf(search: StaffSearch): AdminJobQuery {
  const state = jobStates.find((s) => s === search["state"]);
  const type = search["type"];
  return { state, type: type === undefined || type === "" ? undefined : type, cursor: cursorOf(search) };
}

/** Reads the queue's state, for the entry's loader. */
export const loadJobQueue = (data: AppData): Promise<void> => loadAdminQueue(data);

/** Reads what the list shows at `search` and the types its filter offers, for the route's loader. */
export async function loadJobList(data: AppData, search: StaffSearch): Promise<void> {
  await Promise.all([loadAdminQueue(data), loadAdminJobs(data, jobQueryOf(search))]);
}

/** Reads the job of `id` and its attempts, for the route's loader. */
export const loadJob = (data: AppData, id: string): Promise<void> => loadAdminJob(data, id);

/** Reads the rules, for the routes' loaders. */
export const loadLinkCardDomains = (data: AppData): Promise<void> => loadLinkCardRules(data);

/** The URL whose link card the screen shows at an address's query; none without one. */
export function linkCardURLOf(search: StaffSearch): string | undefined {
  const url = search["url"]?.trim();
  return url === undefined || url === "" ? undefined : url;
}

/** Reads the link card the screen shows at `search`, for the entry's loader. */
export async function loadLinkCard(data: AppData, search: StaffSearch): Promise<void> {
  const url = linkCardURLOf(search);
  if (url !== undefined) await loadAdminLinkCard(data, url);
}

export type Window = (typeof uxWindows)[number];

/** The window of an address's query, in hours: the last 24 hours unless it names another the screen offers. */
export function uxWindowOf(search: StaffSearch): Window {
  return uxWindows.find((w) => String(w) === search["hours"]) ?? 24;
}

/** Reads what the screen shows at `search`, for the route's loader. */
export async function loadUXScreen(data: AppData, search: StaffSearch): Promise<void> {
  const viewer = await data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
  // The setting's form is only for a holder of `manage_settings`, whose permission the settings' read needs.
  const keeps = viewer?.permissions.includes("manage_settings") === true;
  await Promise.all([keeps ? loadAdminSettings(data) : undefined, loadUXMeasurements(data, uxWindowOf(search))]);
}
