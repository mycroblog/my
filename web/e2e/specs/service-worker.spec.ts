// SPDX-License-Identifier: AGPL-3.0-only

// Who gets the app's Service Worker (ADR-0028 §3, #4107): a reader with a session, from the page that opened it; never
// a visit without one, which would download the whole client. A browser that has the worker keeps it and its updates
// while signed out, until a sign-out takes it away. What the worker does offline is offline.spec.ts's, and with a push
// web-push.spec.ts's.

import type { BrowserContext, Page } from "@playwright/test";
import { controlledBy, newerWorkerCache, workerHeld, workerProxy } from "../src/service-worker";
import { Frame, Landing, Opening, Settings, Share, SignIn } from "./screens";
import { expect, test } from "./test";

const none = { registrations: 0, precaches: 0 };
const one = { registrations: 1, precaches: 1 };

/** The requests for the worker's script that the pages of `context` make from now on. */
function scriptRequests(context: BrowserContext): readonly string[] {
  const asked: string[] = [];
  context.on("request", (request) => {
    if (new URL(request.url()).pathname === "/sw.js") asked.push(request.url());
  });
  return asked;
}

/** Sends `text` and a picture to the app as the system's share sheet does: the manifest's share target, a form. */
async function shareFile(page: Page, text: string): Promise<void> {
  await page.evaluate((shared) => {
    const form = document.createElement("form");
    form.method = "POST";
    form.action = "/share";
    form.enctype = "multipart/form-data";
    const words = document.createElement("input");
    words.name = "text";
    words.value = shared;
    const files = document.createElement("input");
    files.type = "file";
    files.name = "media";
    const picture = Uint8Array.from(
      atob("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="),
      (c) => c.charCodeAt(0),
    );
    const held = new DataTransfer();
    held.items.add(new File([picture], "towpath.png", { type: "image/png" }));
    files.files = held.files;
    form.append(words, files);
    document.body.append(form);
    form.submit();
  }, text);
}

test("a visit without a session registers no worker and precaches nothing, and signing in registers it", async ({
  page,
  context,
  signIn,
  fresh,
}) => {
  const asked = scriptRequests(context);
  const landing = new Landing(page);
  await landing.open();
  await expect(landing.signIn).toBeVisible();
  // A second load: what the first one began has reached the browser by then.
  await page.reload();
  await expect(landing.signIn).toBeVisible();
  await expect.poll(() => workerHeld(page)).toEqual(none);
  expect(asked).toEqual([]);

  await signIn(await fresh.person());

  await controlledBy(page);
  await expect.poll(() => workerHeld(page)).toEqual(one);
  expect(asked).not.toEqual([]);
});

test("a visit whose session the server cannot tell registers no worker, whether its answer fails or stalls", async ({
  page,
  context,
}) => {
  await page.clock.install();
  const asked = scriptRequests(context);
  let stalls = false;
  let refreshes = 0;
  await context.route(
    (url) => url.pathname === "/oauth/token/refresh",
    async (route) => {
      refreshes += 1;
      if (!stalls) await route.fulfill({ status: 503 });
    },
  );
  const landing = new Landing(page);
  await landing.open();
  await expect(landing.signIn).toBeVisible();
  await expect.poll(() => refreshes).toBeGreaterThan(0);
  await expect.poll(() => workerHeld(page)).toEqual(none);

  stalls = true;
  refreshes = 0;
  await page.reload();
  await expect.poll(() => refreshes).toBe(1);
  await page.clock.runFor(10_500);
  await expect(new Opening(page).tryAgain()).toBeVisible();

  await expect.poll(() => workerHeld(page)).toEqual(none);
  expect(asked).toEqual([]);
});

test("opening the app with a session registers the worker", async ({ page, signedIn, fresh }) => {
  await signedIn(page, await fresh.person());
  await page.goto("/notifications");
  await expect(new Frame(page).heading("Notifications")).toBeVisible();

  await controlledBy(page);
  await expect.poll(() => workerHeld(page)).toEqual(one);
});

test("a signed-out browser that has the worker keeps it, and takes a newer one", async ({
  browser,
  signedIn,
  fresh,
}) => {
  const proxy = await workerProxy();
  const context = await browser.newContext({ proxy: { server: proxy.server } });
  try {
    const page = await context.newPage();
    await signedIn(page, await fresh.person());
    await page.goto("/notifications");
    await controlledBy(page);

    await context.clearCookies();
    proxy.deploy();
    await page.goto("/");

    await expect(new Landing(page).signIn).toBeVisible();
    // The browser checks for a newer worker at a time of its own after the navigation, so this has no limit but the test's.
    await expect(async () => {
      await expect.poll(() => page.evaluate((name) => caches.has(name), newerWorkerCache)).toBe(true);
    }).toPass();
    await expect.poll(async () => (await workerHeld(page)).registrations).toBe(1);
  } finally {
    await context.close();
    proxy.stop();
  }
});

test("a sign-out takes the worker and its precache away, and the next visit does not bring them back", async ({
  page,
  signIn,
  fresh,
}) => {
  await signIn(await fresh.person());
  await controlledBy(page);
  const settings = new Settings(page);
  await settings.goTo();
  await settings.signOut();
  const landing = new Landing(page);
  await expect(landing.signIn).toBeVisible();

  await page.reload();
  await expect(landing.signIn).toBeVisible();
  await expect.poll(() => workerHeld(page)).toEqual(none);
});

test("a share to the installed app opens the composer with its text and file for a signed-in reader", async ({
  page,
  signIn,
  fresh,
}) => {
  await signIn(await fresh.person());
  await controlledBy(page);

  await shareFile(page, "The towpath this morning.");

  const composer = new Share(page).composer();
  await composer.holds("The towpath this morning.");
  await expect(composer.attachments).toHaveCount(1);
});

test("a share without a worker goes through the sign-in to the composer with its text, without the file", async ({
  page,
  fresh,
}) => {
  await new Landing(page).open();
  await expect(new Landing(page).signIn).toBeVisible();

  await shareFile(page, "The towpath this morning.");

  const signIn = new SignIn(page);
  await expect(signIn.heading).toBeVisible();
  const reader = await fresh.person();
  await signIn.withPassword(reader.email, reader.password);
  const composer = new Share(page).composer();
  await composer.holds("The towpath this morning.");
  await expect(composer.attachments).toHaveCount(0);
});
