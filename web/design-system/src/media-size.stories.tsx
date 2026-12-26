// SPDX-License-Identifier: AGPL-3.0-only

// The two sizes a reader chooses between for a post's pictures, kept on the device (#4213), each as a home timeline in
// the app's frame, so that it reads at the phone, tablet and PC widths of the toolbar's viewport: posts with one
// picture (a landscape, a portrait, a panorama), two (a video with its length and a portrait), three (one a GIF) and
// four of mixed proportions (one a long video), some described (ALT), and two sensitive ones under their line, among
// posts without pictures. Large, the size with no choice kept, is the one box as wide as the post; Small is a tile a
// picture, in a row from the start of the text. Both are `MediaGrid` (media.tsx), told its size here as the device's
// choice tells it in the app.

import { color } from "@my/design-tokens";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useLocale } from "react-aria-components";
import { Avatar } from "./avatar";
import { ActionRow, Byline, Entry, Stamp } from "./entry";
import { IconButton } from "./icon-button";
import { MediaGrid, type MediaItem } from "./media";
import { sketches, type Sketch } from "./media-size.samples";
import type { PictureSize } from "./picture-size";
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

function Feed({ size, w }: { size: PictureSize; w: Words }) {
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
            <MediaGrid items={itemsOf(post)} sensitive={post.sensitive ?? false} pictureSize={size} onOpen={noop} />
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

function Home({ size }: { size: PictureSize }) {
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

const sizeOf = (parameters: StoryContext["parameters"]): PictureSize =>
  (parameters as { pictureSize?: PictureSize }).pictureSize ?? "large";

// Tagged `themes`: the check of every story shows it in dark too.
const meta = {
  title: "Media size",
  tags: ["themes"],
  parameters: { layout: "fullscreen" },
  render: (_, { parameters }) => <Home size={sizeOf(parameters)} />,
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The size with no choice kept: one box as wide as the post. */
export const Large: Story = { parameters: { pictureSize: "large" } };
/** Small tiles in a row from the start of the text, each a quarter of the column. */
export const Small: Story = { parameters: { pictureSize: "small" } };
