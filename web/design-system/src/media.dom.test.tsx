// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, test } from "bun:test";
import { fireEvent, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { I18nProvider } from "react-aria-components";
import { Button } from "./button";
import { AudioRow, FileLink, MediaGrid, SensitiveLine, stillOf, type MediaItem } from "./media";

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

const inLocale = (locale: string, node: ReactNode) => render(<I18nProvider locale={locale}>{node}</I18nProvider>);

/** A video or a sound has no role to find it by: the players of the document, in its order. */
const players = <K extends "video" | "audio">(kind: K) => Array.from(document.getElementsByTagName(kind));

/** The bar of the document's one sound. */
const position = () => screen.getByRole<HTMLInputElement>("slider", { name: "Playback position" });

/** The document's one sound has loaded: its file's length, and how far the browser can seek in it. */
const loads = ({ duration, seekableTo }: { duration: number; seekableTo: number }) => {
  const [player] = players("audio");
  if (player === undefined) throw new Error("no sound is drawn");
  Object.defineProperty(player, "readyState", { configurable: true, value: 1 });
  Object.defineProperty(player, "duration", { configurable: true, value: duration });
  Object.defineProperty(player, "seekable", {
    configurable: true,
    value: { length: 1, start: () => 0, end: () => seekableTo },
  });
  fireEvent.loadedMetadata(player);
  return player;
};

/** Every address the document would have the browser fetch from the media's server. */
const asked = () =>
  Array.from(document.querySelectorAll("*"))
    .flatMap((element) => element.getAttributeNames().map((name) => element.getAttribute(name) ?? ""))
    .filter((value) => value.includes("https://m.example/"));

test("no media draw nothing", () => {
  const { container } = render(<MediaGrid items={[]} />);

  expect(container.childElementCount).toBe(0);
});

describe("each kind of media", () => {
  test("each image has its description as its alternative text, and is no button where nothing opens it", () => {
    render(
      <MediaGrid
        items={[
          { id: "a", src: "https://m.example/a.webp", alt: "A ridge at dawn" },
          { id: "b", src: "https://m.example/b.webp", alt: "A harbour in fog" },
        ]}
      />,
    );

    expect(screen.getByRole("img", { name: "A ridge at dawn" }).getAttribute("src")).toBe("https://m.example/a.webp");
    expect(screen.getByRole("img", { name: "A harbour in fog" }).getAttribute("src")).toBe("https://m.example/b.webp");
    expect(screen.queryByRole("button")).toBeNull();
  });

  test("an image is a button that opens it, named by its kind and its description, with the ALT mark", async () => {
    const user = userEvent.setup();
    const opened: number[] = [];
    render(
      <MediaGrid
        items={[picture, { ...picture, id: "undescribed", alt: "" }]}
        onOpen={(index) => opened.push(index)}
      />,
    );

    expect(screen.getByRole("img", { name: "A ridge at dawn" }).getAttribute("src")).toBe(picture.src);
    // The mark shows that there is a description; the one image without one has none.
    expect(screen.getAllByText("ALT")).toHaveLength(1);
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Open image: A ridge at dawn" }));
    await user.keyboard("{Enter}");
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Open image" }));
    await user.keyboard(" ");

    expect(opened).toEqual([0, 1]);
  });

  test("a GIF loops silently in place from its file, a button that opens it, with the GIF mark", async () => {
    const user = userEvent.setup();
    const opened: number[] = [];
    render(
      <MediaGrid items={[gif, { ...gif, id: "described", alt: "Gulls" }]} onOpen={(index) => opened.push(index)} />,
    );

    const [first, second] = players("video");
    expect(first?.getAttribute("src")).toBe("https://m.example/g.mp4");
    expect(first?.getAttribute("poster")).toBe("https://m.example/g-still.webp");
    expect(["muted", "loop", "autoplay", "controls"].map((name) => first?.hasAttribute(name))).toEqual([
      true,
      true,
      true,
      false,
    ]);
    expect(second?.getAttribute("aria-label")).toBe("Gulls");
    expect(screen.getAllByText("GIF")).toHaveLength(2);
    await user.click(screen.getByRole("button", { name: "Open GIF" }));
    await user.click(screen.getByRole("button", { name: "Open GIF: Gulls" }));

    expect(opened).toEqual([0, 1]);
  });

  test("a video shows its poster and its length, and loads nothing of its file before it plays", () => {
    render(<MediaGrid items={[video, { ...video, id: "undescribed", alt: "" }]} onOpen={() => undefined} />);

    expect(screen.getByRole("img", { name: "Waves at dusk" }).getAttribute("src")).toBe(video.src);
    expect(screen.getByRole("button", { name: "Play video: Waves at dusk" })).not.toBeNull();
    expect(screen.getByRole("button", { name: "Play video" })).not.toBeNull();
    expect(screen.getAllByText("1:32")).toHaveLength(2);
    expect(players("video")).toEqual([]);
    expect(asked()).not.toContain("https://m.example/v.webm");
  });

  test("a press on a video's play button plays it in place, with the player's controls, named by its description", async () => {
    const user = userEvent.setup();
    render(<MediaGrid items={[video]} onOpen={() => undefined} />);

    await user.click(screen.getByRole("button", { name: "Play video: Waves at dusk" }));

    const [player] = players("video");
    expect(player?.getAttribute("src")).toBe("https://m.example/v.webm");
    expect(player?.getAttribute("aria-label")).toBe("Waves at dusk");
    expect(["controls", "autoplay"].map((name) => player?.hasAttribute(name))).toEqual([true, true]);
    expect(screen.queryByRole("button", { name: /^Play video/ })).toBeNull();
  });

  test("Enter on a video's play button leaves the focus in the video's place", async () => {
    const user = userEvent.setup();
    render(
      <>
        <Button>Before</Button>
        <MediaGrid items={[video]} onOpen={() => undefined} />
      </>,
    );
    await user.tab();
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Play video: Waves at dusk" }));

    await user.keyboard("{Enter}");

    expect(players("video")).toHaveLength(1);
    expect(document.activeElement === document.body).toBe(false);
  });

  test("a video opens whole from its own button, by its place among the pictures", async () => {
    const user = userEvent.setup();
    const opened: number[] = [];
    render(<MediaGrid items={[picture, sound, video]} onOpen={(index) => opened.push(index)} />);

    await user.click(screen.getByRole("button", { name: "Open video" }));

    // A sound is no picture: the video is the second of them.
    expect(opened).toEqual([1]);
  });

  test("a sound is a row: its play button, its description, and its time read in words; nothing loads before it plays", () => {
    render(<MediaGrid items={[sound]} />);

    const play = screen.getByRole("button", { name: "Play audio" });
    // It says what a press does by its name, not by a state.
    expect(play.hasAttribute("aria-pressed")).toBe(false);
    expect(screen.getByText("Rain on a tin roof")).not.toBeNull();
    expect(position().getAttribute("aria-valuetext")).toBe("0:00 of 3:12");
    const [player] = players("audio");
    expect(player?.getAttribute("src")).toBe("https://m.example/s.mp3");
    expect(player?.preload).toBe("none");
  });

  test("a press on a sound's play button plays it, and the button then pauses it", async () => {
    const user = userEvent.setup();
    render(<AudioRow item={sound} />);

    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Play audio" }));
    await user.keyboard("{Enter}");

    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Pause audio" }));
    expect(screen.queryByRole("button", { name: "Play audio" })).toBeNull();
  });

  test("the bar of a sound moves its position before it plays, and says it as a time", () => {
    render(<AudioRow item={sound} />);
    const [player] = players("audio");

    fireEvent.change(position(), { target: { value: "96" } });

    expect(player?.currentTime).toBe(96);
    expect(position().getAttribute("aria-valuetext")).toBe("1:36 of 3:12");
    expect(screen.getByText("1:36 / 3:12")).not.toBeNull();
  });

  test("a sound of an unknown length takes its file's once it loads, and its position moves from then on", () => {
    render(<AudioRow item={{ ...sound, duration: undefined }} />);
    expect(position().disabled).toBe(true);

    loads({ duration: 61, seekableTo: 61 });

    expect(position().disabled).toBe(false);
    expect(position().max).toBe("61");
    expect(position().getAttribute("aria-valuetext")).toBe("0:00 of 1:01");
  });

  test("the position of a sound stays the reader's to move while its file begins to load", () => {
    render(<AudioRow item={sound} />);
    const [player] = players("audio");
    if (player === undefined) throw new Error("no sound is drawn");

    fireEvent.progress(player);

    expect(position().disabled).toBe(false);
  });

  test("a sound the browser cannot seek shows its position, which the reader cannot move", () => {
    render(<AudioRow item={sound} />);

    const player = loads({ duration: 192, seekableTo: 0 });
    player.currentTime = 48;
    fireEvent.timeUpdate(player);

    expect(position().disabled).toBe(true);
    expect(position().getAttribute("aria-valuetext")).toBe("0:48 of 3:12");
  });

  test("a sound without a description says its kind", () => {
    render(<AudioRow item={{ ...sound, alt: "" }} />);

    expect(screen.getByText("Audio")).not.toBeNull();
  });

  test("a file of an unknown kind is a link that opens in a new tab and says so, by its file's name, with its host", () => {
    render(<MediaGrid items={[file]} />);

    const link = screen.getByRole<HTMLAnchorElement>("link", {
      name: "slides.key files.example.org (opens in a new tab)",
    });
    expect(link.getAttribute("href")).toBe("https://files.example.org/slides.key");
    expect(link.target).toBe("_blank");
    expect(link.rel.split(" ")).toContain("noopener");
    // A host reads left to right in either direction.
    expect(within(link).getByText("files.example.org").dir).toBe("ltr");
  });

  test("a file is named by its description, else by its file's name as it is written, else as an attached file", () => {
    render(
      <>
        <FileLink item={{ ...file, alt: "Slides of the talk" }} />
        <FileLink item={{ ...file, href: "https://files.example.org/a/%E8%B3%87%E6%96%99.pdf/" }} />
        <FileLink item={{ ...file, href: "https://files.example.org/" }} />
      </>,
    );

    expect(screen.getByRole("link", { name: /^Slides of the talk files\.example\.org/ })).not.toBeNull();
    expect(screen.getByRole("link", { name: /^資料\.pdf files\.example\.org/ })).not.toBeNull();
    expect(screen.getByRole("link", { name: /^Open attached file files\.example\.org/ })).not.toBeNull();
  });

  test("the names read in the reader's locale", () => {
    inLocale(
      "ja",
      <MediaGrid
        items={[picture, video, sound, { ...file, href: "https://files.example.org/" }]}
        onOpen={() => undefined}
      />,
    );

    expect(screen.getByRole("button", { name: "画像を開く: A ridge at dawn" })).not.toBeNull();
    expect(screen.getByRole("button", { name: "動画を再生: Waves at dusk" })).not.toBeNull();
    expect(screen.getByRole("button", { name: "音声を再生" })).not.toBeNull();
    expect(screen.getByRole("slider").getAttribute("aria-valuetext")).toBe("3:12 中 0:00");
    expect(screen.getByRole("link", { name: /^添付ファイルを開く/ })).not.toBeNull();
  });

  test("a locale of its own names the media, whatever the provider's", () => {
    inLocale("ja", <MediaGrid items={[picture]} onOpen={() => undefined} locale="en" />);

    expect(screen.getByRole("button", { name: "Open image: A ridge at dawn" })).not.toBeNull();
  });
});

describe("sensitive media", () => {
  /** The words of the line over `items` covered, and of its button. */
  function line(items: MediaItem[], locale = "en") {
    const { unmount } = inLocale(locale, <MediaGrid items={items} sensitive onOpen={() => undefined} />);
    const button = screen.getByRole("button", { expanded: false });
    const described = document.getElementById(button.getAttribute("aria-describedby") ?? "");
    const words = [described?.textContent, button.textContent];
    unmount();
    return words;
  }

  test("one line above the media names them by kind and count, then Show, which the line describes", () => {
    expect(line([picture])).toEqual(["Sensitive image", "Show"]);
    expect(line(many(picture, 4))).toEqual(["4 sensitive images", "Show"]);
    expect(line([video])).toEqual(["Sensitive video", "Show"]);
    expect(line(many(gif, 2))).toEqual(["2 sensitive GIFs", "Show"]);
    expect(line([sound])).toEqual(["Sensitive audio", "Show"]);
    expect(line(many(file, 3))).toEqual(["3 sensitive files", "Show"]);
    expect(line([picture, gif, sound])).toEqual(["3 sensitive attachments", "Show"]);
  });

  test("the line reads in the reader's locale", () => {
    expect(line([picture], "ja")).toEqual(["センシティブな画像", "表示"]);
    expect(line(many(picture, 4), "ja")).toEqual(["センシティブな画像 4 枚", "表示"]);
  });

  test("covered, no picture is read and no file is asked for", () => {
    render(<MediaGrid items={[picture, gif, video]} sensitive onOpen={() => undefined} />);

    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(players("video")).toEqual([]);
    expect(asked()).toEqual([]);
    expect(screen.queryByRole("button", { name: /^Open|^Play/ })).toBeNull();
  });

  test("Show shows the media it controls and becomes Hide in the same place, which covers them again", async () => {
    const user = userEvent.setup();
    render(
      <>
        <MediaGrid items={many(picture, 2)} sensitive onOpen={() => undefined} />
        <Button>After</Button>
      </>,
    );
    const show = screen.getByRole("button", { name: "Show", description: "2 sensitive images", expanded: false });
    const covered = document.getElementById(show.getAttribute("aria-controls") ?? "");
    expect(covered).not.toBeNull();

    await user.tab();
    expect(document.activeElement).toBe(show);
    await user.keyboard("{Enter}");

    const hide = screen.getByRole("button", { name: "Hide", description: "2 sensitive images", expanded: true });
    expect(hide).toBe(show);
    expect(document.activeElement).toBe(hide);
    expect(within(covered as HTMLElement).getAllByRole("img", { name: "A ridge at dawn" })).toHaveLength(2);
    expect(within(covered as HTMLElement).getAllByRole("button", { name: "Open image: A ridge at dawn" })).toHaveLength(
      2,
    );

    await user.keyboard(" ");
    expect(screen.getByRole("button", { name: "Show", expanded: false })).toBe(show);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(asked()).toEqual([]);
  });

  test("the covered media are a press that shows them, out of the tab order and hidden from a screen reader", async () => {
    const user = userEvent.setup();
    render(
      <>
        <MediaGrid items={many(picture, 2)} sensitive onOpen={() => undefined} />
        <Button>After</Button>
      </>,
    );
    // The line's Show is the one way in for the keyboard and a screen reader.
    expect(screen.getAllByRole("button").map((button) => button.textContent)).toEqual(["Show", "After"]);
    await user.tab();
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "After" }));

    await user.click(screen.getByRole("button", { name: "2 sensitive images · Show", hidden: true }));

    expect(screen.getByRole("button", { name: "Hide", expanded: true })).not.toBeNull();
    expect(screen.getAllByRole("img", { name: "A ridge at dawn" })).toHaveLength(2);
  });

  test("a press on the covered media shows them and leaves the focus where it was", async () => {
    const user = userEvent.setup();
    render(
      <>
        <Button>Before</Button>
        <MediaGrid items={many(picture, 2)} sensitive onOpen={() => undefined} />
      </>,
    );
    const cover = () => screen.getByRole("button", { name: "2 sensitive images · Show", hidden: true });
    await user.tab();
    const before = screen.getByRole("button", { name: "Before" });
    expect(document.activeElement).toBe(before);

    await user.click(cover());
    expect(screen.getAllByRole("img", { name: "A ridge at dawn" })).toHaveLength(2);
    expect(document.activeElement).toBe(before);

    // From the line's own button too, which the press turns into Hide.
    await user.tab();
    await user.keyboard("{Enter}");
    const show = screen.getByRole("button", { name: "Show", expanded: false });
    expect(document.activeElement).toBe(show);
    await user.click(cover());
    expect(screen.getByRole("button", { name: "Hide", expanded: true })).toBe(show);
    expect(document.activeElement).toBe(show);
  });

  test("as a quoted post's previews, each image has its description, and sensitive ones are covered too", () => {
    const { unmount } = render(<MediaGrid items={many(picture, 2)} size="preview" />);
    expect(screen.getAllByRole("img", { name: "A ridge at dawn" })).toHaveLength(2);
    unmount();

    render(<MediaGrid items={many(picture, 2)} size="preview" sensitive />);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(asked()).toEqual([]);
  });

  test("as a quoted post's previews, a video, a GIF and a sound are named by their kinds, an image by its description", () => {
    render(<MediaGrid items={[picture, video, gif, sound]} size="preview" />);

    expect(
      screen.getAllByRole("img").map((still) => still.getAttribute("aria-label") ?? still.getAttribute("alt")),
    ).toEqual(["A ridge at dawn", "Video: Waves at dusk", "GIF", "Audio: Rain on a tin roof"]);
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(screen.queryByText("GIF")?.closest("[aria-hidden]")).not.toBeNull();
  });

  test("the line alone says what it covers and whether it is shown, and a press asks to toggle it", async () => {
    const user = userEvent.setup();
    let toggles = 0;
    const { rerender } = render(
      <>
        <SensitiveLine label="Sensitive image" shown={false} onToggle={() => toggles++} controls="covered" />
        <div id="covered" />
      </>,
    );
    const button = screen.getByRole("button", { name: "Show", description: "Sensitive image", expanded: false });
    expect(button.getAttribute("aria-controls")).toBe("covered");

    await user.click(button);
    expect(toggles).toBe(1);
    // Its owner keeps the state.
    expect(screen.getByRole("button", { name: "Show", expanded: false })).toBe(button);

    rerender(
      <>
        <SensitiveLine label="Sensitive image" shown onToggle={() => toggles++} controls="covered" locale="ja" />
        <div id="covered" />
      </>,
    );
    expect(screen.getByRole("button", { name: "非表示", description: "Sensitive image", expanded: true })).toBe(button);
  });
});

describe("a video or a GIF without a poster shows its first frame (#3830)", () => {
  const unposted: MediaItem = { ...video, id: "u", src: "" };
  const unstilled: MediaItem = { ...gif, id: "w", src: "", alt: "Gulls" };

  /** Whether `player` is a still: the first frame of `href`, loading only its metadata, never playing, never focused. */
  const stillOfFile = (player: HTMLVideoElement | undefined, href: string) => ({
    src: player?.getAttribute("src"),
    preload: player?.getAttribute("preload"),
    plays: ["controls", "autoplay", "loop", "tabindex", "poster"].filter((name) => player?.hasAttribute(name)),
    href,
  });
  const aStill = (href: string) => ({ src: `${href}#t=0.001`, preload: "metadata", plays: [], href });

  test("a still with a picture is its image, named by its description", () => {
    render(
      stillOf({ src: "https://m.example/v-poster.webp", alt: "Waves at dusk", video: "https://m.example/v.webm" }),
    );

    expect(screen.getByRole("img", { name: "Waves at dusk" }).getAttribute("src")).toBe(
      "https://m.example/v-poster.webp",
    );
    expect(players("video")).toEqual([]);
  });

  test("a still without a picture is the first frame of its video, muted, inline, never played nor focused", () => {
    render(stillOf({ src: "", alt: "Waves at dusk", video: "https://m.example/v.webm" }));

    const [player] = players("video");
    expect(stillOfFile(player, "https://m.example/v.webm")).toEqual(aStill("https://m.example/v.webm"));
    expect(["muted", "playsinline", "disablepictureinpicture"].map((name) => player?.hasAttribute(name))).toEqual([
      true,
      true,
      true,
    ]);
    expect(player?.getAttribute("aria-label")).toBe("Waves at dusk");
    expect(player?.hasAttribute("aria-hidden")).toBe(false);
    expect(screen.queryByRole("img")).toBeNull();
  });

  test("a still without a description is hidden from a screen reader, and a fragment of its own is kept", () => {
    render(stillOf({ src: "", alt: "", video: "https://m.example/v.webm#t=3" }));

    const [player] = players("video");
    expect(player?.getAttribute("src")).toBe("https://m.example/v.webm#t=3");
    expect(player?.getAttribute("aria-hidden")).toBe("true");
    expect(player?.hasAttribute("aria-label")).toBe(false);
  });

  test("in a post, the first frame is drawn under the play button, hidden from a screen reader, with Open video", () => {
    render(<MediaGrid items={[unposted, { ...unposted, id: "undescribed", alt: "" }]} onOpen={() => undefined} />);

    const stills = players("video");
    expect(stills.map((player) => stillOfFile(player, "https://m.example/v.webm"))).toEqual([
      aStill("https://m.example/v.webm"),
      aStill("https://m.example/v.webm"),
    ]);
    expect(stills.map((player) => player.getAttribute("aria-hidden"))).toEqual(["true", "true"]);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(screen.getByRole("button", { name: "Play video: Waves at dusk" })).not.toBeNull();
    expect(screen.getByRole("button", { name: "Play video" })).not.toBeNull();
    expect(screen.getAllByRole("button", { name: "Open video" })).toHaveLength(2);
    expect(screen.getAllByText("1:32")).toHaveLength(2);
  });

  test("a press on Play plays the video from its file, with no empty poster", async () => {
    const user = userEvent.setup();
    render(<MediaGrid items={[unposted]} onOpen={() => undefined} />);

    await user.click(screen.getByRole("button", { name: "Play video: Waves at dusk" }));

    const playing = players("video").filter((player) => player.hasAttribute("controls"));
    expect(playing.map((player) => player.getAttribute("src"))).toEqual(["https://m.example/v.webm"]);
    expect(playing[0]?.getAttribute("aria-label")).toBe("Waves at dusk");
    expect(playing[0]?.hasAttribute("poster")).toBe(false);
  });

  test("a GIF without a still loops from its file with no empty poster", () => {
    render(<MediaGrid items={[unstilled]} onOpen={() => undefined} />);

    const [player] = players("video");
    expect(player?.getAttribute("src")).toBe("https://m.example/g.mp4");
    expect(player?.hasAttribute("poster")).toBe(false);
    expect(screen.getByRole("button", { name: "Open GIF: Gulls" })).not.toBeNull();
  });

  test("as a quoted post's previews, a video's and a GIF's first frames are named by their kinds and descriptions", () => {
    render(<MediaGrid items={[unposted, unstilled]} size="preview" />);

    const stills = players("video");
    expect(stills.map((player) => player.getAttribute("aria-label"))).toEqual(["Video: Waves at dusk", "GIF: Gulls"]);
    expect(stills.map((player) => stillOfFile(player, player.getAttribute("src")?.split("#")[0] ?? ""))).toEqual([
      aStill("https://m.example/v.webm"),
      aStill("https://m.example/g.mp4"),
    ]);
    expect(screen.queryAllByRole("img")).toEqual([]);
  });

  test("sensitive and covered, only the blurhash is drawn: no video and no file asked for, until it is shown", async () => {
    const user = userEvent.setup();
    render(<MediaGrid items={[unposted, unstilled]} sensitive onOpen={() => undefined} />);

    expect(players("video")).toEqual([]);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(asked()).toEqual([]);

    await user.click(screen.getByRole("button", { name: "Show", expanded: false }));

    expect(players("video").map((player) => player.getAttribute("src"))).toEqual([
      "https://m.example/v.webm#t=0.001",
      "https://m.example/g.mp4",
    ]);
  });

  test("sensitive previews are covered too, with no video", () => {
    render(<MediaGrid items={[unposted, unstilled]} size="preview" sensitive />);

    expect(players("video")).toEqual([]);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(asked()).toEqual([]);
  });
});

describe("a quoted post's preview tiles are marked by their kind (#3840)", () => {
  const unposted: MediaItem = { ...video, id: "u", src: "" };
  const unstilled: MediaItem = { ...gif, id: "w", src: "" };

  /**
   * The marks of the document, in its order: what is drawn for the eye alone, each the outermost element hidden from
   * screen readers that holds a glyph (`glyph`) or words (the words). A blurhash's cover holds neither.
   */
  const marks = () =>
    Array.from(document.querySelectorAll("[aria-hidden='true']"))
      .filter((hidden) => hidden.parentElement?.closest("[aria-hidden='true']") == null)
      .flatMap((hidden) => {
        const words = hidden.textContent.trim();
        if (words !== "") return [words];
        return hidden.matches("svg") || hidden.querySelector("svg") !== null ? ["glyph"] : [];
      });

  /** The names of the tiles' pictures, an image's or a sound's by its role, a first frame's by its label. */
  const names = () => [
    ...screen.getAllByRole("img").map((still) => still.getAttribute("aria-label") ?? still.getAttribute("alt")),
    ...players("video").map((player) => player.getAttribute("aria-label")),
  ];

  test("an image's tile is its picture named by its description, with no mark", () => {
    render(<MediaGrid items={[picture]} size="preview" />);

    expect(screen.getByRole("img", { name: "A ridge at dawn" }).getAttribute("src")).toBe(picture.src);
    expect(marks()).toEqual([]);
  });

  test("each kind's tile carries its own mark: a video's a glyph, a GIF's the word GIF, a sound's and a file's a glyph", () => {
    const tiles: [MediaItem, string[]][] = [
      [video, ["glyph"]],
      [unposted, ["glyph"]],
      [gif, ["GIF"]],
      [unstilled, ["GIF"]],
      [sound, ["glyph"]],
      // A file's tile is unchanged: its glyph, as before.
      [file, ["glyph"]],
    ];
    const drawn = tiles.map(([item]) => {
      const { unmount } = render(<MediaGrid items={[item]} size="preview" />);
      const mark = marks();
      unmount();
      return [item.id, mark];
    });

    expect(drawn).toEqual(tiles.map(([item, mark]) => [item.id, mark]));
  });

  test("each kind's tile is named by its kind, then its description where it has one", () => {
    render(
      <MediaGrid
        items={[
          { ...video, alt: "" },
          { ...gif, alt: "Gulls" },
          { ...sound, alt: "" },
          { ...unposted, alt: "" },
          { ...unstilled, alt: "Gulls" },
        ]}
        size="preview"
      />,
    );

    expect(names()).toEqual(["Video", "GIF: Gulls", "Audio", "Video", "GIF: Gulls"]);
  });

  test("sensitive and covered, the tiles carry the same marks, and no picture is read", () => {
    render(<MediaGrid items={[picture, video, gif]} size="preview" sensitive />);

    expect(marks()).toEqual(["glyph", "GIF"]);
    expect(screen.queryAllByRole("img")).toEqual([]);
    expect(asked()).toEqual([]);
  });

  test("the marks add no button and no tab stop: the keyboard goes past the previews", async () => {
    const user = userEvent.setup();
    render(
      <>
        <Button>Before</Button>
        <MediaGrid items={[picture, video, unposted, gif, sound]} size="preview" />
        <Button>After</Button>
      </>,
    );

    expect(screen.getAllByRole("button").map((button) => button.textContent)).toEqual(["Before", "After"]);
    // Nothing else the keyboard reaches: no link, no field, no element put in the tab order.
    expect(
      document.querySelectorAll(
        "[tabindex]:not([tabindex='-1']):not(button), a[href], input, select, textarea, video[controls]",
      ),
    ).toHaveLength(0);
    await user.tab();
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "After" }));
  });

  test("the names read in the reader's locale", () => {
    inLocale(
      "ja",
      <MediaGrid
        items={[picture, video, { ...gif, alt: "" }, { ...sound, alt: "" }, { ...unstilled, alt: "Gulls" }]}
        size="preview"
      />,
    );

    expect(names()).toEqual(["A ridge at dawn", "動画: Waves at dusk", "GIF", "音声", "GIF: Gulls"]);
  });
});
