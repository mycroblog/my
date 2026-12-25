// SPDX-License-Identifier: AGPL-3.0-only

// The composer always on the screen (#4214): an option of the reader's, off by default, that from `tablet` keeps the
// composer on the screen, so that a new post starts without opening anything. Not built yet: three places it could
// stand, in grays, for the decider's pick (`composer-on-screen`), each in the states of the screen. The frame is the
// design system's, with sample places and sample posts; the composer is drawn from the design system's parts and
// writes nothing: a press on its line opens it, its close folds it, its Post posts the sample. Where New post does
// not lead to it (and on a phone, where nothing changes), New post opens the app's own composer on the fake server,
// as today. The page scrolls inside the story, a screenful tall, so that what is held in view shows where it is held.
//
// - top: at the head of the home timeline, in the flow of the main column at every width from `tablet`: one line at
//   rest, which opens in place into the dialog's panel while the reader writes, and scrolls away with the timeline.
//   Home alone. New post gives it the focus while it is in view, and opens the dialog elsewhere.
// - column: in the column beside the main one, from `wide`, on every screen that shows what is around the reader,
//   whole at rest too (the text's room, the tools, Post), over the sections; New post leaves the sidebar there.
//   Under `wide` no such column is: it stands as `top` does.
// - foot: held at the foot of the main column at every width from `tablet`, on every screen, over what scrolls under
//   it: one line at rest, which grows upward into the dialog's panel, the page behind neither dimmed nor held. New
//   post gives it the focus.

import { AppDataProvider, createAppData } from "@my/app-data";
import { ComposeLayer, type ComposeTarget } from "@my/app-features";
import {
  AttachmentList,
  AttachmentRow,
  Avatar,
  Button,
  Byline,
  CharCount,
  Entry,
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameHeading,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  IconButton,
  MenuSheet,
  NavItem,
  NavList,
  Row,
  SectionLine,
  SectionList,
  Stamp,
  ToolText,
  useLocale,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import { breakpoint } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
import { createFakeApi, fakeHost, fakeOrigin } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type CSSProperties,
  type ReactNode,
  type RefObject,
} from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { useNarrowViewport } from "./shell/viewport";

/** Where the option puts the composer. */
type Place = "top" | "column" | "foot";

/** What the composer holds: nothing; a text being written; a text and an image; nothing again, just after a post. */
type Holds = "rest" | "writing" | "image" | "posted";

/** A scene of a story: what the composer holds, the screen the reader is on, and how far down they scrolled. */
type Scene = { holds: Holds; at: "home" | "notifications"; down?: true };

// Placeholders of the copy role's words, the catalog's where it has them.
const words = {
  en: {
    navigation: "Main",
    around: "Server activity",
    newPost: "New post",
    placeholder: "What's on your mind?",
    post: "Post",
    drafts: "Drafts",
    close: "Close",
    emoji: "Add emoji",
    attach: "Add images",
    poll: "Add a poll",
    warning: "Add a content warning",
    audience: "Who can see it: Public",
    schedule: "Schedule",
    language: "English",
    public: "Public",
    writing: "Walked along the river this morning. The first frost turned every leaf on the path silver, and the",
    posted: "Walked along the river this morning. The first frost turned every leaf on the path silver.",
    pictured: "The view from the ridge before the fog came in.",
    description: "Description",
    descriptionHint: "What the image shows, for those who cannot see it",
    alt: "Low hills under a dusk sky, a sun just above the ridge",
    remove: "Remove",
    reply: "Reply",
    boost: "Boost",
    favourite: "Favourite",
    more: "More",
    places: {
      home: "Home",
      local: "Local",
      notifications: "Notifications",
      search: "Search",
      profile: "Profile",
      settings: "Settings",
    },
    announcements: "Announcements",
    announced: ["Scheduled maintenance on Sunday, 03:00–04:00 UTC", "Custom emoji requests are open"],
    events: "Upcoming events",
    planned: ["Trail talk", "Coffee chat", "Flea market"],
    days: ["Sat, Jan 2, 19:00", "Sun, Jan 3, 10:00", "Sat, Jan 9, 9:00"],
    ago: ["1d ago", "2d ago"],
    posts: [
      "Developed the first roll from the coast. The grain came out just right.",
      "Day 3 of the sourdough experiment. The crumb is finally open enough to call it bread.",
      "The voice room for the meetup opens at 19:00. Bring your own tea.",
      "Maintenance notice: the server stops for about ten minutes at 3 on Saturday morning.",
      "Next week's gathering is settled: the second floor of the coffee shop by the station. Seats for twelve, so tell me by Thursday if you are coming, and whether you bring the long lens.",
      "The sunset over the bay tonight was something else.",
      "Quotes, polls and the new composer are out. Tell me what breaks.",
    ],
    notified: [
      "Layla reacted to your post",
      "Sam Rivera reacted to your post",
      "Marco boosted your post",
      "Marco favourited your post",
      "Hana followed you",
      "Ren replied to your post",
      "Sora mentioned you",
      "Mika boosted your post",
    ],
    hours: (n: number) => `${String(n)}h ago`,
  },
  ja: {
    navigation: "メイン",
    around: "サーバーの動き",
    newPost: "新しい投稿",
    placeholder: "いまどうしてる？",
    post: "投稿する",
    drafts: "下書き",
    close: "閉じる",
    emoji: "絵文字を入れる",
    attach: "画像を添付",
    poll: "投票を付ける",
    warning: "注意書きを付ける",
    audience: "見られる人: 公開",
    schedule: "予約する",
    language: "日本語",
    public: "公開",
    writing: "今朝は川沿いを歩いた。初霜で道の葉っぱがぜんぶ銀色になっていて、",
    posted: "今朝は川沿いを歩いた。初霜で道の葉っぱがぜんぶ銀色になっていた。",
    pictured: "霧が出る前の尾根からの眺め。",
    description: "説明",
    descriptionHint: "見えない人のために、画像に写っているもの",
    alt: "夕暮れの空の下の低い丘。尾根のすぐ上に太陽",
    remove: "外す",
    reply: "返信",
    boost: "ブースト",
    favourite: "お気に入り",
    more: "その他",
    places: {
      home: "ホーム",
      local: "ローカル",
      notifications: "通知",
      search: "検索",
      profile: "プロフィール",
      settings: "設定",
    },
    announcements: "お知らせ",
    announced: ["日曜 3:00〜4:00（UTC）に定期メンテナンスを行います", "カスタム絵文字のリクエストを受け付けています"],
    events: "これからのイベント",
    planned: ["山道のおしゃべり会", "コーヒーチャット", "フリーマーケット"],
    days: ["1月2日(土) 19:00", "1月3日(日) 10:00", "1月9日(土) 9:00"],
    ago: ["1日前", "2日前"],
    posts: [
      "海辺で撮ったフィルムの一本目を現像した。粒子の出方がちょうどいい。",
      "サワードウの実験 3 日目。やっとパンと呼べるくらい気泡が開いた。",
      "オフ会のボイスルームは 19 時に開けます。お茶は各自で。",
      "メンテナンスのお知らせ: 土曜の朝 3 時から 10 分ほど止まります。",
      "来週の集まりは、駅前の喫茶店の二階に決まりました。席は十二人ぶんなので、来られる人は木曜までに教えてください。長いレンズを持ってくる人も。",
      "今夜の湾の夕焼けはすごかった。",
      "引用と投票と新しい投稿欄を出しました。壊れたところがあれば教えてください。",
    ],
    notified: [
      "Layla さんがあなたの投稿にリアクションしました",
      "Sam Rivera さんがあなたの投稿にリアクションしました",
      "Marco さんがあなたの投稿をブーストしました",
      "Marco さんがあなたの投稿をお気に入りにしました",
      "Hana さんがあなたをフォローしました",
      "Ren さんがあなたの投稿に返信しました",
      "Sora さんがあなたをメンションしました",
      "Mika さんがあなたの投稿をブーストしました",
    ],
    hours: (n: number) => `${String(n)}時間前`,
  },
};
type Words = (typeof words)["en"];

const noop = () => undefined;

/** The reader, whose posts the composer writes. */
const reader = { name: "Yuki 雪", handle: "@yuki@my.example", avatar: images.snow };

const people = [
  { name: "Sora そら", handle: "@sora@photos.example", avatar: images.dusk },
  { name: "Sam Rivera", handle: "@sam@my.example", avatar: images.logo },
  { name: "Hana 花", handle: "@hana@my.example", avatar: images.snow },
  { name: "Ren 蓮", handle: "@ren@my.example", avatar: images.dusk },
];

/** How far down the timeline the reader of `FurtherDown` scrolled. */
const downPx = 1400;

/** The character limit the count counts down from. */
const limit = 500;

// --- The viewport: the frame's own widths ------------------------------------------------------------------------

const wideQuery = `(width >= ${String(breakpoint.wide)}rem)`;
const subscribeWide = (listener: () => void) => {
  const list = window.matchMedia(wideQuery);
  list.addEventListener("change", listener);
  return () => {
    list.removeEventListener("change", listener);
  };
};

/** Whether the frame shows the column beside the main one (from `wide`). */
const useWideViewport = () =>
  useSyncExternalStore(
    subscribeWide,
    () => window.matchMedia(wideQuery).matches,
    () => false,
  );

/**
 * Where the composer stands on a screen: at the head of the main column, in the column beside it, at the main
 * column's foot, or nowhere (a phone, and a screen the option leaves as it is).
 */
type Stands = "head" | "aside" | "foot" | undefined;

/** Where the composer stands on the screen `at`, for `place` at this width. */
function standsAt(place: Place, at: Scene["at"], phone: boolean, wide: boolean): Stands {
  if (phone) return undefined;
  if (place === "foot") return "foot";
  if (place === "column" && wide) return "aside";
  return at === "home" ? "head" : undefined;
}

// --- The composer, drawn ------------------------------------------------------------------------------------------

/** What the drawn composer hears: a press on its line, its close, and its Post. */
type Hears = { onOpen: () => void; onClose: () => void; onPost: () => void };

const lineStyle: CSSProperties = {
  display: "flex",
  alignItems: "center",
  gap: "var(--entry-avatar-gap)",
  boxSizing: "border-box",
  inlineSize: "100%",
  minBlockSize: "var(--shell-item)",
  paddingInline: "var(--control-timeline-padding-inline)",
  border: 0,
  borderRadius: "var(--radius-control)",
  background: "var(--color-surface-raised)",
  color: "var(--color-muted-text)",
  font: "inherit",
  fontSize: "var(--composer-text-size)",
  textAlign: "start",
  cursor: "text",
};

/** The composer at rest, one line: the reader's face and the text's placeholder on the raised surface. */
function Line({ w, onOpen }: { w: Words; onOpen: () => void }) {
  return (
    <button type="button" style={lineStyle} onClick={onOpen}>
      <Avatar name={reader.name} src={reader.avatar} size="row" decorative />
      {w.placeholder}
    </button>
  );
}

const textStyle: CSSProperties = {
  flex: "1 1 0",
  minInlineSize: 0,
  minBlockSize: "calc(var(--composer-text-lines) * var(--composer-text-leading) * var(--composer-text-size))",
  margin: 0,
  fontSize: "var(--composer-text-size)",
  lineHeight: "var(--composer-text-leading)",
  overflowWrap: "anywhere",
};

const caretStyle: CSSProperties = {
  display: "inline-block",
  inlineSize: "var(--composer-mark-line)",
  blockSize: "1.2em",
  marginInlineStart: "1px",
  verticalAlign: "text-bottom",
  background: "currentColor",
};

/** The text of the post: what is written, the caret after it; or the placeholder, muted. */
function Written({ w, text }: { w: Words; text: string }) {
  return (
    <p style={textStyle}>
      {text === "" ? (
        <span style={{ color: "var(--color-muted-text)" }}>{w.placeholder}</span>
      ) : (
        <>
          {text}
          <span style={caretStyle} aria-hidden="true" />
        </>
      )}
    </p>
  );
}

/** The image attached, as the composer lists it: its thumbnail, its description, and remove. */
function Pictures({ w }: { w: Words }) {
  return (
    <AttachmentList>
      <AttachmentRow
        src={images.dusk}
        state="ready"
        status=""
        description={w.alt}
        onDescription={noop}
        descriptionLabel={w.description}
        placeholder={w.descriptionHint}
        removeLabel={w.remove}
        onRemove={noop}
      />
    </AttachmentList>
  );
}

/** The composer's row: its tools, the count of what is left, and Post. */
function Tools({ w, text, onPost }: { w: Words; text: string; onPost: () => void }) {
  const left = limit - Array.from(text).length;
  return (
    <Row align="center" gap="entry-caption">
      <Row grow wrap align="center" bleedStart="icon-button-inline">
        <IconButton icon="attach" label={w.attach} />
        <IconButton icon="poll" label={w.poll} />
        <IconButton icon="hidden" label={w.warning} />
        <IconButton icon="public" label={w.audience} />
        <IconButton icon="schedule" label={w.schedule} />
        <ToolText label={w.language}>{w.language}</ToolText>
      </Row>
      {text !== "" && <CharCount left={left} near={20} label={String(left)} />}
      <Button kind="primary" size="timeline" isDisabled={text === ""} onPress={onPost}>
        {w.post}
      </Button>
    </Row>
  );
}

/** What the composer holds as its text. */
const textOf = (w: Words, holds: Holds) => (holds === "writing" ? w.writing : holds === "image" ? w.pictured : "");

const panelStyle: CSSProperties = {
  display: "grid",
  gap: "var(--entry-gap)",
  padding: "var(--dialog-padding)",
  paddingBlockStart: "calc(var(--dialog-padding) * 0.6)",
  borderRadius: "var(--radius-overlay)",
  background: "var(--color-surface)",
  boxShadow: "var(--shadow-overlay)",
};

/**
 * The composer open, as the dialog's panel: its head (the title, the drafts, close), the text with the emoji picker's
 * button at its first line's end, the images, and the row; as tall as what it holds.
 */
function Panel({ w, holds, hears }: { w: Words; holds: Holds; hears: Hears }) {
  const text = textOf(w, holds);
  return (
    <section className="text-body" style={panelStyle} aria-label={w.newPost}>
      <Row align="center" justify="between" gap="entry-caption" bleedEnd="icon-button-inline">
        <h2 className="text-title" style={{ margin: 0 }}>
          {w.newPost}
        </h2>
        <Row as="span" inline rigid align="center">
          <IconButton icon="drafts" label={w.drafts} />
          <IconButton icon="close" label={w.close} onPress={hears.onClose} />
        </Row>
      </Row>
      <div style={{ display: "flex", alignItems: "start", gap: "var(--entry-caption-gap)" }}>
        <Written w={w} text={text} />
        <IconButton icon="emoji" label={w.emoji} />
      </div>
      {holds === "image" && <Pictures w={w} />}
      <Tools w={w} text={text} onPost={hears.onPost} />
    </section>
  );
}

/** The composer in the main column, in the flow or held at its foot: one line at rest, the panel while it is written. */
function Folding({ w, holds, hears }: { w: Words; holds: Holds; hears: Hears }) {
  return holds === "writing" || holds === "image" ? (
    <Panel w={w} holds={holds} hears={hears} />
  ) : (
    <Line w={w} onOpen={hears.onOpen} />
  );
}

const fieldStyle: CSSProperties = {
  display: "flex",
  padding: "var(--composer-field-block) var(--control-timeline-padding-inline)",
  borderRadius: "var(--radius-control)",
  background: "var(--color-surface-raised)",
  color: "var(--color-text)",
};

/**
 * The composer as a section of the column beside the main one, whole at rest too: under its heading, which ends in
 * the drafts, the text's room on the raised surface, the images, and the row.
 */
function InColumn({ w, holds, hears }: { w: Words; holds: Holds; hears: Hears }) {
  const text = textOf(w, holds);
  return (
    <FrameSection
      id="composer-on-screen-column"
      icon="compose"
      href="#compose"
      heading={w.newPost}
      all={{ text: w.drafts, name: w.drafts }}
    >
      <div style={fieldStyle}>
        <Written w={w} text={text} />
      </div>
      {holds === "image" && <Pictures w={w} />}
      <Tools w={w} text={text} onPost={hears.onPost} />
    </FrameSection>
  );
}

// --- The screens, with sample words --------------------------------------------------------------------------------

type Post = { name: string; handle: string; avatar: string; text: string; hours: number };

/** The posts of the home timeline: the reader's own first, just after it was posted. */
function postsOf(w: Words, own: boolean): Post[] {
  const others = Array.from({ length: 24 }, (_, i) => ({
    ...(people[i % people.length] ?? reader),
    text: w.posts[i % w.posts.length] ?? "",
    hours: i + 1,
  }));
  return own ? [{ ...reader, text: w.posted, hours: 0 }, ...others] : others;
}

function Timeline({ w, own }: { w: Words; own: boolean }) {
  const now = Date.now();
  return (
    <div style={{ display: "grid", gap: "var(--feed-gap)" }}>
      {postsOf(w, own).map((p, i) => {
        const id = `composer-on-screen-post-${String(i)}`;
        return (
          <Entry key={id} labelledBy={id}>
            <Byline
              avatar={<Avatar name={p.name} src={p.avatar} size="post" decorative />}
              name={p.name}
              nameId={id}
              handle={p.handle}
              end={<Stamp glyph={{ icon: "public", label: w.public }} date={new Date(now - p.hours * 3_600_000)} />}
            />
            <p style={{ margin: 0 }}>{p.text}</p>
            <Row align="center" gap="entry-action" bleedStart="icon-button-inline">
              <IconButton icon="reply" label={w.reply} />
              <IconButton icon="boost" label={w.boost} />
              <IconButton icon="favourite" label={w.favourite} />
              <IconButton icon="more" label={w.more} />
            </Row>
          </Entry>
        );
      })}
    </div>
  );
}

const plainList: CSSProperties = {
  display: "grid",
  gap: "var(--feed-tight-gap)",
  margin: 0,
  padding: 0,
  listStyle: "none",
};

function Notifications({ w }: { w: Words }) {
  return (
    <ul style={plainList}>
      {w.notified.map((text, i) => (
        <li key={text} style={{ display: "flex", alignItems: "center", gap: "var(--entry-avatar-gap)" }}>
          <Avatar name={text} src={people[i % people.length]?.avatar} size="post" decorative />
          <span style={{ flex: "1 1 0", minInlineSize: 0 }}>{text}</span>
          <span style={{ color: "var(--color-muted-text)", fontSize: "var(--text-caption)" }}>{w.hours(i + 1)}</span>
        </li>
      ))}
    </ul>
  );
}

const placeIcons = ["home", "local", "notifications", "search", "profile", "settings"] as const;

function PlaceItems({ w, at }: { w: Words; at: Scene["at"] }) {
  return (
    <NavList>
      {placeIcons.map((place) => (
        <NavItem key={place} href={`#${place}`} icon={place} label={w.places[place]} current={place === at} />
      ))}
    </NavList>
  );
}

/** What is around the reader, as the column beside the main one shows it. */
function Around({ w }: { w: Words }) {
  return (
    <>
      <FrameSection
        id="composer-on-screen-announcements"
        icon="announcements"
        href="#announcements"
        heading={w.announcements}
      >
        <SectionList>
          {w.announced.map((title, i) => (
            <SectionLine key={title} href="#announcement" title={title} caption={w.ago[i]} />
          ))}
        </SectionList>
      </FrameSection>
      <FrameSection id="composer-on-screen-events" icon="events" href="#events" heading={w.events}>
        <SectionList>
          {w.planned.map((title, i) => (
            <SectionLine key={title} href="#event" title={title} caption={w.days[i]} />
          ))}
        </SectionList>
      </FrameSection>
    </>
  );
}

const footStyle: CSSProperties = {
  position: "sticky",
  insetBlockEnd: 0,
  zIndex: 2,
  marginBlockStart: "auto",
  paddingBlock: "var(--shell-inset)",
  background: "var(--color-surface)",
};

/** The foot's shadow falls on what scrolls under it, above it alone. */
const footAtRest: CSSProperties = { ...footStyle, boxShadow: "var(--shadow-bar)", clipPath: "inset(-2rem 0 0 0)" };

/**
 * The main column as tall as the viewport at least, so that what is held at its foot rests on the viewport's bottom
 * on a short screen too, and over the room the frame keeps under a screen.
 */
const tallStyle: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "var(--feed-gap)",
  minBlockSize: "calc(100dvh - var(--shell-gap))",
  marginBlockEnd: "calc(-1 * var(--shell-end))",
};

/** A screen of the app in the frame, the composer where `place` puts it at this width. */
function Screen({
  place,
  scene,
  holds,
  hears,
  onNewPost,
}: {
  place: Place;
  scene: Scene;
  holds: Holds;
  hears: Hears;
  /** New post of the rail, the sidebar and a phone's floating action, with where the composer stands on the screen. */
  onNewPost: (stands: Stands) => void;
}) {
  const { locale } = useLocale();
  const w = words[locale.startsWith("ja") ? "ja" : "en"];
  const phone = useNarrowViewport();
  const wide = useWideViewport();
  const stands = standsAt(place, scene.at, phone, wide);
  const screen = scene.at === "home" ? <Timeline w={w} own={holds === "posted"} /> : <Notifications w={w} />;
  const newPost = (
    <FrameAction
      icon="compose"
      label={w.newPost}
      onPress={() => {
        onNewPost(stands);
      }}
    />
  );
  return (
    <Frame>
      <FrameSide label={w.navigation}>
        <FrameMark href="#" label={fakeHost} light={wordmarkLight} dark={wordmarkDark} />
        {stands !== "aside" && newPost}
        <PlaceItems w={w} at={scene.at} />
      </FrameSide>
      <FrameMain>
        <FrameHeading>{w.places[scene.at]}</FrameHeading>
        {stands === "foot" ? (
          <div style={tallStyle}>
            {screen}
            <div style={holds === "writing" || holds === "image" ? footStyle : footAtRest}>
              <Folding w={w} holds={holds} hears={hears} />
            </div>
          </div>
        ) : (
          <div style={{ display: "grid", gap: "var(--feed-gap)" }}>
            {stands === "head" && <Folding w={w} holds={holds} hears={hears} />}
            {screen}
          </div>
        )}
      </FrameMain>
      <FrameAside label={w.around}>
        {stands === "aside" && <InColumn w={w} holds={holds} hears={hears} />}
        <Around w={w} />
      </FrameAside>
      <FrameDock
        label={w.navigation}
        tabs={<PlaceItems w={w} at={scene.at} />}
        action={scene.at === "home" ? newPost : undefined}
      />
    </Frame>
  );
}

// --- The story: the screen in the place picked, and the app's composer over it -------------------------------------

/** Grays only while the place is settled: the whole page, the composer over it too. */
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

/** Starts the page `px` down, where the scene is further down the timeline. */
function useScrolledDown(page: RefObject<HTMLDivElement | null>, px: number) {
  useLayoutEffect(() => {
    if (page.current !== null) page.current.scrollTop = px;
  }, [page, px]);
}

/** How far the page may be scrolled with the head of the main column still in view. */
const headInView = 64;

const target: ComposeTarget = { kind: "new" };

function OnScreen({ scene }: { scene: Scene }) {
  useGrays();
  const phone = useNarrowViewport();
  const [holds, setHolds] = useState(scene.holds);
  // The app's own composer, over the page: where New post does not lead to the one on the screen.
  const [dialog, setDialog] = useState(false);
  const [data] = useState(() => {
    const fake = createFakeApi({});
    return createAppData(createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: fake.serve }));
  });
  const page = useRef<HTMLDivElement>(null);
  useScrolledDown(page, scene.down ? downPx : 0);
  const hears: Hears = {
    onOpen: () => {
      setHolds("writing");
    },
    onClose: () => {
      setHolds("rest");
    },
    onPost: () => {
      setHolds("posted");
    },
  };
  const shows = (place: Place): ReactNode => (
    <Screen
      place={place}
      scene={scene}
      holds={holds}
      hears={hears}
      onNewPost={(stands) => {
        // The one at the head of the timeline is reached only while it is in view; else New post opens the dialog.
        const away = stands === "head" && (page.current?.scrollTop ?? 0) > headInView;
        if (stands === undefined || away) setDialog(true);
        else setHolds((h) => (h === "image" ? h : "writing"));
      }}
    />
  );
  return (
    <AppDataProvider data={data}>
      <MenuSheet sheet={phone}>
        <div ref={page} style={{ blockSize: "100dvh", overflowY: "auto" }}>
          <Options
            id="composer-on-screen"
            variants={{ top: shows("top"), column: shows("column"), foot: shows("foot") }}
          />
        </div>
        <ComposeLayer
          target={dialog ? target : undefined}
          onOpen={noop}
          onClose={() => {
            setDialog(false);
          }}
          phone="screen"
          pickerSheet={phone}
        />
      </MenuSheet>
    </AppDataProvider>
  );
}

const sceneOf = (parameters: StoryContext["parameters"]): Scene =>
  (parameters as { scene?: Scene }).scene ?? { holds: "rest", at: "home" };

const meta = {
  title: "Composer on screen",
  parameters: { screen: true, layout: "fullscreen" },
  render: (_, { id, parameters }) => <OnScreen key={id} scene={sceneOf(parameters)} />,
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Home, before the reader writes: how much of the composer shows at rest, and where. */
export const AtRest: Story = { parameters: { scene: { holds: "rest", at: "home" } } };
/** The reader writes: the text, its count, and Post. */
export const Writing: Story = { parameters: { scene: { holds: "writing", at: "home" } } };
/** A text with an image attached: its row of the thumbnail and the description. */
export const WithImage: Story = { parameters: { scene: { holds: "image", at: "home" } } };
/** Just after posting: the composer at rest again, the post at the head of the timeline. */
export const Posted: Story = { parameters: { scene: { holds: "posted", at: "home" } } };
/** Further down the home timeline: whether the composer is still on the screen. */
export const FurtherDown: Story = { parameters: { scene: { holds: "rest", at: "home", down: true } } };
/** Another screen (the notifications): whether the composer is there too. */
export const Elsewhere: Story = { parameters: { scene: { holds: "rest", at: "notifications" } } };
