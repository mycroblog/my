// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder slot (#3985) and its three states, loading, empty and failed, in the three places it stands: a list
// column (a list's timeline), a section of a screen (the events, the voice chat rooms) and a section of the side column,
// in the reader's language (the toolbar's locale; ja, else en; ar-XB reads right to left). Three arrangements of the
// empty and the failed state, in grays, for the decider's pick (`placeholder-slot`); the skeletons are the same in all
// three. The words are placeholders of the copy role's.
//
// - center: a glyph on a disc over the sentence and the action, centred.
// - start: the shape of a row of a list: the glyph in a row's box at the start, the sentence and the action beside it.
// - line: one line at the start: the glyph before the sentence, the action as words after it.

import { Options } from "@my/devtools/options";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { useLocale } from "react-aria-components";
import { Stack } from "./layout";
import { ScreenTitle } from "./list";
import { Placeholder, type PlaceholderLook } from "./placeholder";
import { FrameSection } from "./shell";

const words = {
  en: {
    loading: "Loading",
    empty: "Empty",
    failed: "Failed",
    column: "In a list column",
    section: "In a section of a screen",
    aside: "In a section of the side column",
    list: "Bakers",
    events: "Events",
    rooms: "Voice chat rooms",
    notifications: "Notifications",
    postsLoading: "Loading posts…",
    eventsLoading: "Loading events…",
    notificationsLoading: "Loading notifications…",
    postsEmpty: "No posts yet.",
    eventsEmpty: "No upcoming events.",
    roomsEmpty: "No voice chat room is open on this server right now.",
    asideEmpty: "No room is open now.",
    create: "Create event",
    open: "Open a room",
    postsFailed: "The posts could not be loaded.",
    eventsFailed: "The events could not be loaded.",
    notificationsFailed: "The notifications could not be loaded.",
    retry: "Try again",
  },
  ja: {
    loading: "読み込み中",
    empty: "空",
    failed: "失敗",
    column: "リストの列で",
    section: "画面の区画で",
    aside: "横の列の区画で",
    list: "パン屋さん",
    events: "イベント",
    rooms: "音声チャットルーム",
    notifications: "通知",
    postsLoading: "投稿を読み込んでいます…",
    eventsLoading: "イベントを読み込んでいます…",
    notificationsLoading: "通知を読み込んでいます…",
    postsEmpty: "まだ投稿はありません。",
    eventsEmpty: "これからのイベントはありません。",
    roomsEmpty: "このサーバーでは、いま参加できる音声チャットルームはひとつも開かれていません。",
    asideEmpty: "いま開いているルームはありません。",
    create: "イベントを作成",
    open: "ルームを開く",
    postsFailed: "投稿を読み込めませんでした。",
    eventsFailed: "イベントを読み込めませんでした。",
    notificationsFailed: "通知を読み込めませんでした。",
    retry: "再試行",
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

/** A screen's head over the slot, as a list's or the events' screen has. */
function Screen({ glyph, title, children }: { glyph: "list" | "events" | "room"; title: string; children: ReactNode }) {
  return (
    <Stack gap="entry-room">
      <ScreenTitle glyph={glyph}>{title}</ScreenTitle>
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

function States({ look }: { look: PlaceholderLook }) {
  const w = useWords();
  const retry = { label: w.retry, onPress: noop };
  return (
    <Stack gap="feed">
      <Places
        title={w.loading}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder look={look} place="column" state="loading" shape="post" label={w.postsLoading} />
          </Screen>
        }
        section={
          <Screen glyph="events" title={w.events}>
            <Placeholder look={look} place="section" state="loading" shape="row" label={w.eventsLoading} />
          </Screen>
        }
        aside={
          <Aside id={`${look}-loading-aside`} icon="notifications" heading={w.notifications}>
            <Placeholder look={look} place="aside" state="loading" shape="notice" label={w.notificationsLoading} />
          </Aside>
        }
      />
      <Places
        title={w.empty}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder look={look} place="column" state="empty" icon="list" text={w.postsEmpty} />
          </Screen>
        }
        section={
          <Stack gap="feed">
            <Screen glyph="events" title={w.events}>
              <Placeholder
                look={look}
                place="section"
                state="empty"
                icon="events"
                text={w.eventsEmpty}
                action={{ label: w.create, href: "#" }}
              />
            </Screen>
            <Screen glyph="room" title={w.rooms}>
              <Placeholder
                look={look}
                place="section"
                state="empty"
                icon="room"
                text={w.roomsEmpty}
                action={{ label: w.open, href: "#" }}
              />
            </Screen>
          </Stack>
        }
        aside={
          <Aside id={`${look}-empty-aside`} icon="room" heading={w.rooms}>
            <Placeholder look={look} place="aside" state="empty" icon="room" text={w.asideEmpty} />
          </Aside>
        }
      />
      <Places
        title={w.failed}
        column={
          <Screen glyph="list" title={w.list}>
            <Placeholder look={look} place="column" state="failed" text={w.postsFailed} retry={retry} />
          </Screen>
        }
        section={
          <Screen glyph="events" title={w.events}>
            <Placeholder look={look} place="section" state="failed" text={w.eventsFailed} retry={retry} />
          </Screen>
        }
        aside={
          <Aside id={`${look}-failed-aside`} icon="notifications" heading={w.notifications}>
            <Placeholder look={look} place="aside" state="failed" text={w.notificationsFailed} retry={retry} />
          </Aside>
        }
      />
    </Stack>
  );
}

const meta = { title: "Placeholder", tags: ["themes"] } satisfies Meta;

export default meta;

export const Slot: StoryObj = {
  render: () => (
    <Options
      id="placeholder-slot"
      variants={{
        center: <States look="center" />,
        start: <States look="start" />,
        line: <States look="line" />,
      }}
    />
  ),
};
