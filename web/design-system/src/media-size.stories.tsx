// SPDX-License-Identifier: AGPL-3.0-only

// The two sizes a reader chooses between for a post's pictures, kept on the device (#4213), each as a home timeline in
// the app's frame, so that it reads at the phone, tablet and PC widths of the toolbar's viewport: posts with one
// picture (a landscape, a portrait, a panorama), two (a video with its length and a portrait), three (one a GIF) and
// four of mixed proportions (one a long video), some described (ALT), and two sensitive ones under their line, among
// posts without pictures. Standard, the size with no choice kept, is the box as it is, drawn by `MediaGrid`.
// Thumbnails is not built yet: it is drawn here, as what to build.
//
// Thumbnails:
// - Each picture is a tile, in one row from the start of the text, in the post's order; a post has four pictures at
//   most, so the row never wraps.
// - A tile is a quarter of the column less the row's three gaps, at every width, and 4:3: the same tile whether the
//   post has one picture or four. Its picture fills it, cut to it around its middle. The gap is the box's
//   (`--media-gap`), and each tile has the corners of a control.
// - The marks sit along a tile's lower edge, as far from it as in the box (`--media-badge-inset`): ALT and GIF from
//   the start, a video's length at the end. Where the column is under 28rem (a tile under about 7rem), a tile with a
//   kind's mark (GIF, a video's length) drops ALT; an image keeps it at every width.
// - A video's play disc, at the size of a quoted post's tile, is in the middle of the room the marks' row leaves
//   above it, and in the tile's middle where the tile has no mark: the disc and the marks never overlap.
// - Sensitive pictures keep their tiles, each its blurhash alone, with no mark and no disc, under the line that names
//   them; Show follows the line's words directly, so that it stays by the tiles, which end short of the column.

import { color } from "@my/design-tokens";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useId, useState } from "react";
import { useLocale } from "react-aria-components";
import { Avatar } from "./avatar";
import { Button } from "./button";
import { ActionRow, Byline, Entry, Stamp } from "./entry";
import { IconButton } from "./icon-button";
import { Icon } from "./icons";
import { Box, Row } from "./layout";
import { stringsIn, useReader } from "./locale";
import { MediaGrid, playTime, sensitiveLabel, type MediaItem } from "./media";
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

/**
 * A picture of a post: its drawing, its kind (an image unless said), a video's length in seconds, and its
 * description, if it has one.
 */
type Picture = { sketch: Sketch; kind?: "video" | "gif"; duration?: number; alt?: string };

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
      { sketch: clip, kind: "video", duration: 20, alt: "Dough rising behind an oven's glass" },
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
    pictures: [
      { sketch: frame },
      { sketch: square, kind: "gif", alt: "車窓を流れる杉林" },
      { sketch: portrait, alt: "峠の駅の駅名標" },
    ],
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
      { sketch: clip, kind: "video", duration: 3723 },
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

/** The size of a post's pictures: `standard`, the box as it is; `thumbnails`, small tiles in a row. */
type Size = "standard" | "thumbnails";

const gap = "var(--media-gap)";
const inset = "var(--media-badge-inset)";
const mark = "rounded-control bg-media-badge px-media-mark text-caption font-label text-on-media";

/** A tile: a quarter of the column less the row's three gaps, and 4:3. */
const tile = { flex: "none", width: `calc((100cqw - 3 * ${gap}) / 4)`, aspectRatio: "4 / 3" };

const itemsOf = (post: Post): MediaItem[] =>
  (post.pictures ?? []).map(({ sketch, kind, duration, alt }, i) => ({
    id: `${post.key}-${String(i)}`,
    src: sketch.src,
    alt: alt ?? "",
    kind: kind === "video" ? "video" : kind === "gif" ? "gifv" : "image",
    duration,
    width: sketch.width,
    height: sketch.height,
    blurhash: "IxHWWH%h01",
  }));

/**
 * One picture as a tile, cut to it around its middle. Along the lower edge, ALT where it is described and GIF from the
 * start, a video's length at the end; in a column under 28rem a tile with a kind's mark drops ALT. A video has its
 * play disc, at the size of a quoted post's tile, in the middle of the room above the marks' row. `covered`, a
 * sensitive picture not yet shown: a blur of it, as its blurhash is, with no disc and no mark.
 */
function Tile({ picture, covered }: { picture: Picture; covered: boolean }) {
  const { t } = stringsIn(useReader(undefined).lang);
  const { kind, duration, alt } = picture;
  const kindMarked = kind === "gif" || duration !== undefined;
  return (
    <div className="rounded-control bg-surface-raised" style={{ position: "relative", overflow: "hidden", ...tile }}>
      <img
        src={picture.sketch.src}
        alt={covered ? "" : (alt ?? "")}
        className="object-cover"
        style={{
          display: "block",
          width: "100%",
          height: "100%",
          ...(covered ? { filter: "blur(1.5rem)", transform: "scale(1.5)" } : {}),
        }}
      />
      {!covered && (
        <span aria-hidden="true" style={{ position: "absolute", inset: 0, display: "flex", flexDirection: "column" }}>
          <span style={{ flex: "1 1 0", minHeight: 0, display: "grid", placeItems: "center" }}>
            {kind === "video" && (
              <span
                className="rounded-full bg-media-badge p-media-mark text-caption text-on-media ring-1 ring-on-media/50"
                style={{ display: "grid", placeItems: "center" }}
              >
                <Icon name="play" place="caption" />
              </span>
            )}
          </span>
          {(alt !== undefined || kindMarked) && (
            <span style={{ display: "flex", alignItems: "flex-end", gap, marginInline: inset, marginBlockEnd: inset }}>
              {alt !== undefined && (
                <span className={kindMarked ? `${mark} @max-[28rem]:hidden` : mark}>{t("media.alt")}</span>
              )}
              {kind === "gif" && <span className={mark}>{t("media.gif")}</span>}
              {duration !== undefined && (
                <span className={`${mark} tabular-nums`} style={{ marginInlineStart: "auto" }}>
                  {playTime(duration)}
                </span>
              )}
            </span>
          )}
        </span>
      )}
    </div>
  );
}

/**
 * The pictures of a post as tiles in one row from the start. Sensitive ones stand under the line that names them, as
 * the box's does, but for Show, which follows the line's words directly: the tiles end short of the column, and Show
 * stays by them. The line's button shows and hides them.
 */
function Tiles({ post, pictures }: { post: Post; pictures: readonly Picture[] }) {
  const { lang } = useReader(undefined);
  const { t } = stringsIn(lang);
  const [shown, setShown] = useState(false);
  const label = useId();
  const sensitive = post.sensitive === true;
  const row = (
    <div style={{ containerType: "inline-size" }}>
      <div style={{ display: "flex", gap }}>
        {pictures.map((picture, i) => (
          <Tile key={i} picture={picture} covered={sensitive && !shown} />
        ))}
      </div>
    </div>
  );
  if (!sensitive) return row;
  return (
    <div style={{ display: "grid", gap }}>
      <Row align="start" gap="entry-caption" className="font-sans text-caption text-muted-text">
        <Row as="span" rigid align="center" className="h-control-timeline">
          <Icon name="hidden" place="caption" />
        </Row>
        <Box as="span" id={label} className="py-media-line">
          {sensitiveLabel(itemsOf(post), t)}
        </Box>
        <Button
          kind="quiet"
          size="timeline"
          aria-expanded={shown}
          aria-describedby={label}
          onPress={() => {
            setShown(!shown);
          }}
        >
          <span lang={lang}>{t(shown ? "media.hide" : "media.show")}</span>
        </Button>
      </Row>
      {row}
    </div>
  );
}

function Feed({ size, w }: { size: Size; w: Words }) {
  return (
    <div className="grid gap-feed">
      {posts.map((post) => {
        const name = `picture-size-${post.key}`;
        const pictures = post.pictures ?? [];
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
            {pictures.length > 0 &&
              (size === "standard" ? (
                <MediaGrid items={itemsOf(post)} sensitive={post.sensitive ?? false} />
              ) : (
                <Tiles post={post} pictures={pictures} />
              ))}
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

function Home({ size }: { size: Size }) {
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
        <Feed size={size} w={w} />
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

const sizeOf = (parameters: StoryContext["parameters"]): Size =>
  (parameters as { pictureSize?: Size }).pictureSize ?? "standard";

// Tagged `themes`: the check of every story shows it in dark too.
const meta = {
  title: "Media size",
  tags: ["themes"],
  parameters: { layout: "fullscreen" },
  render: (_, { parameters }) => <Home size={sizeOf(parameters)} />,
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The size with no choice kept: the box as it is. */
export const Standard: Story = { parameters: { pictureSize: "standard" } };
/** Small tiles in a row from the start of the text, each a quarter of the column. */
export const Thumbnails: Story = { parameters: { pictureSize: "thumbnails" } };
