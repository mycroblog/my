// SPDX-License-Identifier: AGPL-3.0-only

// The grid of an entry's pictures (media.tsx): one alone, two side by side, three with the first as tall as the two
// after it, four in two rows, in a box 16:9 of its width; and what covers a sensitive picture, its blurhash, drawn in
// the picture's place. A quoted post's previews: tiles of one size, each picture filling its tile, a video's, a GIF's
// and a sound's marked by their kind inside it, an image's not, covered or not. And the pictures a reader chose to have
// small (#4213): a tile each, a quarter of the column wide and 4:3, in one row from the column's start; in a narrow
// column a tile with its kind's mark leaves ALT out; covered, each tile is its blurhash in its place, under a line
// whose Show follows its words; and in a post the row starts where the text starts.
// A sound's bar: a line of one height whose thumb stands where a press put it, in either direction (#4306).
// A video that plays shows whole in the box its still filled, and in the browser's full screen (#4251).

import { expectNoComputedViolations, setTheme } from "../axe";
import {
  atRest,
  boxesAtRest,
  expectMirrored,
  expectNoSidewaysScroll,
  lengthOf,
  outside,
  shownTexts,
  type Box,
} from "../boxes";
import type { Locator, Page } from "@playwright/test";
import { expect, from, minimum, pc, test } from "../test";

const story = "design-system-media--default";

/** The box around every picture: the grid's. */
const around = (boxes: Box[]) => ({
  left: Math.min(...boxes.map((b) => b.left)),
  right: Math.max(...boxes.map((b) => b.right)),
  top: Math.min(...boxes.map((b) => b.top)),
  bottom: Math.max(...boxes.map((b) => b.bottom)),
});

// One page opens the story with each count, a step each.
test("1 picture fills a box 16:9 of the column's width, and 2, 3 and 4 pictures share one", async ({ page, open }) => {
  // The pictures by their descriptions; the second has none, and is found by what it does, in English.
  const described = {
    dawn: page.getByRole("img", { name: "Low hills at dawn under a peach sky", exact: true }),
    forest: page.getByRole("img", { name: "Green hills under a pale sky", exact: true }),
    night: page.getByRole("img", { name: "A night sky over dark hills", exact: true }),
  };
  const sea = page.getByRole("button", { name: "Open image", exact: true });

  for (const count of [1, 2, 3, 4] as const)
    await test.step(`${String(count)} ${count === 1 ? "picture" : "pictures"}`, async () => {
      const shown: Record<string, Locator> = { dawn: described.dawn };
      if (count > 2) shown["forest"] = described.forest;
      if (count > 3) shown["night"] = described.night;

      await open(story, { args: { count } });
      await expectNoSidewaysScroll(page);
      const ltr = await boxesAtRest(count > 1 ? { ...shown, sea } : shown);
      const { dawn: a, sea: b, forest: c, night: d } = ltr;
      if (a === undefined) throw new Error("the first picture is always there");
      const grid = around(Object.values(ltr));
      expect(Math.abs((grid.right - grid.left) * (9 / 16) - (grid.bottom - grid.top))).toBeLessThan(1.5);
      expect(grid.right - grid.left).toBeGreaterThan(280);
      if (b !== undefined) {
        // From two: the second beside the first, as wide.
        expect(b.top).toBe(a.top);
        expect(b.left).toBeGreaterThanOrEqual(a.right);
        expect(Math.abs(b.width - a.width)).toBeLessThan(1);
      }
      if (b !== undefined && c !== undefined && d === undefined) {
        // Three: the first as tall as the box, the third under the second.
        expect(a.height).toBeGreaterThan(b.height * 2);
        expect(c.top).toBeGreaterThanOrEqual(b.bottom);
        expect(c.left).toBe(b.left);
      }
      if (b !== undefined && c !== undefined && d !== undefined) {
        // Four: two rows of two.
        expect(c.top).toBeGreaterThanOrEqual(a.bottom);
        expect(c.left).toBe(a.left);
        expect(d.top).toBe(c.top);
        expect(d.left).toBe(b.left);
      }
      if (count === 4) await expectNoComputedViolations(page);
      if (count % 2 === 0) {
        await open(story, { locale: "ar-XB", args: { count } });
        await expectNoSidewaysScroll(page);
        await expectMirrored(page, ltr, shown);
      }
    });
});

/** The value of a string of blurhash's base 83. */
function base83(text: string): number {
  const digits = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz#$%*+,-.:;=?@[]^_{|}~";
  return text.split("").reduce((value, digit) => value * 83 + digits.indexOf(digit), 0);
}

test("a sensitive picture is covered by its blurhash, drawn in the picture's box until it is shown", async ({
  page,
  open,
}) => {
  await open(story, { args: { count: 1, sensitive: true } });
  const show = page.getByRole("button", { name: "Show", exact: true });
  const picture = page.getByRole("img", { name: "Low hills at dawn under a peach sky", exact: true });
  await expect(show).toBeVisible();
  await expect(picture).toHaveCount(0);
  /**
   * The cover, a picture hidden from screen readers that only its pixels tell: its box, and the mean of its colours.
   */
  const cover = () =>
    page.evaluate(() => {
      const canvas = document.querySelector("canvas");
      const pixels = canvas?.getContext("2d")?.getImageData(0, 0, canvas.width, canvas.height).data;
      if (canvas === null || pixels === undefined) return undefined;
      const sum = [0, 0, 0];
      for (let i = 0; i < pixels.length; i += 4)
        for (let c = 0; c < 3; c += 1) sum[c] = (sum[c] ?? 0) + (pixels[i + c] ?? 0);
      const { width, height } = canvas.getBoundingClientRect();
      return { width, height, mean: sum.map((s) => Math.round(s / (pixels.length / 4))) };
    });
  // The story's picture of dawn has the blurhash IuPrad~U8_, whose third to sixth characters hold its mean colour.
  const mean = base83("Prad");
  const [red, green, blue] = [mean >> 16, (mean >> 8) & 255, mean & 255];
  await expect
    .poll(async () => {
      const drawn = (await cover())?.mean ?? [];
      return drawn.length === 3
        ? Math.max(...[red, green, blue].map((v, i) => Math.abs(v - (drawn[i] ?? 0))))
        : undefined;
    })
    .toBeLessThanOrEqual(16);
  // The cover has the box the picture will have: 16:9 of the column's width.
  await expect
    .poll(async () => {
      const box = await cover();
      return box === undefined ? undefined : Math.abs(box.width * (9 / 16) - box.height);
    })
    .toBeLessThan(1.5);
  const covered = await cover();
  await show.click();
  await expect(picture).toBeVisible();
  await expect.poll(async () => (await boxesAtRest({ picture })).picture.width).toBe(covered?.width);
});

/** A preview tile as the page draws it: its picture's box, and the boxes of the marks drawn over it. */
type Tile = { picture: Box; marks: { text: string; box: Box }[] };

/**
 * The tiles of the previews story, in the order of the page: each picture (an image, a video's first frame, a sound's
 * named place, or the blurhash covering a sensitive one), with the marks whose middle falls on it. A mark is what is
 * drawn for the eye alone outside a button: a glyph, or a text, inside an element hidden from screen readers.
 */
const tilesOf = (page: Page): Promise<Tile[]> =>
  page.evaluate(() => {
    const boxOf = (rect: DOMRect) => {
      const { left, top, right, bottom, width, height } = rect;
      return { left, top, right, bottom, width, height };
    };
    const root = document.getElementById("storybook-root");
    if (root === null) return [];
    const tiles = Array.from(root.querySelectorAll("img, video, canvas, [role='img']"), (picture) => ({
      picture: boxOf(picture.getBoundingClientRect()),
      marks: [] as { text: string; box: ReturnType<typeof boxOf> }[],
    }));
    const forTheEye = (element: Element) =>
      element.closest("[aria-hidden='true']") !== null && !element.closest("button");
    const marks = Array.from(root.querySelectorAll("svg"))
      .filter(forTheEye)
      .map((glyph) => ({ text: "", box: boxOf(glyph.getBoundingClientRect()) }));
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node !== null; node = walker.nextNode()) {
      const text = (node.textContent ?? "").trim();
      if (text === "" || node.parentElement === null || !forTheEye(node.parentElement)) continue;
      const range = document.createRange();
      range.selectNodeContents(node);
      marks.push({ text, box: boxOf(range.getBoundingClientRect()) });
    }
    for (const mark of marks) {
      const [x, y] = [(mark.box.left + mark.box.right) / 2, (mark.box.top + mark.box.bottom) / 2];
      const tile = tiles.find(({ picture: p }) => p.left <= x && x <= p.right && p.top <= y && y <= p.bottom);
      tile?.marks.push(mark);
    }
    return tiles;
  });

/** What is drawn over each tile, in words: none, a glyph in its middle, a text in its bottom-start corner, or else. */
const markOf = ({ picture, marks }: Tile, rtl: boolean): string => {
  if (marks.length === 0) return "none";
  return marks
    .map(({ text, box }) => {
      const out = outside(box, picture);
      if (out.length > 0) return `out of its tile: ${out.join(", ")}`;
      const [x, y] = [(box.left + box.right) / 2, (box.top + box.bottom) / 2];
      const middle =
        Math.abs(x - (picture.left + picture.right) / 2) <= 1 && Math.abs(y - (picture.top + picture.bottom) / 2) <= 1;
      const start = rtl ? picture.right - box.right : box.left - picture.left;
      const corner = start < picture.width / 4 && picture.bottom - box.bottom < picture.height / 4;
      const where = middle
        ? "middle"
        : corner
          ? "bottom-start"
          : `at ${String(x - picture.left)}, ${String(y - picture.top)}`;
      return `${text === "" ? "glyph" : "text"} in its ${where}`;
    })
    .join(" and ");
};

// The story's tiles: an image, a video with a poster, a video showing its first frame, a GIF and a sound; then,
// sensitive and covered, an image, a video and a GIF.
const marked = [
  "none",
  "glyph in its middle",
  "glyph in its middle",
  "text in its bottom-start",
  "glyph in its middle",
  "none",
  "glyph in its middle",
  "text in its bottom-start",
];

test("a quoted post's tiles are filled by their pictures, and a video's, a GIF's and a sound's carry their kind's mark inside", async ({
  page,
  open,
}) => {
  await open("design-system-media--previews");
  const size = {
    width: await lengthOf(page, "--media-preview-width"),
    height: await lengthOf(page, "--media-preview-height"),
  };
  for (const width of [320, from.tablet, pc])
    await test.step(`${String(width)} px`, async () => {
      await page.setViewportSize({ width, height: 640 });
      const tiles = await atRest(() => tilesOf(page));
      expect(tiles.map(({ picture }) => [picture.width, picture.height])).toEqual(
        tiles.map(() => [size.width, size.height]),
      );
      expect(tiles.map((tile) => markOf(tile, false))).toEqual(marked);
      // The GIF's chip is seen on its picture and on its cover alike.
      const chips = page.getByText("GIF", { exact: true });
      await expect(chips).toHaveCount(2);
      for (const chip of await chips.all()) await expect.poll(() => shownTexts(chip)).toEqual(["GIF"]);
      for (const theme of ["light", "dark"] as const) {
        await setTheme(page, theme);
        await expectNoComputedViolations(page);
      }
    });

  await test.step("right to left", async () => {
    await open("design-system-media--previews", { locale: "ar-XB" });
    const tiles = await atRest(() => tilesOf(page));
    expect(tiles.map((tile) => markOf(tile, true))).toEqual(marked);
  });
});

// The edges of two boxes a layout rounded to device pixels may differ by less than a pixel.
const slack = 0.75;

/** The boxes of the elements of `parts`, in the page's order, once two reads in a row agree. */
const boxesOfAll = (parts: Locator): Promise<Box[]> =>
  atRest(() =>
    parts.evaluateAll((elements) =>
      elements.map((element) => {
        const { left, top, right, bottom, width, height } = element.getBoundingClientRect();
        return { left, top, right, bottom, width, height };
      }),
    ),
  );

/** How `tiles` differ from tiles of one size, 4:3, on one line with one gap between them; empty when they do not. */
function unlikeARow(tiles: readonly Box[]): string[] {
  const [first] = tiles;
  if (first === undefined) return ["no tile"];
  const said: string[] = [];
  const gaps = tiles.slice(1).map((tile, i) => tile.left - (tiles[i]?.right ?? 0));
  tiles.forEach((tile, i) => {
    const nth = `tile ${String(i + 1)}`;
    if (Math.abs(tile.width - first.width) > slack) said.push(`${nth} is ${String(tile.width)} px wide`);
    if (Math.abs(tile.width * (3 / 4) - tile.height) > 1)
      said.push(`${nth} is not 4:3: ${String(tile.height)} px high`);
    if (Math.abs(tile.top - first.top) > slack) said.push(`${nth} is not on the first one's line`);
  });
  gaps.forEach((gap, i) => {
    if (gap < 0 || Math.abs(gap - (gaps[0] ?? 0)) > slack)
      said.push(`the gap after tile ${String(i + 1)} is ${String(gap)}`);
  });
  return said;
}

test("small pictures are tiles a quarter of the column wide and 4:3, in one row from the column's start, whatever their number", async ({
  page,
  open,
}) => {
  const dawn = page.getByRole("img", { name: "Low hills at dawn under a peach sky", exact: true });
  const forest = page.getByRole("img", { name: "Green hills under a pale sky", exact: true });
  // A tile is what a press meets: the button over its picture, the second one's without a description.
  const tiles = page.getByRole("button", { name: /^Open image(: .+)?$/ });

  for (const width of [minimum, pc])
    await test.step(`${String(width)} px`, async () => {
      // The column, as wide as the one large picture that fills it.
      await open(story, { width, args: { count: 1 } });
      const { column } = await boxesAtRest({ column: dawn });

      // Four tiles and the gaps between them fill the column: each is a quarter of it, less its share of the gaps.
      await open(story, { width, args: { count: 4, pictureSize: "small" } });
      await expectNoSidewaysScroll(page);
      const four = await boxesOfAll(tiles);
      expect(four).toHaveLength(4);
      expect(unlikeARow(four)).toEqual([]);
      const [first, second] = four;
      const last = four.at(-1);
      if (first === undefined || second === undefined || last === undefined) throw new Error("four tiles are there");
      expect(Math.abs(first.left - column.left)).toBeLessThanOrEqual(slack);
      expect(Math.abs(last.right - column.right)).toBeLessThanOrEqual(slack);
      const gap = second.left - first.right;
      expect(gap).toBeGreaterThan(0);
      expect(gap).toBeLessThan(first.width / 8);
      // The picture fills its tile.
      const { picture } = await boxesAtRest({ picture: dawn });
      expect(outside(picture, first)).toEqual([]);
      expect(outside(first, picture)).toEqual([]);
      for (const theme of ["light", "dark"] as const) {
        await setTheme(page, theme);
        await expectNoComputedViolations(page);
      }

      // Fewer pictures are tiles of the same size from the same edge: the row ends short of the column.
      for (const count of [3, 2, 1] as const) {
        await open(story, { width, args: { count, pictureSize: "small" } });
        const fewer = await boxesOfAll(tiles);
        expect(fewer).toHaveLength(count);
        expect(unlikeARow(fewer)).toEqual([]);
        expect(fewer.map((tile) => Math.abs(tile.width - first.width) <= slack)).toEqual(fewer.map(() => true));
        expect(Math.abs((fewer[0]?.left ?? 0) - column.left)).toBeLessThanOrEqual(slack);
        if (count > 1) expect(Math.abs((fewer[1]?.left ?? 0) - second.left)).toBeLessThanOrEqual(slack);
      }

      // Right to left the row starts at the column's other edge.
      await open(story, { width, args: { count: 3, pictureSize: "small" } });
      const ltr = await boxesAtRest({ dawn, forest });
      await open(story, { width, locale: "ar-XB", args: { count: 3, pictureSize: "small" } });
      await expectNoSidewaysScroll(page);
      await expectMirrored(page, ltr, { dawn, forest });
    });
});

/** What is drawn over each small tile of the page for the eye alone, in the page's order: its words, a glyph as `disc`. */
async function marksOf(page: Page): Promise<{ marks: string[][]; out: string[]; sizes: Box[] }> {
  const tiles = await atRest(() => tilesOf(page));
  return {
    marks: tiles.map(({ marks }) => marks.map(({ text }) => (text === "" ? "disc" : text)).sort()),
    out: tiles.flatMap(({ picture, marks }, i) =>
      marks.flatMap(({ text, box }) =>
        outside(box, picture).map((edge) => `tile ${String(i + 1)}: ${text === "" ? "disc" : text} ${edge}`),
      ),
    ),
    sizes: tiles.map(({ picture }) => picture),
  };
}

// The posts of the small stories, a row each: one to four images, the second without a description; a video, a GIF
// and an image; a video over an hour long, a described GIF, a video showing its first frame and an image; and two
// images over a sound.
const roomy = [
  [["ALT"]],
  [["ALT"], []],
  [["ALT"], [], ["ALT"]],
  [["ALT"], [], ["ALT"], ["ALT"]],
  [["1:32", "ALT", "disc"], ["GIF"], ["ALT"]],
  [["1:02:03", "ALT", "disc"], ["ALT", "GIF"], ["0:01", "ALT", "disc"], ["ALT"]],
  [["ALT"], []],
].flat();
/** In a narrow column a tile with its kind's mark has no room for ALT beside it; an image keeps it. */
const inNarrow = (tiles: string[][]) =>
  tiles.map((marks) =>
    marks.some((mark) => mark !== "ALT" && mark !== "disc") ? marks.filter((mark) => mark !== "ALT") : marks,
  );
const narrow = inNarrow(roomy);

test("a small tile carries its marks inside it, and in a narrow column a GIF's or a video's leaves ALT out while an image keeps it", async ({
  page,
  open,
}) => {
  const columns = [
    // The same window, a post's column and a phone's: the column decides, not the viewport.
    { id: "design-system-media--small", width: pc, drawn: roomy },
    { id: "design-system-media--small-narrow", width: pc, drawn: narrow },
    { id: "design-system-media--small", width: minimum, drawn: narrow },
  ];
  for (const { id, width, drawn } of columns)
    await test.step(`${id} at ${String(width)} px`, async () => {
      await open(id, { width });
      await expectNoSidewaysScroll(page);
      const { marks, out, sizes } = await marksOf(page);

      expect(marks).toEqual(drawn);
      expect(out).toEqual([]);
      // Every tile of the column has one size, whatever its kind and its post's number of pictures.
      const [one] = sizes;
      if (one === undefined) throw new Error("the story draws tiles");
      expect(Math.abs(one.width * (3 / 4) - one.height)).toBeLessThan(1);
      expect(
        sizes.filter((tile) => Math.abs(tile.width - one.width) > slack || Math.abs(tile.height - one.height) > slack),
      ).toEqual([]);
      // The description left out of sight stays with the picture: the tile's name still says it.
      await expect(page.getByRole("button", { name: "Open GIF: Wind through green hills", exact: true })).toBeVisible();
      await expect(page.getByRole("img", { name: "Wind through green hills", exact: true })).toBeVisible();
    });
});

/** The line over sensitive media whose words are `label`: the box of its words, and of the Show they describe. */
const lineOf = (label: Locator): Promise<{ words: Box; show: Box }> =>
  atRest(() =>
    label.evaluate((words) => {
      const boxOf = (element: Element) => {
        const { left, top, right, bottom, width, height } = element.getBoundingClientRect();
        return { left, top, right, bottom, width, height };
      };
      const show = Array.from(document.querySelectorAll("button")).find((button) =>
        (button.ariaDescribedByElements ?? []).includes(words),
      );
      if (show === undefined) throw new Error("no button is described by the line's words");
      // The words' own box, not their element's, which may fill the line.
      const range = document.createRange();
      range.selectNodeContents(words);
      const said = range.getBoundingClientRect();
      const { left, top, right, bottom, width, height } = said;
      return { words: { left, top, right, bottom, width, height }, show: boxOf(show) };
    }),
  );

test("sensitive small tiles keep their size and place under their blurhash, with nothing over them, and Show follows the line's words", async ({
  page,
  open,
}) => {
  const images = page.getByText("2 sensitive images", { exact: true });
  const sound = page.getByText("Sensitive audio", { exact: true });
  // The third post is the second one shown: a video, a GIF and an image.
  const shown = page.getByRole("button", { name: /^Open (video|GIF|image)(: .+)?$/ });

  for (const width of [minimum, pc])
    await test.step(`${String(width)} px`, async () => {
      await open("design-system-media--small-sensitive", { width });
      await expectNoSidewaysScroll(page);
      const tiles = await atRest(() => tilesOf(page));
      // Two covered, three covered, three shown: the covered ones carry no mark and no play disc.
      const marks = [[], [], [], [], [], ["1:32", "ALT", "disc"], ["GIF"], ["ALT"]];
      expect(tiles.map((tile) => tile.marks.map(({ text }) => (text === "" ? "disc" : text)).sort())).toEqual(
        width === minimum ? inNarrow(marks) : marks,
      );
      const [, , ...rest] = tiles.map(({ picture }) => picture);
      const covered = rest.slice(0, 3);
      const open3 = await boxesOfAll(shown);
      expect(open3).toHaveLength(3);
      expect(unlikeARow(covered)).toEqual([]);
      // Each covered tile stands where its picture stands once shown, as large.
      expect(covered.map(({ left, width: w, height }) => [left, w, height])).toEqual(
        open3.map(({ left, width: w, height }) => [left, w, height]),
      );

      // Show directly after the words, on their line, where the tiles end short of the column.
      const line = await lineOf(images);
      const after = line.show.left - line.words.right;
      expect(after).toBeGreaterThanOrEqual(0);
      expect(after).toBeLessThanOrEqual(16);
      expect(Math.abs((line.show.top + line.show.bottom) / 2 - (line.words.top + line.words.bottom) / 2)).toBeLessThan(
        2,
      );
      // A sound's line, which fills the column, keeps Show at its end.
      const full = await lineOf(sound);
      expect(full.show.left - full.words.right).toBeGreaterThan(16);
      expect(full.show.right).toBeGreaterThan(line.show.right + line.show.width);
    });

  await test.step("each covered tile is drawn from its own blurhash", async () => {
    await open("design-system-media--small-sensitive", { width: pc });
    /** The mean colour of each blurhash drawn, in the page's order. */
    const means = () =>
      page.evaluate(() =>
        Array.from(document.querySelectorAll("canvas"), (canvas) => {
          const pixels = canvas.getContext("2d")?.getImageData(0, 0, canvas.width, canvas.height).data;
          if (pixels === undefined) return [];
          const sum = [0, 0, 0];
          for (let i = 0; i < pixels.length; i += 4)
            for (let c = 0; c < 3; c += 1) sum[c] = (sum[c] ?? 0) + (pixels[i + c] ?? 0);
          return sum.map((s) => Math.round(s / (pixels.length / 4)));
        }),
      );
    // The story's blurhashes, whose third to sixth characters hold the mean colour.
    const hashes = { dawn: "IuPrad~U8_", sea: "IxHWWH%h01", forest: "I#K2tg.80K", night: "IE68O8WBDz" };
    const colours = Object.entries(hashes).map(([name, hash]) => {
      const mean = base83(hash.slice(2, 6));
      return { name, colour: [mean >> 16, (mean >> 8) & 255, mean & 255] };
    });
    /** The story's picture whose blurhash has the mean colour nearest to `drawn`, or what is drawn when none is near. */
    const nearest = (drawn: number[]) => {
      const far = ({ colour }: { colour: number[] }) =>
        Math.max(...colour.map((value, c) => Math.abs(value - (drawn[c] ?? -255))));
      const [best] = [...colours].sort((a, b) => far(a) - far(b));
      // A blurhash's pixels average a little off its mean colour; a blank or a black cover is far from every one.
      return best !== undefined && far(best) <= 24 ? best.name : `rgb(${drawn.join(", ")})`;
    };
    // Dawn and the sea; then the video's night, the GIF's forest and dawn.
    await expect.poll(async () => (await means()).map(nearest)).toEqual(["dawn", "sea", "night", "forest", "dawn"]);
  });
});

test("in a post, the row of small tiles starts where the post's text starts, in both directions", async ({
  page,
  open,
}) => {
  const post = page
    .getByRole("article")
    .filter({ has: page.getByRole("img", { name: "A snowy ridge under a pale sky", exact: true }) });
  const parts = {
    text: post.getByRole("paragraph"),
    first: post.getByRole("img", { name: "A snowy ridge under a pale sky", exact: true }),
    second: post.getByRole("img", { name: "The same ridge at dusk, in orange light", exact: true }),
  };

  for (const width of [minimum, pc])
    await test.step(`${String(width)} px`, async () => {
      await open("app-components-post--small-pictures", { width });
      await expectNoSidewaysScroll(page);
      const ltr = await boxesAtRest(parts);
      expect(Math.abs(ltr.first.left - ltr.text.left)).toBeLessThanOrEqual(slack);
      expect(ltr.first.top).toBeGreaterThanOrEqual(ltr.text.bottom);
      expect(unlikeARow([ltr.first, ltr.second])).toEqual([]);
      // A quarter of the text's column, not the half two large pictures take.
      expect(ltr.first.width).toBeLessThanOrEqual(ltr.text.width / 4);
      expect(ltr.first.width).toBeGreaterThan(ltr.text.width / 5);

      await open("app-components-post--small-pictures", { width, locale: "ar-XB" });
      await expectNoSidewaysScroll(page);
      const rtl = await boxesAtRest(parts);
      expect(Math.abs(rtl.first.right - rtl.text.right)).toBeLessThanOrEqual(slack);
      expect(rtl.second.right).toBeLessThan(rtl.first.left);
    });
});

test("a video taller than wide plays whole in the box of its still, and in the browser's full screen", async ({
  page,
  open,
}) => {
  await open("design-system-media--portrait-video");
  // The press layer covers the box, before the video takes its place.
  const play = page.getByRole("button", { name: "Play video: Dusk over dark hills", exact: true });
  const { still } = await boxesAtRest({ still: play });

  await play.click();
  const player = page.getByLabel("Dusk over dark hills", { exact: true });
  await expect(player).toHaveAttribute("controls");
  await expect(player).toHaveCSS("object-fit", "contain");
  expect((await boxesAtRest({ player })).player).toEqual(still);

  await player.evaluate((video) => video.requestFullscreen());
  await expect(player).toHaveCSS("object-fit", "contain");
});

test("a press on a sound's bar puts its thumb there, and the bar is as long whatever it shows", async ({
  page,
  open,
}) => {
  const position = page.getByRole("slider");
  // Neither the line before the input nor the thumb after it has a role: the input is read in their place.
  const drawn = () =>
    position.evaluate((input: HTMLInputElement) => {
      const line = input.previousElementSibling?.getBoundingClientRect();
      const thumb = input.nextElementSibling?.getBoundingClientRect();
      if (line === undefined || thumb === undefined) throw new Error("the bar draws a line and a thumb");
      return {
        line: { left: line.left, right: line.right, width: line.width, height: line.height },
        middle: line.top + line.height / 2,
        thumb: thumb.left + thumb.width / 2,
        share: input.valueAsNumber / Number(input.max),
      };
    });

  for (const locale of ["en", "ar-XB"] as const)
    await test.step(locale, async () => {
      await open("design-system-media--audio-and-file", { locale });
      const before = await drawn();
      const start = locale === "en" ? before.line.left : before.line.right;
      expect(Math.abs(before.thumb - start)).toBeLessThanOrEqual(slack);

      // A quarter of the way from the left, which is three quarters of the sound where the page reads from the right.
      const x = before.line.left + before.line.width / 4;
      await page.mouse.click(x, before.middle);
      await expect(position).not.toHaveValue("0");
      const after = await drawn();
      expect(Math.abs(after.thumb - x)).toBeLessThanOrEqual(1);
      expect(after.line).toEqual(before.line);
      expect(after.share).toBeCloseTo(locale === "en" ? 0.25 : 0.75, 1);
    });
});
