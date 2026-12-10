// SPDX-License-Identifier: AGPL-3.0-only

// A page of sections that each stand beside a picture for the eye alone, as a landing page is (the server's, and the
// tour the documentation site draws), read for its layout tests: the sections under the headings of the second level,
// with the box of each one's text and of each picture drawn in it.

import type { Page } from "@playwright/test";
import type { Box } from "./boxes";
import { minimum, pc } from "./test";

/** A tablet's width, between the phone's layout and the desktop's. */
const tablet = 768;

/** The three widths such a page is read at. */
export const widths = [minimum, tablet, pc];

// The edges of two boxes a layout rounded to device pixels may differ by less than a pixel.
export const slack = 0.75;

/** A section of the page under a heading of the second level: its text, and the pictures drawn in it. */
export type Section = {
  /** The box around the heading and the lines of text under it. */
  text: Box;
  /** Each picture's box, whether it is painted, and where a tile's name stands when the picture is a tile's. */
  pictures: { box: Box; painted: boolean; name: Box | null }[];
};

/**
 * The sections of the page in its order. A picture has no role and no name: it is the part of a section kept from
 * assistive technology (`aria-hidden`) that is no glyph of a link, found from the section's heading.
 */
export const sectionsOf = (page: Page): Promise<Section[]> =>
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
export const tourOf = (sections: Section[]): Section[] => sections.filter((section) => section.pictures.length === 1);

/** Whether two boxes share a part of the page's height: they stand side by side, not one under the other. */
export const sideBySide = (a: Box, b: Box): boolean =>
  a.top < b.bottom - slack && b.top < a.bottom - slack && (a.right <= b.left + slack || b.right <= a.left + slack);

/** The glimpse of the product beside the page's name, in its introduction: both boxes, found from the name. */
export const glimpseOf = (page: Page): Promise<{ name: Box; glimpse: Box | null }> =>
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
