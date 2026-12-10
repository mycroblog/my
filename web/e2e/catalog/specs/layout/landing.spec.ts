// SPDX-License-Identifier: AGPL-3.0-only

// The landing page as a visitor sees it (#4007), on its screen stories, at a phone's, a tablet's and a desktop's width:
// each section of the tour draws its picture of the product at work, under its text on a phone and beside it from a
// tablet on, in both directions and in Japanese; each tile draws its sample over its name; the introduction stands
// under a wide picture, beside one of a photo's shape, or beside a glimpse of posts; and a picture is for the eye
// alone: Tab walks the page's own links, a press over a sample's button reaches nothing of it, and it stands still
// under reduced motion. Which sections a server gets, and what each says, is the route test's
// (web/app/src/landing-tour.dom.test.tsx).

import type { Page } from "@playwright/test";
import { atRest, boxesAtRest, expectNoSidewaysScroll, type Box } from "../boxes";
import { expect, minimum, pc, test, type View } from "../test";

const story = (name: "wide" | "beside" | "plain" | "small") => `screens-landing--${name}`;

/** A tablet's width, between the phone's layout and the desktop's. */
const tablet = 768;

/** The three widths the page is read at. */
const widths = [minimum, tablet, pc];

// The edges of two boxes a layout rounded to device pixels may differ by less than a pixel.
const slack = 0.75;

/** A section of the page under a heading of the second level: its text, and the pictures drawn in it. */
type Section = {
  /** The box around the heading and the lines of text under it. */
  text: Box;
  /** Each picture's box, whether it is painted, and where a tile's name stands when the picture is a tile's. */
  pictures: { box: Box; painted: boolean; name: Box | null }[];
};

/**
 * The sections of the page in its order. A picture has no role and no name: it is the part of a section kept from
 * assistive technology (`aria-hidden`) that is no glyph of a link, found from the section's heading.
 */
const sectionsOf = (page: Page): Promise<Section[]> =>
  page
    .getByRole("main")
    .getByRole("heading", { level: 2 })
    .evaluateAll((headings) => {
      const boxOf = (element: Element) => {
        const { left, top, right, bottom, width, height } = element.getBoundingClientRect();
        return { left, top, right, bottom, width, height };
      };
      const around = (elements: Element[]) => {
        const boxes = elements.map(boxOf);
        const left = Math.min(...boxes.map((box) => box.left));
        const top = Math.min(...boxes.map((box) => box.top));
        const right = Math.max(...boxes.map((box) => box.right));
        const bottom = Math.max(...boxes.map((box) => box.bottom));
        return { left, top, right, bottom, width: right - left, height: bottom - top };
      };
      const hidden = (element: Element | null | undefined) => element?.closest("[aria-hidden='true']") ?? null;
      return headings.map((heading) => {
        const section = heading.closest("section");
        if (section === null) throw new Error(`catalog: "${heading.textContent}" heads no section`);
        const pictures = [...section.querySelectorAll("[aria-hidden='true']")].filter(
          (part) => part.closest("a") === null && hidden(part.parentElement) === null,
        );
        const lines = [...section.querySelectorAll("p, a")].filter(
          (line) => hidden(line) === null && line.closest("li") === null,
        );
        return {
          text: around([heading, ...lines]),
          pictures: pictures.map((picture) => {
            const style = getComputedStyle(picture);
            const name = picture.closest("li")?.querySelector("h3") ?? null;
            return {
              box: boxOf(picture),
              painted: style.visibility === "visible" && style.display !== "none" && style.opacity !== "0",
              name: name === null ? null : boxOf(name),
            };
          }),
        };
      });
    });

/** The sections of the tour: those that draw one picture beside their text. */
const tourOf = (sections: Section[]) => sections.filter((section) => section.pictures.length === 1);

/** Whether two boxes share a part of the page's height: they stand side by side, not one under the other. */
const sideBySide = (a: Box, b: Box) =>
  a.top < b.bottom - slack && b.top < a.bottom - slack && (a.right <= b.left + slack || b.right <= a.left + slack);

for (const [name, count, locales] of [
  ["wide", 7, ["en", "ja", "ar-XB"]],
  ["small", 2, ["en"]],
] as const)
  test(`each section of the tour draws its picture under its text on a phone and beside it from a tablet on (${name})`, async ({
    page,
    open,
  }) => {
    for (const locale of locales)
      for (const width of widths)
        await test.step(`${locale} at ${String(width)} px`, async () => {
          const view: View = { width, locale };
          // One load per locale: the widths after the first are the same page, resized.
          if (width === minimum) await open(story(name), view);
          else await page.setViewportSize({ width, height: 640 });
          const tour = tourOf(await atRest(() => sectionsOf(page)));

          expect(tour).toHaveLength(count);
          for (const { text, pictures } of tour) {
            const [picture] = pictures;
            if (picture === undefined) throw new Error("catalog: a section of the tour has no picture");
            expect(picture.painted).toBe(true);
            // A picture a reader can make out, not a strip: at least half of the narrowest page's width, and as high.
            expect(picture.box.width).toBeGreaterThanOrEqual(minimum / 2);
            expect(picture.box.height).toBeGreaterThanOrEqual(minimum / 2);
            if (width === minimum) expect(picture.box.top).toBeGreaterThanOrEqual(text.bottom - slack);
            else expect(sideBySide(text, picture.box)).toBe(true);
          }
          await expectNoSidewaysScroll(page);
        });
  });

test("each tile of what the server offers draws its sample over its name, at the three widths", async ({
  page,
  open,
}) => {
  await open(story("wide"), { width: minimum });
  for (const width of widths)
    await test.step(`at ${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const [tiles, ...others] = (await atRest(() => sectionsOf(page))).filter(
        (section) => section.pictures.length > 1,
      );

      expect(others).toHaveLength(0);
      // Polls, content warnings, quotes, articles, search and translation, on the server with everything on.
      expect(tiles?.pictures).toHaveLength(6);
      for (const { box, painted, name } of tiles?.pictures ?? []) {
        expect(painted).toBe(true);
        expect(box.height).toBeGreaterThan(0);
        expect(name).not.toBeNull();
        expect(box.bottom).toBeLessThanOrEqual((name?.top ?? 0) + slack);
      }
    });
});

/** The introduction's parts: the server's name, and the server's picture when it has one. */
const introduction = (page: Page) => {
  const main = page.getByRole("main");
  return { name: main.getByRole("heading", { level: 1 }), picture: main.getByRole("img") };
};

test("a wide picture of the server stands over the introduction, as wide as the page's column, at the three widths", async ({
  page,
  open,
}) => {
  await open(story("wide"), { width: minimum });
  for (const width of widths)
    await test.step(`at ${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const at = await boxesAtRest(introduction(page));

      expect(at.picture.bottom).toBeLessThanOrEqual(at.name.top + slack);
      expect(at.picture.left).toBeLessThanOrEqual(at.name.left + slack);
      expect(at.picture.right).toBeGreaterThanOrEqual(at.name.right - slack);
      // A banner: more than twice as wide as it is high.
      expect(at.picture.width).toBeGreaterThan(at.picture.height * 2);
    });
});

test("a picture of a photo's shape stands beside the introduction from a tablet on, and under it on a phone, at its own shape", async ({
  page,
  open,
}) => {
  await open(story("beside"), { width: minimum });
  for (const width of widths)
    await test.step(`at ${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const at = await boxesAtRest(introduction(page));

      if (width === minimum) expect(at.picture.top).toBeGreaterThanOrEqual(at.name.bottom - slack);
      else expect(at.picture.left).toBeGreaterThanOrEqual(at.name.right - slack);
      // The fake's picture is 8:5, and stays so: it is not cut to a banner.
      expect(Math.abs(at.picture.width / at.picture.height - 8 / 5)).toBeLessThan(0.02);
      await expectNoSidewaysScroll(page);
    });
});

/** The glimpse of sample posts in the introduction of a server without a picture, found from the server's name. */
const glimpseOf = (page: Page): Promise<{ name: Box; glimpse: Box | null }> =>
  page
    .getByRole("main")
    .getByRole("heading", { level: 1 })
    .evaluate((heading) => {
      const boxOf = (element: Element) => {
        const { left, top, right, bottom, width, height } = element.getBoundingClientRect();
        return { left, top, right, bottom, width, height };
      };
      const glimpse = heading.closest("section")?.querySelector("[aria-hidden='true']") ?? null;
      return { name: boxOf(heading), glimpse: glimpse === null ? null : boxOf(glimpse) };
    });

test("a server without a picture shows a glimpse of posts beside its introduction on a desktop, and under it below that", async ({
  page,
  open,
}) => {
  await open(story("plain"), { width: minimum });
  for (const width of widths)
    await test.step(`at ${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const { name, glimpse } = await atRest(() => glimpseOf(page));

      if (glimpse === null) throw new Error("catalog: the introduction draws no glimpse");
      expect(glimpse.height).toBeGreaterThanOrEqual(minimum / 2);
      if (width === pc) expect(sideBySide(name, glimpse)).toBe(true);
      else expect(glimpse.top).toBeGreaterThanOrEqual(name.bottom - slack);
      await expectNoSidewaysScroll(page);
    });
});

test("Tab walks the page's own links and stops in no picture", async ({ page, open }) => {
  await open(story("wide"), { width: pc });
  const links = page.getByRole("link");
  // The bar's two, the account's, the tour's three, the invitation's two and the footer's four.
  await expect(links).toHaveCount(12);

  const stops: string[] = [];
  for (let i = 0; i < 40; i += 1) {
    await page.keyboard.press("Tab");
    const stop = await page.evaluate(() => {
      const focused = document.activeElement;
      if (focused === null || focused === document.body) return null;
      return `${focused.closest("[aria-hidden='true']") === null ? "" : "in a picture: "}${focused.tagName.toLowerCase()}`;
    });
    if (stop === null) break;
    stops.push(stop);
  }

  expect(stops).toEqual(Array.from({ length: 12 }, () => "a"));
});

test("a press over a sample's button or link reaches nothing of its picture", async ({ page, open }) => {
  await open(story("wide"), { width: pc });

  const reached = () =>
    page
      .getByRole("main")
      .getByRole("heading", { level: 2 })
      .evaluateAll((headings) => {
        const said = { controls: 0, hit: [] as string[] };
        for (const heading of headings) {
          const pictures = heading.closest("section")?.querySelectorAll("[aria-hidden='true']") ?? [];
          for (const picture of pictures)
            for (const control of picture.querySelectorAll("a[href], button, input")) {
              control.scrollIntoView({ block: "center" });
              const box = control.getBoundingClientRect();
              if (box.width === 0 || box.height === 0) continue;
              said.controls += 1;
              const top = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
              if (top !== null && picture.contains(top)) said.hit.push(control.textContent.trim().slice(0, 40));
            }
        }
        return said;
      });

  // The pictures hold controls, as the product they show does, and a pointer finds none of them.
  await expect.poll(async () => (await reached()).controls).toBeGreaterThan(10);
  await expect.poll(async () => (await reached()).hit).toEqual([]);
});

test("under reduced motion no picture moves", async ({ page, open }) => {
  await open(story("wide"), { width: pc });

  const moving = () =>
    page
      .getByRole("main")
      .evaluate(
        (main) =>
          main
            .getAnimations({ subtree: true })
            .filter((animation) => animation.playState === "running" || animation.playState === "paused").length,
      );

  await expect.poll(moving).toBe(0);
});
