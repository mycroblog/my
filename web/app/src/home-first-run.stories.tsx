// SPDX-License-Identifier: AGPL-3.0-only

// What a new account sees on Home when there is nothing to read (#3992), as the decider picked (`home-first-run`,
// doors): the placeholder's centred state, its glyph on its disc over one muted sentence, over a group of doors, each
// way on a title over a line that says where it leads, the one to take first on the accent's fill. In the cases of the
// issue: a reader who follows no one on a server that suggests people; on a server that suggests no one, or whose
// suggestions failed; on a one-person server; a reader who follows people whose timeline is still empty; and one who
// has read to the end. Each case leads on only by what the server offers: Find people while it suggests someone, the
// local timeline where others post on it, the federated timeline beside it, and writing a first post everywhere; on a
// one-person server, a search for someone the reader knows. Not built into Home yet: the page around is the app's frame
// drawn from the design system's parts; the words, en or ja by the toolbar's locale, are placeholders of the copy
// role's.

import {
  Avatar,
  Byline,
  Entry,
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  NavItem,
  NavList,
  Placeholder,
  ScreenStack,
  SectionLine,
  SectionList,
  Stamp,
  useLocale,
  type PlaceholderDoor,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";

const host = "my.example";

/**
 * A case of the first-run Home: following no one, with people suggested; with no one suggested (none, or the
 * suggestions failed); on a one-person server; following people whose timeline is still empty; read to the end.
 */
type Case = "suggested" | "none" | "single" | "following" | "end";

const words = {
  en: {
    home: "Home",
    local: "Local",
    notifications: "Notifications",
    search: "Search",
    navigation: "Navigation",
    around: "Server activity",
    newPost: "New post",
    announcements: "Announcements",
    announcement: "Welcome to my.example: read the server rules",
    announcementAge: "2d ago",
    empty: "No posts in your home timeline yet.",
    followingEmpty: "The people you follow have not posted yet.",
    end: "You have read everything.",
    doors: "Ways to start",
    findPeople: "Find people",
    findHint: "Mika, Ren and 3 others are suggested for you",
    localTimeline: "Local timeline",
    localHint: `Public posts from people on ${host}`,
    federatedTimeline: "Federated timeline",
    federatedHint: "Public posts from across the fediverse",
    write: "Write your first post",
    writeHint: "Say hello and introduce yourself",
    writePost: "Write a post",
    writePostHint: "Share what you are up to",
    searchSomeone: "Search for someone",
    searchHint: "Follow someone you know by their address",
    posts: ["The sunset over the bay tonight was something else.", "v0.2 is out: quotes, polls and the new composer."],
  },
  ja: {
    home: "ホーム",
    local: "ローカル",
    notifications: "通知",
    search: "検索",
    navigation: "ナビゲーション",
    around: "サーバーの動き",
    newPost: "新しい投稿",
    announcements: "お知らせ",
    announcement: "my.example へようこそ: サーバーのルールをお読みください",
    announcementAge: "2日前",
    empty: "まだホームタイムラインの投稿はありません。",
    followingEmpty: "フォローしている人の投稿はまだありません。",
    end: "すべて読みました。",
    doors: "はじめかた",
    findPeople: "人を探す",
    findHint: "Mika、Ren ほか 3 人がおすすめ",
    localTimeline: "ローカルタイムライン",
    localHint: `${host} の人の公開投稿`,
    federatedTimeline: "連合タイムライン",
    federatedHint: "フェディバース全体の公開投稿",
    write: "最初の投稿を書く",
    writeHint: "あいさつと自己紹介を書く",
    writePost: "投稿を書く",
    writePostHint: "いまのことを書く",
    searchSomeone: "人を検索する",
    searchHint: "アドレスで知っている人をフォロー",
    posts: ["今夜の湾の夕焼けは格別だった。", "v0.2 を公開しました。引用、投票、新しい投稿欄。"],
  },
};

type Words = (typeof words)["en"];

const useWords = (): Words => (new Intl.Locale(useLocale().locale).language === "ja" ? words.ja : words.en);

const people = [
  { key: "mika", name: "Mika", handle: `@mika@${host}`, avatar: images.dusk },
  { key: "ren", name: "Ren", handle: `@ren@${host}`, avatar: images.logo },
] as const;

const noop = () => undefined;

/**
 * The doors of a case, the one to take first first: Find people while the server suggests someone, else the local
 * timeline, else (a one-person server) writing a first post; only what the server offers.
 */
function doorsOf(c: Case, w: Words): PlaceholderDoor[] {
  const find = { href: "/people", icon: "follow", title: w.findPeople, hint: w.findHint } as const;
  const local = { href: "/local", icon: "local", title: w.localTimeline, hint: w.localHint } as const;
  const federated = {
    href: "/federated",
    icon: "federated",
    title: w.federatedTimeline,
    hint: w.federatedHint,
  } as const;
  const write = { href: "/compose", icon: "compose", title: w.write, hint: w.writeHint } as const;
  const search = { href: "/search", icon: "search", title: w.searchSomeone, hint: w.searchHint } as const;
  switch (c) {
    case "suggested":
      return [find, local, federated, write];
    case "none":
      return [local, federated, write];
    case "single":
      // No one to suggest and no one else posting on it: the reader finds people they know by their address.
      return [write, search];
    case "following":
    case "end":
      return [find, local, federated, { ...write, title: w.writePost, hint: w.writePostHint }];
  }
}

/** The sentence of the centred state of a case. */
function sentenceOf(c: Case, w: Words): string {
  return c === "following" ? w.followingEmpty : c === "end" ? w.end : w.empty;
}

/** The posts above the end of a timeline read to its end. */
function Posts({ w }: { w: Words }) {
  return (
    <div className="grid gap-feed">
      {w.posts.map((text, i) => {
        const p = people[i] ?? people[0];
        return (
          <Entry key={p.key} labelledBy={`first-run-post-${String(i)}`}>
            <Byline
              avatar={<Avatar name={p.name} src={p.avatar} size="post" decorative />}
              name={p.name}
              nameId={`first-run-post-${String(i)}`}
              handle={p.handle}
              end={
                <Stamp glyph={{ icon: "public", label: "Public" }} date={new Date(Date.now() - (i + 1) * 3_600_000)} />
              }
            />
            <p className="m-0">{text}</p>
          </Entry>
        );
      })}
    </div>
  );
}

function Doors({ c, w }: { c: Case; w: Words }) {
  return (
    <ScreenStack>
      {c === "end" && <Posts w={w} />}
      <Placeholder
        place="column"
        state="empty"
        icon="home"
        text={sentenceOf(c, w)}
        doors={doorsOf(c, w)}
        doorsLabel={w.doors}
      />
    </ScreenStack>
  );
}

// --- The app's frame, as the shell draws it, with sample places ---------------------------------------------------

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

function AppFrame({ w, children }: { w: Words; children: ReactNode }) {
  return (
    <Frame>
      <FrameSide label={w.navigation}>
        <FrameMark href="/" label={host} light={wordmarkLight} dark={wordmarkDark} />
        <FrameAction icon="compose" label={w.newPost} onPress={noop} />
        <PlaceItems w={w} />
      </FrameSide>
      <FrameMain>{children}</FrameMain>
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

// --- The story ------------------------------------------------------------------------------------------------------

function FirstRun({ c }: { c: Case }) {
  const w = useWords();
  return (
    <AppFrame w={w}>
      <Doors c={c} w={w} />
    </AppFrame>
  );
}

const caseOf = (parameters: StoryContext["parameters"]): Case =>
  (parameters as { firstRun?: Case }).firstRun ?? "suggested";

const meta = {
  title: "Home first run",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  render: (_, { parameters }) => <FirstRun c={caseOf(parameters)} />,
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Following no one, on a server that suggests people: Find people leads, then the timelines and a first post. */
export const Suggested: Story = { parameters: { firstRun: "suggested" } };
/** Following no one, on a server that suggests no one, or whose suggestions failed: the local timeline leads. */
export const NoSuggestions: Story = { parameters: { firstRun: "none" } };
/** Following no one on a one-person server: writing a first post leads, then a search for someone known. */
export const SingleUser: Story = { parameters: { firstRun: "single" } };
/** Following people who have not posted yet: Find people leads, for more to follow. */
export const FollowingEmpty: Story = { parameters: { firstRun: "following" } };
/** Read to the end of a short home timeline. */
export const ReadToEnd: Story = { parameters: { firstRun: "end" } };
