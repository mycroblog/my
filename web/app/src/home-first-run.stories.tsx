// SPDX-License-Identifier: AGPL-3.0-only

// What a new account sees on Home when there is nothing to read (#3992). Not built yet: three arrangements of the
// column, in grays, for the decider's pick (`home-first-run`), each in the cases of the issue: a reader who follows no
// one on a server that suggests people; on a server that suggests no one, or whose suggestions failed; on a one-person
// server; a reader who follows people whose timeline is still empty; and one who has read to the end. Each case leads
// on only by what the server offers: Find people while it suggests someone, the local timeline where others post on
// it, the federated timeline beside it, and writing a first post everywhere. The page around is the app's frame drawn
// from the design system's parts; the words, en or ja by the toolbar's locale, are placeholders of the copy role's.
//
// - centred: the placeholder's centred state, the case's first way on its one button, the rest quiet buttons under it.
// - people: the suggested people are the column's content, then the timelines and writing under their own heading;
//   the centred state heads the column only where no one is suggested.
// - doors: the centred state over one list of door rows, each way on with a line saying what is behind it.

import {
  Avatar,
  Button,
  Byline,
  Entry,
  FeedNotice,
  Fold,
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  LinkButton,
  NavItem,
  NavList,
  OpenRow,
  Placeholder,
  ResultGroup,
  Row,
  RowItem,
  RowList,
  AccountRow,
  ScreenStack,
  SectionLine,
  SectionList,
  Stack,
  Stamp,
  TextLink,
  useLocale,
  type IconName,
} from "@my/design-system";
import { images } from "@my/design-system/samples";
import { Options } from "@my/devtools/options";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, type ReactNode } from "react";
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
    intro: "You follow no one yet. Follow people to read their posts here.",
    followingEmpty: "The people you follow have not posted yet.",
    end: "You have read everything.",
    findPeople: "Find people",
    findHint: "Mika, Ren and 3 others are suggested for you",
    suggested: "Suggested for you",
    follow: "Follow",
    more: "Find more people",
    lookAround: "Look around",
    localTimeline: "Local timeline",
    localHint: `Public posts from people on ${host}`,
    federatedTimeline: "Federated timeline",
    federatedHint: "Public posts from across the fediverse",
    write: "Write your first post",
    writeHint: "Say hello, and what you like to talk about",
    writePost: "Write a post",
    searchHint: "Follow someone you know by their address, such as @mika@example.social",
    searchSomeone: "Search for someone",
    note: {
      mika: "Photos of the bay at dusk, most evenings.",
      ren: "Maintains this server. Release notes and maintenance.",
      sora: "Organizes the Tokyo fediverse meetups.",
      aki: "Bread, sourdough and the odd failed loaf.",
      nao: "Trains, timetables and long rides.",
    },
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
    intro: "まだ誰もフォローしていません。人をフォローすると、その投稿がここに表示されます。",
    followingEmpty: "フォローしている人の投稿はまだありません。",
    end: "すべて読みました。",
    findPeople: "人を探す",
    findHint: "Mika、Ren ほか 3 人がおすすめです",
    suggested: "おすすめ",
    follow: "フォロー",
    more: "ほかの人を探す",
    lookAround: "見てまわる",
    localTimeline: "ローカルタイムライン",
    localHint: `${host} の人の公開投稿`,
    federatedTimeline: "連合タイムライン",
    federatedHint: "フェディバース全体の公開投稿",
    write: "最初の投稿を書く",
    writeHint: "あいさつや、話したいことを書いてみましょう",
    writePost: "投稿を書く",
    searchHint: "知っている人をアドレスでフォローできます（例: @mika@example.social）",
    searchSomeone: "人を検索する",
    note: {
      mika: "夕暮れの湾の写真を、だいたい毎晩。",
      ren: "このサーバーの管理人。リリースとメンテナンスのお知らせ。",
      sora: "東京のフェディバース交流会の幹事です。",
      aki: "パンとサワードウ、ときどき失敗作。",
      nao: "鉄道と時刻表と長旅。",
    },
    posts: ["今夜の湾の夕焼けは格別だった。", "v0.2 を公開しました。引用、投票、新しい投稿欄。"],
  },
};

type Words = (typeof words)["en"];

const useWords = (): Words => (new Intl.Locale(useLocale().locale).language === "ja" ? words.ja : words.en);

const people = [
  { key: "mika", name: "Mika", handle: `@mika@${host}`, avatar: images.dusk },
  { key: "ren", name: "Ren", handle: `@ren@${host}`, avatar: images.logo },
  { key: "sora", name: "Sora", handle: "@sora@tokyo.social", avatar: images.snow },
  { key: "aki", name: "Aki", handle: `@aki@${host}`, avatar: undefined },
  { key: "nao", name: "Nao 🚃", handle: "@nao@rail.example", avatar: undefined },
] as const;

const noop = () => undefined;

// --- The ways on, and which a case offers ------------------------------------------------------------------------

/** A way on from an empty Home: where it leads, its glyph, its name and a line on what is behind it. */
type Lead = { key: string; href: string; icon: IconName; label: string; hint: string };

/** The ways on of a case, the first the one to take first; only what the server offers. */
function leadsOf(c: Case, w: Words): Lead[] {
  const find: Lead = { key: "find", href: "/people", icon: "follow", label: w.findPeople, hint: w.findHint };
  const local: Lead = { key: "local", href: "/local", icon: "local", label: w.localTimeline, hint: w.localHint };
  const federated: Lead = {
    key: "federated",
    href: "/federated",
    icon: "federated",
    label: w.federatedTimeline,
    hint: w.federatedHint,
  };
  const write: Lead = { key: "write", href: "/compose", icon: "compose", label: w.write, hint: w.writeHint };
  const search: Lead = { key: "search", href: "/search", icon: "search", label: w.searchSomeone, hint: w.searchHint };
  switch (c) {
    case "suggested":
      return [find, local, federated, write];
    case "none":
      return [local, federated, write];
    case "single":
      // A one-person server: no one to suggest and no one else posting on it; the reader finds people they know by
      // their address.
      return [write, search];
    case "following":
    case "end":
      return [find, local, federated, { ...write, label: w.writePost }];
  }
}

/** The sentence of the centred state of a case. */
function sentenceOf(c: Case, w: Words): string {
  return c === "following" ? w.followingEmpty : c === "end" ? w.end : w.empty;
}

// --- The parts the options share -----------------------------------------------------------------------------------

/** The suggested accounts, `count` of them, each a row with Follow. */
function SuggestedRows({ count, w }: { count: number; w: Words }) {
  return (
    <RowList label={w.suggested}>
      {people.slice(0, count).map((p) => (
        <RowItem key={p.key}>
          <AccountRow
            avatar={<Avatar name={p.name} src={p.avatar} size="post" decorative />}
            name={p.name}
            handle={p.handle}
            href={`/${p.handle}`}
            note={w.note[p.key]}
            end={
              <Button size="timeline" kind="primary" onPress={noop}>
                {w.follow}
              </Button>
            }
          />
        </RowItem>
      ))}
    </RowList>
  );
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

/** The column's centred state: the home glyph on its disc over the case's sentence, and its action, if any. */
function Centred({ c, w, action }: { c: Case; w: Words; action?: Lead | undefined }) {
  return (
    <Placeholder
      place="column"
      state="empty"
      icon="home"
      text={sentenceOf(c, w)}
      action={action === undefined ? undefined : { label: action.label, href: action.href }}
    />
  );
}

// --- centred: one centred block ------------------------------------------------------------------------------------

function CentredOption({ c, w }: { c: Case; w: Words }) {
  const [first, ...rest] = leadsOf(c, w);
  const end = c === "end";
  return (
    <ScreenStack>
      {end && <Posts w={w} />}
      {/* The placeholder's own room above, its action the first way on, the rest quiet under it. */}
      <div className="py-placeholder-room">
        <Stack justify="center" gap="screen-row-gap">
          <Placeholder
            place="section"
            state="empty"
            icon="home"
            text={sentenceOf(c, w)}
            action={first === undefined ? undefined : { label: first.label, href: first.href }}
          />
          <Row wrap justify="center" gap="screen-row-gap">
            {rest.map((l) => (
              <LinkButton key={l.key} href={l.href} kind="quiet" size="target">
                {l.label}
              </LinkButton>
            ))}
          </Row>
        </Stack>
      </div>
    </ScreenStack>
  );
}

// --- people: the suggested people as the column's content ----------------------------------------------------------

function LookAround({ leads, w }: { leads: Lead[]; w: Words }) {
  return (
    <ResultGroup title={w.lookAround}>
      <RowList label={w.lookAround}>
        {leads.map((l) => (
          <RowItem key={l.key}>
            <OpenRow href={l.href} icon={l.icon} title={l.label} hint={l.hint} />
          </RowItem>
        ))}
      </RowList>
    </ResultGroup>
  );
}

function PeopleOption({ c, w }: { c: Case; w: Words }) {
  const leads = leadsOf(c, w).filter((l) => l.key !== "find");
  const offered = c === "suggested" || c === "following" || c === "end";
  // Following no one: the people lead, five of them; following some: a few more to follow, after the timelines.
  if (c === "suggested")
    return (
      <ScreenStack>
        <FeedNotice lead>{w.intro}</FeedNotice>
        <ResultGroup title={w.suggested}>
          <SuggestedRows count={5} w={w} />
          <Fold>
            <TextLink href="/people">{w.more}</TextLink>
          </Fold>
        </ResultGroup>
        <LookAround leads={leads} w={w} />
      </ScreenStack>
    );
  return (
    <ScreenStack>
      {c === "end" && <Posts w={w} />}
      {c === "end" || c === "following" ? <FeedNotice lead>{sentenceOf(c, w)}</FeedNotice> : <Centred c={c} w={w} />}
      <LookAround leads={leads} w={w} />
      {offered && (
        <ResultGroup title={w.suggested}>
          <SuggestedRows count={3} w={w} />
          <Fold>
            <TextLink href="/people">{w.more}</TextLink>
          </Fold>
        </ResultGroup>
      )}
    </ScreenStack>
  );
}

// --- doors: the centred state over one list of door rows -----------------------------------------------------------

function DoorsOption({ c, w }: { c: Case; w: Words }) {
  const leads = leadsOf(c, w);
  return (
    <ScreenStack>
      {c === "end" && <Posts w={w} />}
      <Centred c={c} w={w} />
      <RowList label={w.lookAround}>
        {leads.map((l) => (
          <RowItem key={l.key}>
            <OpenRow href={l.href} icon={l.icon} title={l.label} hint={l.hint} raised />
          </RowItem>
        ))}
      </RowList>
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

/** Grays only while the arrangement is settled: the whole page. */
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

function FirstRun({ c }: { c: Case }) {
  useGrays();
  const w = useWords();
  return (
    <AppFrame w={w}>
      <Options
        id="home-first-run"
        variants={{
          centred: <CentredOption c={c} w={w} />,
          people: <PeopleOption c={c} w={w} />,
          doors: <DoorsOption c={c} w={w} />,
        }}
      />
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

/** Following no one, on a server that suggests people: Find people, the timelines, a first post. */
export const Suggested: Story = { parameters: { firstRun: "suggested" } };
/** Following no one, on a server that suggests no one, or whose suggestions failed: no Find people. */
export const NoSuggestions: Story = { parameters: { firstRun: "none" } };
/** Following no one on a one-person server: no one to suggest, no local timeline; a first post, and search. */
export const SingleUser: Story = { parameters: { firstRun: "single" } };
/** Following people who have not posted yet. */
export const FollowingEmpty: Story = { parameters: { firstRun: "following" } };
/** Read to the end of a short home timeline. */
export const ReadToEnd: Story = { parameters: { firstRun: "end" } };
