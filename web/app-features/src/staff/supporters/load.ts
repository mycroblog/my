// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the supporter program's routes read, and what its list of subscriptions shows at an address's
// query: in a module apart from the screens, whose code loads only when one opens, since the app loads the loaders with
// the page.

import {
  loadAdminPlans,
  loadAdminRoles,
  loadAdminSettings,
  loadAdminSubscription,
  loadAdminSubscriptions,
  loadSupporterProgram,
  subscriptionStates,
  viewerQuery,
  type AppData,
  type SubscriptionQuery,
} from "@my/app-data";
import type { StaffSearch } from "../entries";
import { cursorOf } from "../address";

/** Reads the plans, for the routes' loaders of the plans' screens. */
export const loadPlans = (data: AppData): Promise<void> => loadAdminPlans(data);

/** Reads the plans and, for a holder of `manage_roles`, the roles a new plan is on, for the new plan's loader. */
export async function loadPlanCreate(data: AppData): Promise<void> {
  const viewer = await data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
  await Promise.all([
    loadAdminPlans(data),
    viewer?.permissions.includes("manage_roles") === true ? loadAdminRoles(data) : undefined,
  ]);
}

/** Reads what the first page of Supporters shows, for the route's loader. */
export async function loadSupportersAdmin(data: AppData): Promise<void> {
  const viewer = await data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
  await Promise.all([
    loadSupporterProgram(data),
    viewer?.permissions.includes("manage_settings") === true ? loadAdminSettings(data) : undefined,
  ]);
}

/** The subscriptions an address's query asks for: of a plan and a state, each of every kind where left out. */
export function subscriptionsOf(search: StaffSearch): SubscriptionQuery {
  const plan = search["plan"];
  return {
    plan: plan === undefined || plan === "" ? undefined : plan,
    state: subscriptionStates.find((s) => s === search["state"]),
  };
}

/** Reads the subscriptions of an address's query and the plans its filter names, for the route's loader. */
export async function loadSubscriptionList(data: AppData, search: StaffSearch): Promise<void> {
  await Promise.all([loadAdminSubscriptions(data, subscriptionsOf(search), cursorOf(search)), loadAdminPlans(data)]);
}

/** Reads the subscription of `id`, for the route's loader. */
export const loadSubscription = (data: AppData, id: string): Promise<void> => loadAdminSubscription(data, id);
