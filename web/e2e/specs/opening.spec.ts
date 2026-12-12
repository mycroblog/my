// SPDX-License-Identifier: AGPL-3.0-only

// The app opening on a network that holds its requests (#4072): a token refresh that does not answer shows a page with
// Try again after 10 s, and a retry, or the answer that comes late, opens the app signed in, with what the device
// keeps of the reader as it was; and words whose file is held give way to English until they come. When the page shows
// and what each answer does to it is the component's test (web/app/src/opening.dom.test.tsx).

import type { BrowserContext, Page, Route } from "@playwright/test";
import { controlledBy } from "../src/service-worker";
import { Frame, Opening } from "./screens";
import { expect, test } from "./test";

/** Holds every request `matches` picks until `release()`: it neither answers nor fails. */
async function held(context: BrowserContext, matches: (url: URL) => boolean) {
  const routes: Route[] = [];
  let released = false;
  await context.route(matches, async (route) => {
    if (released) await route.continue();
    else routes.push(route);
  });
  return {
    requests: routes as readonly Route[],
    /** Lets the requests from now on through; the ones held stay so. */
    pass: () => {
      released = true;
    },
    /** Lets every request through, the held ones too. */
    release: async () => {
      released = true;
      // A request the page gave up meanwhile has nothing left to continue.
      for (const route of routes) await route.continue().catch(() => undefined);
    },
  };
}

const refresh = (url: URL) => url.pathname === "/oauth/token/refresh";

/** What the test leaves on the device, as the app keeps the reader's: in the tab's storage and in a cache. */
const keep = (page: Page) =>
  page.evaluate(async () => {
    sessionStorage.setItem("my.confirmation.link", "kept");
    localStorage.setItem("test:kept", "kept");
    await caches.open("test:kept");
  });
const kept = (page: Page) =>
  page.evaluate(async () => [
    sessionStorage.getItem("my.confirmation.link"),
    localStorage.getItem("test:kept"),
    await caches.has("test:kept"),
  ]);

for (const then of ["a retry", "the late answer"] as const)
  test(`a token refresh that stalls shows a way to try again after 10 s, and ${then} opens the app signed in, with what the device keeps`, async ({
    page,
    context,
    signIn,
    fresh,
  }) => {
    await page.clock.install();
    await signIn(await fresh.person());
    await controlledBy(page);
    await keep(page);
    const refreshes = await held(context, refresh);
    const opening = new Opening(page);

    await page.goto("/notifications", { waitUntil: "commit" });
    await expect.poll(() => refreshes.requests.length).toBe(1);
    await page.clock.runFor(9_000);
    await expect(opening.tryAgain()).toHaveCount(0);
    await page.clock.runFor(1_500);
    await expect(opening.tryAgain()).toBeVisible();

    if (then === "a retry") {
      refreshes.pass();
      await opening.tryAgain().click();
    } else await refreshes.release();

    await expect(new Frame(page).heading("Notifications")).toBeVisible();
    await expect(opening.tryAgain()).toHaveCount(0);
    await expect(page).toHaveURL("/notifications");
    await expect.poll(() => kept(page)).toEqual(["kept", "kept", true]);
  });

test.describe("in Japanese", () => {
  test.use({ locale: "ja" });

  test("words that are held give way to English on the page of a stalled opening, and to Japanese once they come", async ({
    page,
    context,
  }) => {
    await page.clock.install();
    const words = await held(context, (url) => /\/assets\/.*\bja\b.*\.js$/.test(url.pathname));
    const refreshes = await held(context, refresh);
    const opening = new Opening(page);

    await page.goto("/", { waitUntil: "commit" });
    await expect.poll(() => words.requests.length).toBeGreaterThan(0);
    await expect(async () => {
      await page.clock.runFor(1_000);
      expect(refreshes.requests.length).toBe(1);
    }).toPass();
    await page.clock.runFor(10_500);
    await expect(opening.tryAgain("en")).toBeVisible();

    await words.release();

    await expect(opening.tryAgain("ja")).toBeVisible();
    await expect(opening.tryAgain("en")).toHaveCount(0);
  });
});
