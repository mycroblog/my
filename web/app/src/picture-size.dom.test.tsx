// SPDX-License-Identifier: AGPL-3.0-only

// A reader chooses how large a post's pictures are drawn (#4213): with no choice kept the posts draw them as before;
// Small, chosen in the display settings, makes them tiles on the screens the reader goes to next, with no reload, and
// a tile opens the viewer at its picture, a video's too; and no request the app makes from the choice on carries it.
// What a tile is and does by itself is the design system's (picture-size.dom.test.tsx), the row the settings'
// (app-features, settings/display.dom.test.tsx), and that the choice reaches the root, here and from another tab,
// @my/platform's; that it survives a reload of the app and reaches its other tabs is the E2E's
// (web/e2e/specs/settings.spec.ts).

import { expect, onTestFinished, test } from "bun:test";
import { createAppData, watchServer } from "@my/app-data";
import { createFakeApi, fakeOrigin, type FakeOptions } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import { screen, within } from "@testing-library/react";
import { main, renderApp, type TestApp } from "./test/app";
import { feedOf, postOf } from "./test/posts";
import type { FakeApp } from "./test/server";

const key = "my:picture-size";

/** Forgets the choice when the test ends, as the device had none before it. */
function forgetting() {
  onTestFinished(() => {
    localStorage.removeItem(key);
    document.documentElement.removeAttribute("data-picture-size");
  });
}

/**
 * The app's server as `fakeApp` makes it, which keeps every request the app sends it: its method and address, its
 * headers and its body, as text.
 */
function recording(options: FakeOptions): FakeApp & { sent: string[] } {
  const fake = createFakeApi(options);
  const sent: string[] = [];
  const watch = watchServer({
    server: fakeOrigin,
    fetch: async (request) => {
      const copy = request.clone();
      const headers = Array.from(copy.headers, ([name, value]) => `${name}: ${value}`).join("\n");
      sent.push(`${copy.method} ${copy.url}\n${headers}\n\n${await copy.text()}`);
      return fake.serve(request);
    },
    followDevice: false,
  });
  const api = createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: watch.fetch });
  const data = createAppData(api, undefined, watch);
  return {
    fake,
    watch,
    data: { ...data, connection: { server: fakeOrigin, fetch: watch.fetch } },
    visitor: false,
    sent,
  };
}

/** The requests among `sent` that say anything of the choice: its name, in any spelling, or the size chosen. */
const carrying = (sent: readonly string[]) => sent.filter((request) => /picture|small/i.test(request));

const walk = "週末の散歩、三枚";
const tide = "夕方の潮が満ちてくるところ";
const ridge = "朝の山並み。尾根が三つ重なっている";
const sea = "昼の海。空は淡い青";
const loaf = "丸いパンを上から見たところ";
const dusk = "夕暮れの浜に波が寄せる。空が橙から紫に変わっていく";

/** Yuki's post in the home timeline that holds `text`. */
const yukis = async (text: string) => postOf(await feedOf("Home timeline"), "Yuki 雪", text);
/** What the buttons of `post` for its pictures are named, in the post's order. */
const pictures = (post: HTMLElement) =>
  within(post)
    .getAllByRole("button")
    .map((button) => button.getAttribute("aria-label") ?? "")
    .filter((name) => /^(Open|Play) (image|GIF|video)/.test(name));

test("with no choice kept, a post's pictures are drawn as before: a video plays in place and opens whole from its corner", async () => {
  forgetting();
  await renderApp("/", { viewer: "hana" });

  expect(document.documentElement.hasAttribute("data-picture-size")).toBe(false);
  expect(pictures(await yukis(tide))).toEqual([`Play video: ${dusk}`, "Open video"]);
});

/** Chooses `size` in the display settings, and returns how many requests the app had sent before it. */
async function choose(app: TestApp, on: { sent: string[] }, size: "Small" | "Large"): Promise<number> {
  const row = await main().findByRole<HTMLSelectElement>("combobox", { name: "Images and videos in posts" });
  const before = on.sent.length;
  await app.user.selectOptions(row, size);
  return before;
}

test("Small, chosen in the display settings, makes the posts' pictures tiles with no reload, and Large puts the box back", async () => {
  forgetting();
  const on = recording({ viewer: "hana" });
  const app = await renderApp("/", { on });
  expect(pictures(await yukis(tide))).toEqual([`Play video: ${dusk}`, "Open video"]);

  await app.navigate("/settings/display");
  const before = await choose(app, on, "Small");

  // A screen the app had not read yet, which it asks the server for: the post's thread draws tiles too.
  await app.navigate(app.fake.postPath("yuki-walk"));
  const inThread = postOf(await feedOf("Thread"), "Yuki 雪", walk);
  expect(pictures(inThread)).toEqual([ridge, sea, loaf].map((alt) => `Open image: ${alt}`));
  await app.navigate("/");

  // The video is a tile that opens it: nothing plays in the timeline.
  expect(pictures(await yukis(tide))).toEqual([`Open video: ${dusk}`]);
  expect(pictures(await yukis(walk))).toEqual([ridge, sea, loaf].map((alt) => `Open image: ${alt}`));

  await app.navigate("/settings/display");
  await choose(app, on, "Large");
  await app.navigate("/");
  expect(pictures(await yukis(tide))).toEqual([`Play video: ${dusk}`, "Open video"]);

  // The app went on asking the server (the thread): nothing it sent says the choice.
  expect(on.sent.length).toBeGreaterThan(before);
  expect(carrying(on.sent.slice(before))).toEqual([]);
});

test("a tile opens the viewer at its picture, a video's too, and no request says the choice", async () => {
  forgetting();
  const on = recording({ viewer: "hana" });
  const app = await renderApp("/settings/display", { on });
  const before = await choose(app, on, "Small");
  await app.navigate("/");

  await app.user.click(within(await yukis(walk)).getByRole("button", { name: `Open image: ${sea}` }));
  const media = within(await screen.findByRole("dialog", { name: "Media" }));
  expect(media.getByText("2 of 3")).toBeDefined();
  expect(media.getByRole("paragraph").textContent).toBe(sea);
  await app.user.keyboard("{Escape}");

  const tile = within(await yukis(tide)).getByRole("button", { name: `Open video: ${dusk}` });
  await app.user.click(tile);
  const whole = within(await screen.findByRole("dialog", { name: "Media" }));
  expect(whole.getByRole("paragraph").textContent).toBe(dusk);
  await app.user.click(whole.getByRole("button", { name: "Close" }));
  expect(screen.queryByRole("dialog", { name: "Media" })).toBeNull();
  expect(app.focused()).toBe(tile);
  expect(carrying(on.sent.slice(before))).toEqual([]);
});
