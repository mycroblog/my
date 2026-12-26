// SPDX-License-Identifier: AGPL-3.0-only

// The composer always on the screen (#4214): an option of the reader's, off by default, that from `tablet` keeps the
// composer at the head of the home timeline, whole and live at every moment. Not built yet: the frame is the design
// system's, with sample places and posts; the composer is drawn from the parts of the app's own and writes nothing (a
// press in its text writes the sample, a press on the timeline takes the caret out, Post posts). The page scrolls
// inside the story, a screenful tall, so that what is held in view shows where it is. For the one who builds it:
//
// Where. Home only, from `tablet` (40rem); another timeline, another screen and a phone are as today. It is the first
// thing of the main column, on the column's own edges, the feed's gap (1.75rem) over the first post.
//
// What. No head (no title, no close) and no surface of its own. The text, a field on the raised surface, two lines
// tall at rest (62px), the emoji picker's button at its first line's end; 0.5rem under it the row (2rem): from the
// start the tools (attach with its count, poll, content warning, audience, schedule, language, the drafts' menu the
// last), at the end the count and Post, the one primary action, disabled while nothing is written. At rest 102px.
// A content warning stands over the text; images (a row each, the sensitive check under them) or the poll under it.
// It takes the caret by a press in the text or by New post; nothing opens it, and it is the same with and without the
// caret, at the head and further down.
//
// Growing. The field grows with the text (500 characters: 186px at the column's 37.5rem). At the head of the
// timeline the composer shows all that is written, however tall (a poll of three options: 409px; four images: 470px),
// and the timeline starts under it.
//
// Held. It stays at the head of the main column while the timeline scrolls under it: of the column's room over it
// (1.5rem) all but 0.5rem scrolls away, so at rest it holds 118px of the viewport (0.5rem, 102px, 0.5rem). A taller
// one is cut as the timeline scrolls: its lower edge goes up with the first post until the whole (the room over it,
// the composer, 0.5rem under it) is half the viewport tall (50dvh), and holds there, 50dvh less 1rem from the top;
// it is whole again as the reader comes back to the head. Cut, what is written (the warning, the text, the images or
// the poll) scrolls inside it and the row stays, casting up over what scrolls a shadow as firm as the one under the
// composer, fading out toward the column's edges. Further down at 800px high four images or the poll are cut; at
// 1024px only a long text with four images is. Further down the timeline never moves as the composer grows, shrinks
// or is cut; scrolled less far than the composer shrinks by, it ends at its head.
//
// Edges. It is on the page's surface, 0.5rem wider than the column at each side, so that nothing of a post shows
// beside it, and nothing marks its sides. At the head of the timeline it casts nothing; once the timeline has scrolled
// at all, a shadow under its lower edge alone, as wide as the column and fading out at its ends, firmer than a
// menu's: drawn as `--shadow-overlay` twice (and the row's as `--shadow-bar` three times), each needs a token of its
// own. The column's edges fall on half pixels: a shadow clipped at the composer's sides leaves a line there.
//
// Posting. At the head of the timeline the post lands right under the composer, which is empty again. Further down
// it lands out of sight: the composer empties in place, the timeline stays where it is, and a toast in the dock says
// "Posted" with "Show", which goes to the head of Home; it passes after 6s, as the composer's other notices do.
//
// Clearing. A written post leaves by Post, by emptying it, by Escape, or, where there is no Escape (a touch tablet),
// by Discard, a group of its own in the drafts' menu, there only while something is written; both discard it with the
// app's notice and Undo. Until then, further down, it holds half the screen at most.
//
// New post. On Home it only gives the composer the caret, wherever the timeline is, so Post alone is the primary
// action there: in the sidebar (from `desktop`) the labelled action, tonal; in the rail its glyph alone, muted and with
// no tile, as the places under it, since a tile beside the field reads as a part of the composer. On every other
// screen and on a phone it is the accent's and opens the app's own composer, as do reply, quote, edit and a draft.
//
// Under it. A post's actions lie partly under the held composer at some scroll positions, as they do over a phone's
// tab bar, which axe reads as too small a target (`target-size`). Home's scroller takes a scroll padding at its start
// of the composer's held height, so that a post reached by the keyboard or by Show is whole under it, never behind.
//
// Answering (the motion role's; live here: Post in flight for a moment, Escape and Ctrl or ⌘ with Enter in the text,
// Show, Undo, and where the focus goes). Nothing has a time of its own but Post's spinner (`motion.spin`) and Show's
// glide; every other change is at once, and the same with reduced motion: typing, a scroll, and what a state of the
// screen gives or takes move nothing (the motion role's frequency decisions). No token is added.
//
// Size. It grows and shrinks at once with what is written and is at rest at once after Post or Discard; the edge's
// shadow and the sign of a cut show and go at once. A tall one's lower edge is the scroll's own: in the same frame as
// the posts, by layout, a scroll-driven animation, or the offset written to a custom property in the scroll's handler
// (as here), never by state set from a scroll listener, which trails by a frame. Where it would still trail, the
// composer is cut at once to half the viewport as it becomes held, and the room it leaves stays empty until the
// timeline has scrolled up to it. Cut, what scrolls inside keeps the caret's line in view. While posts are under it
// the timeline stays: the feed anchors itself (scroll.tsx; the browser's anchoring is off in a feed and Safari has
// none), so the composer's change of height reaches the feed's `keep` before the paint, the anchor's place taken
// apart from the scroll padding, which changes with the same height (as must the margin of the observer that tells
// whether the feed's top is in view, read once today). At the head the posts move with it. Scrolled less far than it
// shrinks by, the timeline cannot stay and ends at its head (Four images, scrolled 100px, Post).
//
// Post. In flight Post is busy and the rest is the dialog's in flight: the text read-only with its caret, Escape and
// Discard nothing. Landed with the timeline's head in view once the composer has emptied: the composer at rest and
// the post first under it in one paint, no notice. Landed out of sight: the composer empties, the timeline stays (one
// `keep` for the post gone in and the composer shrunk), and the notice stays its 6s, or until Show, or until the
// reader reaches the head. Show does what the new posts' button does (the feed's `showNewest`): a glide to the head,
// at once with reduced motion, the focus to the heading. Refused or unanswered (Post unsent): Post at rest again, the
// dialog's alert directly over the row, outside what scrolls and over the half of the viewport a cut one holds, so
// that what is written keeps its room, what is written and the focus staying.
//
// Discard. Escape in the text or the warning, with something written, never in flight nor while an input method
// composes: the composer is at rest, the caret still in it. Discard in the menu: the focus back on the menu's button.
// Undo puts the whole post back in the composer (in the dialog, away from Home), the caret at the text's end; what
// was written since is kept as a post left by accident.
//
// The caret. The composer takes it only where the reader gives it: a press in the text, Tab, New post or its key
// (`compose.open`, n, a screen action: not from a field, nor under a layer), Undo. New post gives it at the text's
// end, that line in view inside the composer, the page not scrolling, with no other mark on the field, as in the
// dialog. Arriving at Home the focus is on the heading, as on every route, and after Post too: Post is disabled
// again, a touch keyboard goes down, and the timeline's keys are free. They act on a post, never with the caret in a
// field: Escape with nothing written is the way past the composer, to the post at the top of the view, as n is the
// way in.
//
// Across screens. No new kind of change of screen: New post on Home and Show navigate nowhere, and the composer, a
// part of Home's screen, moves with it on a push or a pop. What is written is the page's one new post: when the
// reader leaves Home, turns the option off or the window goes under `tablet`, it is kept as the layer keeps a post
// left by accident (layer.tsx: here, and as a draft on the server, without a word), is in the composer at once when
// Home is back, with no caret, and is what New post opens the dialog with elsewhere. A post in flight goes on. The
// dialog for a reply, a quote, an edit or a draft opens over Home as a modal, as today: the composer keeps what it
// holds under the backdrop, and the focus goes back to what opened the dialog.

import { PollCard, PollOption, PollOptions } from "@my/app-components";
import { AppDataProvider, createAppData } from "@my/app-data";
import { ComposeLayer, type ComposeTarget } from "@my/app-features";
import {
  AttachmentList,
  AttachmentRow,
  Avatar,
  Button,
  Byline,
  CharCount,
  CheckField,
  ChoiceSelect,
  Entry,
  focusFrameHeading,
  FormAlert,
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameHeading,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  Icon,
  IconButton,
  MenuButton,
  MenuGroup,
  MenuItem,
  MenuSheet,
  motionReduced,
  NavItem,
  NavList,
  PollSettings,
  Row,
  SectionLine,
  SectionList,
  Stamp,
  Toast,
  ToolText,
  useLocale,
  WarningField,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import { breakpoint } from "@my/design-tokens";
import { createFakeApi, fakeHost, fakeOrigin } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { createContext, use, useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { flushSync } from "react-dom";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { useNarrowViewport } from "./shell/viewport";

/**
 * What the composer holds: nothing; a text; a text and an image; a text and four images; a poll; a content warning
 * over a text; a long text; nothing again, just after a post.
 */
type Holds = "rest" | "writing" | "image" | "images" | "poll" | "warning" | "long" | "tallest" | "posted";

/**
 * A scene of a story: what the composer holds, whether the caret is in it, the screen the reader is on, whether they
 * scrolled further down it, and whether the drafts' menu is open.
 */
type Scene = {
  holds: Holds;
  caret?: true;
  at: "home" | "local" | "notifications";
  /** Further down: far down, or by so many px. */
  down?: true | number;
  menu?: true;
  /** The post got no answer. */
  failed?: true;
};

// Placeholders of the copy role's words, the catalog's where it has them.
const words = {
  en: {
    navigation: "Main",
    around: "Server activity",
    newPost: "New post",
    placeholder: "What's on your mind?",
    post: "Post",
    sent: "Posted",
    failed: "Posting did not finish. Try again.",
    show: "Show",
    drafts: "Drafts",
    saveDraft: "Save as draft",
    openDrafts: "Drafts and scheduled posts",
    discard: "Discard",
    discarded: "Post discarded",
    undo: "Undo",
    emoji: "Add emoji",
    attach: "Add images",
    poll: "Add a poll",
    pollOff: "Remove the poll",
    warning: "Add a content warning",
    warningOff: "Remove the content warning",
    audience: "Who can see it: Public",
    schedule: "Schedule",
    language: "English",
    public: "Public",
    writing: "Walked along the river this morning. The first frost turned every leaf on the path silver, and the",
    posted: "Walked along the river this morning. The first frost turned every leaf on the path silver.",
    pictured: "The view from the ridge before the fog came in.",
    long: "Notes from the first month of running a small server, for anyone who is thinking about it. The hardware was the easy part: an old laptop and a backup drive did the job, and the setup took one evening. What took longer was deciding what kind of place it should be. We wrote three rules, read them aloud at the first meetup, and changed two of them a week later. The timeline is slow and that is the point. People reply to each other instead of broadcasting, and nobody has",
    warned: "Spoilers for the season finale",
    warnedText:
      "I did not expect the lighthouse keeper to be the narrator all along. Rewatching the first episode now.",
    asked: "Which day works for the next meetup?",
    pollTitle: "Poll",
    options: ["Saturday morning", "Saturday evening", "Sunday afternoon"],
    option: (n: number) => `Option ${String(n)}`,
    removeOption: (n: number) => `Remove option ${String(n)}`,
    addOption: "Add an option",
    endsIn: "Ends in",
    ends: "Ends in 3 days",
    days: "3 days",
    multiple: "Allow several choices",
    hideTotals: "Hide the counts until it ends",
    description: "Description",
    descriptionHint: "What the image shows, for those who cannot see it",
    noDescription: "No description yet",
    alts: [
      "Low hills under a dusk sky, a sun just above the ridge",
      "",
      "The mark of the server on a pale ground",
      "The same hills an hour later, the sun gone",
    ],
    remove: "Remove",
    sensitive: "Mark media as sensitive",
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
    dates: ["Sat, Jan 2, 19:00", "Sun, Jan 3, 10:00", "Sat, Jan 9, 9:00"],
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
    sent: "投稿しました",
    failed: "投稿を完了できませんでした。もう一度試してください。",
    show: "見る",
    drafts: "下書き",
    saveDraft: "下書きに保存",
    openDrafts: "下書きと予約投稿",
    discard: "破棄",
    discarded: "投稿を破棄しました",
    undo: "元に戻す",
    emoji: "絵文字を入れる",
    attach: "画像を添付",
    poll: "投票を付ける",
    pollOff: "投票を外す",
    warning: "注意書きを付ける",
    warningOff: "注意書きを外す",
    audience: "見られる人: 公開",
    schedule: "予約する",
    language: "日本語",
    public: "公開",
    writing: "今朝は川沿いを歩いた。初霜で道の葉っぱがぜんぶ銀色になっていて、",
    posted: "今朝は川沿いを歩いた。初霜で道の葉っぱがぜんぶ銀色になっていた。",
    pictured: "霧が出る前の尾根からの眺め。",
    long: "小さなサーバーを一か月動かしてみての覚え書き。これから立てようと思っている人のために。機材はいちばん簡単だった。古いノートパソコンとバックアップ用のディスクで足りて、設定はひと晩で終わった。時間がかかったのは、どんな場所にしたいかを決めることのほう。ルールを三つ書いて、最初のオフ会で読み上げて、一週間後に二つ書き直した。タイムラインはゆっくり流れるけれど、それでいい。みんな発信するより返事をしていて、トレンドの画面がほしいと言った人はまだいない。もし立てるなら、なぜ立てるのかを書いておくこと。ルールは短く。それから、ひとりで抱えないこと。困ったら手伝ってくれる人は思ったよりいる。サーバーの名前は三回変えたけれど、最初の名前がいちばん好きだったので、結局それに戻した。次は絵文字を増やす予定。みんなが描いた絵をそのまま使えるようにしたい。週末に集まって描く会をやるので、",
    warned: "最終回のネタバレ",
    warnedText: "灯台守がずっと語り手だったとは思わなかった。いま第一話を見直している。",
    asked: "次のオフ会、どの日がいい？",
    pollTitle: "投票",
    options: ["土曜の午前", "土曜の夜", "日曜の午後"],
    option: (n: number) => `選択肢 ${String(n)}`,
    removeOption: (n: number) => `選択肢 ${String(n)} を外す`,
    addOption: "選択肢を追加",
    endsIn: "締切",
    ends: "3 日後に締切",
    days: "3 日後",
    multiple: "複数選べるようにする",
    hideTotals: "締切まで票数を隠す",
    description: "説明",
    descriptionHint: "見えない人のために、画像に写っているもの",
    noDescription: "説明がまだありません",
    alts: [
      "夕暮れの空の下の低い丘。尾根のすぐ上に太陽",
      "",
      "淡い地にサーバーのマーク",
      "一時間後の同じ丘。日は沈んだ",
    ],
    remove: "外す",
    sensitive: "メディアをセンシティブにする",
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
    dates: ["1月2日(土) 19:00", "1月3日(日) 10:00", "1月9日(土) 9:00"],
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

const pictures = [images.dusk, images.snow, images.logo, images.dusk];

/** A minute past the hour a sample post is dated, so that its stamp reads the same hour whenever it is drawn. */
const aMinute = 60_000;

/** How far down the timeline the reader of a scene further down scrolled. */
const downPx = 1400;

/** How long the notice of a post sent from further down, or of a discarded one, stays. */
const noticeMs = 6000;

/** How long a post is in flight here: a sample of the server's answer, one turn of the spinner. */
const flightMs = 800;

/** The character limit the count counts down from. */
const limit = 500;

// --- The composer, drawn ------------------------------------------------------------------------------------------

/** What the drawn composer hears: a press in its text, Escape there, its Post, and Discard in the drafts' menu. */
type Hears = { onCaret: () => void; onEscape: () => void; onPost: () => void; onDiscard: () => void };

/** How the post sent from the composer goes: in flight, or left without an answer. */
type Flight = "busy" | "failed" | undefined;

/** How the composer answers, for its text and its row: how its post goes, and what the text's keys do. */
const Answers = createContext<{ flight: Flight; onEscape: () => void; onPost: () => void }>({
  flight: undefined,
  onEscape: noop,
  onPost: noop,
});

/** The drafts' menu: whether it is open, and what hears it open and close. */
type Drafts = { open: boolean; onOpenChange: (open: boolean) => void };

/** The text the composer holds. */
function textOf(w: Words, holds: Holds): string {
  switch (holds) {
    case "writing":
      return w.writing;
    case "image":
    case "images":
      return w.pictured;
    case "poll":
      return w.asked;
    case "warning":
      return w.warnedText;
    case "long":
    case "tallest":
      return w.long;
    case "rest":
    case "posted":
      return "";
  }
}

/** How many images the composer holds. */
const picturesOf = (holds: Holds) => (holds === "images" || holds === "tallest" ? 4 : holds === "image" ? 1 : 0);

/** The height of `lines` lines of the composer's text. */
const linesOf = (lines: number) => `calc(${String(lines)} * var(--composer-text-leading) * var(--composer-text-size))`;

const fieldStyle: CSSProperties = {
  display: "flex",
  alignItems: "start",
  gap: "var(--entry-caption-gap)",
  flex: "1 1 0",
  minInlineSize: 0,
  boxSizing: "border-box",
  paddingBlock: "var(--composer-field-block)",
  paddingInlineStart: "var(--control-timeline-padding-inline)",
  paddingInlineEnd: "var(--composer-inset)",
  borderRadius: "var(--radius-control)",
  background: "var(--color-surface-raised)",
  color: "var(--color-text)",
};

const textStyle: CSSProperties = {
  flex: "1 1 0",
  minInlineSize: 0,
  margin: 0,
  fontSize: "var(--composer-text-size)",
  lineHeight: "var(--composer-text-leading)",
  overflowWrap: "anywhere",
  cursor: "text",
  outline: "none",
};

const caretStyle: CSSProperties = {
  display: "inline-block",
  inlineSize: "var(--composer-mark-line)",
  blockSize: "1.2em",
  marginInlineStart: "1px",
  verticalAlign: "text-bottom",
  background: "currentColor",
};

/**
 * The text of the post, a field on the raised surface that starts where the posts start: the placeholder, muted, or
 * what is written, the caret where it is, in the room of two lines at least, the emoji picker's button at its first
 * line's end.
 */
function Text({ w, text, caret, onCaret }: { w: Words; text: string; caret: boolean; onCaret: () => void }) {
  const { flight, onEscape, onPost } = use(Answers);
  const field = useRef<HTMLParagraphElement>(null);
  // The caret is the focus: given, the text takes it, the page not scrolling; taken, the text lets it go.
  useEffect(() => {
    const el = field.current;
    if (caret) el?.focus({ preventScroll: true });
    else if (el !== null && el === document.activeElement) el.blur();
  }, [caret]);
  return (
    <div style={fieldStyle}>
      <p
        ref={field}
        role="textbox"
        aria-multiline="true"
        aria-label={w.newPost}
        aria-placeholder={w.placeholder}
        aria-readonly={flight === "busy"}
        tabIndex={0}
        style={{ ...textStyle, minBlockSize: linesOf(2) }}
        onPointerDown={onCaret}
        onKeyDown={(e) => {
          if (e.nativeEvent.isComposing) return;
          if (e.key === "Escape") onEscape();
          else if (e.key === "Enter" && (e.ctrlKey || e.metaKey)) onPost();
        }}
      >
        {text === "" && !caret && <span style={{ color: "var(--color-muted-text)" }}>{w.placeholder}</span>}
        {text}
        {caret && <span style={caretStyle} aria-hidden="true" />}
      </p>
      <IconButton icon="emoji" label={w.emoji} />
    </div>
  );
}

/**
 * The tools of the composer's row: what a post holds marks its tool. The drafts' menu is the last: it keeps the post
 * as a draft, opens the drafts and, while something is written, discards it (with Undo, as Escape does).
 */
function Glyphs({ w, holds, drafts, onDiscard }: { w: Words; holds: Holds; drafts: Drafts; onDiscard: () => void }) {
  const count = picturesOf(holds);
  return (
    <>
      <IconButton icon="attach" label={w.attach} count={count > 0 ? count : undefined} isDisabled={holds === "poll"} />
      <IconButton icon="poll" label={w.poll} pressed={holds === "poll"} isDisabled={count > 0} />
      <IconButton icon="hidden" label={w.warning} pressed={holds === "warning"} />
      <IconButton icon="public" label={w.audience} />
      <IconButton icon="schedule" label={w.schedule} />
      <ToolText label={w.language}>{w.language}</ToolText>
      <MenuButton icon="drafts" label={w.drafts} align="start" open={drafts.open} onOpenChange={drafts.onOpenChange}>
        <MenuGroup>
          <MenuItem id="save" icon="saveDraft">
            {w.saveDraft}
          </MenuItem>
          <MenuItem id="drafts" icon="drafts">
            {w.openDrafts}
          </MenuItem>
        </MenuGroup>
        {textOf(w, holds) !== "" && (
          <MenuGroup>
            <MenuItem id="discard" icon="delete" onAction={onDiscard}>
              {w.discard}
            </MenuItem>
          </MenuGroup>
        )}
      </MenuButton>
    </>
  );
}

/** The count of what is left before the limit. */
function Count({ text }: { text: string }) {
  const left = limit - Array.from(text).length;
  return <CharCount left={left} near={20} label={String(left)} />;
}

/** The count, and Post, busy while the post is in flight. */
function Sends({ w, text, onPost }: { w: Words; text: string; onPost: () => void }) {
  const { flight } = use(Answers);
  return (
    <>
      <Count text={text} />
      <Button kind="primary" size="timeline" busy={flight === "busy"} isDisabled={text === ""} onPress={onPost}>
        {w.post}
      </Button>
    </>
  );
}

/** A post that got no answer: the dialog's alert, directly over the row that sent it, outside what scrolls. */
function Unsent({ w }: { w: Words }) {
  const { flight } = use(Answers);
  if (flight !== "failed") return null;
  return (
    <div style={{ marginBlockEnd: "var(--entry-gap)" }}>
      <FormAlert>{w.failed}</FormAlert>
    </div>
  );
}

/** The images attached, as the composer lists them, and the checkbox that marks them sensitive. */
function Pictures({ w, count }: { w: Words; count: number }) {
  return (
    <>
      <AttachmentList>
        {pictures.slice(0, count).map((src, i) => (
          <AttachmentRow
            key={i}
            src={src}
            state="ready"
            status=""
            description={w.alts[i] ?? ""}
            onDescription={noop}
            descriptionLabel={w.description}
            placeholder={w.descriptionHint}
            missing={w.alts[i] === "" ? { text: w.noDescription, required: false } : undefined}
            removeLabel={w.remove}
            onRemove={noop}
          />
        ))}
      </AttachmentList>
      <CheckField
        id="composer-on-screen-sensitive"
        name="sensitive"
        value="1"
        label={w.sensitive}
        checked={false}
        onChange={noop}
      />
    </>
  );
}

/** The poll, as the composer's card of it. */
function Asked({ w }: { w: Words }) {
  return (
    <PollCard title={w.pollTitle} removeLabel={w.pollOff} onRemove={noop}>
      <PollOptions add={{ label: w.addOption, onPress: noop }}>
        {w.options.map((option, i) => (
          <PollOption
            key={option}
            value={option}
            onChange={noop}
            label={w.option(i + 1)}
            multiple={false}
            maxLength={50}
            remove={{ label: w.removeOption(i + 1), onPress: noop }}
          />
        ))}
      </PollOptions>
      <PollSettings>
        <ChoiceSelect
          label={w.endsIn}
          icon="time"
          value={w.ends}
          items={[{ id: "3", icon: "time", label: w.days }]}
          chosen="3"
          onChoose={noop}
        />
        <CheckField
          id="composer-on-screen-multiple"
          name="multiple"
          value="1"
          label={w.multiple}
          checked={false}
          onChange={noop}
        />
        <CheckField
          id="composer-on-screen-hide"
          name="hide_totals"
          value="1"
          label={w.hideTotals}
          checked
          onChange={noop}
        />
      </PollSettings>
    </PollCard>
  );
}

const wholeStyle: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "var(--entry-gap)",
  minBlockSize: 0,
};

/** What is written scrolls inside the composer where it is cut. */
const bodyStyle: CSSProperties = { flex: "0 1 auto", minBlockSize: 0, overflowY: "auto" };

/** The composer's parts, one over the other; the row and the sign of a cut stack over what is written. */
const partsStyle: CSSProperties = { ...wholeStyle, position: "relative", isolation: "isolate" };

/**
 * The row of the tools and Post, over what is written where that is cut: on the page's surface as far as the bar's
 * edges, so that of the sign under it only what falls on what is written shows.
 */
const rowStyle: CSSProperties = {
  position: "relative",
  zIndex: 2,
  marginInline: "calc(-1 * var(--shell-inset))",
  marginBlockEnd: "calc(-1 * var(--shell-inset))",
  paddingInline: "var(--shell-inset)",
  paddingBlockEnd: "var(--shell-inset)",
  background: "var(--color-surface)",
};

/**
 * The sign that more is written than shows: a shadow over the row's upper edge, cast on what scrolls under it, as
 * firm as the one the composer casts on the timeline, fading out toward the column's edges. It is cast by a box
 * behind the row, narrower than the column.
 */
const cutStyle: CSSProperties = {
  position: "absolute",
  insetBlockEnd: 0,
  insetInline: "calc(2 * var(--shell-inset))",
  zIndex: 1,
  blockSize: "var(--control-timeline-height)",
  boxShadow: "var(--shadow-bar), var(--shadow-bar), var(--shadow-bar)",
  pointerEvents: "none",
};

/**
 * The composer whole: the content warning, the text with the emoji picker's button at its first line's end, the
 * images or the poll, and the row of the tools, the count and Post. No head and no surface of its own: its text's
 * field marks it. `room`, how tall what is written may show; `onTall` hears how tall it is.
 */
function Whole({
  w,
  holds,
  caret,
  drafts,
  hears,
  room,
  onTall,
}: {
  w: Words;
  holds: Holds;
  caret: boolean;
  drafts: Drafts;
  hears: Hears;
  room: string | undefined;
  onTall: (tall: number) => void;
}) {
  const text = textOf(w, holds);
  const count = picturesOf(holds);
  const body = useRef<HTMLDivElement>(null);
  const written = useRef<HTMLDivElement>(null);
  // Whether what is written is taller than the room it has, so that it scrolls under the row.
  const [more, setMore] = useState(false);
  useLayoutEffect(() => {
    const [around, within] = [body.current, written.current];
    if (!around || !within) return;
    const read = () => {
      setMore(within.offsetHeight > around.clientHeight + 1);
      onTall(within.offsetHeight);
    };
    read();
    const sized = new ResizeObserver(read);
    sized.observe(around);
    sized.observe(within);
    return () => {
      sized.disconnect();
    };
  }, [onTall]);
  return (
    <section className="text-body" style={partsStyle} aria-label={w.newPost}>
      <div ref={body} style={{ ...bodyStyle, maxBlockSize: room }}>
        <div ref={written} style={wholeStyle}>
          {holds === "warning" && (
            <WarningField>
              <span style={{ flex: "1 1 0", minInlineSize: 0 }}>{w.warned}</span>
            </WarningField>
          )}
          <Text w={w} text={text} caret={caret} onCaret={hears.onCaret} />
          {count > 0 && <Pictures w={w} count={count} />}
          {holds === "poll" && <Asked w={w} />}
        </div>
      </div>
      {more && <div style={cutStyle} />}
      <div style={rowStyle}>
        <Unsent w={w} />
        <Row align="center" gap="entry-caption">
          <Row grow wrap align="center" bleedStart="icon-button-inline">
            <Glyphs w={w} holds={holds} drafts={drafts} onDiscard={hears.onDiscard} />
          </Row>
          <Sends w={w} text={text} onPost={hears.onPost} />
        </Row>
      </div>
    </section>
  );
}

/** The room the composer takes besides what is written: over it, under it, and its row with the gap over that. */
const besides = "var(--shell-gap) + var(--shell-inset) + var(--entry-gap) + var(--control-timeline-height)";

/** How far the timeline scrolls before the composer is held: the room over it, all but an inset. */
const before = "(var(--shell-gap) - var(--shell-inset))";

/**
 * Where the composer is held: at the head of the main column, while the timeline scrolls under it; of the room over
 * it, all but an inset scrolls away. It keeps the room of the composer whole, so that the timeline does not move as
 * the composer is cut, and takes no press where the composer is not.
 */
const pinStyle: CSSProperties = {
  position: "sticky",
  insetBlockStart: `calc(-1 * ${before})`,
  zIndex: 2,
  marginBlockStart: "calc(-1 * var(--shell-gap))",
  marginBlockEnd: "calc(var(--feed-gap) - var(--shell-inset))",
  marginInline: "calc(-1 * var(--shell-inset))",
  pointerEvents: "none",
};

/** The composer's bar, on the page's surface, an inset wider than the column, so that nothing shows beside it. */
const barStyle: CSSProperties = {
  position: "relative",
  boxSizing: "border-box",
  paddingBlockStart: "var(--shell-gap)",
  paddingBlockEnd: "var(--shell-inset)",
  paddingInline: "var(--shell-inset)",
  background: "var(--color-surface)",
  pointerEvents: "auto",
};

/**
 * Posts pass under it: a shadow under its lower edge alone holds it apart from them, firmer than a menu's, whose own
 * lets a row of glyphs under it read as one with the composer's. It is cast by a box behind the bar, narrower than
 * the column, so that it fades out toward the column's edges and nothing of it shows beside the bar.
 */
const edgeStyle: CSSProperties = {
  position: "absolute",
  insetBlockEnd: 0,
  insetInline: "calc(1.5 * var(--shell-inset))",
  zIndex: -1,
  blockSize: "var(--shell-edge)",
  boxShadow: "var(--shadow-overlay), var(--shadow-overlay)",
};

/**
 * How far the timeline has scrolled, a length the page's scroller holds: written as it scrolls, so that the cut of a
 * tall composer is laid out in the frame of the scroll, where a state would land a frame late.
 */
const scrolledBy = "--composer-on-screen-scrolled";

/**
 * The composer where it stands: whole at the head of the timeline, however tall; as the timeline scrolls, its lower
 * edge goes up with the first post until the composer is half the viewport tall, and it is held there, what is
 * written cut at its end, under the row; it is whole again as the reader comes back to the head.
 */
function Held({
  w,
  holds,
  caret,
  drafts,
  hears,
  under,
}: {
  w: Words;
  holds: Holds;
  caret: boolean;
  drafts: Drafts;
  hears: Hears;
  /** Whether the timeline has scrolled at all, so that posts pass under the composer. */
  under: boolean;
}) {
  // How tall what is written is, in px.
  const [tall, setTall] = useState<number>();
  const room =
    tall === undefined
      ? undefined
      : `max(calc(50dvh - (${besides})), calc(${String(tall)}px - max(0px, var(${scrolledBy}, 0px) - ${before})))`;
  return (
    <div style={tall === undefined ? pinStyle : { ...pinStyle, minBlockSize: `calc(${String(tall)}px + ${besides})` }}>
      <div style={barStyle}>
        {under && <div style={edgeStyle} />}
        <Whole w={w} holds={holds} caret={caret} drafts={drafts} hears={hears} room={room} onTall={setTall} />
      </div>
    </div>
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
      {postsOf(w, own).map((p) => {
        // By its hour, so that the reader's own is a new one at the head, and the browser keeps the rest in place.
        const id = `composer-on-screen-post-${String(p.hours)}`;
        return (
          <Entry key={id} labelledBy={id}>
            <Byline
              avatar={<Avatar name={p.name} src={p.avatar} size="post" decorative />}
              name={p.name}
              nameId={id}
              handle={p.handle}
              end={
                <Stamp
                  glyph={{ icon: "public", label: w.public }}
                  date={new Date(now - p.hours * 3_600_000 - aMinute)}
                />
              }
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
            <SectionLine key={title} href="#event" title={title} caption={w.dates[i]} />
          ))}
        </SectionList>
      </FrameSection>
    </>
  );
}

const railQuery = `(width < ${String(breakpoint.desktop)}rem)`;

/** Whether the frame's side is the rail of glyphs, narrower than `desktop`; following it as it changes. */
function useRail(): boolean {
  const [rail, setRail] = useState(() => window.matchMedia(railQuery).matches);
  useEffect(() => {
    const list = window.matchMedia(railQuery);
    const read = () => {
      setRail(list.matches);
    };
    list.addEventListener("change", read);
    return () => {
      list.removeEventListener("change", read);
    };
  }, []);
  return rail;
}

/** New post in the rail on Home: its glyph with no tile, as the places under it stand. */
const glyphStyle: CSSProperties = {
  display: "flex",
  alignItems: "center",
  justifyContent: "center",
  boxSizing: "border-box",
  inlineSize: "100%",
  blockSize: "var(--shell-item)",
  margin: 0,
  padding: 0,
  border: 0,
  background: "none",
  color: "var(--color-muted-text)",
  cursor: "pointer",
};

/**
 * The state of the composer on the screen: what it holds, whether the caret is in it, whether the timeline has
 * scrolled under it, and the notice in the dock: that a post went from further down, or that one was discarded.
 */
type Composing = { holds: Holds; caret: boolean; under: boolean; notice: "sent" | "discarded" | undefined };

/** A screen of the app in the frame: on Home, from `tablet`, the composer held at the head of the main column. */
function Screen({
  at,
  composing,
  drafts,
  hears,
  onBlur,
  onNewPost,
  onShow,
  onUndo,
}: {
  at: Scene["at"];
  composing: Composing;
  drafts: Drafts;
  hears: Hears;
  /** A press on the timeline: the caret leaves the composer. */
  onBlur: () => void;
  /** New post of the rail, the sidebar and a phone's floating action; `reaches`, whether it leads to the composer. */
  onNewPost: (reaches: boolean) => void;
  /** Show of the notice of a post sent from further down: to the head of the timeline, where the post is. */
  onShow: () => void;
  /** Undo of the notice of a discarded post: the post is in the composer again. */
  onUndo: () => void;
}) {
  const { locale } = useLocale();
  const w = words[locale.startsWith("ja") ? "ja" : "en"];
  const phone = useNarrowViewport();
  const rail = useRail();
  const { holds, caret, under, notice } = composing;
  const stands = !phone && at === "home";
  const press = () => {
    onNewPost(stands);
  };
  // On Home it only gives the composer the caret, so Post alone is the primary action there: tonal in the sidebar,
  // and in the rail, where a tile beside the composer's field reads as a part of it, the glyph alone.
  const newPost =
    stands && rail ? (
      <button type="button" style={glyphStyle} aria-label={w.newPost} onClick={press}>
        <Icon name="compose" place="navigation" />
      </button>
    ) : (
      <FrameAction icon="compose" label={w.newPost} secondary={stands} onPress={press} />
    );
  return (
    <Frame>
      <FrameSide label={w.navigation}>
        <FrameMark href="#" label={fakeHost} light={wordmarkLight} dark={wordmarkDark} />
        {newPost}
        <PlaceItems w={w} at={at} />
      </FrameSide>
      <FrameMain>
        <FrameHeading>{w.places[at]}</FrameHeading>
        {stands && <Held w={w} holds={holds} caret={caret} drafts={drafts} hears={hears} under={under} />}
        <div onPointerDown={onBlur}>
          {at === "notifications" ? <Notifications w={w} /> : <Timeline w={w} own={stands && holds === "posted"} />}
        </div>
      </FrameMain>
      <FrameAside label={w.around}>
        <Around w={w} />
      </FrameAside>
      <FrameDock
        label={w.navigation}
        tabs={<PlaceItems w={w} at={at} />}
        action={at === "home" ? newPost : undefined}
        toasts={
          notice === "sent" ? (
            <Toast action={w.show} onAction={onShow}>
              {w.sent}
            </Toast>
          ) : (
            notice === "discarded" && (
              <Toast action={w.undo} onAction={onUndo}>
                {w.discarded}
              </Toast>
            )
          )
        }
      />
    </Frame>
  );
}

// --- The story: the screen as the reader scrolled it, and the app's composer over it ------------------------------

const target: ComposeTarget = { kind: "new" };

function OnScreen({ scene }: { scene: Scene }) {
  const phone = useNarrowViewport();
  const [holds, setHolds] = useState(scene.holds);
  const [caret, setCaret] = useState(scene.caret === true);
  const far = scene.down === true ? downPx : (scene.down ?? 0);
  // Whether the timeline has scrolled: past its head, posts pass under the composer.
  const [under, setUnder] = useState(far > 0);
  // The notice in the dock: of a post sent from further down, where it lands out of sight, or of a discarded one.
  const [notice, setNotice] = useState<Composing["notice"]>(far > 0 && scene.holds === "posted" ? "sent" : undefined);
  // Whether that notice came of a press, and so passes; a scene's stays to be looked at.
  const passes = useRef(false);
  // What a discarded post held, for Undo.
  const [discarded, setDiscarded] = useState<Holds>("rest");
  // How the post sent from the composer goes.
  const [flight, setFlight] = useState<Flight>(scene.failed ? "failed" : undefined);
  const [menu, setMenu] = useState(scene.menu === true);
  // The app's own composer, over the page: where New post does not lead to the one on the screen.
  const [dialog, setDialog] = useState(false);
  const [data] = useState(() => {
    const fake = createFakeApi({});
    return createAppData(createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: fake.serve }));
  });
  const page = useRef<HTMLDivElement>(null);
  const follow = () => {
    const top = page.current?.scrollTop ?? 0;
    page.current?.style.setProperty(scrolledBy, `${String(top)}px`);
    setUnder(top > 0);
    // Back at the head by the reader's own scroll, the notice of the post has nothing left to show.
    if (top === 0) setNotice((n) => (n === "sent" ? undefined : n));
  };
  // A scene further down the timeline starts there.
  useLayoutEffect(() => {
    if (page.current === null || far === 0) return;
    page.current.scrollTop = far;
    page.current.style.setProperty(scrolledBy, `${String(far)}px`);
  }, [far]);
  const written = holds !== "rest" && holds !== "posted";
  // The caret goes to the composer's text from a press elsewhere (New post, Undo), the page not scrolling.
  const toText = () => {
    setCaret(true);
    page.current?.querySelector<HTMLElement>('[role="textbox"]')?.focus({ preventScroll: true });
  };
  const discard = () => {
    passes.current = true;
    setDiscarded(holds);
    setHolds("rest");
    setFlight(undefined);
    setNotice("discarded");
  };
  const hears: Hears = {
    onCaret: () => {
      setCaret(true);
      setHolds((h) => (h === "rest" || h === "posted" ? "writing" : h));
    },
    // With something written Escape discards it and the caret stays; with nothing written the focus goes on into
    // the timeline, to the first post whole under the composer. In flight it does nothing.
    onEscape: () => {
      if (flight === "busy") return;
      if (written) {
        discard();
        return;
      }
      setCaret(false);
      const edge = page.current?.querySelector("section")?.getBoundingClientRect().bottom ?? 0;
      Array.from(page.current?.querySelectorAll<HTMLElement>("[data-entry]") ?? [])
        .find((post) => post.getBoundingClientRect().top >= edge)
        ?.focus({ preventScroll: true });
    },
    onPost: () => {
      if (written && flight !== "busy") setFlight("busy");
    },
    onDiscard: () => {
      if (flight === "busy") return;
      setCaret(false);
      discard();
    },
  };
  // The post in flight lands after a moment: the composer is at rest and the post at the head of the timeline in one
  // paint; further down, what the reader reads stays where it is, as the browser anchors the scroll. Where it landed
  // is read once the composer has emptied: a timeline scrolled less far than the composer shrank by is at its head,
  // and the post shows. The caret leaves, and the focus goes to the heading, the page not scrolling.
  useEffect(() => {
    if (flight !== "busy") return;
    const landing = setTimeout(() => {
      passes.current = true;
      flushSync(() => {
        setFlight(undefined);
        setCaret(false);
        setHolds("posted");
      });
      setNotice((page.current?.scrollTop ?? 0) > 0 ? "sent" : undefined);
      focusFrameHeading(document);
    }, flightMs);
    return () => {
      clearTimeout(landing);
    };
  }, [flight]);
  // The notice passes.
  useEffect(() => {
    if (notice === undefined || !passes.current) return;
    const passing = setTimeout(() => {
      setNotice(undefined);
    }, noticeMs);
    return () => {
      clearTimeout(passing);
    };
  }, [notice]);
  return (
    <AppDataProvider data={data}>
      <MenuSheet sheet={phone}>
        <Answers value={{ flight, onEscape: hears.onEscape, onPost: hears.onPost }}>
          <div ref={page} style={{ blockSize: "100dvh", overflowY: "auto" }} onScroll={follow}>
            <Screen
              at={scene.at}
              composing={{ holds, caret, under, notice }}
              drafts={{ open: menu, onOpenChange: setMenu }}
              hears={hears}
              onBlur={() => {
                setCaret(false);
              }}
              onNewPost={(reaches) => {
                if (reaches) {
                  hears.onCaret();
                  toText();
                } else setDialog(true);
              }}
              // As the new posts' button goes: gliding unless the app moves less, the focus to the heading.
              onShow={() => {
                setNotice(undefined);
                page.current?.scrollTo({ top: 0, behavior: motionReduced(document) ? "instant" : "smooth" });
                focusFrameHeading(document);
              }}
              // The whole post is back, and the caret with it.
              onUndo={() => {
                setNotice(undefined);
                setHolds(discarded);
                toText();
              }}
            />
          </div>
        </Answers>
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
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  render: (_, { id, parameters }) => <OnScreen key={id} scene={sceneOf(parameters)} />,
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Home, before the reader writes: the composer live at the head of the main column, its tools and Post there. */
export const AtRest: Story = { parameters: { scene: { holds: "rest", at: "home" } } };
/** The reader writes: the text where the placeholder stood, the count, and Post. */
export const Writing: Story = { parameters: { scene: { holds: "writing", caret: true, at: "home" } } };
/** A text with an image: its row of the thumbnail and the description, whose cross removes it. */
export const WithImage: Story = { parameters: { scene: { holds: "image", caret: true, at: "home" } } };
/** Four images, as many as a post takes: at the head of the timeline the composer shows them all. */
export const FourImages: Story = { parameters: { scene: { holds: "images", caret: true, at: "home" } } };
/** A poll: its card under the text. */
export const Poll: Story = { parameters: { scene: { holds: "poll", caret: true, at: "home" } } };
/** A content warning: its band over the text. */
export const ContentWarning: Story = { parameters: { scene: { holds: "warning", caret: true, at: "home" } } };
/** A long post, near the limit. */
export const LongPost: Story = { parameters: { scene: { holds: "long", caret: true, at: "home" } } };
/** Just after posting: the composer at rest again, the post right under it. */
export const Posted: Story = { parameters: { scene: { holds: "posted", at: "home" } } };
/** Further down the home timeline, nothing written, the caret not in it: the composer whole, as at the top. */
export const FurtherDown: Story = { parameters: { scene: { holds: "rest", at: "home", down: true } } };
/** Further down, a post with four images written and left there: the caret is not in the composer. */
export const FurtherDownWritten: Story = { parameters: { scene: { holds: "images", at: "home", down: true } } };
/** Further down, writing that post: the caret is in the composer. */
export const FurtherDownWriting: Story = {
  parameters: { scene: { holds: "images", caret: true, at: "home", down: true } },
};
/** Further down, the tallest post there is, the caret in it: a long text and four images, cut at half the viewport. */
export const FurtherDownTallest: Story = {
  parameters: { scene: { holds: "tallest", caret: true, at: "home", down: true } },
};
/** A little down, a post half under the composer's lower edge: what holds the edge against the text under it. */
export const UnderTheEdge: Story = { parameters: { scene: { holds: "rest", at: "home", down: 96 } } };
/** A little down with four images written: the composer's lower edge goes up with the timeline, the images cut. */
export const ScrollingTall: Story = { parameters: { scene: { holds: "images", at: "home", down: 96 } } };
/** Further down, the drafts' menu open on that post: Discard empties the composer, with Undo in the dock. */
export const FurtherDownDiscarding: Story = {
  parameters: { scene: { holds: "images", at: "home", down: true, menu: true } },
};
/** A post that got no answer: Post at rest again, the alert directly over the row, what is written still there. */
export const PostUnsent: Story = { parameters: { scene: { holds: "writing", caret: true, at: "home", failed: true } } };
/** Further down, just after posting: the composer empty in place, the timeline where it was, and the notice. */
export const FurtherDownPosted: Story = { parameters: { scene: { holds: "posted", at: "home", down: true } } };
/** Another timeline (the local one): the composer is Home's alone, where every post of the reader's lands. */
export const AnotherTimeline: Story = { parameters: { scene: { holds: "rest", at: "local" } } };
/** Another screen (the notifications): the composer is Home's alone, and New post, the accent's, opens the dialog. */
export const Elsewhere: Story = { parameters: { scene: { holds: "rest", at: "notifications" } } };
