// SPDX-License-Identifier: AGPL-3.0-only

// What another app's share sends the installed client (#3903): a multipart post to /share, which the Service Worker
// answers with a 303 to the share page; for the tests of the worker and of the page that takes the files it keeps.

import { expect } from "bun:test";
import { sharedFilesQuery } from "@my/platform/sw-protocol";

/** A file to share, of `bytes`. */
export const sharedFile = (name: string, type: string, bytes: readonly number[] = [1, 2, 3, 4]): File =>
  new File([new Uint8Array(bytes)], name, { type });

/** The post an app's share makes to /share of `origin`: the words given, each file as `media`, and `others` beside. */
export function sharePost(
  origin: string,
  words: { title?: string; text?: string; url?: string },
  files: readonly File[] = [],
  others: Record<string, File> = {},
): Request {
  const form = new FormData();
  for (const [name, value] of Object.entries(words)) form.append(name, value);
  for (const f of files) form.append("media", f, f.name);
  for (const [name, f] of Object.entries(others)) form.append(name, f, f.name);
  return new Request(`${origin}/share`, { method: "POST", body: form });
}

/** Where the worker's answer sends the page, as a path and its query, once it is a 303 to `origin`. */
export function sentTo(answer: Response, origin: string): { path: string; query: URLSearchParams } {
  expect(answer.status).toBe(303);
  const location = answer.headers.get("Location");
  if (location === null) throw new Error("test: the answer has no Location");
  const to = new URL(location, origin);
  expect(to.origin).toBe(origin);
  return { path: to.pathname, query: to.searchParams };
}

/** The key the address names for the kept files. */
export function keyOf(to: { query: URLSearchParams }): string {
  const key = to.query.get(sharedFilesQuery);
  if (key === null || key === "") throw new Error("test: the address names no files");
  return key;
}
