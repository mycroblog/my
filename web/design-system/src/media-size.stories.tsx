// SPDX-License-Identifier: AGPL-3.0-only

// How small a post's pictures are drawn, as a choice of the reader's kept on the device (#4213). Not built yet: three
// kinds of choice, in grays, for the decider's pick (`picture-size`), each with its sizes, today's the largest, and a
// home timeline drawn at each: posts with one picture (a landscape, a portrait, a panorama), two (a video and a
// portrait), three (one a GIF) and four of mixed proportions, some described (ALT), and two sensitive ones under their
// line, among posts without pictures, in the app's frame, so that each reads at the phone, tablet and PC widths of the
// toolbar's viewport. The size with no choice kept is the box as it is today, drawn by `MediaGrid` itself; the smaller
// sizes are drawn here. The choice over the timeline stands in for the row of the display settings and switches the
// timeline under it; a story starts on today's size, the option's next smaller one, or its smallest, and says so where
// the option has one smaller size alone. The words, en or ja by the toolbar's locale, are placeholders of the copy
// role's.
//
// - lower: Large, Medium, Small. The box's height steps down, to three quarters of today's, then to half. A picture
//   alone is drawn at that height and its own proportions, from the start, nothing cut away while it fits the column;
//   several share the box at the column's width, cut to fit: at Medium in today's grid, at Small side by side in one
//   row. A video's play disc is a third of the box's height, and today's at most.
// - tiles: Standard, Thumbnails. Thumbnails are small tiles in a row from the start, each a quarter of the column at
//   every width (about 82 px on a phone, 147 px on PC) and cut to 4:3; the text leads and a post is short.
// - beside: Standard, Beside the text. One small box at the end of the text's first lines, a third of the column and
//   10rem at most, the text beside it and then under it: the first picture, and how many more there are.

import { color } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { useLocale } from "react-aria-components";
import { Avatar } from "./avatar";
import { SegmentChoice } from "./choice";
import { ActionRow, Byline, Entry, Stamp } from "./entry";
import { IconButton } from "./icon-button";
import { Icon } from "./icons";
import { stringsIn, useReader } from "./locale";
import { MediaGrid, SensitiveLine, sensitiveLabel, type MediaItem } from "./media";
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
    oneSmaller: "This option has one smaller size: the timeline below is at it.",
    today: "as today",
    sizes: {
      large: "Large",
      medium: "Medium",
      small: "Small",
      standard: "Standard",
      thumbnails: "Thumbnails",
      beside: "Beside the text",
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
    oneSmaller: "この案の小さいサイズは 1 つだけです。下のタイムラインはそのサイズです。",
    today: "今と同じ",
    sizes: {
      large: "大",
      medium: "中",
      small: "小",
      standard: "標準",
      thumbnails: "サムネイル",
      beside: "本文の横",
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

/** A picture of a post: its drawing, its kind (an image unless said), and its description, if it has one. */
type Picture = { sketch: Sketch; kind?: "video" | "gif"; alt?: string };

type Post = {
  key: string;
  lang: "en" | "ja";
  name: string;
  handle: string;
  avatar?: string;
  hours: number;
  text: string;
  pictures?: readonly Picture[];
  /** Its pictures are covered until the reader shows them. */
  sensitive?: boolean;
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
    pictures: [{ sketch: photo, alt: "Frost on a ridge under a pale sky" }],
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
    pictures: [
      { sketch: clip, kind: "video" },
      { sketch: portrait, alt: "A loaf with a tall, split crust" },
    ],
    counts: [3, 5, 47],
  },
  {
    key: "nao",
    lang: "ja",
    name: "なお 🚃",
    handle: "@nao@rail.example",
    hours: 7,
    text: "始発で峠を越えてきました。",
    pictures: [{ sketch: frame }, { sketch: square, kind: "gif" }, { sketch: portrait, alt: "峠の駅の駅名標" }],
    counts: [0, 2, 16],
  },
  {
    key: "kenji",
    lang: "en",
    name: "Kenji",
    handle: `@kenji@${host}`,
    hours: 8,
    text: "The last two frames of tonight's finale, for those who have seen it.",
    pictures: [{ sketch: photo }, { sketch: portrait }],
    sensitive: true,
    counts: [5, 1, 11],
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
    text: "Four from the weekend market, and the map that got us there. The cheese stall by the east gate is back, the knife sharpener moved next to the bakery, and the flower seller takes cards now.",
    pictures: [
      { sketch: photo, alt: "Crates of apples under a striped awning" },
      { sketch: classic },
      { sketch: screenshot, alt: "A map of the market's stalls" },
      { sketch: frame },
    ],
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
 * How the pictures of a post are drawn: `today`, the box as it is, by `MediaGrid`; `lower`, the box at three quarters
 * of its height, in today's grid; `low`, at half, the pictures in one row; `tiles`, small tiles in a row; `beside`, one
 * small box at the end of the text.
 */
type Look = "today" | "lower" | "low" | "tiles" | "beside";

const gap = "var(--media-gap)";
const inset = "var(--media-badge-inset)";
const mark = "rounded-control bg-media-badge px-media-mark text-caption font-label text-on-media";

const itemsOf = (post: Post): MediaItem[] =>
  (post.pictures ?? []).map(({ sketch, kind, alt }, i) => ({
    id: `${post.key}-${String(i)}`,
    src: sketch.src,
    alt: alt ?? "",
    kind: kind === "video" ? "video" : kind === "gif" ? "gifv" : "image",
    width: sketch.width,
    height: sketch.height,
    blurhash: "IxHWWH%h01",
  }));

/**
 * A video's play disc in the middle of its picture: as on a picture of today's box; at a tile's size (`tile`); or as
 * wide as given (a CSS length), where the picture is lower than today's.
 */
type Disc = "full" | "tile" | { width: string };

function PlayDisc({ disc }: { disc: Disc }) {
  const look =
    disc === "tile"
      ? "rounded-full bg-media-badge p-media-mark text-caption text-on-media ring-1 ring-on-media/50"
      : disc === "full"
        ? "size-media-play rounded-full bg-media-badge text-on-media ring-1 ring-on-media/50"
        : "rounded-full bg-media-badge text-on-media ring-1 ring-on-media/50";
  const size = typeof disc === "object" ? { width: disc.width, aspectRatio: "1" } : {};
  return (
    <span aria-hidden="true" style={{ position: "absolute", inset: 0, display: "grid", placeItems: "center" }}>
      <span className={look} style={{ display: "grid", placeItems: "center", ...size }}>
        <Icon name="play" place={disc === "tile" ? "caption" : "action"} />
      </span>
    </span>
  );
}

/**
 * The marks of a picture along its lower edge, as today's box has them: ALT where it is described and GIF at the
 * start, and at the end how many more pictures it stands for (`more`).
 */
function Marks({ picture, more }: { picture: Picture; more: number }) {
  const { t } = stringsIn(useReader(undefined).lang);
  if (picture.alt === undefined && picture.kind !== "gif" && more === 0) return null;
  return (
    <span
      aria-hidden="true"
      style={{
        position: "absolute",
        insetInline: inset,
        insetBlockEnd: inset,
        display: "flex",
        alignItems: "flex-end",
        gap,
      }}
    >
      {picture.alt !== undefined && <span className={mark}>{t("media.alt")}</span>}
      {picture.kind === "gif" && <span className={mark}>{t("media.gif")}</span>}
      {more > 0 && (
        <span className={mark} style={{ marginInlineStart: "auto" }}>
          +{more}
        </span>
      )}
    </span>
  );
}

/**
 * One picture in its cell, cut to it where their proportions differ; `alone`, with corners of its own; `disc`, a
 * video's play disc; `more`, how many pictures of its post it stands for besides itself; `covered`, a sensitive
 * picture not yet shown: a blur of it, as its blurhash is, without its marks.
 */
function Cell({
  picture,
  alone = false,
  disc = "full",
  more = 0,
  covered = false,
  style,
}: {
  picture: Picture;
  alone?: boolean;
  disc?: Disc;
  more?: number;
  covered?: boolean;
  style?: CSSProperties;
}) {
  return (
    <div
      className={alone ? "rounded-control bg-surface-raised" : "bg-surface-raised"}
      style={{ position: "relative", overflow: "hidden", minWidth: 0, minHeight: 0, ...style }}
    >
      <img
        src={picture.sketch.src}
        alt={covered ? "" : (picture.alt ?? "")}
        className="object-cover"
        style={{
          display: "block",
          width: "100%",
          height: "100%",
          ...(covered ? { filter: "blur(1.5rem)", transform: "scale(1.5)" } : {}),
        }}
      />
      {!covered && picture.kind === "video" && <PlayDisc disc={disc} />}
      {!covered && <Marks picture={picture} more={more} />}
    </div>
  );
}

/**
 * The pictures of a post under the line of sensitive media, which shows and hides them, as today's box has it; those
 * of any other post as they are. It draws them covered or not.
 */
function Sensitive({ post, children }: { post: Post; children: (covered: boolean) => ReactNode }) {
  const { t } = stringsIn(useReader(undefined).lang);
  const [shown, setShown] = useState(false);
  if (post.sensitive !== true) return children(false);
  return (
    <div style={{ display: "grid", gap }}>
      <SensitiveLine
        label={sensitiveLabel(itemsOf(post), t)}
        shown={shown}
        onToggle={() => {
          setShown(!shown);
        }}
      />
      {children(!shown)}
    </div>
  );
}

/**
 * Today's box at a share of its height, three quarters, or half (`low`). A picture alone is drawn at that height and
 * its own proportions, from the start, and cut only where it would pass the column; several share the box at the
 * column's width: at three quarters in today's grid, at half in one row. A video's play disc is a third of the box's
 * height, and today's at most.
 */
function LoweredBox({ pictures, low, covered }: { pictures: readonly Picture[]; low: boolean; covered: boolean }) {
  const n = pictures.length;
  const [only] = pictures;
  const share = low ? "0.5" : "0.75";
  const height = `min(calc(100cqw * var(--media-ratio) * ${share}), calc(var(--media-max-height) * ${share}))`;
  const disc = { width: `min(var(--media-play), calc(${height} / 3))` };
  if (n === 1 && only !== undefined)
    return (
      <div style={{ containerType: "inline-size" }}>
        <Cell
          picture={only}
          alone
          disc={disc}
          covered={covered}
          style={{ height, aspectRatio: String(only.sketch.width / only.sketch.height), maxWidth: "100%" }}
        />
      </div>
    );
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
          height,
          gridTemplateColumns: `repeat(${String(columns)}, minmax(0, 1fr))`,
          gridTemplateRows: `repeat(${String(rows)}, minmax(0, 1fr))`,
        }}
      >
        {pictures.map((picture, i) => (
          <Cell
            key={i}
            picture={picture}
            disc={disc}
            covered={covered}
            {...(!low && n === 3 && i === 0 ? { style: { gridRow: "span 2" } } : {})}
          />
        ))}
      </div>
    </div>
  );
}

/** Small tiles in a row from the start, each a quarter of the column, whatever the width. */
function Tiles({ pictures, covered }: { pictures: readonly Picture[]; covered: boolean }) {
  return (
    <div style={{ containerType: "inline-size" }}>
      <div style={{ display: "flex", gap }}>
        {pictures.map((picture, i) => (
          <Cell
            key={i}
            picture={picture}
            alone
            disc="tile"
            covered={covered}
            style={{ flex: "none", width: `calc((100cqw - 3 * ${gap}) / 4)`, aspectRatio: "4 / 3" }}
          />
        ))}
      </div>
    </div>
  );
}

/**
 * The text of a post with its pictures as one small box at the end of its first lines, a third of the column and a
 * width at most: the first picture and how many more there are; the text runs beside the box, then under it.
 */
function Beside({
  post,
  pictures,
  covered,
}: {
  post: Post;
  pictures: readonly [Picture, ...Picture[]];
  covered: boolean;
}) {
  return (
    <div style={{ containerType: "inline-size" }}>
      <div style={{ display: "flow-root" }}>
        <Cell
          picture={pictures[0]}
          alone
          disc="tile"
          more={pictures.length - 1}
          covered={covered}
          style={{
            float: "inline-end",
            width: "min(10rem, 33cqw)",
            aspectRatio: "4 / 3",
            marginInlineStart: "0.75rem",
            marginBlockEnd: "0.25rem",
          }}
        />
        <p className="m-0">{post.text}</p>
      </div>
    </div>
  );
}

/** The text of a post and its pictures at a size; beside the text, the line of sensitive media stands over both. */
function Body({ post, look }: { post: Post; look: Look }) {
  const text = <p className="m-0">{post.text}</p>;
  const [first, ...rest] = post.pictures ?? [];
  if (first === undefined) return text;
  const pictures = [first, ...rest] as const;
  if (look === "today")
    return (
      <>
        {text}
        <MediaGrid items={itemsOf(post)} sensitive={post.sensitive ?? false} />
      </>
    );
  if (look === "beside")
    return (
      <Sensitive post={post}>{(covered) => <Beside post={post} pictures={pictures} covered={covered} />}</Sensitive>
    );
  return (
    <>
      {text}
      <Sensitive post={post}>
        {(covered) =>
          look === "tiles" ? (
            <Tiles pictures={pictures} covered={covered} />
          ) : (
            <LoweredBox pictures={pictures} low={look === "low"} covered={covered} />
          )
        }
      </Sensitive>
    </>
  );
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
            <Body post={post} look={look} />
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

/** Where a size stands under today's: the story that starts on it. */
type Slot = "today" | "smaller" | "smallest";
type SizeName = keyof Words["sizes"];
type Size = { name: SizeName; look: Look; slot: Slot };

const lower: readonly Size[] = [
  { name: "large", look: "today", slot: "today" },
  { name: "medium", look: "lower", slot: "smaller" },
  { name: "small", look: "low", slot: "smallest" },
];
const tiles: readonly Size[] = [
  { name: "standard", look: "today", slot: "today" },
  { name: "thumbnails", look: "tiles", slot: "smaller" },
];
const beside: readonly Size[] = [
  { name: "standard", look: "today", slot: "today" },
  { name: "beside", look: "beside", slot: "smaller" },
];

/**
 * The choice of an option, standing in for the row of the display settings, over the timeline at the chosen size: at
 * first the size of `slot`, or the option's one smaller size where it has no smallest, which the line under the choice
 * then says.
 */
function Timeline({ sizes, slot, w }: { sizes: readonly Size[]; slot: Slot; w: Words }) {
  const first = sizes.find((size) => size.slot === slot);
  const [chosen, setChosen] = useState<SizeName>(
    () => (first ?? sizes.find((size) => size.slot === "smaller"))?.name ?? "standard",
  );
  const look = sizes.find((size) => size.name === chosen)?.look ?? "today";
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
        about={first === undefined ? `${w.oneSmaller} ${w.about}` : w.about}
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
            lower: <Timeline key="lower" sizes={lower} slot={slot} w={w} />,
            tiles: <Timeline key="tiles" sizes={tiles} slot={slot} w={w} />,
            beside: <Timeline key="beside" sizes={beside} slot={slot} w={w} />,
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

/** The size with no choice kept, the box as it is today: Large of lower, Standard of tiles and of beside. */
export const Today: Story = { parameters: { pictureSize: "today" } };
/** The option's next smaller size: Medium of lower, Thumbnails of tiles, Beside the text of beside. */
export const Smaller: Story = { parameters: { pictureSize: "smaller" } };
/** The option's smallest size: Small of lower; tiles and beside have their one smaller size alone. */
export const Smallest: Story = { parameters: { pictureSize: "smallest" } };
