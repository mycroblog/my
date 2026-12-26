// SPDX-License-Identifier: AGPL-3.0-only

// The settings on the real server (#3198, #3199): a reader signs out from them, which ends the session on the server
// (its token is refused from then on, a reload finds no session, and the reader's other tab leaves with them), and the
// display language a reader chose there is
// the account's, so that it is theirs again when they sign in after signing out. A sign-out that the network stalls, at
// the revocation or at the start page, leaves the reader a way on, with two tabs open (#4068), in the tab that follows
// too (#4072). Each reader is a fresh person: the
// scenario's people keep their sessions and their language. What each control of the settings saves is a component
// test on the fake (app-features, settings/display.dom.test.tsx). How large a post's pictures are drawn (#4213) is
// the browser's alone: the choice shows in the reader's other tab at once and after a reload of the app, and the
// server is told nothing of it and holds what it held.

import type { BrowserContext, Request, Route } from "@playwright/test";
import type { Drawing } from "../src/drawing";
import { Frame, homeTimeline, Landing, ProfileForm, Settings, SignIn } from "./screens";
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

/** A landscape picture, which a post draws as wide as itself where no size is chosen. */
const ridge: Drawing = {
  width: 1600,
  height: 1000,
  top: [250, 190, 140],
  bottom: [60, 70, 110],
  shapes: [{ kind: "wave", y: 600, amplitude: 60, period: 700, phase: 0, color: [40, 50, 60] }],
};

/**
 * What `request` says of the size of a post's pictures: the choice's name anywhere in its address, its headers or
 * its body, or the size itself in a request of the API; empty when it says nothing.
 */
function saysTheSize(request: Request): string[] {
  const url = new URL(request.url());
  const whole = `${request.url()}\n${JSON.stringify(request.headers())}\n${request.postData() ?? ""}`;
  const said: string[] = [];
  if (/picture/i.test(whole)) said.push(`${request.method()} ${url.pathname} names the choice`);
  const ofTheApi = url.pathname.startsWith("/api/") || url.pathname.startsWith("/oauth/");
  if (ofTheApi && /small/i.test(`${url.pathname}${url.search}\n${request.postData() ?? ""}`))
    said.push(`${request.method()} ${url.pathname} says small`);
  return said;
}

test("small pictures, chosen in the settings, show in the reader's other tab at once and after a reload, and the server is told nothing and holds what it held", async ({
  page,
  context,
  signIn,
  fresh,
}) => {
  const alt = "A ridge at dawn";
  const author = await fresh.person();
  const post = await fresh.post(author, {
    text: "The ridge this morning.",
    image: { name: "ridge.png", description: alt, drawing: ridge },
  });
  const asked = page.waitForRequest(withToken);
  await signIn(await fresh.person({ follows: [author] }));
  const token = (await asked).headers()["authorization"] ?? "";
  /**
   * What the server keeps for the reader, by name: the members of their preferences. Their values are not compared:
   * the app settles the language and the zone of an account that follows the browser by itself, when it opens.
   */
  const kept = async () => {
    const answer = await page.request.get("/api/v1/preferences", { headers: { Authorization: token } });
    const preferences = (await answer.json()) as Record<string, unknown>;
    return Object.keys(preferences).sort();
  };
  const before = await kept();
  expect(before).toContain("link_card_size");

  // The reader's other tab, on the home timeline: with no choice kept, the picture is as wide as the post.
  const other = await context.newPage();
  await other.goto("/");
  const there = homeTimeline(other).post(author.displayName, post.text);
  await expect(there.image(alt)).toBeVisible();
  const share = () => there.imageShare(alt, post.text);
  await expect.poll(share).toBeGreaterThan(0.9);

  // Every request of both tabs from here on.
  const sent: Request[] = [];
  context.on("request", (request) => sent.push(request));
  const settings = new Settings(page);
  await settings.goTo();
  const display = await settings.openDisplay();
  await expect(display.pictures).toHaveValue("large");

  await display.choosePictures("small");

  await expect(display.pictures).toHaveValue("small");
  // The other tab follows with no reload: the picture is a tile, a quarter of the post's width.
  await expect.poll(share).toBeLessThan(0.3);

  // A reload of each tab: the app starts with the choice the browser kept.
  await other.reload();
  await expect(there.image(alt)).toBeVisible();
  await expect.poll(share).toBeLessThan(0.3);
  await page.reload();
  await expect(display.pictures).toHaveValue("small");

  // The tabs asked the server for their screens again, and nothing they sent says the choice.
  const toTheApi = sent.filter((request) => new URL(request.url()).pathname.startsWith("/api/v1/"));
  expect(toTheApi.length).toBeGreaterThan(0);
  expect(sent.flatMap(saysTheSize)).toEqual([]);
  const after = await kept();
  expect(after).toEqual(before);

  // Large again forgets it, in the other tab too.
  await display.choosePictures("large");
  await expect(display.pictures).toHaveValue("large");
  await expect.poll(share).toBeGreaterThan(0.9);
});
