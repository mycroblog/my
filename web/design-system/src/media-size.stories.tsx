// SPDX-License-Identifier: AGPL-3.0-only

// How large a post's pictures are drawn, as a choice of the reader's kept on the device (#4213). Not built yet: three
// kinds of choice, in grays, for the decider's pick (`picture-size`), each with its sizes and a home timeline drawn at
// each: posts with one picture (a landscape, a portrait, a panorama), two (a video and a portrait), three and four of
// mixed proportions, among posts without pictures, in the app's frame, so that each reads at the phone, tablet and PC
// widths of the toolbar's viewport. The size with no choice kept is the box as it is today, drawn by `MediaGrid`
// itself; the other sizes are drawn here. The choice over the timeline stands in for the row of the display settings
// and switches the timeline under it; a story starts on the option's smaller size, today's, or its larger one, and
// says so where the option has none. The words, en or ja by the toolbar's locale, are placeholders of the copy role's.
//
// - steps: Small, Medium, Large. One box at the column's width, cut to fit as today; its height steps. Small is half
//   of today's (32:9 up to 10rem), its pictures side by side in one row; Large is 4:3 up to 30rem, in today's grid.
// - tiles: Thumbnails, Standard. Thumbnails are small tiles in a row from the start, as a quoted post's previews are
//   (6rem by 4.5rem, four to a phone's row), each cut to its tile; the text leads and a post is short.
// - whole: Cropped, Whole. Whole draws each picture at its own proportions, nothing cut away: one alone, or several
//   in rows of two at one height (three: one, then two), the rows of one width; a post's pictures are up to 30rem tall
//   together, and narrower than the column where they would be taller.

import { color } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, useState, type CSSProperties } from "react";
import { useLocale } from "react-aria-components";
import { Avatar } from "./avatar";
import { SegmentChoice } from "./choice";
import { ActionRow, Byline, Entry, Stamp } from "./entry";
import { IconButton } from "./icon-button";
import { Icon } from "./icons";
import { MediaGrid, type MediaItem } from "./media";
import { sketches, type Sketch } from "./media-size.samples";
import { ago, images } from "./samples";
import {
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameHeading,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  NavItem,
  NavList,
  SectionLine,
  SectionList,
} from "./shell";

const host = "my.example";
const noop = () => undefined;

const words = {
  en: {
    navigation: "Navigation",
    home: "Home",
    local: "Local",
    notifications: "Notifications",
    search: "Search",
    newPost: "New post",
    around: "Server activity",
    announcements: "Announcements",
    announcement: "Welcome to my.example: read the server rules",
    announcementAge: "2d ago",
    setting: "Picture size",
    about: "Stands in the display settings, not in a timeline. Here it switches the timeline below.",
    noSmaller: "This option has no smaller size: the timeline below is as today.",
    noLarger: "This option has no larger size: the timeline below is as today.",
    today: "as today",
    sizes: {
      small: "Small",
      medium: "Medium",
      large: "Large",
      thumbnails: "Thumbnails",
      standard: "Standard",
      cropped: "Cropped",
      whole: "Whole",
    },
    public: "Public",
    reply: "Reply",
    boost: "Boost",
    favourite: "Favourite",
    bookmark: "Bookmark",
    more: "More",
  },
  ja: {
    navigation: "ナビゲーション",
    home: "ホーム",
    local: "ローカル",
    notifications: "通知",
    search: "検索",
    newPost: "新しい投稿",
    around: "サーバーの動き",
    announcements: "お知らせ",
    announcement: "my.example へようこそ: サーバーのルールをお読みください",
    announcementAge: "2日前",
    setting: "画像の大きさ",
    about: "実際には表示の設定に置きます。ここでは下のタイムラインを切り替えます。",
    noSmaller: "この案には小さいサイズがありません。下のタイムラインは今と同じです。",
    noLarger: "この案には大きいサイズがありません。下のタイムラインは今と同じです。",
    today: "今と同じ",
    sizes: {
      small: "小",
      medium: "中",
      large: "大",
      thumbnails: "サムネイル",
      standard: "標準",
      cropped: "切り抜き",
      whole: "全体",
    },
    public: "公開",
    reply: "返信",
    boost: "ブースト",
    favourite: "お気に入り",
    bookmark: "ブックマーク",
    more: "その他",
  },
};

type Words = (typeof words)["en"];

const useWords = (): Words => (new Intl.Locale(useLocale().locale).language === "ja" ? words.ja : words.en);

// --- The timeline's posts -------------------------------------------------------------------------------------------

type Picture = { sketch: Sketch; video?: boolean };

type Post = {
  key: string;
  lang: "en" | "ja";
  name: string;
  handle: string;
  avatar?: string;
  hours: number;
  text: string;
  pictures?: readonly Picture[];
  counts: readonly [number, number, number];
};

const { photo, portrait, panorama, screenshot, frame, clip, square, classic } = sketches;

const posts: readonly Post[] = [
  {
    key: "mika",
    lang: "en",
    name: "Mika",
    handle: `@mika@${host}`,
    avatar: images.dusk,
    hours: 1,
    text: "Took the long way home along the bay tonight. No camera, for once.",
    counts: [2, 0, 9],
  },
  {
    key: "ren",
    lang: "en",
    name: "Ren",
    handle: `@ren@${host}`,
    avatar: images.snow,
    hours: 2,
    text: "First frost on the ridge this morning.",
    pictures: [{ sketch: photo }],
    counts: [4, 12, 38],
  },
  {
    key: "hana",
    lang: "ja",
    name: "山田 はな",
    handle: `@hana@${host}`,
    hours: 3,
    text: "駅前の喫茶店、季節のタルトが始まりました。",
    pictures: [{ sketch: portrait }],
    counts: [1, 3, 21],
  },
  {
    key: "sora",
    lang: "ja",
    name: "そら",
    handle: "@sora@tokyo.example",
    avatar: images.logo,
    hours: 4,
    text: "来週の交流会は 19 時から。ボイスルームも同じ時間に開けます。質問があればこの投稿に返信してください。",
    counts: [6, 8, 14],
  },
  {
    key: "aki",
    lang: "en",
    name: "Aki",
    handle: "@aki@bread.example",
    hours: 5,
    text: "The oven spring, in twenty seconds, and the loaf it gave.",
    pictures: [{ sketch: clip, video: true }, { sketch: portrait }],
    counts: [3, 5, 47],
  },
  {
    key: "nao",
    lang: "ja",
    name: "なお 🚃",
    handle: "@nao@rail.example",
    hours: 7,
    text: "始発で峠を越えてきました。",
    pictures: [{ sketch: frame }, { sketch: square }, { sketch: portrait }],
    counts: [0, 2, 16],
  },
  {
    key: "lena",
    lang: "en",
    name: "Lena Novak",
    handle: "@lena@toot.example.eu",
    avatar: images.dusk,
    hours: 9,
    text: "A quiet week on the server: two new accounts, no reports, and the backups ran on time. The release notes for the next version are in the announcements, and the maintenance window is on Sunday morning.",
    counts: [1, 0, 5],
  },
  {
    key: "ravi",
    lang: "en",
    name: "Ravi",
    handle: "@ravi@fedi.example.net",
    avatar: images.snow,
    hours: 12,
    text: "Four from the weekend market, and the map that got us there.",
    pictures: [{ sketch: photo }, { sketch: classic }, { sketch: screenshot }, { sketch: frame }],
    counts: [7, 19, 82],
  },
  {
    key: "takuya",
    lang: "ja",
    name: "たくや",
    handle: "@takuya@example.jp",
    hours: 20,
    text: "展望台から、湾の端から端まで。",
    pictures: [{ sketch: panorama }],
    counts: [2, 6, 33],
  },
];

// --- The pictures of a post at a size ---------------------------------------------------------------------------------

/**
 * How the pictures of a post are drawn: `today`, the box as it is, by `MediaGrid`; `low`, the box at half its height,
 * the pictures in one row; `tall`, the box at 4:3 up to 30rem, in today's grid; `tiles`, small tiles in a row; `whole`,
 * each picture at its own proportions.
 */
type Look = "today" | "low" | "tall" | "tiles" | "whole";

const gap = "var(--media-gap)";

const ratioOf = ({ sketch }: Picture) => sketch.width / sketch.height;

const itemsOf = (post: Post): MediaItem[] =>
  (post.pictures ?? []).map(({ sketch, video }, i) => ({
    id: `${post.key}-${String(i)}`,
    src: sketch.src,
    alt: "",
    kind: video ? "video" : "image",
    width: sketch.width,
    height: sketch.height,
  }));

/** A video's play disc in the middle of its picture: as on a picture of today's box, or at a tile's size. */
function PlayDisc({ small }: { small: boolean }) {
  const disc = small
    ? "rounded-full bg-media-badge p-media-mark text-caption text-on-media ring-1 ring-on-media/50"
    : "size-media-play rounded-full bg-media-badge text-on-media ring-1 ring-on-media/50";
  return (
    <span aria-hidden="true" style={{ position: "absolute", inset: 0, display: "grid", placeItems: "center" }}>
      <span className={disc} style={{ display: "grid", placeItems: "center" }}>
        <Icon name="play" place={small ? "caption" : "action"} />
      </span>
    </span>
  );
}

/** One picture in its cell, cut to it where their proportions differ; `alone`, with corners of its own. */
function Cell({
  picture,
  alone = false,
  small = false,
  style,
}: {
  picture: Picture;
  alone?: boolean;
  small?: boolean;
  style?: CSSProperties;
}) {
  return (
    <div
      className={alone ? "rounded-control bg-surface-raised" : "bg-surface-raised"}
      style={{ position: "relative", overflow: "hidden", minWidth: 0, minHeight: 0, ...style }}
    >
      <img
        src={picture.sketch.src}
        alt=""
        className="object-cover"
        style={{ display: "block", width: "100%", height: "100%" }}
      />
      {picture.video && <PlayDisc small={small} />}
    </div>
  );
}

/** Today's box at another height: `low`, half of today's with the pictures in one row; `tall`, 4:3 in today's grid. */
function SteppedBox({ pictures, low }: { pictures: readonly Picture[]; low: boolean }) {
  const n = pictures.length;
  const columns = low ? n : Math.min(n, 2);
  const rows = low || n < 3 ? 1 : 2;
  return (
    <div style={{ containerType: "inline-size" }}>
      <div
        className="rounded-control"
        style={{
          display: "grid",
          gap,
          overflow: "hidden",
          height: low ? "min(calc(100cqw * 9 / 32), 10rem)" : "min(calc(100cqw * 3 / 4), 30rem)",
          gridTemplateColumns: `repeat(${String(columns)}, minmax(0, 1fr))`,
          gridTemplateRows: `repeat(${String(rows)}, minmax(0, 1fr))`,
        }}
      >
        {pictures.map((picture, i) => (
          <Cell key={i} picture={picture} {...(!low && n === 3 && i === 0 ? { style: { gridRow: "span 2" } } : {})} />
        ))}
      </div>
    </div>
  );
}

/** Small tiles in a row from the start, a quoted post's tile at most, four to the row of a phone. */
function Tiles({ pictures }: { pictures: readonly Picture[] }) {
  return (
    <div style={{ containerType: "inline-size" }}>
      <div style={{ display: "flex", gap }}>
        {pictures.map((picture, i) => (
          <Cell
            key={i}
            picture={picture}
            alone
            small
            style={{
              flex: "none",
              width: `min(var(--media-preview-width), calc((100cqw - 3 * ${gap}) / 4))`,
              aspectRatio: "4 / 3",
            }}
          />
        ))}
      </div>
    </div>
  );
}

/** The most the pictures of a post may be tall together, drawn whole, in rem. */
const wholeHeight = 30;

/**
 * Each picture at its own proportions: rows of two at most (three: one, then two), the pictures of a row at one
 * height; the rows are of one width, the column's, or less where the pictures together would pass their height.
 */
function Whole({ pictures }: { pictures: readonly Picture[] }) {
  const rows = pictures.length > 2 ? [pictures.slice(0, -2), pictures.slice(-2)] : [pictures];
  // A row is as tall as its width over the sum of its pictures' proportions: the rows' height per unit of width.
  const tall = rows.reduce((sum, row) => sum + 1 / row.reduce((wide, p) => wide + ratioOf(p), 0), 0);
  const most = `calc((${String(wholeHeight)}rem - ${String(rows.length - 1)} * ${gap}) / ${String(tall)})`;
  return (
    <div style={{ display: "grid", gap, maxWidth: most }}>
      {rows.map((row, r) => (
        <div key={r} style={{ display: "flex", alignItems: "flex-start", gap }}>
          {row.map((picture, i) => (
            <Cell
              key={i}
              picture={picture}
              alone
              // A share of the row by its proportions; as a whole number, since shares under one leave room unused.
              style={{
                flex: `${String(Math.round(ratioOf(picture) * 1000))} 1 0%`,
                aspectRatio: String(ratioOf(picture)),
              }}
            />
          ))}
        </div>
      ))}
    </div>
  );
}

function Pictures({ post, look }: { post: Post; look: Look }) {
  const pictures = post.pictures ?? [];
  if (pictures.length === 0) return null;
  if (look === "today") return <MediaGrid items={itemsOf(post)} />;
  if (look === "tiles") return <Tiles pictures={pictures} />;
  if (look === "whole") return <Whole pictures={pictures} />;
  return <SteppedBox pictures={pictures} low={look === "low"} />;
}

function Feed({ look, w }: { look: Look; w: Words }) {
  return (
    <div className="grid gap-feed">
      {posts.map((post) => {
        const name = `picture-size-${post.key}`;
        return (
          <Entry key={post.key} lang={post.lang} labelledBy={name}>
            <Byline
              avatar={<Avatar name={post.name} src={post.avatar} size="post" decorative />}
              name={post.name}
              nameId={name}
              handle={post.handle}
              end={<Stamp glyph={{ icon: "public", label: w.public }} date={ago(post.hours * 3_600_000)} />}
            />
            <p className="m-0">{post.text}</p>
            <Pictures post={post} look={look} />
            <ActionRow end={<IconButton icon="more" label={w.more} />}>
              <IconButton icon="reply" label={w.reply} count={post.counts[0]} />
              <IconButton icon="boost" label={w.boost} count={post.counts[1]} />
              <IconButton icon="favourite" label={w.favourite} count={post.counts[2]} />
              <IconButton icon="bookmark" label={w.bookmark} />
            </ActionRow>
          </Entry>
        );
      })}
    </div>
  );
}

// --- The options: the sizes of each, and the timeline at the chosen one ---------------------------------------------

/** Where a size stands against today's: the story that starts on it. */
type Slot = "smaller" | "today" | "larger";
type SizeName = keyof Words["sizes"];
type Size = { name: SizeName; look: Look; slot: Slot };

const steps: readonly Size[] = [
  { name: "small", look: "low", slot: "smaller" },
  { name: "medium", look: "today", slot: "today" },
  { name: "large", look: "tall", slot: "larger" },
];
const tiles: readonly Size[] = [
  { name: "thumbnails", look: "tiles", slot: "smaller" },
  { name: "standard", look: "today", slot: "today" },
];
const whole: readonly Size[] = [
  { name: "cropped", look: "today", slot: "today" },
  { name: "whole", look: "whole", slot: "larger" },
];

/**
 * The choice of an option, standing in for the row of the display settings, over the timeline at the chosen size: at
 * first the size of `slot`, or today's where the option has none, which the line under the choice then says.
 */
function Timeline({ sizes, slot, w }: { sizes: readonly Size[]; slot: Slot; w: Words }) {
  const first = sizes.find((size) => size.slot === slot);
  const [chosen, setChosen] = useState<SizeName>(
    () => (first ?? sizes.find((size) => size.slot === "today"))?.name ?? "medium",
  );
  const look = sizes.find((size) => size.name === chosen)?.look ?? "today";
  const missing = first === undefined ? (slot === "smaller" ? w.noSmaller : w.noLarger) : undefined;
  return (
    <div style={{ display: "grid", gap: "1.5rem" }}>
      <SegmentChoice
        label={w.setting}
        shown
        options={sizes.map((size) => ({
          value: size.name,
          label: w.sizes[size.name],
          note: size.slot === "today" ? w.today : undefined,
        }))}
        value={chosen}
        onChange={setChosen}
        about={missing === undefined ? w.about : `${missing} ${w.about}`}
      />
      <Feed look={look} w={w} />
    </div>
  );
}

// --- The app's frame, with sample places ----------------------------------------------------------------------------

// A stand-in for the brand's wordmark, in the text's color of a scheme.
const wordmark = (fill: string) =>
  `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 44 24" width="44" height="24"><text x="2" y="19" font-family="system-ui, sans-serif" font-size="21" font-style="italic" font-weight="800" fill="${fill}">my</text></svg>`)}`;

function PlaceItems({ w }: { w: Words }) {
  const places = [
    { href: "/", icon: "home", label: w.home },
    { href: "/local", icon: "local", label: w.local },
    { href: "/notifications", icon: "notifications", label: w.notifications },
    { href: "/search", icon: "search", label: w.search },
  ] as const;
  return (
    <NavList>
      {places.map((p) => (
        <NavItem key={p.href} href={p.href} icon={p.icon} label={p.label} current={p.href === "/"} />
      ))}
    </NavList>
  );
}

/** Grays only while the sizes are settled: the whole page. */
function useGrays() {
  useEffect(() => {
    const root = document.documentElement;
    const before = root.style.filter;
    root.style.filter = "grayscale(1)";
    return () => {
      root.style.filter = before;
    };
  }, []);
}

function Home({ slot }: { slot: Slot }) {
  useGrays();
  const w = useWords();
  return (
    <Frame>
      <FrameSide label={w.navigation}>
        <FrameMark href="/" label={host} light={wordmark(color.text.light)} dark={wordmark(color.text.dark)} />
        <FrameAction icon="compose" label={w.newPost} onPress={noop} />
        <PlaceItems w={w} />
      </FrameSide>
      <FrameMain>
        <FrameHeading>{w.home}</FrameHeading>
        <Options
          id="picture-size"
          variants={{
            steps: <Timeline key="steps" sizes={steps} slot={slot} w={w} />,
            tiles: <Timeline key="tiles" sizes={tiles} slot={slot} w={w} />,
            whole: <Timeline key="whole" sizes={whole} slot={slot} w={w} />,
          }}
        />
      </FrameMain>
      <FrameAside label={w.around}>
        <FrameSection id="around-announcements" icon="announcements" href="/announcements" heading={w.announcements}>
          <SectionList>
            <SectionLine href="/announcements/1" title={w.announcement} caption={w.announcementAge} />
          </SectionList>
        </FrameSection>
      </FrameAside>
      <FrameDock label={w.navigation} tabs={<PlaceItems w={w} />} />
    </Frame>
  );
}

const slotOf = (parameters: StoryContext["parameters"]): Slot =>
  (parameters as { pictureSize?: Slot }).pictureSize ?? "today";

const meta = {
  title: "Media size",
  parameters: { layout: "fullscreen" },
  render: (_, { parameters }) => <Home slot={slotOf(parameters)} />,
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The size with no choice kept, the box as it is today: Medium of steps, Standard of tiles, Cropped of whole. */
export const Today: Story = { parameters: { pictureSize: "today" } };
/** The option's smaller size: Small of steps, Thumbnails of tiles; whole has none. */
export const Smaller: Story = { parameters: { pictureSize: "smaller" } };
/** The option's larger size: Large of steps, Whole of whole; tiles has none. */
export const Larger: Story = { parameters: { pictureSize: "larger" } };
