// SPDX-License-Identifier: AGPL-3.0-only

// The media of an entry: Default, driven by the Controls (how many pictures, their kinds, their size, and sensitive),
// and a story per state: one to four images, a video and a GIF with their marks, a video without a poster, a sound and
// a file, the previews of a quoted post, and sensitive media of each kind under its line, in a column of a post's
// width; the pictures as the small tiles a reader may choose on the device, in that column and in a phone's, and
// sensitive ones covered and shown; and how a picture, a tile and a covered one look at rest, hovered and pressed.

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { MediaGrid, type MediaItem } from "./media";
import { pictures, samplePortraitVideo, sampleVideo } from "./media.samples";
import type { PictureSize } from "./picture-size";
import { Preview, type PreviewState } from "./preview";

const rem = (px: number) => `${px / rootPx}rem`;

/** Each picture's blurhash, as the server would give it: its sky, its light and its ridges, top to bottom. */
const blurhashes = {
  dawn: "IuPrad~U8_",
  sea: "IxHWWH%h01",
  forest: "I#K2tg.80K",
  night: "IE68O8WBDz",
};

const image = (id: string, picture: keyof typeof pictures, alt: string): MediaItem => ({
  id,
  src: pictures[picture],
  alt,
  blurhash: blurhashes[picture],
});

const samples: MediaItem[] = [
  image("a", "dawn", "Low hills at dawn under a peach sky"),
  image("b", "sea", ""),
  image("c", "forest", "Green hills under a pale sky"),
  image("d", "night", "A night sky over dark hills"),
];
const video: MediaItem = {
  id: "v",
  src: pictures.night,
  alt: "Waves at dusk",
  kind: "video",
  duration: 92,
  blurhash: blurhashes.night,
};
/** A remote video whose server declared no poster: its first frame shows. */
const unposted: MediaItem = {
  id: "u",
  src: "",
  alt: "Dusk over dark hills",
  kind: "video",
  href: sampleVideo,
  duration: 1,
  blurhash: blurhashes.night,
};
const gif: MediaItem = { id: "g", src: pictures.forest, alt: "", kind: "gifv", blurhash: blurhashes.forest };
/** A GIF with a description, and a video over an hour long with one: the marks a small tile has least room for. */
const describedGif: MediaItem = { ...gif, id: "dg", alt: "Wind through green hills" };
const longVideo: MediaItem = { ...video, id: "lv", duration: 3723 };
const audio: MediaItem = {
  id: "s",
  src: "",
  alt: "Field recording: steady rain on a tin roof, with distant thunder",
  kind: "audio",
  duration: 194,
};
const file: MediaItem = { id: "f", src: "", alt: "", kind: "unknown", href: "https://files.example.org/slides.key" };

/** A column of a post's width, or of a post's on a phone (`narrow`). */
const Column = ({ narrow = false, children }: { narrow?: boolean; children: ReactNode }) => (
  <div style={{ maxWidth: rem(narrow ? 343 : 568), display: "grid", gap: rem(28) }}>{children}</div>
);

type Args = { count: number; kinds: "images" | "video" | "gif"; pictureSize: PictureSize; sensitive: boolean };

const itemsOf = ({ count, kinds }: Args) => {
  const first = kinds === "video" ? video : kinds === "gif" ? gif : samples[0];
  return [first, ...samples.slice(1)].filter((m) => m !== undefined).slice(0, count);
};

// Tagged `themes`: the check of every story shows it in dark too.
const meta = {
  title: "Media",
  tags: ["themes"],
  args: { count: 1, kinds: "images", pictureSize: "large", sensitive: false },
  argTypes: {
    count: { control: { type: "range", min: 1, max: 4 }, description: "How many pictures" },
    kinds: { control: "select", options: ["images", "video", "gif"], description: "What the first picture is" },
    pictureSize: {
      control: "inline-radio",
      options: ["large", "small"],
      description: "One box as wide as the post, or a small tile a picture (the reader's choice on the device)",
    },
    sensitive: { control: "boolean", description: "Covered until shown" },
  },
  render: (args) => (
    <Column>
      <MediaGrid
        key={JSON.stringify(args)}
        items={itemsOf(args)}
        pictureSize={args.pictureSize}
        sensitive={args.sensitive}
        onOpen={() => undefined}
      />
    </Column>
  ),
} satisfies Meta<Args>;
export default meta;

type Story = StoryObj<typeof meta>;

const fixed = { parameters: { controls: { disable: true } } };
const open = () => undefined;

export const Default: Story = {};
/** One, two, three and four images. */
export const Images: Story = {
  ...fixed,
  render: () => (
    <Column>
      {[1, 2, 3, 4].map((n) => (
        <MediaGrid key={n} items={samples.slice(0, n)} onOpen={open} />
      ))}
    </Column>
  ),
};
/** A video with its play disc, its length and its way to open whole; a GIF with its mark; and both beside an image. */
export const VideoAndGif: Story = {
  ...fixed,
  render: () => (
    <Column>
      <MediaGrid items={[video]} onOpen={open} />
      <MediaGrid items={[gif]} onOpen={open} />
      <MediaGrid items={[samples[0] ?? video, gif, video]} onOpen={open} />
    </Column>
  ),
};
/**
 * A video without a poster: its first frame under the play disc, alone and beside an image; as a quoted post's tile;
 * and sensitive, its blurhash with nothing of it loaded.
 */
export const VideoWithoutPoster: Story = {
  ...fixed,
  render: () => (
    <Column>
      <MediaGrid items={[unposted]} onOpen={open} />
      <MediaGrid items={[samples[0] ?? unposted, unposted]} onOpen={open} />
      <MediaGrid items={[unposted, samples[1] ?? unposted]} size="preview" />
      <MediaGrid items={[unposted]} sensitive onOpen={open} />
    </Column>
  ),
};
/** A video taller than wide: its still fills the box, and once it plays, the whole of it shows. */
export const PortraitVideo: Story = {
  ...fixed,
  render: () => (
    <Column>
      <MediaGrid items={[{ ...unposted, id: "tall", href: samplePortraitVideo }]} onOpen={open} />
    </Column>
  ),
};
/** A sound and a file of a kind the client cannot show. */
export const AudioAndFile: Story = {
  ...fixed,
  render: () => (
    <Column>
      <MediaGrid items={[audio, file]} />
    </Column>
  ),
};
/**
 * A quoted post's media: small tiles, each marked by its kind (an image, a video with a poster and one with its first
 * frame, a GIF and a sound); sensitive ones blurred.
 */
export const Previews: Story = {
  ...fixed,
  render: () => (
    <Column>
      <MediaGrid items={[samples[0] ?? video, video, unposted, gif, audio]} size="preview" />
      <MediaGrid items={[samples[0] ?? video, video, gif]} size="preview" sensitive />
    </Column>
  ),
};
/**
 * Sensitive media under its line, named by kind and count: one image, two, a video, a sound (folded), and several
 * kinds.
 */
export const Sensitive: Story = {
  ...fixed,
  render: () => (
    <Column>
      <MediaGrid items={samples.slice(0, 1)} sensitive onOpen={open} />
      <MediaGrid items={samples.slice(0, 2)} sensitive onOpen={open} />
      <MediaGrid items={[video]} sensitive onOpen={open} />
      <MediaGrid items={[audio]} sensitive />
      <MediaGrid items={[samples[0] ?? video, gif, audio]} sensitive onOpen={open} />
    </Column>
  ),
};

/** The small tiles' posts: one to four images; a video, a GIF and an image; the marks at their fullest; a sound under. */
const smallPosts: readonly (readonly MediaItem[])[] = [
  ...[1, 2, 3, 4].map((n) => samples.slice(0, n)),
  [video, gif, ...samples.slice(0, 1)],
  [longVideo, describedGif, unposted, ...samples.slice(2, 3)],
  [...samples.slice(0, 2), audio],
];

/**
 * The pictures as small tiles, the size a reader may choose on the device: one to four images, each tile a quarter of
 * the column whatever their number; a video with its play disc and its length and a GIF with its mark beside an image;
 * a long video and a GIF with descriptions, and a video without a poster; and a sound, which stays a row under them.
 */
export const Small: Story = {
  ...fixed,
  render: () => (
    <Column>
      {smallPosts.map((items, i) => (
        <MediaGrid key={i} items={items} pictureSize="small" onOpen={open} />
      ))}
    </Column>
  ),
};
/** The small tiles in a phone's column: a tile with a kind's mark (GIF, a length) leaves ALT out; an image keeps it. */
export const SmallNarrow: Story = {
  ...fixed,
  render: () => (
    <Column narrow>
      {smallPosts.map((items, i) => (
        <MediaGrid key={i} items={items} pictureSize="small" onOpen={open} />
      ))}
    </Column>
  ),
};
/**
 * Sensitive small tiles: each keeps its size and place under its blurhash, with no mark and no play disc, and Show
 * follows the line's words; then shown, under Hide; and a sound alone, whose line keeps Show at its end.
 */
export const SmallSensitive: Story = {
  ...fixed,
  render: () => (
    <Column>
      <MediaGrid items={samples.slice(0, 2)} pictureSize="small" sensitive onOpen={open} />
      <MediaGrid items={[video, gif, ...samples.slice(0, 1)]} pictureSize="small" sensitive onOpen={open} />
      <MediaGrid
        items={[video, gif, ...samples.slice(0, 1)]}
        pictureSize="small"
        sensitive
        defaultShown
        onOpen={open}
      />
      <MediaGrid items={[audio]} pictureSize="small" sensitive />
    </Column>
  ),
};

const pictureSteps = [
  { label: "At rest", state: undefined },
  { label: "Hovered", state: "hover" },
  { label: "Pressed", state: "pressed" },
] as const satisfies readonly { label: string; state: PreviewState | undefined }[];

/**
 * Pictures at rest, hovered and pressed, a column each, three across where they fit: an image that opens, small tiles
 * that open, and apart from them, sensitive media under its line, in the box and as tiles.
 */
function PictureSteps() {
  return (
    <div style={{ display: "grid", gap: rem(28), gridTemplateColumns: `repeat(auto-fit, minmax(${rem(240)}, 1fr))` }}>
      {pictureSteps.map(({ label, state }) => (
        <Preview key={label} state={state}>
          <div style={{ display: "grid", gap: rem(28), alignContent: "start" }}>
            <div style={{ display: "grid", gap: rem(4) }}>
              <p className="m-0 text-caption font-label text-text">{label}</p>
              <MediaGrid items={samples.slice(0, 1)} onOpen={open} />
              <MediaGrid items={[...samples.slice(1, 2), video]} pictureSize="small" onOpen={open} />
            </div>
            <MediaGrid items={samples.slice(2, 3)} sensitive onOpen={open} />
            <MediaGrid items={samples.slice(2, 4)} pictureSize="small" sensitive onOpen={open} />
          </div>
        </Preview>
      ))}
    </div>
  );
}

/**
 * How a picture answers a hover and a press, in the box and as a small tile: the press tokens' shade over it, 10% and
 * 20%; it does not move.
 */
export const PicturePress: Story = { ...fixed, render: () => <PictureSteps /> };
