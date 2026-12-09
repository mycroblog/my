// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder slot (Placeholder) as a reader sees it, on its stories: each state in each of its three places
// stays inside its page and what holds it, at the minimum width and on a desktop, in both directions; empty, emptied
// by a filter and failed stand centred in their slot; a load says it loads and shows its skeletons only once the
// delay passed, its slot keeping its height while it waits; an area's creating link stands at its heading's end. What
// the slot is to assistive technology and the keyboard is its component test's (placeholder.dom.test.tsx).

import type { Locator, Page } from "@playwright/test";
import { expectNoComputedViolations } from "../axe";
import { atRest, boxOf, expectNoSidewaysScroll, reachingOut } from "../boxes";
import { expect, pc, test } from "../test";

const story = (name: "slot" | "area-head" | "change") => `design-system-placeholder--${name}`;

/** How many loading slots assistive technology reads: busy statuses, shown. */
const busySlots = (page: Page): Promise<number> =>
  page.getByRole("status").evaluateAll((slots) => slots.filter((slot) => slot.ariaBusy === "true").length);

/** Waits until every loading slot of the page shows, its delay passed. */
async function loadingShown(page: Page): Promise<void> {
  await expect
    .poll(() =>
      page
        .getByRole("status", { includeHidden: true })
        .evaluateAll((slots) =>
          slots.filter((slot) => slot.ariaBusy === "true" && getComputedStyle(slot).visibility !== "visible"),
        )
        .then((waiting) => waiting.length),
    )
    .toBe(0);
}

/**
 * What reaches out of what holds it (`reachingOut`), but the words a loading slot keeps for assistive technology
 * alone: they take a pixel's room, past their holder's edge as such words do, and no reader sees them.
 */
async function reachingOutSeen(page: Page): Promise<string[]> {
  const spoken = await page
    .getByRole("status")
    .evaluateAll((slots) =>
      slots.flatMap((slot) =>
        [...(slot.ariaBusy === "true" ? slot.querySelectorAll("*") : [])]
          .filter((element) => element.getBoundingClientRect().width <= 1 && element.textContent.trim() !== "")
          .map((element) => element.textContent.trim().replaceAll(/\s+/g, " ").slice(0, 40)),
      ),
    );
  return (await reachingOut(page)).filter((line) => !spoken.some((text) => line.includes(`> "${text}" from `)));
}

test("each story keeps its page's width and what it holds inside it, at the minimum width and on a desktop, in both directions", async ({
  page,
  open,
}) => {
  for (const name of ["slot", "area-head", "change"] as const)
    for (const locale of ["en", "ar-XB"] as const)
      await test.step(`${name} (${locale})`, async () => {
        await open(story(name), { locale });
        await loadingShown(page);
        // The slot's story shows its three loads, their skeletons drawn, before what holds them is read.
        if (name === "slot") await expect.poll(() => busySlots(page)).toBe(3);
        for (const width of [320, pc]) {
          await page.setViewportSize({ width, height: 640 });
          await expectNoSidewaysScroll(page);
          // The other stories draw rows beside the slot, whose surfaces reach toward the screen's edges by design:
          // what stays inside its holder is read of the slot's own story.
          if (name !== "slot") continue;
          const reaching = await atRest(() => reachingOutSeen(page));
          expect({ name, locale, width, reaching }).toEqual({ name, locale, width, reaching: [] });
        }
      });
});

/**
 * How far each line of the words a reader sees in the slots stands from its slot's middle, in px, those more than one
 * off, with their words; the busy slots, which show skeletons, are left out.
 */
const offCentre = (slots: Locator): Promise<string[]> =>
  slots.evaluateAll((elements) =>
    elements.flatMap((slot) => {
      if (slot.ariaBusy === "true") return [];
      const box = slot.getBoundingClientRect();
      const middle = (box.left + box.right) / 2;
      const off: string[] = [];
      const walker = document.createTreeWalker(slot, NodeFilter.SHOW_TEXT);
      const range = document.createRange();
      for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
        const text = (node.textContent ?? "").trim();
        if (text === "") continue;
        range.selectNodeContents(node);
        // A line is the run of its pieces, which the bidirectional algorithm may split (right to left, a mark of
        // the pseudo-locale beside the words).
        const lines = new Map<number, { left: number; right: number }>();
        for (const piece of range.getClientRects()) {
          const top = Math.round(piece.top);
          const line = lines.get(top);
          lines.set(top, {
            left: Math.min(line?.left ?? piece.left, piece.left),
            right: Math.max(line?.right ?? piece.right, piece.right),
          });
        }
        for (const line of lines.values()) {
          const by = Math.abs((line.left + line.right) / 2 - middle);
          if (by > 1) off.push(`"${text.slice(0, 30)}" ${by.toFixed(1)} px off its slot's middle`);
        }
      }
      return off;
    }),
  );

test("empty, emptied by a filter and failed stand centred in their slot, each line of their words and Try again", async ({
  page,
  open,
}) => {
  for (const locale of ["en", "ar-XB"] as const) {
    await open(story("slot"), { locale });
    // The story draws empty in four slots and emptied by a filter in three, statuses besides the loading ones, and
    // failed in three, alerts.
    await expect
      .poll(() =>
        page.getByRole("status").evaluateAll((slots) => slots.filter((slot) => slot.ariaBusy !== "true").length),
      )
      .toBe(7);
    await expect(page.getByRole("alert")).toHaveCount(3);
    for (const width of [320, pc]) {
      await page.setViewportSize({ width, height: 640 });
      const off = await atRest(async () => [
        ...(await offCentre(page.getByRole("status"))),
        ...(await offCentre(page.getByRole("alert"))),
      ]);
      expect({ locale, width, off }).toEqual({ locale, width, off: [] });
    }
  }
});

test("the slot's states pass the computed rules of axe in both themes", async ({ page, open }) => {
  await open(story("slot"), { width: pc });
  await loadingShown(page);
  await expectNoComputedViolations(page);
});

/** The slot that loads, held at `ms` of its delay: whether its words show, and its height. */
const heldAt = (status: Locator, ms: number) =>
  status.evaluate((slot, at) => {
    for (const animation of slot.getAnimations({ subtree: true })) {
      animation.pause();
      animation.currentTime = at;
    }
    const shown = [...slot.querySelectorAll("*")].some((element) => getComputedStyle(element).visibility === "visible");
    return {
      shown: shown || getComputedStyle(slot).visibility === "visible",
      height: slot.getBoundingClientRect().height,
    };
  }, ms);

test("a load says it loads and shows its skeletons only after 400 ms, its slot keeping its height until then", async ({
  page,
  open,
}) => {
  await open(story("change"), { width: pc });
  const load = page.getByRole("button", { name: "Load in 2 s", exact: true });
  // Pressed from the page itself, which then holds the slot's own animations before a frame passed.
  const held = await load.evaluate(async (button) => {
    if (!(button instanceof HTMLElement)) return -1;
    button.click();
    for (let frame = 0; frame < 30; frame += 1) {
      const slot = document.querySelector('[role="status"][aria-busy="true"]');
      if (slot !== null) {
        const animations = slot.getAnimations({ subtree: true });
        for (const animation of animations) animation.pause();
        return animations.length;
      }
      await new Promise((frameDrawn) => requestAnimationFrame(frameDrawn));
    }
    return -1;
  });
  expect(held).toBeGreaterThan(0);
  const status = page.getByRole("status", { includeHidden: true });
  const words = page.getByText("Loading voice chat rooms…", { exact: true });

  const waiting = await heldAt(status, 0);
  expect(waiting.shown).toBe(false);
  await expect(words).toBeHidden();
  // Hidden, it is out of what assistive technology reads.
  await expect(page.getByRole("status")).toHaveCount(0);
  expect(waiting.height).toBeGreaterThan(0);
  expect((await heldAt(status, 399)).shown).toBe(false);

  const shown = await heldAt(status, 400);
  expect(shown).toEqual({ shown: true, height: waiting.height });
  await expect(words).toBeVisible();
  await expect.poll(() => busySlots(page)).toBe(1);
});

test("an area's creating link stands at its heading's end, on its line, in both directions", async ({ page, open }) => {
  for (const locale of ["en", "ar-XB"] as const)
    for (const [heading, link] of [
      ["Events", "Create an event"],
      ["Voice chat rooms", "Open a room"],
    ] as const)
      await test.step(`${heading} (${locale})`, async () => {
        await open(story("area-head"), { locale, width: pc });
        // The story shows each area twice, over its rows and over its empty state: a heading and its link each time.
        const headings = page.getByRole("heading", { name: heading, exact: true });
        const links = page.getByRole("link", { name: link, exact: true });
        await expect(headings).toHaveCount(2);
        await expect(links).toHaveCount(2);
        const pairs = await atRest(async () => {
          const read = async (all: Locator) => Promise.all((await all.all()).map((one) => boxOf(one)));
          const [shown, created] = [await read(headings), await read(links)];
          return shown.map((box, i) => ({ heading: box, link: created[i] }));
        });
        for (const at of pairs) {
          if (at.link === undefined) throw new Error("test: a heading without its link");
          const middle = (at.link.top + at.link.bottom) / 2;
          expect(middle).toBeGreaterThan(at.heading.top);
          expect(middle).toBeLessThan(at.heading.bottom);
          if (locale === "en") expect(at.link.left).toBeGreaterThanOrEqual(at.heading.right);
          else expect(at.link.right).toBeLessThanOrEqual(at.heading.left);
        }
      });
});
