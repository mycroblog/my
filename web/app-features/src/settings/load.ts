// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the settings' routes read, of the entries (entries.tsx) and of the screens under them: in a
// module apart from the screens, whose code loads only when one opens, since the app loads the loaders with the page.

import {
  accountAliasesQuery,
  autoDeleteQuery,
  badgeChoicesQuery,
  blocksQuery,
  dataExportsQuery,
  dataImportsQuery,
  domainMutesQuery,
  eventRemindersQuery,
  followedHashtagsQuery,
  hookAppealQuery,
  instanceQuery,
  keywordFilterQuery,
  keywordFiltersQuery,
  loadDeactivation,
  loadDeletion,
  loadNavigationOrder,
  loadOwnAccount,
  loadOwnEmojis,
  loadPlanBadge,
  loadSupporterAccess,
  mutesQuery,
  notificationPolicyQuery,
  notificationSettingsQuery,
  ownFeaturedHashtagsQuery,
  ownModerationActionsQuery,
  preferencesQuery,
  pushSubscriptionQuery,
  tipAmountsQuery,
  viewerQuery,
  voiceHistoryQuery,
  type AppData,
} from "@my/app-data";

/** What the route's loader reads: the newest of the actions on the account, from the cache when it has them. */
export async function loadModerationAction(data: AppData): Promise<void> {
  await data.queryClient
    .infiniteQuery({ ...ownModerationActionsQuery(data), staleTime: Infinity })
    .catch(() => undefined);
}

/** What the route's loader reads: the appeal of the refusal of the decision of `id`, from the cache when it has it. */
export async function loadRefusedPost(data: AppData, id: string): Promise<void> {
  await data.queryClient.query({ ...hookAppealQuery(data, id), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the reader's aliases, from the cache when it has them. */
export async function loadAccountAliases(data: AppData): Promise<void> {
  await data.queryClient.query({ ...accountAliasesQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the reader's policy, from the cache when it has it. */
export async function loadAccountAutoDelete(data: AppData): Promise<void> {
  await data.queryClient.query({ ...autoDeleteQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: what deactivating would do and what the account confirms with. */
export async function loadAccountDeactivateSettings(data: AppData): Promise<void> {
  await loadDeactivation(data);
}

/** What the route's loader reads: the reader's account, what deactivating would do, and what it confirms with. */
export async function loadAccountDeleteSettings(data: AppData): Promise<void> {
  await loadDeletion(data);
}

/** What the route's loader reads: the reader's exports, from the cache when it has them. */
export async function loadAccountExport(data: AppData): Promise<void> {
  await data.queryClient.query({ ...dataExportsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the reader's imports, from the cache when it has them. */
export async function loadAccountImport(data: AppData): Promise<void> {
  await data.queryClient.query({ ...dataImportsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the reader's account and what it confirms with, from the cache when it has them. */
export async function loadAccountMoveSettings(data: AppData): Promise<void> {
  await loadOwnAccount(data);
}

/** What the route's loader reads: the actions in effect and the newest of them all, from the cache when it has them. */
export async function loadAccountStatus(data: AppData): Promise<void> {
  await Promise.all([
    data.queryClient.infiniteQuery({ ...ownModerationActionsQuery(data, true), staleTime: Infinity }),
    data.queryClient.infiniteQuery({ ...ownModerationActionsQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the route's loader reads: the actions in effect on the account, from the cache when it has them. */
export async function loadAccountSettings(data: AppData): Promise<void> {
  await data.queryClient
    .infiniteQuery({ ...ownModerationActionsQuery(data, true), staleTime: Infinity })
    .catch(() => undefined);
}

/** What the loader of a screen of the entry reads: the reader's emoji and requests. */
export async function loadCustomEmojiSettings(data: AppData): Promise<void> {
  await loadOwnEmojis(data);
}

/** What the route's loader reads: the reader's preferences and the instance, from the cache when it has them. */
export async function loadDisplaySettings(data: AppData): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...preferencesQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...instanceQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the route's loader reads: the reminders, from the cache when it has it. */
export async function loadEventSettings(data: AppData): Promise<void> {
  await data.queryClient.query({ ...eventRemindersQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the reader's filters, and the one of `id` unless it is a new one. */
export async function loadFilterEdit(data: AppData, id: string | undefined): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...keywordFiltersQuery(data), staleTime: Infinity }),
    ...(id === undefined ? [] : [data.queryClient.query({ ...keywordFilterQuery(data, id), staleTime: Infinity })]),
  ]).catch(() => undefined);
}

/** What the route's loader reads: the reader's filters, from the cache when it has them. */
export async function loadFilterSettings(data: AppData): Promise<void> {
  await data.queryClient.query({ ...keywordFiltersQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: the reader's account and the instance, from the cache when it has them. */
export async function loadNavigationOrderScreen(data: AppData): Promise<void> {
  await loadNavigationOrder(data);
}

/**
 * What the route's loader reads: the rows of the settings, the policy, the grant's subscription, the reader's
 * preferences, their account and the instance, from the cache when it has them.
 */
export async function loadNotificationSettings(data: AppData): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...notificationSettingsQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...notificationPolicyQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...pushSubscriptionQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...preferencesQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...instanceQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the route's loader reads: the reader's own account, from the cache when it has it. */
export async function loadProfileEdit(data: AppData): Promise<void> {
  await data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/**
 * What the route's loader reads: the reader's own account, their badges and featured hashtags, and the instance,
 * from the cache when it has them.
 */
export async function loadProfileSettings(data: AppData): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...badgeChoicesQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...ownFeaturedHashtagsQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...instanceQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the route's loader reads: the first page of each list, from the cache when it has them. */
export async function loadRelationshipSettings(data: AppData): Promise<void> {
  await Promise.all([
    data.queryClient.infiniteQuery({ ...blocksQuery(data), staleTime: Infinity }),
    data.queryClient.infiniteQuery({ ...mutesQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...domainMutesQuery(data), staleTime: Infinity }),
    data.queryClient.query({ ...followedHashtagsQuery(data), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What the route's loader reads: who may tip, and the operator's amounts. */
export async function loadSupporterTip(data: AppData): Promise<void> {
  await data.queryClient.query({ ...tipAmountsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the route's loader reads: who may subscribe and tip, the reader's subscription, and its badge. */
export async function loadSupporterSettings(data: AppData): Promise<void> {
  await loadSupporterAccess(data);
  await loadPlanBadge(data);
}

/** What the route's loader reads: the first page of the rooms, from the cache when it has it. */
export async function loadVoiceSettings(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...voiceHistoryQuery(data), staleTime: Infinity }).catch(() => undefined);
}
