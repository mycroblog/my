// SPDX-License-Identifier: AGPL-3.0-only

// The app's Service Worker in the E2E tests (ADR-0028 §3): waiting until it controls a page, so that what the page
// loads next goes through it; what the browser holds of it, whether or not it has one; and a proxy that gives the
// browser a newer worker than the server has.

import { createServer, request, type IncomingHttpHeaders } from "node:http";
import type { AddressInfo } from "node:net";
import type { Page } from "@playwright/test";

/**
 * Resolves once the app's Service Worker is active and controls `page`. Only with a session, or in a browser that has
 * the worker: without one it never resolves. The function is not async: waitForFunction takes a promise for a true value,
 * whatever it resolves to.
 */
export async function controlledBy(page: Page): Promise<void> {
  await page.waitForFunction(() => navigator.serviceWorker.controller?.state === "activated");
}

/** What the browser of `page` holds of the app's worker: how many registrations, and how many precaches. */
export function workerHeld(page: Page): Promise<{ registrations: number; precaches: number }> {
  return page.evaluate(async () => ({
    registrations: (await navigator.serviceWorker.getRegistrations()).length,
    precaches: (await caches.keys()).filter((name) => name.includes("precache")).length,
  }));
}

/** The cache that the newer worker of `workerProxy` opens as it installs: the browser has it once it took the worker. */
export const newerWorkerCache = "test:newer-worker";

/**
 * A forward proxy for a context's `proxy` option, which passes every request on to the server on this machine. From
 * `deploy()` on it answers /sw.js with the server's worker and a listener after it, as a deploy changes the file. The
 * browser's own check for a newer worker goes through it, which `context.route` never sees.
 */
export async function workerProxy(): Promise<{ server: string; deploy: () => void; stop: () => void }> {
  let deployed = false;
  const newer = `\nself.addEventListener("install", (e) => e.waitUntil(caches.open(${JSON.stringify(newerWorkerCache)})));\n`;
  const proxy = createServer((req, res) => {
    const url = new URL(req.url ?? "/", `http://${req.headers.host ?? ""}`);
    const changes = deployed && url.pathname === "/sw.js";
    const headers: IncomingHttpHeaders = { ...req.headers };
    if (changes) {
      // The whole file as text: neither compressed nor "not modified".
      delete headers["accept-encoding"];
      delete headers["if-none-match"];
      delete headers["if-modified-since"];
    }
    const passed = request(
      // The address the demo server listens on, which the name localhost may not lead to first.
      { host: "127.0.0.1", port: url.port, path: url.pathname + url.search, method: req.method, headers },
      (answer) => {
        const answered = { ...answer.headers };
        if (changes) {
          delete answered["content-length"];
          delete answered.etag;
        }
        res.writeHead(answer.statusCode ?? 502, answered);
        answer.pipe(res, { end: !changes });
        if (changes) answer.on("end", () => res.end(newer));
      },
    );
    passed.on("error", () => res.destroy());
    res.on("close", () => passed.destroy());
    req.pipe(passed);
  });
  await new Promise<void>((done) => proxy.listen(0, "127.0.0.1", done));
  return {
    server: `http://127.0.0.1:${String((proxy.address() as AddressInfo).port)}`,
    deploy: () => {
      deployed = true;
    },
    stop: () => {
      proxy.close();
      proxy.closeAllConnections();
    },
  };
}
