// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder slot (#3985) and its three states, loading, empty and failed, in the three places it stands: a list
// column (a list's timeline), a section of a screen and a section of the side column, in the reader's language (the
// toolbar's locale; ja, else en; ar-XB reads right to left). Empty and failed stand centred, as the decider picked
// (`placeholder-slot`). And the head of an area whose content is not obvious (the events, the voice chat rooms): its
// heading with the creating action at its end, over its rows or its empty state, which then repeats no action. The
// words are placeholders of the copy role's.

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { useLocale } from "react-aria-components";
import { IconLink } from "./button";
import { EventLine, EventTime } from "./event";
import type { IconName } from "./icons";
import { Stack } from "./layout";
import { RowItem, RowList, ScreenTitle } from "./list";
import { Placeholder } from "./placeholder";
import { FrameSection } from "./shell";
import { RoomLine } from "./voice";

const words = {
  en: {
    loading: "Loading",
    empty: "Empty",
    failed: "Failed",
    column: "In a list column",
    section: "In a section of a screen",
    aside: "In a section of the side column",
    list: "Bakers",
    lists: "Lists",
    events: "Events",
    rooms: "Voice chat rooms",
    notifications: "Notifications",
    postsLoading: "Loading posts…",
    eventsLoading: "Loading events…",
    notificationsLoading: "Loading notifications…",
    postsEmpty: "No posts yet.",
    listsEmpty: "No lists yet.",
    eventsEmpty: "No upcoming events.",
    roomsEmpty: "No voice chat room is open on this server right now.",
    asideEmpty: "No room is open now.",
    newList: "New list",
    create: "Create event",
    open: "Open a room",
    postsFailed: "The posts could not be loaded.",
    eventsFailed: "The events could not be loaded.",
    notificationsFailed: "The notifications could not be loaded.",
    retry: "Try again",
    withRows: "With its rows",
    withNone: "With none",
    event: "Fediverse meetup in Tokyo",
    eventTime: "Sat, Dec 12, 7:00 PM",
    month: "Dec",
    room: "Morning coffee",
    host: "Hosted by Mika",
    inRoom: "4 in the room",
  },
  ja: {
    loading: "読み込み中",
    empty: "空",
    failed: "失敗",
    column: "リストの列で",
    section: "画面の区画で",
    aside: "横の列の区画で",
    list: "パン屋さん",
    lists: "リスト",
    events: "イベント",
    rooms: "音声チャットルーム",
    notifications: "通知",
    postsLoading: "投稿を読み込んでいます…",
    eventsLoading: "イベントを読み込んでいます…",
    notificationsLoading: "通知を読み込んでいます…",
    postsEmpty: "まだ投稿はありません。",
    listsEmpty: "まだリストはありません。",
    eventsEmpty: "これからのイベントはありません。",
    roomsEmpty: "このサーバーでは、いま参加できる音声チャットルームはひとつも開かれていません。",
    asideEmpty: "いま開いているルームはありません。",
    newList: "新しいリスト",
    create: "イベントを作成",
    open: "ルームを開く",
    postsFailed: "投稿を読み込めませんでした。",
    eventsFailed: "イベントを読み込めませんでした。",
    notificationsFailed: "通知を読み込めませんでした。",
    retry: "再試行",
    withRows: "行があるとき",
    withNone: "ないとき",
    event: "東京でフェディバースの集まり",
    eventTime: "12月12日(土) 19:00",
    month: "12月",
    room: "朝のコーヒー",
    host: "ホスト: Mika",
    inRoom: "ルームに 4 人",
  },
} as const;

type Words = (typeof words)[keyof typeof words];

const useWords = (): Words => words[new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en"];

const noop = () => undefined;

/** A caption of the story's own, naming what follows; not part of the specimen. */
function Label({ children }: { children: ReactNode }) {
  return <p className="text-caption text-muted-text">{children}</p>;
}

/** One state, in its three places, each at its width: the main column's, and the side column's. */
function Places({
  title,
  column,
  section,
  aside,
}: {
  title: string;
  column: ReactNode;
  section: ReactNode;
  aside: ReactNode;
}) {
  const w = useWords();
  return (
    <Stack as="section" gap="feed">
      <h2 className="text-headline">{title}</h2>
      <Stack as={<div style={{ maxInlineSize: "var(--shell-column)" }} />} gap="screen-row-gap">
        <Label>{w.column}</Label>
        {column}
      </Stack>
      <Stack as={<div style={{ maxInlineSize: "var(--shell-column)" }} />} gap="screen-row-gap">
        <Label>{w.section}</Label>
        {section}
      </Stack>
      <Stack as={<div style={{ maxInlineSize: "var(--shell-aside)" }} />} gap="screen-row-gap">
        <Label>{w.aside}</Label>
        {aside}
      </Stack>
    </Stack>
  );
}

/** A screen's head over the slot; `create`, the area's creating action at the heading's end. */
function Screen({
  glyph,
  title,
  create,
  children,
}: {
  glyph: IconName;
  title: string;
  create?: string;
  children: ReactNode;
}) {
  return (
    <Stack gap="entry-room">
      <ScreenTitle
        glyph={glyph}
        actions={create === undefined ? undefined : <IconLink href="#" icon="add" label={create} />}
      >
        {title}
      </ScreenTitle>
      {children}
    </Stack>
  );
}

/** A section of the side column over the slot. */
function Aside({
  id,
  icon,
  heading,
  children,
}: {
  id: string;
  icon: "room" | "notifications";
  heading: string;
  children: ReactNode;
}) {
  return (
    <FrameSection id={id} icon={icon} href="#" heading={heading}>
      {children}
    </FrameSection>
  );
}

function States() {
  const w = useWords();
  const retry = { label: w.retry, onPress: noop };
  return (
    <Stack gap="feed">
      <Places
        title={w.loading}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder place="column" state="loading" shape="post" label={w.postsLoading} />
          </Screen>
        }
        section={
          <Screen glyph="events" title={w.events} create={w.create}>
            <Placeholder place="section" state="loading" shape="row" label={w.eventsLoading} />
          </Screen>
        }
        aside={
          <Aside id="loading-aside" icon="notifications" heading={w.notifications}>
            <Placeholder place="aside" state="loading" shape="notice" label={w.notificationsLoading} />
          </Aside>
        }
      />
      <Places
        title={w.empty}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder place="column" state="empty" icon="list" text={w.postsEmpty} />
          </Screen>
        }
        section={
          <Stack gap="feed">
            <Screen glyph="list" title={w.lists}>
              <Placeholder
                place="section"
                state="empty"
                icon="list"
                text={w.listsEmpty}
                action={{ label: w.newList, href: "#" }}
              />
            </Screen>
            <Screen glyph="room" title={w.rooms} create={w.open}>
              <Placeholder place="section" state="empty" icon="room" text={w.roomsEmpty} />
            </Screen>
          </Stack>
        }
        aside={
          <Aside id="empty-aside" icon="room" heading={w.rooms}>
            <Placeholder place="aside" state="empty" icon="room" text={w.asideEmpty} />
          </Aside>
        }
      />
      <Places
        title={w.failed}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder place="column" state="failed" text={w.postsFailed} retry={retry} />
          </Screen>
        }
        section={
          <Screen glyph="events" title={w.events} create={w.create}>
            <Placeholder place="section" state="failed" text={w.eventsFailed} retry={retry} />
          </Screen>
        }
        aside={
          <Aside id="failed-aside" icon="notifications" heading={w.notifications}>
            <Placeholder place="aside" state="failed" text={w.notificationsFailed} retry={retry} />
          </Aside>
        }
      />
    </Stack>
  );
}

/** The events' and the voice chat rooms' heads, each over its rows and over its empty state. */
function Heads() {
  const w = useWords();
  const column = <div style={{ maxInlineSize: "var(--shell-column)" }} />;
  return (
    <Stack gap="feed">
      <Stack as={column} gap="screen-row-gap">
        <Label>{w.withRows}</Label>
        <Screen glyph="events" title={w.events} create={w.create}>
          <RowList label={w.events}>
            <RowItem>
              <EventLine
                href="#"
                title={w.event}
                date={{ month: w.month, day: "12" }}
                time={<EventTime dateTime="2026-12-12T19:00:00+09:00" shown={w.eventTime} />}
              />
            </RowItem>
          </RowList>
        </Screen>
      </Stack>
      <Stack as={column} gap="screen-row-gap">
        <Label>{w.withNone}</Label>
        <Screen glyph="events" title={w.events} create={w.create}>
          <Placeholder place="section" state="empty" icon="events" text={w.eventsEmpty} />
        </Screen>
      </Stack>
      <Stack as={column} gap="screen-row-gap">
        <Label>{w.withRows}</Label>
        <Screen glyph="room" title={w.rooms} create={w.open}>
          <RowList label={w.rooms}>
            <RowItem>
              <RoomLine href="#" name={w.room} caption={w.host} count={{ shown: "4", label: w.inRoom }} />
            </RowItem>
          </RowList>
        </Screen>
      </Stack>
      <Stack as={column} gap="screen-row-gap">
        <Label>{w.withNone}</Label>
        <Screen glyph="room" title={w.rooms} create={w.open}>
          <Placeholder place="section" state="empty" icon="room" text={w.roomsEmpty} />
        </Screen>
      </Stack>
    </Stack>
  );
}

const meta = { title: "Placeholder", tags: ["themes"] } satisfies Meta;

export default meta;

/** The slot's three states in its three places. */
export const Slot: StoryObj = { render: () => <States /> };

/** The head of an area whose content is not obvious, its creating action at the heading's end. */
export const AreaHead: StoryObj = { render: () => <Heads /> };
