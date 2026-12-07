// SPDX-License-Identifier: AGPL-3.0-only

// The shell's Content-Security-Policy on the real server (#3211): no style or script of the app is refused on the
// home timeline, in a dialog, and in the settings, and the pressables take the rule React Aria would otherwise put in
// a style of its own (`touch-action`), from the design system's stylesheet; and the media viewer loads nothing the
// policy refuses while a picture's original is on its way, nor once it has come (#3827). Each refusal is a
// `securitypolicyviolation` event of the document, which a script the page runs before its own collects.

import type { Locator, Page, Route } from "@playwright/test";
import type { Drawing } from "../src/drawing";
import { Frame, homeTimeline, Settings } from "./screens";
import { expect, test } from "./test";

/** Has the page keep every refusal of the policy in `window.refused`, from before its own scripts run. */
const collectRefusals = async (page: Page): Promise<void> => {
  await page.addInitScript(() => {
    const seen: string[] = [];
    (window as unknown as { refused: string[] }).refused = seen;
    document.addEventListener("securitypolicyviolation", (event) => {
      seen.push(`${event.effectiveDirective} ${event.blockedURI} ${event.sample}`.trim());
    });
  });
};

/** What the policy refused on the page so far, each as its directive, what it blocked and the start of it. */
const refused = (page: Page): Promise<string[]> =>
  page.evaluate(() => (window as unknown as { refused?: string[] }).refused ?? []);

/**
 * The `touch-action` of the first pressable of React Aria on the page, and whether a style claims its rule. Chromium
 * reads `pan-x pan-y pinch-zoom` back as `manipulation`, which allows the same; a pressable without the rule is `auto`.
 */
const pressables = (page: Page) =>
  page.evaluate(() => {
    const pressable = document.querySelector("[data-react-aria-pressable]");
    return {
      touchAction: pressable === null ? "no pressable" : getComputedStyle(pressable).touchAction,
      injected: document.querySelector("style#react-aria-pressable-style") !== null,
    };
  });

test("the shell's policy refuses nothing on the home timeline, in a dialog and in the settings, and a pressable takes its rule from the stylesheet", async ({
  page,
  signIn,
  fresh,
}) => {
  await collectRefusals(page);
  await signIn(await fresh.person());
  const frame = new Frame(page);
  await expect.poll(() => pressables(page)).toEqual({ touchAction: "manipulation", injected: false });
  await expect.poll(() => refused(page)).toEqual([]);

  const composer = await frame.newPost();
  await expect(composer.dialog).toBeVisible();
  await expect.poll(() => refused(page)).toEqual([]);
  await page.keyboard.press("Escape");
  await expect(composer.dialog).toBeHidden();

  await frame.goTo("Settings");
  await expect(new Settings(page).heading).toBeVisible();
  await expect.poll(() => pressables(page)).toEqual({ touchAction: "manipulation", injected: false });
  await expect.poll(() => refused(page)).toEqual([]);
});

/** A landscape picture larger than its preview, so that the server serves an original apart from the preview. */
const ridge: Drawing = {
  width: 1600,
  height: 1000,
  top: [250, 190, 140],
  bottom: [60, 70, 110],
  shapes: [{ kind: "wave", y: 600, amplitude: 60, period: 700, phase: 0, color: [40, 50, 60] }],
};

/**
 * What the viewer's stage shows: the empty box of the original's size the preview fills before the original comes (a
 * canvas, which has no role, hidden from assistive technology) as its width, height, `aria-hidden`, background and
 * drawn shape (width over height, to two places); and the pictures, each as its address, its alt text and whether
 * it is drawn.
 */
const stageOf = (viewer: Locator) =>
  viewer.evaluate((dialog) => {
    const stage = dialog.querySelector("[data-viewer-stage]");
    const boxes = Array.from(stage?.querySelectorAll("canvas") ?? []).map((box) => {
      const drawn = box.getBoundingClientRect();
      return {
        width: box.width,
        height: box.height,
        hidden: box.ariaHidden,
        backing: getComputedStyle(box).backgroundImage,
        shape: drawn.height === 0 ? 0 : Math.round((drawn.width / drawn.height) * 100) / 100,
      };
    });
    const pictures = Array.from(stage?.querySelectorAll("img") ?? []).map((image) => ({
      src: image.src,
      alt: image.alt,
      drawn: image.complete && image.naturalWidth > 0,
    }));
    return { boxes, pictures };
  });

test("the media viewer shows a picture's preview in the original's box before the original comes, then the original, and the policy refuses nothing", async ({
  page,
  signIn,
  fresh,
}) => {
  const author = await fresh.person();
  const post = await fresh.post(author, {
    text: "The ridge this morning.",
    image: { name: "ridge.png", description: "A ridge at dawn", drawing: ridge },
  });
  const [media] = post.media;
  const original = media?.url;
  const preview = media?.preview_url;
  const { width, height } = media?.meta ?? {};
  if (original === undefined || preview === undefined || width === undefined || height === undefined)
    throw new Error("test: the picture has no original, preview or size");
  expect(preview).not.toBe(original);

  // The original's request is held, never answered, until the test lets it go: the viewer stays before it.
  const held: Route[] = [];
  let released = false;
  await page.route(original, (route) => (released ? route.continue() : void held.push(route)));
  await collectRefusals(page);
  await signIn(await fresh.person({ follows: [author] }));
  const article = homeTimeline(page).post(author.displayName, post.text).article;
  await article.getByRole("button", { name: "Open image: A ridge at dawn", exact: true }).click();
  const viewer = page.getByRole("dialog", { name: "Media", exact: true });
  await expect(viewer).toBeVisible();

  // Before the original: one empty box of the original's size and shape, hidden from assistive technology, the
  // preview behind it, and no picture.
  await expect
    .poll(() => stageOf(viewer))
    .toEqual({
      boxes: [
        {
          width,
          height,
          hidden: "true",
          backing: expect.stringContaining(preview),
          shape: Math.round((width / height) * 100) / 100,
        },
      ],
      pictures: [],
    });
  await expect.poll(() => held.length).toBeGreaterThan(0);
  await expect.poll(() => refused(page)).toEqual([]);

  // The original comes: the stage shows it, drawn, in place of the box.
  released = true;
  for (const route of held.splice(0)) await route.continue();
  await expect.poll(() => stageOf(viewer)).toEqual({ boxes: [], pictures: [{ src: original, alt: "", drawn: true }] });
  await expect.poll(() => refused(page)).toEqual([]);
});
