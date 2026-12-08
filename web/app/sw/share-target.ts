// SPDX-License-Identifier: AGPL-3.0-only

// What the worker does with a share from another app (the manifest's `share_target`, which the server generates): the
// form posted to /share carries the title, the text and the URL, and the files under `media`. The files wait in a
// cache of their own for the share page, under a fresh key (@my/platform/sw-protocol); the worker answers with a 303
// to /share with the names given and that key, which the page reads and attaches the files from. Files it cannot keep
// (no room left) are let go, and the page opens with the rest of the share. Kept files the page never took are
// deleted at the next share, or when the reader signs out with every cache.

import {
  sharedFileExpired,
  sharedFileHeaders,
  sharedFilePath,
  sharedFilesCache,
  sharedFilesQuery,
} from "@my/platform/sw-protocol";

/** The names of the share page's query a share carries over, as the manifest's `params` name them. */
const sharedNames = ["title", "text", "url"] as const;

/** The form's name of the shared files. */
const filesName = "media";

/**
 * The address the worker sends a share to: /share with each of `fields` given (a string, not empty), and `key`, the
 * kept files', when some were kept.
 */
export function sharedAddress(fields: (name: string) => unknown, key: string | undefined): string {
  const query = new URLSearchParams();
  for (const name of sharedNames) {
    const value = fields(name);
    if (typeof value === "string" && value !== "") query.set(name, value);
  }
  if (key !== undefined) query.set(sharedFilesQuery, key);
  const search = query.toString();
  return search === "" ? "/share" : `/share?${search}`;
}

/** Deletes the kept files abandoned by `now`. */
async function prune(cache: Cache, now: number): Promise<void> {
  const requests = await cache.keys();
  await Promise.all(
    requests.map(async (request) => {
      const kept = await cache.match(request);
      if (kept === undefined || sharedFileExpired(kept.headers.get(sharedFileHeaders.at), now)) {
        await cache.delete(request);
      }
    }),
  );
}

/** Keeps `files` under a fresh key, which it returns; none when there are none, or they could not all be kept. */
async function keep(files: readonly File[]): Promise<string | undefined> {
  if (files.length === 0) return undefined;
  const key = crypto.randomUUID();
  const now = Date.now();
  let cache: Cache | undefined;
  try {
    cache = await caches.open(sharedFilesCache);
    await prune(cache, now);
    const opened = cache;
    await Promise.all(
      files.map((file, index) =>
        opened.put(
          sharedFilePath(key, index),
          new Response(file, {
            headers: {
              "Content-Type": file.type === "" ? "application/octet-stream" : file.type,
              [sharedFileHeaders.name]: encodeURIComponent(file.name),
              [sharedFileHeaders.at]: String(now),
            },
          }),
        ),
      ),
    );
    return key;
  } catch {
    // No room, or no cache: what was kept of these goes, and the page opens without files.
    if (cache !== undefined) {
      const opened = cache;
      await Promise.all(files.map((_, index) => opened.delete(sharedFilePath(key, index)))).catch(() => undefined);
    }
    return undefined;
  }
}

/** The worker's answer to a share posted to /share: its files kept, a 303 to the share page. */
export async function receiveShare(request: Request, origin: string): Promise<Response> {
  let form: FormData | undefined;
  try {
    form = await request.formData();
  } catch {
    // Not a form the worker can read: the share page opens empty.
    form = undefined;
  }
  const files = form === undefined ? [] : form.getAll(filesName).filter((v): v is File => v instanceof File);
  const key = await keep(files);
  return Response.redirect(
    new URL(
      sharedAddress((name) => form?.get(name), key),
      origin,
    ).href,
    303,
  );
}
