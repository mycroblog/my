// SPDX-License-Identifier: AGPL-3.0-only

// The browser's Cache Storage, for the tests of what the Service Worker keeps and the page takes (the files another app
// shared, #3903): neither Bun nor happy-dom has one. It stands in `caches` of the globals until the test ends, keeps
// each entry by its path (the worker and the page are of one origin), answers every call a turn later as a browser
// does, and says of a delete whether this call removed the entry, so that two tabs reading at once race as they would.
// It can refuse writes (a full disk) or every call (a browser that took the caches away).

import { onTestFinished } from "bun:test";
import {
  sharedFileExpired,
  sharedFileHeaders,
  sharedFilePath,
  sharedFilesCache,
  sharedFilesMaxAgeMs,
} from "@my/platform/sw-protocol";

type Entry = { readonly url: string; readonly response: Response };

export type FakeCacheStorage = {
  /** The paths of the entries of the cache `name`, in the order they were written, and their headers. */
  entries(name: string): { path: string; headers: Headers }[];
  /** The response of the cache `name` at `path`, a copy each time, or undefined. */
  held(name: string, path: string): Response | undefined;
  /** Makes the `n`th write from now on refuse, as a full disk does, and every write after it too if `onward`. */
  refusePut(n: number, onward?: boolean): void;
  /** Makes every call refuse from now on. */
  breakAll(): void;
};

const turn = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

/** The path and query of `request`, read against `origin` where it is relative. */
const pathOf = (request: RequestInfo | URL, origin: string) => {
  const url = new URL(
    typeof request === "string" ? request : request instanceof URL ? request.href : request.url,
    origin,
  );
  return url.pathname + url.search;
};

/** Installs a Cache Storage of the origin `origin` in `caches` until the test ends, and returns it. */
export function fakeCacheStorage(origin: string): FakeCacheStorage {
  const stores = new Map<string, Map<string, Entry>>();
  let puts = 0;
  let refusedFrom: { at: number; onward: boolean } | undefined;
  let broken = false;

  const check = async () => {
    await turn();
    if (broken) throw new DOMException("The caches are gone.", "SecurityError");
  };

  const cacheOf = (store: Map<string, Entry>) => ({
    async match(request: RequestInfo | URL) {
      await check();
      return store.get(pathOf(request, origin))?.response.clone();
    },
    async keys() {
      await check();
      return [...store.values()].map((entry) => new Request(entry.url));
    },
    async put(request: RequestInfo | URL, response: Response) {
      await check();
      puts += 1;
      if (refusedFrom !== undefined && (puts === refusedFrom.at || (refusedFrom.onward && puts > refusedFrom.at)))
        throw new DOMException("The disk is full.", "QuotaExceededError");
      const path = pathOf(request, origin);
      // A browser reads the body whole before the write settles.
      const body = await response.arrayBuffer();
      store.delete(path);
      store.set(path, {
        url: new URL(path, origin).href,
        response: new Response(body, { status: response.status, headers: new Headers(response.headers) }),
      });
    },
    async delete(request: RequestInfo | URL) {
      await check();
      return store.delete(pathOf(request, origin));
    },
  });

  const storage = {
    async open(name: string) {
      await check();
      let store = stores.get(name);
      if (store === undefined) {
        store = new Map();
        stores.set(name, store);
      }
      return cacheOf(store);
    },
    async has(name: string) {
      await check();
      return stores.has(name);
    },
    async delete(name: string) {
      await check();
      return stores.delete(name);
    },
    async keys() {
      await check();
      return [...stores.keys()];
    },
    async match(request: RequestInfo | URL) {
      await check();
      for (const store of stores.values()) {
        const found = store.get(pathOf(request, origin));
        if (found !== undefined) return found.response.clone();
      }
      return undefined;
    },
  };

  const had = Object.getOwnPropertyDescriptor(globalThis, "caches");
  Object.defineProperty(globalThis, "caches", { configurable: true, writable: true, value: storage });
  onTestFinished(() => {
    if (had) Object.defineProperty(globalThis, "caches", had);
    else Reflect.deleteProperty(globalThis, "caches");
  });

  return {
    entries: (name) =>
      [...(stores.get(name)?.entries() ?? [])].map(([path, entry]) => ({ path, headers: entry.response.headers })),
    held: (name, path) => stores.get(name)?.get(path)?.response.clone(),
    refusePut: (n, onward = false) => {
      refusedFrom = { at: puts + n, onward };
    },
    breakAll: () => {
      broken = true;
    },
  };
}

/**
 * The moment the worker stamps on a file it keeps, now, in the form the protocol reads: the one of the forms a stamp
 * could take that `sharedFileExpired` reads as kept now and as expired past the files' age.
 */
function stampNow(): string {
  const now = Date.now();
  for (const at of [String(now), new Date(now).toISOString(), new Date(now).toUTCString()])
    if (!sharedFileExpired(at, now) && sharedFileExpired(at, now + sharedFilesMaxAgeMs + 60_000)) return at;
  throw new Error("test: no form of a stamp reads as now");
}

/** Keeps `files` under `key` as the worker does once an app shared them: one entry each, in order, stamped now. */
export async function keptShared(key: string, files: readonly File[]): Promise<void> {
  const cache = await caches.open(sharedFilesCache);
  const at = stampNow();
  for (const [i, file] of files.entries())
    await cache.put(
      sharedFilePath(key, i),
      new Response(file, {
        headers: { "Content-Type": file.type, [sharedFileHeaders.name]: file.name, [sharedFileHeaders.at]: at },
      }),
    );
}
