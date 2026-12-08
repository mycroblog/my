// SPDX-License-Identifier: AGPL-3.0-only

// What the page and the app's Service Worker (web/app/sw) share (ADR-0028 §3): the names of the worker's caches, the
// shell it falls back to, the messages between them, and where the files shared to the app wait for the page. Both
// programs compile this file, so it uses neither the page's nor the worker's types.

/** The prefix of every cache the worker makes (workbox-core's setCacheNameDetails). */
export const cachePrefix = "my";

/**
 * The generic HTML shell the worker precaches and answers a navigation with when the network does not: a page with no
 * link preview of its own (the shell of / previews the instance).
 */
export const shellPath = "/home";

/** Asks a waiting worker to take over (Update, which then loads the page again). */
export const skipWaitingMessage = { type: "SKIP_WAITING" } as const;

/** Whether `data` is a message of type `type`. */
export function isMessage(data: unknown, type: string): boolean {
  return typeof data === "object" && data !== null && "type" in data && data.type === type;
}

/**
 * Files another app shares to the installed app (the manifest's `share_target`, posted to /share): the worker keeps
 * them in this cache, each under `sharedFilePath`, and sends the page to /share with their key under the query name
 * `sharedFilesQuery`, an internal name no link writes; the share page takes them, deleting them as it does. Each
 * carries its name and the time it was kept in the headers `sharedFileHeaders`; one older than `sharedFilesMaxAgeMs`
 * is abandoned (the reader never came back to the page), and whichever side finds it deletes it.
 */
export const sharedFilesCache = `${cachePrefix}-shared-files`;

/** The query name of /share that carries the key of the files the worker kept. */
export const sharedFilesQuery = "files";

/** How long kept files wait for the share page: long enough to sign in first. */
export const sharedFilesMaxAgeMs = 60 * 60 * 1000;

/** The headers of a kept file's entry: its file name (URI-encoded) and when it was kept (milliseconds since the epoch). */
export const sharedFileHeaders = { name: "X-Shared-Name", at: "X-Shared-At" } as const;

/** The path a kept file is stored under: never fetched, only the key of its cache entry. */
export const sharedFilePath = (key: string, index: number) =>
  `/shared-files/${encodeURIComponent(key)}/${String(index)}`;

/** The key and the place among its files of a kept file's path; none for any other path. */
export function sharedFileOf(pathname: string): { key: string; index: number } | undefined {
  const m = /^\/shared-files\/([^/]+)\/(\d+)$/.exec(pathname);
  return m?.[1] === undefined || m[2] === undefined
    ? undefined
    : { key: decodeURIComponent(m[1]), index: Number(m[2]) };
}

/** Whether a file kept at `at` (its header's value) is abandoned by `now`; one with no valid time is. */
export function sharedFileExpired(at: string | null, now: number): boolean {
  const kept = Number(at);
  return at === null || !Number.isFinite(kept) || now - kept > sharedFilesMaxAgeMs;
}
