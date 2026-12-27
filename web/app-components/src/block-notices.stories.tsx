// SPDX-License-Identifier: AGPL-3.0-only

// What a block leaves to be told of, as the lines the app draws it with, in the reader's language (the toolbar's
// locale; ja, else en), each once and without a reason or a name:
//
// - Two notifications of the server, without an account: that the reader can no longer attend an event, which leads
//   nowhere, as they no longer see it; and that someone they block joined the attendees of an event they answered, which leads to
//   the event. Unread, read, with a title that wraps, and without the title of an event deleted since.
// - The page of a voice chat room the reader can no longer be in, after its call ended so: one sentence.
//
// The words are those of the feature's (appfeatures:notifications.kind.*, voice.end).

import { BackButton, Entry, FeedNotice, NoticeLine, ScreenStack, Stack, useLocale } from "@my/design-system";
import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId } from "react";

const rem = (px: number) => `${px / rootPx}rem`;

const words = {
  en: {
    unread: "Unread",
    ended: (title: string) => `You can no longer attend ${title}`,
    blocked: (title: string) => `Someone you block is now among the attendees of ${title}`,
    untitled: "an event",
    title: "Winter meetup",
    long: "Winter meetup of everyone who reads, translates and reviews, and of those who only want the hot chocolate",
    back: "Voice chat rooms",
    room: "You can no longer be in Morning coffee chat.",
  },
  ja: {
    unread: "未読",
    ended: (title: string) => `「${title}」に参加できなくなりました`,
    blocked: (title: string) => `あなたがブロックしている人が「${title}」の参加者に加わりました`,
    untitled: "イベント",
    title: "冬の集まり",
    long: "読む人・訳す人・校正する人と、ホットチョコレートだけ飲みに来る人のための、長い名前の冬の集まり",
    back: "通話",
    room: "「朝のコーヒー」に参加できなくなりました。",
  },
} as const;

const useWords = () => words[new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en"];

const minute = 60_000;

function Notice({
  kind,
  title,
  ago,
  unread = false,
}: {
  kind: "ended" | "blocked";
  title: string;
  ago: number;
  unread?: boolean;
}) {
  const w = useWords();
  const id = useId();
  return (
    <Entry labelledBy={id}>
      <NoticeLine
        icon={kind === "ended" ? "eventEnded" : "events"}
        date={new Date(Date.now() - ago).toISOString()}
        id={id}
        unread={unread ? w.unread : undefined}
        href={kind === "ended" ? undefined : "/events/1"}
      >
        {w[kind](title)}
      </NoticeLine>
    </Entry>
  );
}

function Notices() {
  const w = useWords();
  return (
    <div style={{ maxWidth: rem(600) }}>
      <Stack gap="feed">
        <Notice kind="ended" title={w.title} ago={5 * minute} unread />
        <Notice kind="blocked" title={w.title} ago={40 * minute} unread />
        <Notice kind="ended" title={w.long} ago={180 * minute} />
        <Notice kind="blocked" title={w.long} ago={300 * minute} />
        <Notice kind="ended" title={w.untitled} ago={2880 * minute} />
      </Stack>
    </div>
  );
}

function RoomLeft() {
  const w = useWords();
  return (
    <ScreenStack>
      <BackButton onPress={() => undefined}>{w.back}</BackButton>
      <FeedNotice lead>{w.room}</FeedNotice>
    </ScreenStack>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Block notices", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The two notifications, unread and read. */
export const Notifications: Story = { render: () => <Notices /> };

/** The room's page after a call that ended because the reader can no longer be in it. */
export const RoomNoLongerOpen: Story = { render: () => <RoomLeft /> };
