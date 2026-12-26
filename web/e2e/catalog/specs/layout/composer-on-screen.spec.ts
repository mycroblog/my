// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on Home (ADR-0110 §11, #4214), as a browser lays it out, on the app's stories of it on the fake
// server and the design system's: from a tablet's width it stands at the head of Home's column and is held at the
// viewport's top while the timeline scrolls under it, 118 px of it at rest, its lower edge's shadow only once the
// timeline has scrolled; a tall one shows whole at the head and is cut at half the viewport once held, what is written
// scrolling inside while the row stays; the timeline does not move as it grows, shrinks or is cut; a post the keyboard
// reaches lands whole under it, and the focus in the sidebar or the composer scrolls nothing; a post sent from further
// down leaves the timeline where it is and says so with Show the post; New post, its key and Undo give the caret;
// nothing scrolls sideways, in either direction, and axe finds nothing in either scheme.

import type { Locator, Page } from "@playwright/test";
import { Composer } from "../../../specs/screens";
import { expectNoComputedViolations, setTheme } from "../axe";
import { expectNoSidewaysScroll, focusedUnder, mirrorOf, pageWidth, reachingOut, type Box } from "../boxes";
import { expect, from, pc, test } from "../test";

const screens = "screens-composer-on-screen--";
const part = "design-system-composer-on-screen--";
const tall = 800;

/** The composer kept on Home, by its name in English. */
const region = (page: Page) => page.getByRole("region", { name: "New post", exact: true });
/** Its text, by its name in English. */
const text = (page: Page) => region(page).getByRole("textbox", { name: "Text", exact: true });
/** The text of a composer that holds nothing: the one text box of the column, whatever the catalog's words are. */
const onlyText = (page: Page) => page.getByRole("main").getByRole("textbox");
/** The button named `name` of the composer. */
const tool = (page: Page, name: string) => region(page).getByRole("button", { name, exact: true });
/** The navigation's New post. */
const newPost = (page: Page) =>
  page.getByRole("navigation", { name: "Main", exact: true }).getByRole("button", { name: "New post", exact: true });
/** The notice of a post sent from further down, by its button. */
const show = (page: Page) => page.getByRole("button", { name: "Show the post", exact: true });

/** Returns once the story shows its composer with its tools, and posts under it. */
async function staged(page: Page, box: Locator = text(page)): Promise<void> {
  await expect(box).toBeVisible();
  await expect(page.getByRole("main").getByRole("button")).not.toHaveCount(0);
  await expect(page.getByRole("article")).not.toHaveCount(0);
}

/** Returns once the story's page stands further down than `least`, where its scene scrolled it. */
const furtherDown = (page: Page, least = 500) =>
  expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(least);

/** What the page measures of the composer: where it is held, its frame, the part that scrolls, and its marks. */
type Measures = {
  /** How far the page has scrolled, and the viewport's height. */
  y: number;
  viewport: number;
  /** How the hold is positioned, its box, the box of its bar (what is painted), and of its frame. */
  position: string;
  hold: { top: number; bottom: number };
  bar: { top: number; bottom: number };
  frame: { top: number; bottom: number };
  /** The part that scrolls: how tall what it holds is, and how much of it shows. */
  written: number;
  shown: number;
  under: boolean;
  cut: boolean;
  /** The shadows painted around the hold: each as the top and the bottom of the box that casts it. */
  shadows: string[];
  /** Where what follows the composer in the column starts. */
  next: number;
  /** 1.75rem, in px. */
  gap: number;
};

const measures = (page: Page, of: Locator = text(page)): Promise<Measures> =>
  of.evaluate((box) => {
    const hold = box.closest<HTMLElement>("[data-composer-on-screen]");
    const bar = hold?.querySelector<HTMLElement>("[data-composer-bar]");
    const body = hold?.querySelector<HTMLElement>("[data-composer-body]");
    const frame = box.closest("section");
    if (!hold || !bar || !body || !frame) throw new Error("the composer has no hold, bar, body or frame");
    const edges = (element: Element) => {
      const { top, bottom } = element.getBoundingClientRect();
      return { top: Math.round(top), bottom: Math.round(bottom) };
    };
    /** Whether a shadow of `value` paints: one of its colours is not transparent. */
    const paints = (value: string) =>
      [...value.matchAll(/rgba?\(([^)]+)\)/g)].some(([, color = ""]) => {
        const channels = color.split(/[,/ ]+/).filter((channel) => channel !== "");
        return channels.length < 4 || Number.parseFloat(channels[3] ?? "1") > 0;
      });
    const shadows = [hold, ...hold.querySelectorAll("*")].flatMap((element) => {
      const { top, bottom } = edges(element);
      return bottom > top && paints(getComputedStyle(element).boxShadow) ? [`${String(top)}..${String(bottom)}`] : [];
    });
    let next = hold.nextElementSibling;
    while (next !== null && next.getBoundingClientRect().height === 0) next = next.nextElementSibling;
    return {
      y: Math.round(window.scrollY),
      viewport: window.innerHeight,
      position: getComputedStyle(hold).position,
      hold: edges(hold),
      bar: edges(bar),
      frame: edges(frame),
      written: body.scrollHeight,
      shown: body.clientHeight,
      under: hold.dataset["under"] !== undefined,
      cut: hold.dataset["cut"] !== undefined,
      shadows,
      next: next === null ? Number.NaN : Math.round(next.getBoundingClientRect().top),
      gap: 1.75 * Number.parseFloat(getComputedStyle(document.documentElement).fontSize),
    };
  });

/** One of the composer's measures, read until it is what the test expects. */
const measure = <K extends keyof Measures>(page: Page, name: K) =>
  expect.poll(async () => (await measures(page))[name]);

/**
 * Where a post that started in the lower half of the viewport at the first read starts now: the same post at every
 * read, so a timeline that moved under the reader's eyes shows.
 */
const watched = (page: Page) =>
  page.getByRole("article").evaluateAll((posts) => {
    const marked = posts.find((one) => one instanceof HTMLElement && one.dataset["watched"] !== undefined);
    const one = marked ?? posts.find((candidate) => candidate.getBoundingClientRect().top > window.innerHeight / 2);
    if (!(one instanceof HTMLElement)) throw new Error("no post starts in the lower half of the viewport");
    one.dataset["watched"] = "";
    return Math.round(one.getBoundingClientRect().top);
  });

/** Turns the wheel by `by` px over the timeline, under the composer, and returns once the page has moved. */
async function wheel(page: Page, by: number): Promise<void> {
  const before = await page.evaluate(() => window.scrollY);
  const size = page.viewportSize();
  if (size === null) throw new Error("the page has no viewport");
  await page.mouse.move(size.width / 2, size.height - 24);
  await page.mouse.wheel(0, by);
  await expect.poll(() => page.evaluate(() => window.scrollY)).not.toBe(before);
}

/**
 * What has the focus: its name's start, whether it is a post, where its box stands in the viewport, where the
 * composer's lower edge is, and how far the page has scrolled.
 */
const focused = (page: Page) =>
  page.evaluate(() => {
    const active = document.activeElement;
    const hold = document.querySelector("[data-composer-on-screen]");
    if (active === null || hold === null) throw new Error("nothing has the focus, or no composer stands");
    const { top, bottom } = active.getBoundingClientRect();
    return {
      name: (active.ariaLabel ?? active.textContent).trim().slice(0, 32),
      post: active.tagName === "ARTICLE",
      top: Math.round(top),
      bottom: Math.round(bottom),
      edge: Math.round(hold.getBoundingClientRect().bottom),
      y: Math.round(window.scrollY),
      inComposer: hold.contains(active),
    };
  });

/** Presses `key` and returns what has the focus once the page has drawn two frames: a post reached scrolls in the next. */
async function pressed(page: Page, key: string) {
  await page.keyboard.press(key);
  await page.evaluate(
    () =>
      new Promise<void>((resolve) => {
        requestAnimationFrame(() => {
          requestAnimationFrame(() => {
            resolve();
          });
        });
      }),
  );
  return focused(page);
}

test("from a tablet's width the composer stands at the head of Home's column, what follows 1.75rem under it; narrower, and on the other screens, the app is as without it", async ({
  page,
  open,
}) => {
  await open(`${screens}at-rest`, { width: from.tablet, height: tall });
  await staged(page);
  await expect(region(page)).toBeVisible();
  const heading = page.getByRole("main").getByRole("heading", { level: 1, name: "Home", exact: true });
  const at = await measures(page);
  expect(at.position).toBe("sticky");
  expect(at.y).toBe(0);
  await expect.poll(async () => (await heading.boundingBox())?.y ?? Number.NaN).toBeLessThan(at.frame.top);
  // What follows it in the column (the announcements' link, then the timeline) starts 1.75rem under its frame.
  await expect.poll(async () => (await measures(page)).next - (await measures(page)).frame.bottom).toBe(at.gap);
  // Whole, with nothing to open: its text, its tools and Post show.
  for (const name of ["Add emoji", "Add images", "Drafts", "Post"]) await expect(tool(page, name)).toBeVisible();
  // Arriving, the caret is not in it.
  await expect(text(page)).not.toBeFocused();

  await test.step("narrower than a tablet the app shows no composer, and wide again it does", async () => {
    await page.setViewportSize({ width: from.tablet - 1, height: tall });
    await expect(region(page)).toHaveCount(0);
    await expect(page.getByRole("article")).not.toHaveCount(0);
    await page.setViewportSize({ width: from.tablet, height: tall });
    await expect(region(page)).toBeVisible();
  });

  await test.step("in the design system's story the first post starts 1.75rem under it", async () => {
    await open(`${part}at-rest`, { width: from.tablet, height: tall });
    await staged(page);
    await expect.poll(async () => (await measures(page)).next - (await measures(page)).frame.bottom).toBe(at.gap);
    await expect
      .poll(() =>
        page
          .getByRole("article")
          .evaluateAll((posts) => Math.round(posts[0]?.firstElementChild?.getBoundingClientRect().top ?? Number.NaN)),
      )
      .toBe(at.frame.bottom + at.gap);
  });

  /** The colour New post is painted in. */
  const paint = (button: Locator) => button.evaluate((element) => getComputedStyle(element).backgroundColor);
  let accent = "";
  for (const elsewhere of ["another-timeline", "elsewhere"])
    await test.step(`${elsewhere}: no composer, and New post is the accent's`, async () => {
      await open(`${screens}${elsewhere}`, { width: pc, height: tall });
      await expect(page.getByRole("main").getByRole("heading", { level: 1 })).toBeVisible();
      await expect(newPost(page)).toBeVisible();
      await expect(region(page)).toHaveCount(0);
      accent = await paint(newPost(page));
    });

  await test.step("on Home, New post leads to the composer and leaves the accent to Post", async () => {
    await open(`${screens}writing`, { width: pc, height: tall });
    await staged(page);
    await expect.poll(() => paint(tool(page, "Post"))).toBe(accent);
    await expect.poll(() => paint(newPost(page))).not.toBe(accent);
    await expect(newPost(page)).toHaveAccessibleName("New post");
  });
});

test("held, the composer at rest takes 118 px of the viewport, and its lower edge casts its shadow only once the timeline has scrolled", async ({
  page,
  open,
}) => {
  await open(`${screens}at-rest`, { width: from.tablet, height: tall });
  await staged(page);
  await measure(page, "under").toBe(false);
  await measure(page, "shadows").toEqual([]);
  const head = await measures(page);
  expect(head.hold.top).toBeGreaterThan(0);

  await wheel(page, 900);

  await measure(page, "hold").toEqual({ top: 0, bottom: 118 });
  await measure(page, "under").toBe(true);
  // The shadow is cast at its lower edge.
  await expect.poll(async () => (await measures(page)).shadows.map((cast) => cast.split("..")[1])).toEqual(["118"]);
  await measure(page, "cut").toBe(false);

  await wheel(page, -2000);
  await measure(page, "y").toBe(0);
  await measure(page, "under").toBe(false);
  await measure(page, "shadows").toEqual([]);
  await measure(page, "hold").toEqual(head.hold);
});

test("a tall composer shows all that is written at the head, and held it is cut at half the viewport, what is written scrolling inside while the row stays", async ({
  page,
  open,
}) => {
  await open(`${screens}four-images`, { width: from.tablet, height: tall });
  await staged(page);
  await expect(region(page).getByRole("listitem")).toHaveCount(4);
  // At the head it is taller than half the viewport, and nothing of it is cut.
  await expect.poll(async () => (await measures(page)).bar.bottom).toBeGreaterThan(tall / 2);
  await measure(page, "cut").toBe(false);
  await expect.poll(async () => (await measures(page)).written - (await measures(page)).shown).toBe(0);

  await wheel(page, 1200);

  for (const height of [tall, 600])
    await test.step(`held in a viewport ${String(height)} px tall`, async () => {
      await page.setViewportSize({ width: from.tablet, height });
      await measure(page, "cut").toBe(true);
      await measure(page, "viewport").toBe(height);
      // What is painted of it ends at half the viewport, less the room the column keeps around it.
      await expect.poll(async () => (await measures(page)).bar.bottom).toBeLessThanOrEqual(height / 2);
      await expect.poll(async () => (await measures(page)).bar.bottom).toBeGreaterThan(height / 2 - 32);
      await expect.poll(async () => (await measures(page)).bar.top).toBe(0);
      // What is written scrolls inside it, and the row of the tools and Post stays in view under it.
      await expect.poll(async () => (await measures(page)).written - (await measures(page)).shown).toBeGreaterThan(0);
      for (const name of ["Add images", "Drafts", "Post"]) await expect(tool(page, name)).toBeInViewport({ ratio: 1 });
      await expect
        .poll(async () => ((await tool(page, "Post").boundingBox())?.y ?? 0) + 1)
        .toBeGreaterThan((await measures(page)).frame.top + (await measures(page)).shown);
    });
});

test("further down, the timeline does not move as the composer grows, is cut and shrinks; scrolled less far than it shrinks by, the timeline ends at its head", async ({
  page,
  open,
}) => {
  await open(`${screens}further-down`, { width: from.tablet, height: tall });
  await staged(page);
  await furtherDown(page);
  await measure(page, "hold").toEqual({ top: 0, bottom: 118 });
  const before = await watched(page);

  await test.step("it grows by the lines written", async () => {
    await text(page).click();
    await page.keyboard.insertText("one\ntwo\nthree\nfour\nfive\nsix\nseven\neight");
    await expect.poll(async () => (await measures(page)).bar.bottom).toBeGreaterThan(200);
    await measure(page, "cut").toBe(false);
    await expect.poll(() => watched(page)).toBe(before);
  });

  await test.step("it is cut", async () => {
    await page.keyboard.press("Enter");
    await page.keyboard.insertText(Array.from({ length: 24 }, (_, n) => `line ${String(n)}`).join("\n"));
    await expect(text(page)).toContainText("line 23");
    await measure(page, "cut").toBe(true);
    await expect.poll(async () => (await measures(page)).bar.bottom).toBeLessThanOrEqual(tall / 2);
    await expect.poll(() => watched(page)).toBe(before);
  });

  await test.step("it shrinks to rest", async () => {
    await page.keyboard.press("ControlOrMeta+a");
    await page.keyboard.press("Delete");
    await measure(page, "hold").toEqual({ top: 0, bottom: 118 });
    await expect.poll(() => watched(page)).toBe(before);
  });

  await test.step("a little down with four images, discarded: the composer shrinks by more than the page scrolled", async () => {
    await open(`${screens}scrolling-tall`, { width: from.tablet, height: tall });
    await staged(page);
    await furtherDown(page, 50);
    await measure(page, "cut").toBe(true);
    await text(page).click();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("button", { name: "Undo", exact: true })).toBeVisible();
    await measure(page, "y").toBe(0);
    await measure(page, "under").toBe(false);
    await measure(page, "cut").toBe(false);
  });
});

test("a post the keyboard reaches lands whole under the held composer, and the focus in the sidebar or the composer scrolls nothing", async ({
  page,
  open,
}) => {
  await open(`${screens}further-down`, { width: from.tablet, height: tall });
  await staged(page);
  await furtherDown(page);

  await test.step("the sidebar and the composer take the focus where the page is", async () => {
    const { y } = await measures(page);
    await newPost(page).focus();
    await measure(page, "y").toBe(y);
    await page
      .getByRole("navigation", { name: "Main", exact: true })
      .getByRole("link", { name: "Settings", exact: true })
      .focus();
    await measure(page, "y").toBe(y);
    await text(page).focus();
    await expect(text(page)).toBeFocused();
    for (const stop of ["Add emoji", "Add images"]) {
      const at = await pressed(page, "Tab");
      expect({ ...at, top: 0, bottom: 0 }).toEqual({ ...at, top: 0, bottom: 0, name: stop, inComposer: true, y });
    }
  });

  await test.step("Escape with nothing written gives the focus to the first post that starts under the composer", async () => {
    await text(page).click();
    const starts = await page.getByRole("article").evaluateAll((posts) => {
      const edge = document.querySelector("[data-composer-on-screen]")?.getBoundingClientRect().bottom ?? 0;
      const first = posts.find((post) => post.getBoundingClientRect().top >= edge);
      return (first?.textContent ?? "").trim().slice(0, 32);
    });
    const at = await pressed(page, "Escape");
    expect(at.post).toBe(true);
    expect(at.name).toBe(starts);
    expect(at.top).toBeGreaterThanOrEqual(at.edge);
    await expect.poll(() => focusedUnder(text(page))).toEqual([]);
  });

  await test.step("each post reached with k and j, and each stop of Tab, is clear of the composer", async () => {
    const names = new Set<string>();
    for (const key of ["k", "k", "k", "j", "Tab", "Tab", "Shift+Tab", "Shift+Tab", "Shift+Tab", "Shift+Tab"]) {
      const at = await pressed(page, key);
      names.add(at.name);
      expect([key, at.edge]).toEqual([key, 118]);
      expect([key, at.inComposer]).toEqual([key, false]);
      // A post lands whole under the composer's edge; a control inside one, at least clear of it.
      if (at.post) expect([key, at.top >= at.edge]).toEqual([key, true]);
      await expect.poll(() => focusedUnder(text(page))).toEqual([]);
    }
    // The walk moved: it stopped at several posts and controls.
    expect(names.size).toBeGreaterThan(4);
  });
});

test("the composer on Home scrolls nothing sideways and keeps what it holds inside it, read from the left or from the right", async ({
  page,
  open,
}) => {
  const stories = ["at-rest", "four-images", "poll", "content-warning", "post-unsent", "further-down-tallest"];
  for (const story of stories)
    await test.step(story, async () => {
      await open(`${screens}${story}`, { width: from.tablet, height: tall });
      await staged(page);
      for (const width of [from.tablet, from.desktop, pc, from.tablet - 1, 320]) {
        await page.setViewportSize({ width, height: tall });
        await expectNoSidewaysScroll(page);
      }
      await page.setViewportSize({ width: from.tablet, height: tall });
      await staged(page);
      await expect.poll(async () => (await reachingOut(page)).filter((line) => line.includes("composer"))).toEqual([]);
    });

  await test.step("right to left, the composer is the mirror of itself", async () => {
    /** The boxes of the parts whose size no word decides: the hold, the frame, the text, and the first two glyphs. */
    const boxes = (): Promise<Box[]> =>
      onlyText(page).evaluate((box) => {
        const hold = box.closest("[data-composer-on-screen]");
        const frame = box.closest("section");
        if (hold === null || frame === null) throw new Error("the composer has no hold or no frame");
        const glyphs = [...hold.querySelectorAll("button")].slice(0, 2);
        return [hold, frame, box, ...glyphs].map((element) => {
          const { left, top, right, bottom, width, height } = element.getBoundingClientRect();
          return { left, top, right, bottom, width, height };
        });
      });
    await open(`${screens}at-rest`, { width: pc, height: tall });
    await staged(page);
    const before = await boxes();
    expect(before).toHaveLength(5);
    await open(`${screens}at-rest`, { width: pc, height: tall, locale: "ar-XB" });
    await staged(page, onlyText(page));
    await expectNoSidewaysScroll(page);
    await expect
      .poll(async () => {
        const width = await pageWidth(page);
        const now = await boxes();
        return before.flatMap((box, n) => {
          const want = mirrorOf(box, width);
          const got = now[n];
          const off = (["left", "right", "top", "bottom"] as const).filter(
            (edge) => got === undefined || Math.abs(want[edge] - got[edge]) > 0.75,
          );
          return off.map((edge) => `part ${String(n)}: ${edge} ${String(got?.[edge])}, mirrored ${String(want[edge])}`);
        });
      })
      .toEqual([]);
  });
});

test("axe finds nothing in the composer's states on Home, in the light scheme and the dark", async ({ page, open }) => {
  const stories = [
    "at-rest",
    "writing",
    "with-image",
    "post-unsent",
    "further-down-tallest",
    "further-down-discarding",
    "further-down-posted",
  ];
  for (const story of stories)
    await test.step(story, async () => {
      await open(`${screens}${story}`, { width: pc, height: tall });
      await staged(page);
      for (const theme of ["light", "dark"] as const) {
        await setTheme(page, theme);
        await expectNoComputedViolations(page);
      }
    });
});

test("a post sent from further down empties the composer in place, leaves the timeline where it is, and says Posted with Show the post, which goes to the head", async ({
  page,
  open,
}) => {
  const words = "Sent from further down the timeline.";
  /** Writes `words` in the composer of the story's Home, further down. */
  const written = async () => {
    await open(`${screens}further-down`, { width: from.tablet, height: tall });
    await staged(page);
    await furtherDown(page);
    await text(page).click();
    await page.keyboard.insertText(words);
    await expect(tool(page, "Post")).toBeEnabled();
  };
  const heading = page.getByRole("main").getByRole("heading", { level: 1, name: "Home", exact: true });

  await test.step("the composer empties, the timeline stays, and Show the post goes to the head with the focus on the heading", async () => {
    await written();
    const before = await watched(page);
    await tool(page, "Post").click();
    await expect(show(page)).toBeVisible();
    await expect(page.getByRole("status").filter({ has: show(page) })).toContainText("Posted");
    await expect(text(page)).toHaveText("");
    await expect(tool(page, "Post")).toBeDisabled();
    // The post went in at the timeline's head, and the posts the reader looks at stand where they stood.
    await expect.poll(() => watched(page)).toBe(before);
    await measure(page, "hold").toEqual({ top: 0, bottom: 118 });

    await show(page).click();
    await measure(page, "y").toBe(0);
    await expect(heading).toBeFocused();
    await expect(show(page)).toHaveCount(0);
    // The post is the first under the composer.
    await expect
      .poll(() => page.getByRole("article").evaluateAll((posts) => posts[0]?.textContent.includes("Sent from further")))
      .toBe(true);
  });

  await test.step("the notice goes once the reader reaches the head", async () => {
    await written();
    await tool(page, "Post").click();
    await expect(show(page)).toBeVisible();
    await wheel(page, -4000);
    await measure(page, "y").toBe(0);
    await expect(show(page)).toHaveCount(0);
  });

  await test.step("the notice stays 6 s", async () => {
    await written();
    await page.clock.install();
    await tool(page, "Post").click();
    await expect(show(page)).toBeVisible();
    await page.clock.fastForward(5000);
    await expect(show(page)).toBeVisible();
    await page.clock.fastForward(1500);
    await expect(show(page)).toHaveCount(0);
    await expect(text(page)).toHaveText("");
  });
});

test("the caret: New post and its key give it to the composer, Undo puts a discarded post back with it at the text's end, and the emoji picker opens beside a held composer", async ({
  page,
  open,
}) => {
  await open(`${screens}at-rest`, { width: from.tablet, height: tall });
  await staged(page);
  const composer = new Composer(region(page));
  await expect(text(page)).not.toBeFocused();

  await test.step("New post gives the caret to a composer that never had it, and opens nothing", async () => {
    await newPost(page).click();
    await expect(text(page)).toBeFocused();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.keyboard.insertText("Written at the caret New post gave.");
    await composer.holds("Written at the caret New post gave.");
  });

  await test.step("Escape discards it, and Undo puts it back with the caret at its end", async () => {
    await page.keyboard.press("Escape");
    await composer.holds("");
    const undo = page.getByRole("button", { name: "Undo", exact: true });
    await expect(page.getByRole("status").filter({ has: undo })).toContainText("Post discarded");
    await undo.click();
    await composer.holds("Written at the caret New post gave.");
    await expect(text(page)).toBeFocused();
    await page.keyboard.insertText(" And on.");
    await composer.holds("Written at the caret New post gave. And on.");
    await page.keyboard.press("Escape");
    await composer.holds("");
  });

  await test.step("with nothing written Escape leaves the composer for the first post, and n comes back to it without writing", async () => {
    const at = await pressed(page, "Escape");
    expect(at.post).toBe(true);
    await page.keyboard.press("n");
    await expect(text(page)).toBeFocused();
    await composer.holds("");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  await test.step("further down, the emoji picker opens in the viewport, and Escape closes it alone", async () => {
    await open(`${screens}further-down-written`, { width: from.tablet, height: tall });
    await staged(page);
    await furtherDown(page);
    const picker = page.getByRole("dialog", { name: "Add emoji", exact: true });
    await composer.emojiButton.click();
    await expect(picker).toBeInViewport({ ratio: 1 });
    await page.keyboard.press("Escape");
    await expect(picker).toHaveCount(0);
    await expect(region(page).getByRole("listitem")).toHaveCount(4);
    await expect(page.getByRole("button", { name: "Undo", exact: true })).toHaveCount(0);
  });

  await test.step("New post gives the caret at the end of a text taller than the cut, its line in view", async () => {
    await open(`${screens}further-down-tallest`, { width: from.tablet, height: tall });
    await staged(page);
    await furtherDown(page);
    await measure(page, "cut").toBe(true);
    await page.getByRole("main").getByRole("heading", { level: 1 }).focus();
    await expect(text(page)).not.toBeFocused();
    await newPost(page).click();
    await expect(text(page)).toBeFocused();
    // The caret is at the text's end, and the line it is on shows inside the part that scrolls.
    await expect
      .poll(() =>
        text(page).evaluate((box) => {
          const selection = getSelection();
          const body = box.closest("[data-composer-body]");
          if (selection === null || selection.rangeCount === 0 || body === null) return "no caret";
          const range = selection.getRangeAt(0);
          // Nothing is written between the caret and the text's end.
          const after = document.createRange();
          after.setStart(range.endContainer, range.endOffset);
          after.setEnd(box, box.childNodes.length);
          const atEnd = range.collapsed && after.toString() === "";
          const line = range.getClientRects()[0] ?? range.getBoundingClientRect();
          const shown = body.getBoundingClientRect();
          const inView = line.top >= shown.top - 1 && line.bottom <= shown.bottom + 1;
          return `${atEnd ? "at the end" : "not at the end"}, ${inView ? "in view" : "out of view"}`;
        }),
      )
      .toBe("at the end, in view");
  });
});
