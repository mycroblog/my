// SPDX-License-Identifier: AGPL-3.0-only

// The settings on the real server (#3198, #3199): a reader signs out from them, which ends the session on the server
// (its token is refused from then on, a reload finds no session, and the reader's other tab leaves with them), and the
// display language a reader chose there is
// the account's, so that it is theirs again when they sign in after signing out. A sign-out that the network stalls, at
// the revocation or at the start page, leaves the reader a way on, with two tabs open (#4068), in the tab that follows
// too (#4072). Each reader is a fresh person: the
// scenario's people keep their sessions and their language. What each control of the settings saves is a component
// test on the fake (app-features, settings/display.dom.test.tsx).

import type { BrowserContext, Request, Route } from "@playwright/test";
import { Frame, Landing, ProfileForm, Settings, SignIn } from "./screens";
import { expect, test } from "./test";

/** Whether `request` is one of the client API that carries the session's access token. */
const withToken = (request: Request) =>
  new URL(request.url()).pathname.startsWith("/api/v1/") && request.headers()["authorization"] !== undefined;

test("a reader signs out from the settings, lands signed out at the server's address, and stays signed out; their other tab follows", async ({
  page,
  context,
  signIn,
  fresh,
}) => {
  const reader = await fresh.person();
  const asked = page.waitForRequest(withToken);
  await signIn(reader);
  const token = (await asked).headers()["authorization"] ?? "";
  // The server takes the token while the session lasts.
  const taken = await page.request.get("/api/v1/preferences", { headers: { Authorization: token } });
  expect(taken.status()).toBe(200);
  // The same session in a second tab of the browser, on a screen only a signed-in reader has.
  const other = await context.newPage();
  await other.goto("/notifications");
  await expect(new Frame(other).heading("Notifications")).toBeVisible();

  await new Frame(page).goTo("Settings");
  const settings = new Settings(page);
  await expect(settings.heading).toBeVisible();
  await settings.signOut();

  const landing = new Landing(page);
  await expect(landing.signIn).toBeVisible();
  await expect(page).toHaveURL("/");
  const refused = await page.request.get("/api/v1/preferences", { headers: { Authorization: token } });
  expect(refused.status()).toBe(401);
  // The other tab heard of it: it left for the server's address by itself, signed out too.
  await expect(new Landing(other).signIn).toBeVisible();
  await expect(other).toHaveURL("/");

  await page.reload();
  await expect(landing.signIn).toBeVisible();
  await expect(page).toHaveURL("/");
});

/**
 * Holds every request of the browser for `path` until `release()`: it neither answers nor fails, as on a network that
 * stalls (#4068). `requests` are the ones it held, in their order.
 */
async function held(context: BrowserContext, path: string) {
  const routes: Route[] = [];
  let released = false;
  await context.route(
    (url) => url.pathname === path,
    async (route) => {
      if (released) await route.continue();
      else routes.push(route);
    },
  );
  return {
    requests: routes as readonly Route[],
    release: async () => {
      released = true;
      // A request the page gave up meanwhile, for a later one of its own, has nothing left to continue.
      for (const route of routes) await route.continue().catch(() => undefined);
    },
  };
}

/** How long the app waits for the server to end the session, with a little over. */
const limit = 10_500;

test("a sign-out whose revocation stalls says that it did not finish, Cancel gives the app back, and a second one signs every tab out", async ({
  page,
  context,
  signIn,
  fresh,
}) => {
  await page.clock.install();
  await signIn(await fresh.person());
  const other = await context.newPage();
  await other.goto("/notifications");
  await expect(new Frame(other).heading("Notifications")).toBeVisible();
  const settings = new Settings(page);
  await settings.goTo();
  const revocation = await held(context, "/oauth/revoke");

  await settings.askToSignOut();
  await settings.confirmSignOut();
  await expect.poll(() => revocation.requests.length).toBe(1);
  await page.clock.runFor(limit);

  await expect(settings.signOutFailed).toBeVisible();
  await settings.cancelSignOut.click();
  await expect(settings.confirmation).toHaveCount(0);
  await new Frame(page).goTo("Notifications");
  await expect(new Frame(page).heading("Notifications")).toBeVisible();
  await expect(new Frame(other).heading("Notifications")).toBeVisible();

  await revocation.release();
  await settings.goTo();
  await settings.signOut();
  await expect(new Landing(page).signIn).toBeVisible();
  await expect(new Landing(other).signIn).toBeVisible();
});

test("a sign-out whose start page stalls offers to open the page, which then shows the reader signed out, as their other tab does", async ({
  page,
  context,
  signIn,
  fresh,
}) => {
  // The app waits 10 s of the wall's clock for the start, a third of a test's usual limit.
  test.slow();
  await signIn(await fresh.person());
  const other = await context.newPage();
  await other.goto("/notifications");
  await expect(new Frame(other).heading("Notifications")).toBeVisible();
  const settings = new Settings(page);
  await settings.goTo();
  const start = await held(context, "/");

  await settings.signOut();
  // Both tabs left for the start, which neither gets.
  await expect.poll(() => start.requests.length).toBe(2);
  // While a load of the page is under way Playwright reads nothing of it and moves no clock of it, but its keyboard
  // works: the focus is on the confirmation's button, which does nothing while the app waits and, 10 s on, asks for the
  // start once more. What the confirmation says then is the component's test.
  await expect(async () => {
    await page.keyboard.press("Enter");
    expect(start.requests.length).toBeGreaterThan(2);
  }).toPass();

  await start.release();
  for (const tab of [page, other]) {
    await expect(new Landing(tab).signIn).toBeVisible();
    await expect(tab).toHaveURL("/");
  }
});

test("a tab that follows a sign-out and whose start page stalls offers to open the page, from a form with unsaved changes too", async ({
  page,
  context,
  signIn,
  fresh,
}) => {
  // The app waits 10 s of the wall's clock for the start, a third of a test's usual limit.
  test.slow();
  await signIn(await fresh.person());
  const other = await context.newPage();
  await other.goto("/settings/profile/edit");
  const form = new ProfileForm(other);
  await expect(form.heading).toBeVisible();
  // A form with unsaved changes holds the page's unload, until the session is over.
  await form.displayName.click();
  await other.keyboard.type(" Snow");
  await expect(form.displayName).toHaveValue(/ Snow$/);
  const asked: string[] = [];
  other.on("dialog", (dialog) => {
    asked.push(dialog.type());
    void dialog.dismiss();
  });
  const settings = new Settings(page);
  await settings.goTo();
  // While a load of the page is under way Playwright reads nothing of it, but hears its console: the page itself says
  // when the focus came to the offer.
  const offered = "test: the focus is in a dialog";
  await other.evaluate((said) => {
    document.addEventListener("focusin", ({ target }) => {
      for (let at = target instanceof Element ? target : null; at !== null; at = at.parentElement)
        if (at.role === "alertdialog") console.log(said);
    });
  }, offered);
  const offer = other.waitForEvent("console", (message) => message.text() === offered);
  const start = await held(context, "/");

  await settings.signOut();
  // Both tabs left for the start, which neither gets; only the one that follows is touched from now on.
  await expect.poll(() => start.requests.length).toBe(2);
  await offer;
  // Its keyboard works too: Escape leads nowhere, and Tab reaches the offer's one button.
  await other.keyboard.press("Escape");
  await other.keyboard.press("Tab");
  await other.keyboard.press("Enter");
  await expect.poll(() => start.requests.length).toBe(3);
  expect(asked).toEqual([]);

  await start.release();
  await expect(new Landing(other).signIn).toBeVisible();
  await expect(other).toHaveURL("/");
});

test("a reader's display language, chosen in the settings, is theirs again when they sign in after signing out", async ({
  page,
  signIn,
  fresh,
}) => {
  const reader = await fresh.person();
  await signIn(reader);
  const settings = new Settings(page);
  await settings.goTo();
  const display = await settings.openDisplay();
  await expect(display.language).toHaveValue("");

  await display.chooseLanguage("日本語");

  // The app reads in Japanese from now on, with no reload.
  const japanese = new Settings(page, "ja");
  await expect(new Frame(page).heading("表示と投稿")).toBeVisible();
  await japanese.goTo();
  await japanese.signOut();
  await expect(new Landing(page).signIn).toBeVisible();

  const signInScreen = new SignIn(page);
  await signInScreen.open();
  await signInScreen.withPassword(reader.email, reader.password);

  await expect(new Frame(page).heading("ホーム")).toBeVisible();
  await japanese.goTo();
  const kept = await japanese.openDisplay();
  await expect(kept.language).toHaveValue("ja");
});
