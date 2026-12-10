// SPDX-License-Identifier: AGPL-3.0-only

// The scenes of the tour the documentation site's landing page draws (#4025), on their stories
// (web/app/src/tour-scenes.stories.tsx), at a phone's, a tablet's and a desktop's width: each scene stands under its
// text on a phone and beside it from a tablet on, on the side the tour gives it, in both directions and in Japanese;
// the product at a glance stands beside the hero's words on a desktop; each tile draws its sample over its name; and a
// scene is for the eye alone: Tab stops in none, and a press over a sample's button reaches nothing of it. None of
// these scenes moves, whatever the reader asked for. What each scene shows is the component test's
// (web/app/src/tour-scenes.dom.test.tsx).

import { atRest, expectNoSidewaysScroll } from "../boxes";
import { glimpseOf, type Section, sectionsOf, sideBySide, slack, tourOf, widths } from "../sections";
import { expect, minimum, pc, test, type View } from "../test";

const story = (name: string) => `screens-landing-tour-scenes--${name}`;

/** The side of its text a scene stands on from a tablet on. */
type Side = "start" | "end";

/** The scenes that have a section of their own, each with the side it stands on in the tour. */
const scenes: readonly (readonly [string, Side])[] = [
  ["moderation", "start"],
  ["supporters", "end"],
  ["books", "start"],
  ["scale", "end"],
  ["extend", "start"],
];

/** A section's scene is painted at a size a reader can make out, under its text on a phone and on `side` of it above. */
function expectBeside(
  { text, pictures }: Section,
  side: Side,
  { width, locale }: Required<Pick<View, "width" | "locale">>,
) {
  const [picture, ...others] = pictures;
  if (picture === undefined || others.length > 0) throw new Error("catalog: the section draws no one scene");
  expect(picture.painted).toBe(true);
  // Not a strip: at least half of the narrowest page's width, and as high.
  expect(picture.box.width).toBeGreaterThanOrEqual(minimum / 2);
  expect(picture.box.height).toBeGreaterThanOrEqual(minimum / 2);
  if (width === minimum) {
    expect(picture.box.top).toBeGreaterThanOrEqual(text.bottom - slack);
    return;
  }
  expect(sideBySide(text, picture.box)).toBe(true);
  // The start is the left where the page reads from left to right, and the right where it reads the other way.
  const onTheLeft = (side === "start") === (locale !== "ar-XB");
  if (onTheLeft) expect(picture.box.right).toBeLessThanOrEqual(text.left + slack);
  else expect(picture.box.left).toBeGreaterThanOrEqual(text.right - slack);
}

for (const [name, side] of scenes)
  test(`the ${name} scene stands under its text on a phone, and at the ${side} of it from a tablet on`, async ({
    page,
    open,
  }) => {
    for (const locale of ["en", "ja", "ar-XB"] as const)
      for (const width of widths)
        await test.step(`${locale} at ${String(width)} px`, async () => {
          // One load per locale: the widths after the first are the same page, resized.
          if (width === minimum) await open(story(name), { width, locale });
          else await page.setViewportSize({ width, height: 640 });
          const sections = await atRest(() => sectionsOf(page));

          expect(sections).toHaveLength(1);
          const [section] = sections;
          if (section === undefined) throw new Error("catalog: the story has no section");
          expectBeside(section, side, { width, locale });
          await expectNoSidewaysScroll(page);
        });
  });

test("the product at a glance stands beside the hero's words on a desktop, and under them below that", async ({
  page,
  open,
}) => {
  for (const locale of ["en", "ja"] as const)
    for (const width of widths)
      await test.step(`${locale} at ${String(width)} px`, async () => {
        if (width === minimum) await open(story("glimpse"), { width, locale });
        else await page.setViewportSize({ width, height: 640 });
        const { name, glimpse } = await atRest(() => glimpseOf(page));

        if (glimpse === null) throw new Error("catalog: the hero draws no glimpse");
        expect(glimpse.width).toBeGreaterThanOrEqual(minimum / 2);
        expect(glimpse.height).toBeGreaterThanOrEqual(minimum / 2);
        if (width === pc) expect(sideBySide(name, glimpse)).toBe(true);
        else expect(glimpse.top).toBeGreaterThanOrEqual(name.bottom - slack);
        await expectNoSidewaysScroll(page);
      });
});

test("each of the four tiles draws its sample over its name, at the three widths", async ({ page, open }) => {
  for (const locale of ["en", "ja"] as const)
    for (const width of widths)
      await test.step(`${locale} at ${String(width)} px`, async () => {
        if (width === minimum) await open(story("tiles"), { width, locale });
        else await page.setViewportSize({ width, height: 640 });
        const [tiles, ...others] = await atRest(() => sectionsOf(page));

        expect(others).toHaveLength(0);
        // Polls, content warnings, quotes and articles: what every server has from its first start.
        expect(tiles?.pictures).toHaveLength(4);
        for (const { box, painted, name } of tiles?.pictures ?? []) {
          expect(painted).toBe(true);
          expect(box.height).toBeGreaterThan(0);
          expect(name).not.toBeNull();
          expect(box.bottom).toBeLessThanOrEqual((name?.top ?? 0) + slack);
        }
        await expectNoSidewaysScroll(page);
      });
});

test("the whole tour in Japanese draws every scene on its side and the four tiles, inside the page at the three widths", async ({
  page,
  open,
}) => {
  await open(story("japanese"), { width: minimum });
  for (const width of widths)
    await test.step(`at ${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const sections = await atRest(() => sectionsOf(page));
      const tour = tourOf(sections);

      expect(tour).toHaveLength(scenes.length);
      for (const [at, section] of tour.entries()) {
        const side = scenes[at]?.[1];
        if (side === undefined) throw new Error("catalog: a section past the tour's scenes");
        expectBeside(section, side, { width, locale: "ja" });
      }
      expect(sections.filter((section) => section.pictures.length > 1).map((tiles) => tiles.pictures.length)).toEqual([
        4,
      ]);
      const { glimpse } = await atRest(() => glimpseOf(page));
      expect(glimpse?.height).toBeGreaterThanOrEqual(minimum / 2);
      await expectNoSidewaysScroll(page);
    });
});

test("Tab walks the page's own link and stops in no scene", async ({ page, open }) => {
  await open(story("japanese"), { width: pc });
  // The hero's way on is the page's one link: every other is a sample's, in a scene.
  await expect(page.getByRole("link")).toHaveCount(1);

  const stops: string[] = [];
  for (let i = 0; i < 40; i += 1) {
    await page.keyboard.press("Tab");
    const stop = await page.evaluate(() => {
      const focused = document.activeElement;
      if (focused === null || focused === document.body) return null;
      return `${focused.closest("[aria-hidden='true']") === null ? "" : "in a scene: "}${focused.tagName.toLowerCase()}`;
    });
    if (stop === null) break;
    stops.push(stop);
  }

  expect(stops).toEqual(["a"]);
});

test("a press over a sample's button or link reaches nothing of its scene", async ({ page, open }) => {
  await open(story("japanese"), { width: pc });

  const reached = () =>
    page.getByRole("main").evaluate((main) => {
      const said = { scenes: 0, controls: 0, hit: [] as string[] };
      const scenes = [...main.querySelectorAll("[aria-hidden='true']")].filter(
        (part) => part.closest("a") === null && (part.parentElement?.closest("[aria-hidden='true']") ?? null) === null,
      );
      for (const scene of scenes) {
        said.scenes += 1;
        for (const control of scene.querySelectorAll("a[href], button, input")) {
          control.scrollIntoView({ block: "center" });
          const box = control.getBoundingClientRect();
          if (box.width === 0 || box.height === 0) continue;
          said.controls += 1;
          const top = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
          if (top !== null && scene.contains(top)) said.hit.push(control.textContent.trim().slice(0, 40));
        }
      }
      return said;
    });

  // The glimpse, the five scenes and the four tiles hold controls, as the product they show does, and a pointer
  // finds none of them.
  await expect.poll(async () => (await reached()).scenes).toBe(10);
  await expect.poll(async () => (await reached()).controls).toBeGreaterThan(10);
  await expect.poll(async () => (await reached()).hit).toEqual([]);
});
