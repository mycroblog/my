// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the conversations' routes read: in a module apart from the screens, whose code loads only when
// one opens, since the app loads the loaders with the page.

import { conversationQuery, conversationsQuery, type AppData } from "@my/app-data";

/** What the list's loader reads: the first page of the conversations, from the cache unless marked stale. */
export async function loadConversations(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...conversationsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What a conversation's loader reads: the conversation, from the list when it holds it. */
export async function loadConversation(data: AppData, id: string): Promise<void> {
  await data.queryClient.query({ ...conversationQuery(data, id), staleTime: Infinity }).catch(() => undefined);
}
