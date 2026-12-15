// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the voice rooms' routes read: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { instanceQuery, voiceRoomQuery, voiceRoomsQuery, type AppData } from "@my/app-data";

/** Whether the server has the voice chat on, as the instance says: no room is read while it is off. */
export async function voiceOn(data: AppData): Promise<boolean> {
  const instance = await data.queryClient.query({ ...instanceQuery(data), staleTime: "static" }).catch(() => undefined);
  return instance?.voice_enabled !== false;
}

/** What the room's loader reads: the room, from the cache unless a write marked it stale; nothing while off. */
export async function loadVoiceRoom(data: AppData, id: string): Promise<void> {
  if (!(await voiceOn(data))) return;
  await data.queryClient.query({ ...voiceRoomQuery(data, id), staleTime: Infinity }).catch(() => undefined);
}

/** What the list's loader reads: its first page, from the cache unless a write marked it stale; nothing while off. */
export async function loadVoiceRooms(data: AppData): Promise<void> {
  if (!(await voiceOn(data))) return;
  await data.queryClient.infiniteQuery({ ...voiceRoomsQuery(data), staleTime: Infinity }).catch(() => undefined);
}
