// SPDX-License-Identifier: AGPL-3.0-only

// How large a post's pictures are drawn (#4213): Large, one box as wide as the post, as before the choice was there, or
// Small, a tile a picture. The size is the root's data-picture-size, which the reader's choice puts there (that a
// choice reaches the root is @my/platform's test), unless the grid is told its size. Small: each picture, a video's
// too, is a button that opens it whole at its place among the pictures, and nothing plays in a tile; a sound and a
// file stay as they are; covered, each tile is its blurhash alone and a press on it shows the pictures. A quoted post's
// previews are the same in both sizes. Where the tiles stand, how wide they are and which marks a narrow column leaves
// out need a layout: web/e2e/catalog/specs/layout/media.spec.ts.

import { afterEach, describe, expect, test } from "bun:test";
import { act, cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Button } from "@my/design-system";
import type { ReactNode } from "react";
import { I18nProvider } from "react-aria-components";
import { MediaGrid, SensitiveLine, type MediaItem } from "./media";
import { pictureSize, usePictureSize, type PictureSize } from "./picture-size";

const picture: MediaItem = {
  id: "p",
  src: "https://m.example/p-small.webp",
  alt: "A ridge at dawn",
  href: "https://m.example/p.webp",
  blurhash: "LEHV6nWB2yk8pyo0adR*.7kCMdnj",
};
const video: MediaItem = {
  id: "v",
  kind: "video",
  src: "https://m.example/v-poster.webp",
  alt: "Waves at dusk",
  href: "https://m.example/v.webm",
  duration: 92,
  blurhash: "LEHV6nWB2yk8pyo0adR*.7kCMdnj",
};
const gif: MediaItem = {
  id: "g",
  kind: "gifv",
  src: "https://m.example/g-still.webp",
  alt: "",
  href: "https://m.example/g.mp4",
  blurhash: "LEHV6nWB2yk8pyo0adR*.7kCMdnj",
};
const sound: MediaItem = {
  id: "s",
  kind: "audio",
  src: "",
  alt: "Rain on a tin roof",
  href: "https://m.example/s.mp3",
  duration: 192,
};
const file: MediaItem = { id: "f", kind: "unknown", src: "", alt: "", href: "https://files.example.org/slides.key" };

const many = (item: MediaItem, n: number) =>
  Array.from({ length: n }, (_, i) => ({ ...item, id: `${item.id}${String(i)}` }));

/** Says the size on the root as the app does from the reader's choice: `small`, or nothing for Large. */
function rootSize(size: string | null) {
  if (size === null) delete document.documentElement.dataset["pictureSize"];
  else document.documentElement.dataset["pictureSize"] = size;
}

/** The root changes outside React, and a part hears it after: the act waits for that. */
const rootSays = (size: string | null) =>
  act(async () => {
    rootSize(size);
    await Promise.resolve();
  });

afterEach(() => {
  // The parts go first, so that none hears the root change back.
  cleanup();
  rootSize(null);
});

/** A video has no role to find it by: the videos of the document, in its order. */
const videos = () => Array.from(document.getElementsByTagName("video"));
/** The blurhashes drawn, which have no role either. */
const covers = () => Array.from(document.getElementsByTagName("canvas"));

/** Every address the document would have the browser fetch from the media's server. */
const asked = () =>
  Array.from(document.querySelectorAll("*"))
    .flatMap((element) => element.getAttributeNames().map((name) => element.getAttribute(name) ?? ""))
    .filter((value) => value.includes("https://m.example/"));

/** The buttons a reader and a screen reader meet, in the document's order. */
const buttons = () => screen.queryAllByRole("button");
/** The buttons of these names, each found by its name: the same elements as `buttons()` when they are all there are. */
const named = (names: readonly string[]) => names.map((name) => screen.getByRole("button", { name }));

/** Whether the pictures are tiles, by what a video offers: a tile opens it, the box plays it in place. */
const videoOffers = () =>
  buttons()
    .map((button) => button.getAttribute("aria-label") ?? button.textContent)
    .filter((name) => /video/.test(name));
const inTiles = ["Open video: Waves at dusk"];
const inTheBox = ["Play video: Waves at dusk", "Open video"];

describe("the size the page's root says", () => {
  test("without a word on the root, the pictures are large", () => {
    expect(pictureSize()).toBe("large");
  });

  test("the root says small, and any other word is large", () => {
    rootSize("small");
    expect(pictureSize()).toBe("small");

    for (const word of ["large", "medium", ""]) {
      rootSize(word);
      expect([word, pictureSize()]).toEqual([word, "large"]);
    }
  });

  test("it reads the root of the document it is given", () => {
    const other = document.implementation.createHTMLDocument("other");
    other.documentElement.dataset["pictureSize"] = "small";

    expect(pictureSize(other)).toBe("small");
    expect(pictureSize()).toBe("large");
  });

  test("a part hears a change of the root's size, as the reader's choice here or in another tab makes it", async () => {
    function Says() {
      return <p>{usePictureSize()}</p>;
    }
    render(<Says />);
    expect(screen.getByText("large")).not.toBeNull();

    await rootSays("small");
    expect(await screen.findByText("small")).not.toBeNull();

    await rootSays(null);
    expect(await screen.findByText("large")).not.toBeNull();
  });
});

describe("small: a tile for each picture", () => {
  const small = (items: MediaItem[], onOpen: (index: number) => void = () => undefined) =>
    render(<MediaGrid items={items} pictureSize="small" onOpen={onOpen} />);

  test("each picture is a button that opens it, named by its kind and its description, in the post's order", () => {
    small([
      picture,
      video,
      gif,
      { ...picture, id: "p2", alt: "" },
      { ...video, id: "v2", alt: "" },
      { ...gif, id: "g2", alt: "Gulls" },
    ]);

    expect(buttons()).toEqual(
      named([
        "Open image: A ridge at dawn",
        "Open video: Waves at dusk",
        "Open GIF",
        "Open image",
        "Open video",
        "Open GIF: Gulls",
      ]),
    );
  });

  test("a press on a tile opens the picture at its place among the pictures, a video's and a GIF's too", async () => {
    const user = userEvent.setup();
    const opened: number[] = [];
    small([picture, sound, video, gif], (index) => opened.push(index));

    await user.click(screen.getByRole("button", { name: "Open video: Waves at dusk" }));
    await user.click(screen.getByRole("button", { name: "Open GIF" }));
    await user.click(screen.getByRole("button", { name: "Open image: A ridge at dawn" }));

    // A sound is no picture: the video is the second of them.
    expect(opened).toEqual([1, 2, 0]);
  });

  test("the keyboard reaches each tile in turn, and Enter or Space opens it", async () => {
    const user = userEvent.setup();
    const opened: number[] = [];
    small([picture, video], (index) => opened.push(index));

    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Open image: A ridge at dawn" }));
    await user.keyboard("{Enter}");
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Open video: Waves at dusk" }));
    await user.keyboard(" ");

    expect(opened).toEqual([0, 1]);
  });

  test("nothing plays in a tile: a video has no Play, and it and a GIF stand on their stills with no file asked for", () => {
    small([video, { ...gif, alt: "Gulls" }]);

    expect(screen.queryByRole("button", { name: /^Play/ })).toBeNull();
    expect(screen.getByRole("img", { name: "Waves at dusk" }).getAttribute("src")).toBe(video.src);
    expect(screen.getByRole("img", { name: "Gulls" }).getAttribute("src")).toBe(gif.src);
    expect(videos()).toEqual([]);
    expect(asked()).not.toContain("https://m.example/v.webm");
    expect(asked()).not.toContain("https://m.example/g.mp4");
  });

  test("a video or a GIF without a still shows its first frame, which never plays and which the tile's button names", () => {
    small([
      { ...video, src: "" },
      { ...gif, src: "", alt: "Gulls" },
    ]);

    expect(
      videos().map((frame) => ({
        src: frame.getAttribute("src"),
        preload: frame.getAttribute("preload"),
        plays: ["controls", "autoplay", "loop", "tabindex", "poster"].filter((name) => frame.hasAttribute(name)),
        hidden: frame.getAttribute("aria-hidden"),
      })),
    ).toEqual([
      { src: "https://m.example/v.webm#t=0.001", preload: "metadata", plays: [], hidden: "true" },
      { src: "https://m.example/g.mp4#t=0.001", preload: "metadata", plays: [], hidden: "true" },
    ]);
    expect(buttons()).toEqual(named(["Open video: Waves at dusk", "Open GIF: Gulls"]));
  });

  test("an image keeps its description as its alternative text", () => {
    small([picture, { ...picture, id: "p2", alt: "" }]);

    expect(screen.getAllByRole("img").map((image) => [image.getAttribute("alt"), image.getAttribute("src")])).toEqual([
      ["A ridge at dawn", picture.src],
    ]);
  });

  test("the marks are for the eye alone: ALT where there is a description, GIF, and a video's length", () => {
    small([picture, { ...picture, id: "p2", alt: "" }, video, gif]);

    // The image and the video have a description; the second image and the GIF have none.
    const marks = [...screen.getAllByText("ALT"), ...screen.getAllByText("GIF"), ...screen.getAllByText("1:32")];
    expect(marks.map((mark) => mark.textContent)).toEqual(["ALT", "ALT", "GIF", "1:32"]);
    expect(marks.map((mark) => mark.closest("[aria-hidden='true']") !== null)).toEqual([true, true, true, true]);
    // No mark is a button, or inside one: a press anywhere on the tile is the tile's.
    expect(marks.map((mark) => mark.closest("button"))).toEqual([null, null, null, null]);
  });

  test("a sound stays a row and a file a link, after the tiles", () => {
    small([picture, sound, file]);

    expect(buttons()).toEqual(named(["Open image: A ridge at dawn", "Play audio"]));
    expect(screen.getByRole("slider").getAttribute("aria-valuetext")).toBe("0:00 of 3:12");
    expect(screen.getByRole("link", { name: /^slides\.key files\.example\.org/ })).not.toBeNull();
  });

  test("the tiles' names read in the reader's locale", () => {
    const inLocale = (node: ReactNode) => render(<I18nProvider locale="ja">{node}</I18nProvider>);
    inLocale(
      <MediaGrid
        items={[picture, video, { ...video, id: "v2", alt: "" }, gif]}
        pictureSize="small"
        onOpen={() => undefined}
      />,
    );

    expect(buttons()).toEqual(
      named(["画像を開く: A ridge at dawn", "動画を開く: Waves at dusk", "動画を開く", "GIF を開く"]),
    );
  });
});

describe("which size is drawn", () => {
  const grid = (size?: PictureSize) => (
    <MediaGrid items={[picture, video, gif]} pictureSize={size} onOpen={() => undefined} />
  );

  test("with no word on the root and none of its own, the box as before: a video plays in place and a GIF loops", () => {
    render(grid());

    expect(videoOffers()).toEqual(inTheBox);
    expect(videos().map((player) => [player.getAttribute("src"), player.hasAttribute("autoplay")])).toEqual([
      ["https://m.example/g.mp4", true],
    ]);
  });

  test("large of its own is the same box", () => {
    render(grid("large"));

    expect(videoOffers()).toEqual(inTheBox);
    expect(videos().map((player) => player.hasAttribute("autoplay"))).toEqual([true]);
  });

  test("a root that says small draws tiles", () => {
    rootSize("small");
    render(grid());

    expect(videoOffers()).toEqual(inTiles);
    expect(videos()).toEqual([]);
  });

  test("the pictures on screen change at once when the root's size changes, and back", async () => {
    render(grid());
    expect(videoOffers()).toEqual(inTheBox);

    await rootSays("small");
    await waitFor(() => {
      expect(videoOffers()).toEqual(inTiles);
    });
    expect(buttons()).toEqual(named(["Open image: A ridge at dawn", "Open video: Waves at dusk", "Open GIF"]));

    await rootSays(null);
    await waitFor(() => {
      expect(videoOffers()).toEqual(inTheBox);
    });
  });

  test("a size of its own wins over the root's, either way", () => {
    rootSize("small");
    const { unmount } = render(grid("large"));
    expect(videoOffers()).toEqual(inTheBox);
    unmount();

    rootSize(null);
    render(grid("small"));
    expect(videoOffers()).toEqual(inTiles);
  });

  test("a grid told its size does not follow a change of the root", async () => {
    // A part beside it that follows the root says when the change was heard.
    function Says() {
      return <p>{usePictureSize()}</p>;
    }
    render(
      <>
        {grid("large")}
        <Says />
      </>,
    );

    await rootSays("small");
    expect(await screen.findByText("small")).not.toBeNull();

    expect(videoOffers()).toEqual(inTheBox);
  });
});

describe("a quoted post's previews are the same in both sizes", () => {
  /** What the previews show: each picture's name, and what a reader could press or focus. */
  const previews = () => ({
    names: [
      ...screen.queryAllByRole("img").map((still) => still.getAttribute("aria-label") ?? still.getAttribute("alt")),
      ...videos().map((frame) => frame.getAttribute("aria-label")),
    ],
    buttons: buttons().length,
    marks: screen.queryAllByText(/^(ALT|GIF|1:32)$/).map((mark) => mark.textContent),
    covers: covers().length,
    asked: asked(),
  });
  const items = [picture, video, gif, { ...video, id: "u", src: "" }, sound];

  test("under a root that says small, and told small itself, the previews are as they are in large", () => {
    const large = render(<MediaGrid items={items} size="preview" />);
    const before = previews();
    large.unmount();
    expect(before.names).toEqual([
      "A ridge at dawn",
      "Video: Waves at dusk",
      "GIF",
      "Audio: Rain on a tin roof",
      "Video: Waves at dusk",
    ]);
    expect(before.buttons).toBe(0);

    rootSize("small");
    const followed = render(<MediaGrid items={items} size="preview" />);
    expect(previews()).toEqual(before);
    followed.unmount();

    render(<MediaGrid items={items} size="preview" pictureSize="small" />);
    expect(previews()).toEqual(before);
  });

  test("sensitive previews stay covered with no line and nothing to press", () => {
    const pictures = [picture, video, gif];
    const large = render(<MediaGrid items={pictures} size="preview" sensitive />);
    const before = previews();
    large.unmount();
    expect(before.names).toEqual([]);
    expect(before.asked).toEqual([]);
    expect(before.covers).toBe(3);

    render(<MediaGrid items={pictures} size="preview" sensitive pictureSize="small" />);

    expect(previews()).toEqual(before);
    expect(screen.queryAllByRole("button", { hidden: true })).toEqual([]);
  });
});

describe("sensitive media as small tiles", () => {
  const cover = "2 sensitive images · Show";
  const covered = (items: MediaItem[] = many(picture, 2)) =>
    render(
      <>
        <MediaGrid items={items} pictureSize="small" sensitive onOpen={() => undefined} />
        <Button>After</Button>
      </>,
    );

  test("covered, each tile is its blurhash alone: no picture read, no file asked for, no mark and nothing to open", () => {
    covered([picture, video, gif]);

    expect(covers()).toHaveLength(3);
    expect(covers().map((canvas) => canvas.getAttribute("aria-hidden"))).toEqual(["true", "true", "true"]);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(videos()).toEqual([]);
    expect(asked()).toEqual([]);
    expect(screen.queryAllByText(/^(ALT|GIF|1:32)$/)).toEqual([]);
    expect(screen.queryByRole("button", { name: /^Open|^Play/ })).toBeNull();
  });

  test("the line above names them by kind and count, then Show, which the line describes and which controls them", () => {
    covered();

    const show = screen.getByRole("button", { name: "Show", description: "2 sensitive images", expanded: false });
    const controlled = document.getElementById(show.getAttribute("aria-controls") ?? "");
    expect(controlled).not.toBeNull();
    expect((controlled as HTMLElement).contains(covers()[0] ?? null)).toBe(true);
  });

  test("Show shows the pictures as tiles and becomes Hide, which covers them again", async () => {
    const user = userEvent.setup();
    covered();
    const show = screen.getByRole("button", { name: "Show", expanded: false });

    await user.tab();
    expect(document.activeElement).toBe(show);
    await user.keyboard("{Enter}");

    const hide = screen.getByRole("button", { name: "Hide", description: "2 sensitive images", expanded: true });
    expect(hide).toBe(show);
    expect(document.activeElement).toBe(hide);
    expect(screen.getAllByRole("button", { name: "Open image: A ridge at dawn" })).toHaveLength(2);
    expect(screen.getAllByRole("img", { name: "A ridge at dawn" })).toHaveLength(2);
    expect(covers()).toEqual([]);

    await user.keyboard(" ");
    expect(screen.getByRole("button", { name: "Show", expanded: false })).toBe(show);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(asked()).toEqual([]);
    expect(covers()).toHaveLength(2);
  });

  test("each covered tile is a press that shows the pictures, out of the tab order and hidden from a screen reader", async () => {
    const user = userEvent.setup();
    covered();

    // The line's Show is the one way in for the keyboard and a screen reader.
    expect(buttons().map((button) => button.textContent)).toEqual(["Show", "After"]);
    await user.tab();
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "After" }));
    const presses = screen.getAllByRole("button", { name: cover, hidden: true });
    // One on each tile: a press anywhere on a covered picture shows them.
    expect(presses).toHaveLength(2);
    expect(presses.map((press) => press.tabIndex)).toEqual([-1, -1]);

    await user.click(presses[1] as HTMLElement);

    expect(screen.getByRole("button", { name: "Hide", expanded: true })).not.toBeNull();
    expect(buttons()).toEqual([
      screen.getByRole("button", { name: "Hide" }),
      ...screen.getAllByRole("button", { name: "Open image: A ridge at dawn" }),
      screen.getByRole("button", { name: "After" }),
    ]);
    expect(screen.queryAllByRole("button", { name: cover, hidden: true })).toEqual([]);
  });

  test("a press on a covered tile opens nothing: the reader sees the picture before the viewer does", async () => {
    const user = userEvent.setup();
    const opened: number[] = [];
    render(<MediaGrid items={[video]} pictureSize="small" sensitive onOpen={(index) => opened.push(index)} />);

    await user.click(screen.getByRole("button", { name: "Sensitive video · Show", hidden: true }));

    expect(opened).toEqual([]);
    expect(screen.getByRole("button", { name: "Open video: Waves at dusk" })).not.toBeNull();
  });

  test("shown from the first, the tiles are drawn under Hide", () => {
    render(<MediaGrid items={[picture, video]} pictureSize="small" sensitive defaultShown onOpen={() => undefined} />);

    expect(buttons()).toEqual(named(["Hide", "Open image: A ridge at dawn", "Open video: Waves at dusk"]));
    expect(covers()).toEqual([]);
  });

  test("a line whose Show follows its words says and does what the line does with Show at its end", async () => {
    const user = userEvent.setup();
    let toggles = 0;
    const line = (close: boolean, shown: boolean) => (
      <>
        <SensitiveLine
          label="Sensitive image"
          shown={shown}
          onToggle={() => toggles++}
          controls="covered"
          close={close}
        />
        <div id="covered" />
      </>
    );
    const { rerender } = render(line(true, false));
    const button = screen.getByRole("button", { name: "Show", description: "Sensitive image", expanded: false });
    expect(button.getAttribute("aria-controls")).toBe("covered");
    expect(within(document.body).getByText("Sensitive image")).not.toBeNull();

    await user.click(button);
    expect(toggles).toBe(1);

    rerender(line(true, true));
    expect(screen.getByRole("button", { name: "Hide", description: "Sensitive image", expanded: true })).toBe(button);
  });
});
