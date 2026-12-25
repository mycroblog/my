// SPDX-License-Identifier: AGPL-3.0-only

// The composer always on the screen (#4214): an option of the reader's, off by default, that from `tablet` keeps the
// composer at the head of the home timeline, live at rest: its text takes the caret by a press in it or by New post,
// its tools and Post are there, and nothing opens it. It stays at the head of the main column while the timeline
// scrolls under it, on the page's surface, a shadow under its lower edge alone while posts pass under it. It wears no
// head (no title, no close); an image's cross removes that image, and a written post is cleared by emptying it or by
// Escape (discarded, with Undo), or kept by the drafts' menu, the last of its tools. It is never taller than half the
// viewport: past that, what is written (the warning, the text, the images or the poll) scrolls inside it, over the row
// of its tools and Post. It is Home's alone: on another screen, and on a phone, where nothing changes, New post opens
// the app's own composer, as today; on Home New post only gives it the caret, so it is tonal there. Not built yet:
// the frame is the design system's, with sample places and sample posts; the composer is drawn from the parts of the
// app's own and writes nothing: a press in its text writes the sample, a press on the timeline takes the caret out,
// Post posts. The page scrolls inside the story, a screenful tall, so that what is held in view shows where it is.
//
// What it is while the reader is further down the timeline and the caret is not in it is the decider's pick
// (`composer-on-screen-rest`):
//
// - whole: as at the top, at every moment: the text's room of two lines and the row under it, and all that is written.
// - row: one row, the text's first line, the tools and Post; whole again while the caret is in it, and the first press
//   on the timeline under it then only folds it to its row again, opening nothing.
//
// A post sent from further down lands out of sight: the composer empties in place, the timeline does not move, and a
// notice in the dock says the post went, for a moment, with the way to it.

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
  MenuSheet,
  NavItem,
  NavList,
  PollSettings,
  Row,
  SectionLine,
  SectionList,
  Toast,
  Stamp,
  ToolText,
  useLocale,
  WarningField,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import { breakpoint } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
import { createFakeApi, fakeHost, fakeOrigin } from "@my/e2e/fake";
import { createClient } from "@mycroblog/mykit";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { useNarrowViewport } from "./shell/viewport";

/** What the composer is while the reader is further down the timeline and the caret is not in it. */
type Lowers = "whole" | "row";

/**
 * What the composer holds: nothing; a text; a text and an image; a text and four images; a poll; a content warning
 * over a text; a long text; nothing again, just after a post.
 */
type Holds = "rest" | "writing" | "image" | "images" | "poll" | "warning" | "long" | "tallest" | "posted";

/**
 * A scene of a story: what the composer holds, whether the caret is in it, the screen the reader is on, and whether
 * they scrolled further down it.
 */
type Scene = { holds: Holds; caret?: true; at: "home" | "local" | "notifications"; down?: true };

// Placeholders of the copy role's words, the catalog's where it has them.
const words = {
  en: {
    navigation: "Main",
    around: "Server activity",
    newPost: "New post",
    placeholder: "What's on your mind?",
    post: "Post",
    sent: "Posted",
    show: "Show",
    drafts: "Drafts",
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
    show: "見る",
    drafts: "下書き",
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

/** How far down the timeline the reader of a scene further down scrolled. */
const downPx = 1400;

/** How long the notice of a post sent from further down stays. */
const noticeMs = 6000;

/** How far the timeline scrolls under the composer before it lowers to one row: about the room that frees. */
const lowersPx = 64;

/** The character limit the count counts down from. */
const limit = 500;

// --- The composer, drawn ------------------------------------------------------------------------------------------

/** What the drawn composer hears: a press in its text, and its Post. */
type Hears = { onCaret: () => void; onPost: () => void };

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
 * The text of the post, a field on the raised surface that starts where it starts at rest: the placeholder, muted, or
 * what is written, the caret where it is; `lines`, the room it keeps, or, on one line, its first line alone.
 */
function Text({
  w,
  text,
  caret,
  lines,
  onCaret,
}: {
  w: Words;
  text: string;
  caret: boolean;
  lines: 1 | 2;
  onCaret: () => void;
}) {
  const one: CSSProperties = lines === 1 ? { whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" } : {};
  return (
    <div style={{ ...fieldStyle, alignItems: lines === 1 ? "center" : "start" }}>
      <p
        role="textbox"
        aria-multiline="true"
        aria-label={w.newPost}
        aria-placeholder={w.placeholder}
        tabIndex={0}
        style={{ ...textStyle, ...one, minBlockSize: linesOf(lines) }}
        onPointerDown={onCaret}
      >
        {text === "" && !caret && <span style={{ color: "var(--color-muted-text)" }}>{w.placeholder}</span>}
        {text}
        {caret && <span style={caretStyle} aria-hidden="true" />}
      </p>
      {lines > 1 && <IconButton icon="emoji" label={w.emoji} />}
    </div>
  );
}

/** The tools of the composer's row, the drafts' menu the last: what a post holds marks its tool. */
function Glyphs({ w, holds }: { w: Words; holds: Holds }) {
  const count = picturesOf(holds);
  return (
    <>
      <IconButton icon="attach" label={w.attach} count={count > 0 ? count : undefined} isDisabled={holds === "poll"} />
      <IconButton icon="poll" label={w.poll} pressed={holds === "poll"} isDisabled={count > 0} />
      <IconButton icon="hidden" label={w.warning} pressed={holds === "warning"} />
      <IconButton icon="public" label={w.audience} />
      <IconButton icon="schedule" label={w.schedule} />
      <ToolText label={w.language}>{w.language}</ToolText>
      <IconButton icon="drafts" label={w.drafts} />
    </>
  );
}

/** The count of what is left before the limit. */
function Count({ text }: { text: string }) {
  const left = limit - Array.from(text).length;
  return <CharCount left={left} near={20} label={String(left)} />;
}

/** The count, and Post. */
function Sends({ w, text, onPost }: { w: Words; text: string; onPost: () => void }) {
  return (
    <>
      <Count text={text} />
      <Button kind="primary" size="timeline" isDisabled={text === ""} onPress={onPost}>
        {w.post}
      </Button>
    </>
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

/** What is written scrolls inside the composer once it may grow no taller. */
const bodyStyle: CSSProperties = { ...wholeStyle, flex: "0 1 auto", overflowY: "auto" };

/** The row of the tools and Post while what is written scrolls under it: a shadow over its upper edge alone. */
const rowOverStyle: CSSProperties = {
  position: "relative",
  paddingBlockStart: "var(--entry-gap)",
  background: "var(--color-surface)",
  boxShadow: "var(--shadow-bar)",
  clipPath: "inset(-3rem 0 0 0)",
};

/**
 * The composer whole: the content warning, the text with the emoji picker's button at its first line's end, the
 * images or the poll, and the row of the tools, the count and Post. No head and no surface of its own: its text's
 * field marks it.
 */
function Whole({ w, holds, caret, hears }: { w: Words; holds: Holds; caret: boolean; hears: Hears }) {
  const text = textOf(w, holds);
  const count = picturesOf(holds);
  const body = useRef<HTMLDivElement>(null);
  // Whether what is written is taller than the room the composer may take, so that it scrolls under the row.
  const [more, setMore] = useState(false);
  useLayoutEffect(() => {
    const el = body.current;
    if (!el) return;
    const read = () => {
      setMore(el.scrollHeight > el.clientHeight + 1);
    };
    read();
    const sized = new ResizeObserver(read);
    sized.observe(el);
    return () => {
      sized.disconnect();
    };
  }, [holds]);
  return (
    <section className="text-body" style={wholeStyle} aria-label={w.newPost}>
      <div ref={body} style={bodyStyle}>
        {holds === "warning" && (
          <WarningField>
            <span style={{ flex: "1 1 0", minInlineSize: 0 }}>{w.warned}</span>
          </WarningField>
        )}
        <Text w={w} text={text} caret={caret} lines={2} onCaret={hears.onCaret} />
        {count > 0 && <Pictures w={w} count={count} />}
        {holds === "poll" && <Asked w={w} />}
      </div>
      <div style={more ? rowOverStyle : undefined}>
        <Row align="center" gap="entry-caption">
          <Row grow wrap align="center" bleedStart="icon-button-inline">
            <Glyphs w={w} holds={holds} />
          </Row>
          <Sends w={w} text={text} onPost={hears.onPost} />
        </Row>
      </div>
    </section>
  );
}

/**
 * The composer on one row, held over the timeline while the caret is not in it: the first line of its text, the
 * tools, and Post; the count comes back with the caret. A press in the text gives it the caret, and it is whole again.
 */
function OneRow({ w, holds, hears }: { w: Words; holds: Holds; hears: Hears }) {
  const text = textOf(w, holds);
  return (
    <section
      className="text-body"
      style={{ display: "flex", alignItems: "center", gap: "var(--entry-caption-gap)" }}
      aria-label={w.newPost}
    >
      <Text w={w} text={text} caret={false} lines={1} onCaret={hears.onCaret} />
      <Row as="span" inline rigid align="center">
        <Glyphs w={w} holds={holds} />
      </Row>
      <Button kind="primary" size="timeline" isDisabled={text === ""} onPress={hears.onPost}>
        {w.post}
      </Button>
    </section>
  );
}

/** The room the composer takes at rest, whole, with the room it keeps over and under it. */
const restRoom = `calc(var(--shell-gap) + 2 * var(--composer-field-block) + ${linesOf(2)} + var(--entry-gap) + var(--control-timeline-height) + var(--shell-inset))`;

/**
 * Where the composer is held: at the head of the main column, while the timeline scrolls under it; of the room over
 * it, all but an inset scrolls away. It keeps a press off what shows under the room it frees on one row.
 */
const pinStyle: CSSProperties = {
  position: "sticky",
  insetBlockStart: "calc(var(--shell-inset) - var(--shell-gap))",
  zIndex: 2,
  marginBlockStart: "calc(-1 * var(--shell-gap))",
  marginBlockEnd: "calc(var(--feed-gap) - var(--shell-inset))",
  marginInline: "calc(-1 * var(--shell-inset))",
  pointerEvents: "none",
};

/** The composer's bar, on the page's surface, an inset wider than the column, never taller than half the viewport. */
const barStyle: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  boxSizing: "border-box",
  maxBlockSize: "50dvh",
  paddingBlockStart: "var(--shell-gap)",
  paddingBlockEnd: "var(--shell-inset)",
  paddingInline: "var(--shell-inset)",
  background: "var(--color-surface)",
  pointerEvents: "auto",
};

/**
 * Posts pass under it: a shadow under its lower edge alone holds it apart from them, firmer than a menu's, whose own
 * lets a row of glyphs under it read as one with the composer's.
 */
const overStyle: CSSProperties = {
  ...barStyle,
  boxShadow: "var(--shadow-overlay), var(--shadow-overlay)",
  clipPath: "inset(0 1px -3rem 1px)",
};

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

/** Over the timeline while the composer is open over it: a press there only folds the composer. */
const foldStyle: CSSProperties = { position: "absolute", inset: 0, zIndex: 1 };

/**
 * The state of the composer on the screen: what it holds, whether the caret is in it, whether posts pass under it,
 * and whether the reader is further down the timeline.
 */
type Composing = { holds: Holds; caret: boolean; under: boolean; down: boolean; sent: boolean };

/** A screen of the app in the frame: on Home, from `tablet`, the composer held at the head of the main column. */
function Screen({
  lowers,
  at,
  composing,
  hears,
  onBlur,
  onNewPost,
  onShow,
}: {
  lowers: Lowers;
  at: Scene["at"];
  composing: Composing;
  hears: Hears;
  /** A press on the timeline: the caret leaves the composer. */
  onBlur: () => void;
  /** New post of the rail, the sidebar and a phone's floating action; `reaches`, whether it leads to the composer. */
  onNewPost: (reaches: boolean) => void;
  /** Show of the notice of a post sent from further down: to the head of the timeline, where the post is. */
  onShow: () => void;
}) {
  const { locale } = useLocale();
  const w = words[locale.startsWith("ja") ? "ja" : "en"];
  const phone = useNarrowViewport();
  const rail = useRail();
  const { holds, caret, under, down, sent } = composing;
  const stands = !phone && at === "home";
  const row = lowers === "row" && down && !caret;
  // Open over the timeline, where one row would do: the first press on the timeline only folds it.
  const folds = stands && lowers === "row" && down && caret;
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
        {stands && (
          // On one row it keeps the room it takes whole at rest, so that the timeline does not move as it lowers.
          <div style={row ? { ...pinStyle, minBlockSize: restRoom } : pinStyle}>
            <div style={under ? overStyle : barStyle}>
              {row ? (
                <OneRow w={w} holds={holds} hears={hears} />
              ) : (
                <Whole w={w} holds={holds} caret={caret} hears={hears} />
              )}
            </div>
          </div>
        )}
        <div style={{ position: "relative" }} onPointerDown={onBlur}>
          {at === "notifications" ? <Notifications w={w} /> : <Timeline w={w} own={stands && holds === "posted"} />}
          {folds && <div style={foldStyle} />}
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
          sent && (
            <Toast action={w.show} onAction={onShow}>
              {w.sent}
            </Toast>
          )
        }
      />
    </Frame>
  );
}

// --- The story: the screen as the variant scrolls it, and the app's composer over it -------------------------------

/** Grays only while the arrangement is settled: the whole page, the composer over it too. */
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

const target: ComposeTarget = { kind: "new" };

function OnScreen({ scene }: { scene: Scene }) {
  useGrays();
  const phone = useNarrowViewport();
  const [holds, setHolds] = useState(scene.holds);
  const [caret, setCaret] = useState(scene.caret === true);
  // Whether posts pass under the composer, and whether the reader is further down than the room it frees on one row.
  const [under, setUnder] = useState(scene.down === true);
  const [down, setDown] = useState(scene.down === true);
  // The notice of a post sent from further down, where it lands out of sight.
  const [sent, setSent] = useState(scene.down === true && scene.holds === "posted");
  // Whether that notice came of a press, and so passes; a scene's stays to be looked at.
  const passes = useRef(false);
  // The app's own composer, over the page: where New post does not lead to the one on the screen.
  const [dialog, setDialog] = useState(false);
  const [data] = useState(() => {
    const fake = createFakeApi({});
    return createAppData(createClient({ server: fakeOrigin, retry: { disabled: true }, fetch: fake.serve }));
  });
  const page = useRef<HTMLDivElement>(null);
  const follow = () => {
    const top = page.current?.scrollTop ?? 0;
    setUnder(top > 0);
    setDown(top > lowersPx);
  };
  // A scene further down the timeline starts there.
  useLayoutEffect(() => {
    if (page.current !== null && scene.down) page.current.scrollTop = downPx;
  }, [scene.down]);
  const hears: Hears = {
    onCaret: () => {
      setCaret(true);
      setHolds((h) => (h === "rest" || h === "posted" ? "writing" : h));
    },
    onPost: () => {
      passes.current = true;
      setCaret(false);
      setHolds("posted");
      setSent(down);
    },
  };
  // The post lands at the head of the timeline; further down, what the reader reads stays where it is, as the
  // browser anchors the scroll. The notice passes.
  useEffect(() => {
    if (!sent || !passes.current) return;
    const passing = setTimeout(() => {
      setSent(false);
    }, noticeMs);
    return () => {
      clearTimeout(passing);
    };
  }, [sent]);
  const shows = (lowers: Lowers): ReactNode => (
    <Screen
      lowers={lowers}
      at={scene.at}
      composing={{ holds, caret, under, down, sent }}
      hears={hears}
      onBlur={() => {
        setCaret(false);
      }}
      onNewPost={(reaches) => {
        if (reaches) hears.onCaret();
        else setDialog(true);
      }}
      onShow={() => {
        setSent(false);
        page.current?.scrollTo({ top: 0 });
      }}
    />
  );
  return (
    <AppDataProvider data={data}>
      <MenuSheet sheet={phone}>
        <div ref={page} style={{ blockSize: "100dvh", overflowY: "auto" }} onScroll={follow}>
          <Options id="composer-on-screen-rest" variants={{ whole: shows("whole"), row: shows("row") }} />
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

/** Home, before the reader writes: the composer live at the head of the main column, its tools and Post there. */
export const AtRest: Story = { parameters: { scene: { holds: "rest", at: "home" } } };
/** The reader writes: the text where the placeholder stood, the count, and Post. */
export const Writing: Story = { parameters: { scene: { holds: "writing", caret: true, at: "home" } } };
/** A text with an image: its row of the thumbnail and the description, whose cross removes it. */
export const WithImage: Story = { parameters: { scene: { holds: "image", caret: true, at: "home" } } };
/** Four images, as many as a post takes: past half the viewport they scroll inside it, over its row. */
export const FourImages: Story = { parameters: { scene: { holds: "images", caret: true, at: "home" } } };
/** A poll: its card under the text. */
export const Poll: Story = { parameters: { scene: { holds: "poll", caret: true, at: "home" } } };
/** A content warning: its band over the text. */
export const ContentWarning: Story = { parameters: { scene: { holds: "warning", caret: true, at: "home" } } };
/** A long post, near the limit. */
export const LongPost: Story = { parameters: { scene: { holds: "long", caret: true, at: "home" } } };
/** Just after posting: the composer at rest again, the post right under it. */
export const Posted: Story = { parameters: { scene: { holds: "posted", at: "home" } } };
/** Further down the home timeline, nothing written, the caret not in it: how much of the composer stays. */
export const FurtherDown: Story = { parameters: { scene: { holds: "rest", at: "home", down: true } } };
/** Further down, a post with four images written and left there: the caret is not in the composer. */
export const FurtherDownWritten: Story = { parameters: { scene: { holds: "images", at: "home", down: true } } };
/** Further down, writing that post: the caret is in the composer. */
export const FurtherDownWriting: Story = {
  parameters: { scene: { holds: "images", caret: true, at: "home", down: true } },
};
/** Further down, the tallest post there is, the caret in it: a long text and four images, in half the viewport. */
export const FurtherDownTallest: Story = {
  parameters: { scene: { holds: "tallest", caret: true, at: "home", down: true } },
};
/** Further down, just after posting: the composer empty in place, the timeline where it was, and the notice. */
export const FurtherDownPosted: Story = { parameters: { scene: { holds: "posted", at: "home", down: true } } };
/** Another timeline (the local one): the composer is Home's alone, where every post of the reader's lands. */
export const AnotherTimeline: Story = { parameters: { scene: { holds: "rest", at: "local" } } };
/** Another screen (the notifications): the composer is Home's alone, and New post, the accent's, opens the dialog. */
export const Elsewhere: Story = { parameters: { scene: { holds: "rest", at: "notifications" } } };
