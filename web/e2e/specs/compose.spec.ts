// SPDX-License-Identifier: AGPL-3.0-only

// A person writes a post in the composer, and it is on their home timeline and their profile, also after a reload. A
// video attached there has a still that the browser took of it (ADR-0005 §9).

import { tinyWebM } from "../src/av";
import { Frame, homeTimeline, Profile } from "./screens";
import { expect, test } from "./test";

test("a person posts from the composer and finds the post on home and on their profile", async ({
  page,
  signIn,
  fresh,
}) => {
  const writer = await fresh.person();
  const text = "Composer check: the reading room opens at nine on Sunday.";
  await signIn(writer);
  const composer = await new Frame(page).newPost();
  await expect(composer.text).toBeFocused();
  await composer.write(text);
  await composer.post();
  await expect(homeTimeline(page).post(writer.displayName, text).article).toBeVisible();
  await page.reload();
  await expect(homeTimeline(page).post(writer.displayName, text).article).toBeVisible();
  const profile = new Profile(page, writer);
  await profile.open();
  await expect(profile.posts.post(writer.displayName, text).article).toBeVisible();
});

test("a video attached in the composer is uploaded with a poster and a blurhash of its frame", async ({
  page,
  signIn,
  fresh,
}) => {
  await signIn(await fresh.person());
  const composer = await new Frame(page).newPost();
  // The state, and whether it has each of the two, that the server last said of the upload, which the app reads until it
  // is processed.
  let said: unknown;
  page.on("response", (r) => {
    if (r.request().method() !== "GET" || !/\/media\/[^/]+$/.test(new URL(r.url()).pathname)) return;
    void r.json().then((media: { state?: string; preview_url?: string; blurhash?: string }) => {
      said = { state: media.state, poster: media.preview_url !== undefined, blurhash: media.blurhash !== undefined };
    });
  });
  await composer.attach({ name: "dusk.webm", mimeType: "video/webm", buffer: Buffer.from(tinyWebM()) });
  await expect.poll(() => said).toEqual({ state: "ready", poster: true, blurhash: true });
});
