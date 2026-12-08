// SPDX-License-Identifier: AGPL-3.0-only

// The files another app shared to the installed app, which the Service Worker kept for the share page
// (sw-protocol.ts): the page takes them by their key, deleting them as it does, so that one page alone attaches them.
// Files gone (abandoned and deleted, or taken by another tab) or unreadable are none, never an error.

import { sharedFileExpired, sharedFileHeaders, sharedFileOf, sharedFilesCache } from "./sw-protocol";

/** The files kept under `key`, in the order they were shared, deleted from where they waited; abandoned ones go too. */
export async function takeSharedFiles(key: string): Promise<File[]> {
  try {
    if (typeof caches === "undefined" || !(await caches.has(sharedFilesCache))) return [];
    const cache = await caches.open(sharedFilesCache);
    const now = Date.now();
    const taken = await Promise.all(
      (await cache.keys()).map(async (request): Promise<{ index: number; file: File } | undefined> => {
        const kept = await cache.match(request);
        const of = sharedFileOf(new URL(request.url).pathname);
        if (kept === undefined || of === undefined || sharedFileExpired(kept.headers.get(sharedFileHeaders.at), now)) {
          await cache.delete(request);
          return undefined;
        }
        if (of.key !== key) return undefined;
        const blob = await kept.blob();
        // Another tab deleted it first: it is that tab's.
        if (!(await cache.delete(request))) return undefined;
        const name = decodeURIComponent(kept.headers.get(sharedFileHeaders.name) ?? "");
        return { index: of.index, file: new File([blob], name, { type: blob.type }) };
      }),
    );
    return taken
      .filter((t) => t !== undefined)
      .sort((a, b) => a.index - b.index)
      .map((t) => t.file);
  } catch {
    return [];
  }
}
