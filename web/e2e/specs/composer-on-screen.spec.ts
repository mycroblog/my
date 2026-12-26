// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on Home on the real server (ADR-0110 §11, #4214): a reader turns it on in the settings, and Home
// holds the composer with no reload and after one; a post written there is the server's, first in the timeline when
// sent at its head, and told with Show the post when sent from further down, where the timeline stays; what is
// written when the reader leaves Home is a draft on the server and in the composer again when Home is back, from where
// it is posted once; the choice is the browser's, of which the server is told nothing; and under a tablet's width the
// app is as without the choice. Each reader is a fresh person. Every state of the composer, and what leaves Home with
// what, is a route test on the fake (web/app, composer-on-screen.dom.test.tsx); how it is laid out is a catalog spec
// (catalog/specs/layout/composer-on-screen.spec.ts).

import type { Page, Request } from "@playwright/test";
import { Frame, homeTimeline, Notice, Settings } from "./screens";
import { expect, test, type FreshPerson } from "./test";

/** Whether `request` is one of the client API that carries the session's access token. */
const withToken = (request: Request) =>
  new URL(request.url()).pathname.startsWith("/api/v1/") && request.headers()["authorization"] !== undefined;

/** The access token the page sent last: each load of the page takes a new one, and the one before is refused. */
function lastToken(page: Page): () => string {
  let token = "";
  page.on("request", (request) => {
    if (withToken(request)) token = request.headers()["authorization"] ?? token;
  });
  return () => token;
}

/** Turns Keep the post form on Home on in the settings, and goes to Home by the navigation, with no reload. */
async function keptOnHome(page: Page): Promise<Frame> {
  const settings = new Settings(page);
  await settings.goTo();
  const display = await settings.openDisplay();
  await display.keepComposerOnHome(true);
  const frame = new Frame(page);
  await frame.goTo("Home");
  await expect(frame.heading("Home")).toBeVisible();
  return frame;
}

/** The texts of the reader's drafts as the server holds them. */
async function draftsOf(page: Page, token: () => string): Promise<string[]> {
  const answer = await page.request.get("/api/v1/drafts", { headers: { Authorization: token() } });
  const { items } = (await answer.json()) as { items: { text: string }[] };
  return items.map((draft) => draft.text);
}

/** How many posts of the home timeline hold `text`. */
const holding = (page: Page, text: string) =>
  homeTimeline(page).posts.evaluateAll(
    (posts, words) => posts.filter((post) => post.textContent.includes(words)).length,
    text,
  );

/** Whether the home timeline's first post holds `text`. */
const leads = (page: Page, text: string) =>
  homeTimeline(page).posts.evaluateAll((posts, words) => posts[0]?.textContent.includes(words) ?? false, text);

/** What `request` of the client API says of the choice: its name anywhere in its address or its body. */
function saysTheChoice(request: Request): string[] {
  const url = new URL(request.url());
  if (!url.pathname.startsWith("/api/") && !url.pathname.startsWith("/oauth/")) return [];
  const whole = `${url.pathname}${url.search}\n${request.postData() ?? ""}`;
  return /composer|on[-_ ]?screen|post[-_ ]?form/i.test(whole) ? [`${request.method()} ${url.pathname}`] : [];
}

test("a reader keeps the post form on Home from the settings: a post sent at the head lands first, one sent from further down leaves the timeline where it is and is shown from its notice, a reload keeps the choice, and the server is told nothing of it", async ({
  page,
  signIn,
  fresh,
}) => {
  const writer: FreshPerson = await fresh.person();
  // Enough of the writer's own posts for Home to scroll.
  for (let n = 0; n < 14; n += 1) await fresh.post(writer, { text: `Earlier note ${String(n)} of the walk.` });
  const token = lastToken(page);
  const asked = page.waitForRequest(withToken);
  await signIn(writer);
  await asked;
  const frame = new Frame(page);
  const notice = new Notice(page);
  const composer = frame.composerOnHome;
  // With no choice kept, Home has no composer.
  await expect(homeTimeline(page).posts).not.toHaveCount(0);
  await expect(composer.text).toHaveCount(0);
  /** What the server keeps for the reader, by name: the members of their preferences. */
  const kept = async () => {
    const answer = await page.request.get("/api/v1/preferences", { headers: { Authorization: token() } });
    return Object.keys((await answer.json()) as Record<string, unknown>).sort();
  };
  const before = await kept();
  const sent: Request[] = [];
  page.on("request", (request) => sent.push(request));

  await keptOnHome(page);

  await expect(composer.text).toBeVisible();
  await expect(composer.text).not.toBeFocused();
  await expect(composer.postButton).toBeDisabled();

  const atTheHead = "Sent from the head of Home, where the form stands.";
  await test.step("a post sent at the head lands first, with no notice, the focus on the heading", async () => {
    await composer.write(atTheHead);
    await composer.postInPlace();
    await expect.poll(() => leads(page, atTheHead)).toBe(true);
    await expect(frame.heading("Home")).toBeFocused();
    await expect(notice.action("Show the post")).toHaveCount(0);
    await expect(composer.postButton).toBeDisabled();
  });

  const furtherDown = "Sent from further down, while reading older notes.";
  await test.step("a post sent from further down leaves the timeline where it is, and Show the post goes to it", async () => {
    await page.mouse.move(640, 600);
    await page.mouse.wheel(0, 900);
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(400);
    /** Where the post the reader looks at stands in the viewport: the first one that starts in its lower half. */
    const watched = () =>
      homeTimeline(page).posts.evaluateAll((posts) => {
        const marked = posts.find((one) => one instanceof HTMLElement && one.dataset["watched"] !== undefined);
        const one = marked ?? posts.find((candidate) => candidate.getBoundingClientRect().top > window.innerHeight / 2);
        if (!(one instanceof HTMLElement)) return Number.NaN;
        one.dataset["watched"] = "";
        return one.getBoundingClientRect().top;
      });
    await composer.write(furtherDown);
    await composer.holds(furtherDown);
    const stood = await watched();
    expect(stood).toBeGreaterThan(0);

    await composer.postInPlace();

    await expect(notice.action("Show the post")).toBeVisible();
    await expect(notice.text("Posted")).toBeVisible();
    // Where it was to the pixel: the page scrolls by whole pixels, the composer's height holds a part of one.
    await expect.poll(async () => Math.abs((await watched()) - stood)).toBeLessThan(1);
    await notice.action("Show the post").click();
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBe(0);
    await expect(frame.heading("Home")).toBeFocused();
    await expect(notice.action("Show the post")).toHaveCount(0);
    await expect.poll(() => leads(page, furtherDown)).toBe(true);
  });

  await test.step("a reload keeps the choice, and the server holds both posts once", async () => {
    await page.reload();
    await expect(composer.text).toBeVisible();
    await composer.holds("");
    await expect.poll(() => leads(page, furtherDown)).toBe(true);
    await expect.poll(() => holding(page, furtherDown)).toBe(1);
    await expect.poll(() => holding(page, atTheHead)).toBe(1);
  });

  // The page wrote to the server (the two posts), and nothing it sent says the choice; the server keeps what it kept.
  const posted = sent.filter((r) => r.method() === "POST" && new URL(r.url()).pathname.endsWith("/statuses"));
  expect(posted).toHaveLength(2);
  expect(sent.flatMap(saysTheChoice)).toEqual([]);
  await expect.poll(kept).toEqual(before);
});

test("what a reader has written on Home when they leave it is a draft on the server, in the dialog elsewhere and in the composer when Home is back, from where it is posted once", async ({
  page,
  signIn,
  fresh,
}) => {
  const writer = await fresh.person();
  const token = lastToken(page);
  const asked = page.waitForRequest(withToken);
  await signIn(writer);
  await asked;
  const frame = await keptOnHome(page);
  const composer = frame.composerOnHome;
  const text = "Left on Home: the ferry timetable changes on Monday.";
  await expect.poll(() => draftsOf(page, token)).toEqual([]);
  await composer.write(text);
  await composer.holds(text);

  // Leaving Home sends it to the server as a draft, and says nothing.
  const kept = page.waitForResponse(
    (r) => r.request().method() === "POST" && new URL(r.url()).pathname.endsWith("/drafts"),
  );
  await frame.goTo("Notifications");
  await kept;
  await expect(frame.heading("Notifications")).toBeVisible();
  await expect(frame.composerOnHome.text).toHaveCount(0);
  await expect(new Notice(page).action("Undo")).toHaveCount(0);
  await expect.poll(() => draftsOf(page, token)).toEqual([text]);

  await test.step("elsewhere, New post opens the dialog with it", async () => {
    const dialog = await frame.newPost();
    await dialog.holds(text);
    // Left by its backdrop, as by accident: the post stays kept.
    await page.mouse.click(8, 8);
    await expect(dialog.dialog).toBeHidden();
  });

  await test.step("back at Home, the composer holds it, without the caret, and posts it once", async () => {
    await frame.goTo("Home");
    await expect(composer.text).toBeVisible();
    await composer.holds(text);
    await expect(composer.text).not.toBeFocused();
    await expect.poll(() => draftsOf(page, token)).toEqual([text]);

    await composer.postInPlace();

    await expect.poll(() => holding(page, text)).toBe(1);
    await expect.poll(() => draftsOf(page, token)).toEqual([]);
  });

  await test.step("after a reload the composer still stands, empty, and the post is there once", async () => {
    await page.reload();
    await expect(composer.text).toBeVisible();
    await composer.holds("");
    await expect.poll(() => holding(page, text)).toBe(1);
    await expect.poll(() => draftsOf(page, token)).toEqual([]);
  });
});

test.describe("on a phone", () => {
  test.use({ viewport: { width: 390, height: 844 } });

  test("the choice changes nothing: Home has no composer and New post opens the dialog, and the same browser made wide shows the composer", async ({
    page,
    signIn,
    fresh,
  }) => {
    const writer = await fresh.person();
    await signIn(writer);
    const frame = await keptOnHome(page);
    await expect(frame.composerOnHome.text).toHaveCount(0);

    const text = "Sent from a phone, by the dialog as before.";
    const dialog = await frame.newPostOnPhone();
    await dialog.write(text);
    await dialog.post();
    await expect(homeTimeline(page).post(writer.displayName, text).article).toBeVisible();
    await expect(frame.composerOnHome.text).toHaveCount(0);

    // The choice was kept all along: wide enough, the same page shows the composer.
    await page.setViewportSize({ width: 1280, height: 720 });
    await expect(frame.composerOnHome.text).toBeVisible();
    await frame.composerOnHome.holds("");
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(frame.composerOnHome.text).toHaveCount(0);
  });
});
