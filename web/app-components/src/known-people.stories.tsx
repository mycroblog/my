// SPDX-License-Identifier: AGPL-3.0-only

// What the reader learns of the people of an event or of a voice chat room beyond who is listed (known-people.tsx), in
// its place on the page, in the reader's language (the toolbar's locale):
//
// - An event: that someone they block or mute is among the attendees, over the answers, before and after they answer;
//   that some attendees cannot be shown, at the end of the lists; both at once, apart; and no one who can be shown.
// - Its date poll: the first over the poll's table, the second under it.
// - A room: over Join in the foot before joining, after the sentence that joining shows the reader's name, so that
//   it never stands right under the names that scroll beneath the foot; and under the room's head in the call.
//
// The words of the notes are the catalog's; the rest of the pages is a sample in English, their people too.

import {
  AnswerChoice,
  BackButton,
  Box,
  Button,
  CandidateRow,
  CandidateTable,
  EventTime,
  FrameFoot,
  GroupHeading,
  HeadcountMark,
  ParticipantGrid,
  ParticipantTile,
  Placeholder,
  RoomControl,
  RoomControls,
  RoomTitle,
  Row,
  RowItem,
  RowList,
  ScreenHead,
  ScreenStack,
  ScreenTitle,
  Stack,
  type Answer,
} from "@my/design-system";
import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState, type ReactNode } from "react";
import { AccountLine } from "./account";
import { useEventWhen } from "./event-time";
import { KnownPeopleNote, UnlistedNote, useUnlistedWords, type KnownPeople } from "./known-people";
import type { PostAccount } from "./status";

const rem = (px: number) => `${px / rootPx}rem`;
const none = () => undefined;

const account = (username: string, display_name: string): PostAccount => ({
  id: username,
  username,
  acct: username,
  domain: "example.social",
  display_name,
  emojis: [],
});
const mika = account("mika", "Mika");
const ren = account("ren", "Ren 蓮");
const sora = account("sora", "Sora");
const long = account("alexandria_montgomery_whitfield", "Alexandria Montgomery-Whitfield of the Northern Isles");

/** The column of a screen: as wide as the app's main column at most; no dock under its foot. */
function Page({ children }: { children: ReactNode }) {
  return (
    <div style={{ maxWidth: rem(600), "--shell-dock": "0px" } as React.CSSProperties}>
      <ScreenStack>{children}</ScreenStack>
    </div>
  );
}

const back = <BackButton onPress={none}>Back</BackButton>;

const at = (day: number, hour: number) => new Date(Date.UTC(2027, 0, day, hour)).toISOString();

function When({ day }: { day: number }) {
  return <EventTime {...useEventWhen({ starts_at: at(day, 10), ends_at: at(day, 12), time_zone: "Asia/Tokyo" })} />;
}

function People({ heading, accounts }: { heading: string; accounts: readonly PostAccount[] }) {
  return (
    <Stack gap="entry-line">
      <GroupHeading>{heading}</GroupHeading>
      <RowList label={heading}>
        {accounts.map((a) => (
          <RowItem key={a.id}>
            <AccountLine account={a} />
          </RowItem>
        ))}
      </RowList>
    </Stack>
  );
}

const names = { yes: "Going", maybe: "Maybe", no: "Not going" };

type EventProps = KnownPeople & {
  /** Some attendees cannot be shown. */
  unlisted?: boolean;
  answer?: Answer | null;
  going?: readonly PostAccount[];
  title?: string;
};

/** The page of an event whose date is fixed. */
function EventPage({
  blocks,
  mutes,
  unlisted = false,
  answer: first = null,
  going = [sora, ren],
  title = "Winter meetup",
}: EventProps) {
  const [answer, setAnswer] = useState(first);
  const unlistedWords = useUnlistedWords("event");
  const count = going.length + (unlisted ? 1 : 0) + (answer === "yes" ? 1 : 0);
  return (
    <Page>
      <ScreenTitle back={back}>{title}</ScreenTitle>
      <Stack gap="entry-line">
        <Box text="body">
          <When day={16} />
        </Box>
        <Row wrap align="center" gapX="entry-caption" text="caption" tone="muted">
          <span>Everyone on this server</span>
          <HeadcountMark count={{ shown: String(count), label: `${String(count)} going` }} />
        </Row>
      </Stack>
      <Stack gap="entry-line">
        <GroupHeading>Your answer</GroupHeading>
        <KnownPeopleNote place="event" blocks={blocks} mutes={mutes} />
        <AnswerChoice label="Your answer" names={names} value={answer} onChange={setAnswer} save={null} />
      </Stack>
      <People heading="Organizer" accounts={[mika]} />
      {going.length === 0 ? (
        <Placeholder place="section" state="empty" icon="members" text={unlistedWords} />
      ) : (
        <Stack gap="entry-room">
          <People heading={`Going · ${String(count)}`} accounts={going} />
          <People heading="Maybe" accounts={[long]} />
          {unlisted && <UnlistedNote place="event" />}
        </Stack>
      )}
    </Page>
  );
}

/** The page of an event whose date is polled. */
function PollPage({ blocks, mutes, unlisted = false }: EventProps) {
  const [votes, setVotes] = useState<readonly (Answer | null)[]>(["yes", null]);
  return (
    <Page>
      <ScreenTitle back={back}>Winter meetup</ScreenTitle>
      <Stack gap="entry-line">
        <GroupHeading>Date poll</GroupHeading>
        <KnownPeopleNote place="poll" blocks={blocks} mutes={mutes} />
        <CandidateTable
          label="Date poll"
          time="Date"
          names={{ yes: "Can go", maybe: "Maybe", no: "Cannot go" }}
          yours="Your answer"
          save={null}
        >
          {votes.map((vote, i) => (
            <CandidateRow
              key={i}
              time={<When day={16 + i} />}
              counts={{ yes: "4", maybe: "1", no: "2" }}
              answer={vote}
              onAnswer={(next) => {
                setVotes(votes.map((v, at_) => (at_ === i ? next : v)));
              }}
            />
          ))}
        </CandidateTable>
        {unlisted && <UnlistedNote place="poll" />}
      </Stack>
      <People heading="Organizer" accounts={[mika]} />
    </Page>
  );
}

type RoomProps = KnownPeople & { joined?: boolean; name?: string; moves?: boolean };

/** The page of a room, before the reader joins it, or in the call. */
function RoomPage({ blocks, mutes, joined = false, name = "Morning coffee chat", moves = false }: RoomProps) {
  const note = <KnownPeopleNote place="room" blocks={blocks} mutes={mutes} />;
  const count = joined ? 7 : 6;
  return (
    <Page>
      <ScreenHead back={back}>
        <RoomTitle icon="☕" name={name} count={{ shown: `${String(count)}/10`, label: `${String(count)} of 10` }} />
      </ScreenHead>
      <Box as="p" text="body">
        Coffee, and what we read this week. Come and go as you like.
      </Box>
      {joined && note}
      <Stack gap="entry-line">
        <GroupHeading>Speakers</GroupHeading>
        <ParticipantGrid label="Speakers" size="stage">
          <ParticipantTile name="Mika" size="stage" role="Host" speaking={joined ? "Speaking" : undefined} />
          <ParticipantTile name="Ren 蓮" size="stage" muted={joined ? "Microphone off" : undefined} />
          <ParticipantTile name="Sora" size="stage" />
        </ParticipantGrid>
      </Stack>
      <Stack gap="entry-line">
        <GroupHeading>Listeners</GroupHeading>
        <ParticipantGrid label="Listeners" size="listener">
          {["Yui", "Kenji", "Nao", ...(joined ? ["Yuki"] : [])].map((n) => (
            <ParticipantTile key={n} name={n} size="listener" self={n === "Yuki" ? "You" : undefined} />
          ))}
        </ParticipantGrid>
      </Stack>
      <FrameFoot>
        {joined ? (
          <RoomControls label="Room controls" end={<RoomControl icon="leave" label="Leave" onPress={none} />}>
            <RoomControl icon="hand" label="Raise hand" onPress={none} />
            <RoomControl icon="react" label="React" onPress={none} />
          </RoomControls>
        ) : (
          <Stack gap="screen-field-gap">
            <Box as="p" text="body">
              Everyone in the room sees your name in the list.
            </Box>
            {note}
            {moves && (
              <Box as="p" text="body" tone="muted">
                You leave Release party when you join.
              </Box>
            )}
            <Stack>
              <Button kind="primary" size="form" onPress={none}>
                Join
              </Button>
            </Stack>
          </Stack>
        )}
      </FrameFoot>
    </Page>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Blocks and mutes among people", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Before the reader answers: someone they block is among the attendees. */
export const EventBlocks: Story = { render: () => <EventPage blocks /> };

/** After they answered: the note stays in its place. */
export const EventMutesAnswered: Story = { render: () => <EventPage mutes answer="yes" /> };

/** All three at once: one sentence for the block and the mute over the answers; the attendees not shown, after them. */
export const EventAll: Story = {
  render: () => (
    <EventPage
      blocks
      mutes
      unlisted
      answer="maybe"
      title="Winter meetup of everyone who reads, translates and reviews, and of those who only want the hot chocolate"
    />
  ),
};

/** No one of the attendees can be shown: the list's empty state says so, and not that no one answered. */
export const EventNoneListed: Story = { render: () => <EventPage unlisted going={[]} /> };

/** A date poll, all three at once. */
export const PollAll: Story = { render: () => <PollPage blocks mutes unlisted /> };

/** Before joining: over Join, in the foot. */
export const RoomBeforeJoining: Story = { render: () => <RoomPage blocks /> };

/** Before joining, both at once, while the reader is in another room. */
export const RoomBeforeJoiningBoth: Story = {
  render: () => (
    <RoomPage blocks mutes moves name="A room with a name long enough to wrap onto a second line of a phone" />
  ),
};

/** In the call: under the room's head, also when that person joins later. */
export const RoomInCall: Story = { render: () => <RoomPage joined blocks mutes /> };
