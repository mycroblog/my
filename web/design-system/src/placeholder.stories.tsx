// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder slot (#3985) and its states, loading, empty, emptied by a filter and failed, in the three places it
// stands: a list column (a list's timeline), a section of a screen and a section of the side column, in the reader's
// language (the toolbar's locale; ja, else en; ar-XB reads right to left). Empty and failed stand centred, as the
// decider picked (`placeholder-slot`). And the head of an area whose content is not obvious (the events, the voice chat rooms): its
// heading with the creating action at its end, over its rows or its empty state, which then repeats no action. And
// how the slot changes, run on the stage: a fast load that shows no skeleton, a slow one, a failure and Try again, and
// an empty list whose first item arrives. The words are placeholders of the copy role's.

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useLocale } from "react-aria-components";
import { Button, IconLink } from "./button";
import { EventLine, EventTime } from "./event";
import type { IconName } from "./icons";
import { Row, Stack } from "./layout";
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
    roomsEmpty: "No room is open now.",
    asideEmpty: "No room is open now.",
    newList: "New list",
    create: "Create an event",
    open: "Open a room",
    postsFailed: "The posts could not be loaded.",
    eventsFailed: "The events could not be loaded.",
    notificationsFailed: "The notifications could not be loaded.",
    withRows: "With its rows",
    withNone: "With none",
    event: "Fediverse meetup in Tokyo",
    eventTime: "Sat, Dec 12, 7:00 PM",
    month: "Dec",
    room: "Morning coffee",
    host: "Hosted by Mika",
    inRoom: "4 in the room",
    changes: "Run a change",
    fast: "Load in 0.2 s",
    slow: "Load in 2 s",
    failing: "Fail in 2 s",
    arrives: "Empty, a room opens in 2 s",
    roomsLoading: "Loading voice chat rooms…",
    roomsFailed: "The voice chat rooms could not be loaded.",
    filtered: "Emptied by a filter",
    postsFiltered: "No posts match. Clear the filter to see them all.",
    eventsFiltered: "No events match. Clear the filter to see them all.",
    notificationsFiltered: "No notifications match. Clear the filter to see them all.",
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
    rooms: "通話のルーム",
    notifications: "通知",
    postsLoading: "投稿を読み込んでいます…",
    eventsLoading: "イベントを読み込んでいます…",
    notificationsLoading: "通知を読み込んでいます…",
    postsEmpty: "まだ投稿はありません。",
    listsEmpty: "まだリストはありません。",
    eventsEmpty: "これからのイベントはありません。",
    roomsEmpty: "いま開いているルームはありません。",
    asideEmpty: "いま開いているルームはありません。",
    newList: "新しいリスト",
    create: "イベントを作成",
    open: "ルームを開く",
    postsFailed: "投稿を読み込めませんでした。",
    eventsFailed: "イベントを読み込めませんでした。",
    notificationsFailed: "通知を読み込めませんでした。",
    withRows: "行があるとき",
    withNone: "ないとき",
    event: "東京のフェディバース交流会",
    eventTime: "12月12日(土) 19:00",
    month: "12月",
    room: "朝のコーヒー",
    host: "ホスト: Mika",
    inRoom: "4 人が参加中",
    changes: "変化を動かす",
    fast: "0.2 秒で読み込む",
    slow: "2 秒で読み込む",
    failing: "2 秒で失敗する",
    arrives: "空から、2 秒でルームが開く",
    roomsLoading: "ルームを読み込んでいます…",
    roomsFailed: "ルームを読み込めませんでした。",
    filtered: "絞り込みで空",
    postsFiltered: "一致する投稿はありません。絞り込みを外すと、すべて表示します。",
    eventsFiltered: "一致するイベントはありません。絞り込みを外すと、すべて表示します。",
    notificationsFiltered: "一致する通知はありません。絞り込みを外すと、すべて表示します。",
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
        title={w.filtered}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder place="column" state="filtered" text={w.postsFiltered} />
          </Screen>
        }
        section={
          <Screen glyph="events" title={w.events} create={w.create}>
            <Placeholder place="section" state="filtered" text={w.eventsFiltered} />
          </Screen>
        }
        aside={
          <Aside id="filtered-aside" icon="notifications" heading={w.notifications}>
            <Placeholder place="aside" state="filtered" text={w.notificationsFiltered} />
          </Aside>
        }
      />
      <Places
        title={w.failed}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder place="column" state="failed" text={w.postsFailed} onRetry={noop} />
          </Screen>
        }
        section={
          <Screen glyph="events" title={w.events} create={w.create}>
            <Placeholder place="section" state="failed" text={w.eventsFailed} onRetry={noop} />
          </Screen>
        }
        aside={
          <Aside id="failed-aside" icon="notifications" heading={w.notifications}>
            <Placeholder place="aside" state="failed" text={w.notificationsFailed} onRetry={noop} />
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

type Shown = "rooms" | "loading" | "empty" | "failed";

/**
 * The slot's changes, run: a load of `ms` that ends in the rooms, in nothing, or in a failure, which Try again loads
 * again for 2 s, then the rooms.
 */
function Changes() {
  const w = useWords();
  const [shown, setShown] = useState<Shown>("rooms");
  const [retrying, setRetrying] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(
    () => () => {
      clearTimeout(timer.current);
    },
    [],
  );
  const after = (ms: number, then: () => void) => {
    clearTimeout(timer.current);
    timer.current = setTimeout(then, ms);
  };
  const load = (ms: number, end: Shown) => {
    setRetrying(false);
    setShown("loading");
    after(ms, () => {
      setShown(end);
    });
  };
  const retry = () => {
    setRetrying(true);
    after(2000, () => {
      setRetrying(false);
      setShown("rooms");
    });
  };
  const arrive = () => {
    setRetrying(false);
    setShown("empty");
    after(2000, () => {
      setShown("rooms");
    });
  };
  return (
    <Stack gap="feed" as={<div style={{ maxInlineSize: "var(--shell-column)" }} />}>
      <Stack gap="screen-row-gap">
        <Label>{w.changes}</Label>
        <Row gap="feed-tight" wrap>
          <Button
            kind="secondary"
            onPress={() => {
              load(200, "rooms");
            }}
          >
            {w.fast}
          </Button>
          <Button
            kind="secondary"
            onPress={() => {
              load(2000, "rooms");
            }}
          >
            {w.slow}
          </Button>
          <Button
            kind="secondary"
            onPress={() => {
              load(2000, "failed");
            }}
          >
            {w.failing}
          </Button>
          <Button kind="secondary" onPress={arrive}>
            {w.arrives}
          </Button>
        </Row>
      </Stack>
      <Screen glyph="room" title={w.rooms} create={w.open}>
        {shown === "rooms" && (
          <RowList label={w.rooms}>
            <RowItem>
              <RoomLine href="#" name={w.room} caption={w.host} count={{ shown: "4", label: w.inRoom }} />
            </RowItem>
          </RowList>
        )}
        {shown === "loading" && <Placeholder place="section" state="loading" shape="row" label={w.roomsLoading} />}
        {shown === "empty" && <Placeholder place="section" state="empty" icon="room" text={w.roomsEmpty} />}
        {shown === "failed" && (
          <Placeholder place="section" state="failed" text={w.roomsFailed} onRetry={retry} retrying={retrying} />
        )}
      </Screen>
    </Stack>
  );
}

const meta = { title: "Placeholder", tags: ["themes"] } satisfies Meta;

export default meta;

/** The slot's states in its three places. */
export const Slot: StoryObj = { render: () => <States /> };

/** The head of an area whose content is not obvious, its creating action at the heading's end. */
export const AreaHead: StoryObj = { render: () => <Heads /> };

/** How the slot changes, run on the stage: no skeleton for a fast load, at once from one state to the next. */
export const Change: StoryObj = { render: () => <Changes /> };
