// SPDX-License-Identifier: AGPL-3.0-only

// The parts of a voice chat room (ADR-0100 §5, §8, §10), each in every state, and the room they make together: the
// stage's tiles (the host speaking, a co-host with the microphone off, a speaker without an image, a name
// too long for its tile); the listeners' compact tiles (a hand raised, a co-host who
// listens); what stands over the controls: the lines of the call, and the band of who raised a hand, folded, unfolded,
// answered; the microphone's level, moving and still, and its check; reactions rising over the stage, Unicode and custom emoji, which stand still with reduced motion; a
// room as a line of a list (with its icon emoji, a custom one, none, a name that wraps, no speaker yet); the room's bar
// of controls for a speaker and for a listener, on and off; a host's tile opening its menu, the room's own menu open,
// and the confirmation of ending it; the room as the card of a post that links to it, open and ended; and the whole
// room at a phone's, a tablet's and a PC's width. The names are samples in English; the card's words are the app's
// catalog's, in en or ja by the story's locale.

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useLocale } from "react-aria-components";
import { Avatar } from "./avatar";
import { CustomEmoji } from "./content";
import { sampleCustomEmoji } from "./emoji.samples";
import { Button } from "./button";
import { ConfirmDialog } from "./dialog";
import { ActionRow, Byline, Entry, Stamp } from "./entry";
import { IconButton } from "./icon-button";
import { Box, Row, Stack } from "./layout";
import { PreviewStill } from "./preview";
import { GroupHeading, RowItem, RowList } from "./list";
import { MenuGroup, MenuItem, MenuSurface } from "./menu";
import { ago, images } from "./samples";
import {
  ParticipantGrid,
  ParticipantTile,
  ReactionFlow,
  RoomCard,
  RoomControl,
  RoomControls,
  RoomLine,
  RoomTitle,
  type Reaction,
} from "./voice";
import { RaisedHands, StatusLines, type RaisedHand } from "./voice-hands";
import { MicrophoneCheck, MicrophoneLevel, type WatchLevel } from "./voice-level";

const rem = (px: number) => `${px / rootPx}rem`;
const none = () => undefined;

/** The column of a screen: as wide as the app's main column at most, the frame's edge around it. */
function Column({ children }: { children: ReactNode }) {
  return <div style={{ maxWidth: rem(600), padding: rem(16) }}>{children}</div>;
}

const custom = (shortcode: string) => {
  const url = sampleCustomEmoji[shortcode] ?? "";
  return <CustomEmoji shortcode={shortcode} url={url} staticUrl={url} />;
};

/** The stage: the host speaking, two co-hosts, speakers, one without an image, a long name. */
function Stage() {
  return (
    <ParticipantGrid label="Speakers" size="stage">
      <ParticipantTile name="Mika" src={images.dusk} size="stage" role="Host" speaking="Speaking" onPress={none} />
      <ParticipantTile name="Ren" src={images.snow} size="stage" role="Co-host" muted="Microphone off" onPress={none} />
      <ParticipantTile name="Sora" src={images.logo} size="stage" onPress={none} />
      <ParticipantTile name="Aoi Tanaka" size="stage" speaking="Speaking" onPress={none} />
      <ParticipantTile name="Haruto" src={images.dusk} size="stage" muted="Microphone off" onPress={none} />
      <ParticipantTile
        name="Someone with a display name far too long for a tile"
        size="stage"
        self="You"
        role="Co-host"
        onPress={none}
      />
    </ParticipantGrid>
  );
}

const listenerNames = [
  "Yui",
  "Kenji",
  "Nao",
  "Emi",
  "Taro",
  "Saki",
  "Riku",
  "Hana",
  "Daichi",
  "Mei",
  "Shun",
  "Kana",
  "Yuto",
  "Alexandria Montgomery-Whitfield",
  "ليلى Layla",
];

/** The listeners: a hand raised, a co-host who listens, and the rest. */
function Listeners() {
  return (
    <ParticipantGrid label="Listeners" size="listener">
      {listenerNames.map((name, i) => (
        <ParticipantTile
          key={name}
          name={name}
          src={[images.dusk, images.snow, images.logo, undefined][i % 4]}
          size="listener"
          role={i === 2 ? "Co-host" : undefined}
          hand={i === 0 || i === 5 ? "Hand raised" : undefined}
          onPress={none}
        />
      ))}
    </ParticipantGrid>
  );
}

const sent: readonly (() => ReactNode)[] = [
  () => "👏",
  () => "😂",
  () => custom("sparkle"),
  () => "❤️",
  () => custom("party"),
  () => "🔥",
  () => "🙌",
];

/** Reactions as the room's stream brings them: one every so often, each gone once it has risen. */
function useReactions(every: number): [readonly Reaction[], (id: string) => void] {
  const [reactions, setReactions] = useState<readonly Reaction[]>(() =>
    [0, 1, 2].map((i) => ({ id: `r${String(i)}`, emoji: sent[i % sent.length]?.() })),
  );
  const next = useRef(3);
  useEffect(() => {
    const timer = setInterval(() => {
      const n = next.current++;
      setReactions((rs) => [...rs, { id: `r${String(n)}`, emoji: sent[n % sent.length]?.() }]);
    }, every);
    return () => {
      clearInterval(timer);
    };
  }, [every]);
  return [
    reactions,
    (id) => {
      setReactions((rs) => rs.filter((r) => r.id !== id));
    },
  ];
}

/** Readings of a microphone that hears a steady voice, so that a shot shows the same bar. */
const steadyVoice: WatchLevel = (listener) => {
  listener(0.6);
  const timer = setInterval(() => {
    listener(0.6);
  }, 100);
  return () => {
    clearInterval(timer);
  };
};

/** Readings of someone talking: words that swell and fall, and a pause now and then. */
const movingVoice: WatchLevel = (listener) => {
  let n = 0;
  const timer = setInterval(() => {
    n += 1;
    listener(n % 40 > 28 ? 0 : 0.35 + 0.35 * Math.sin(n * 1.3) + 0.25 * Math.sin(n * 0.4));
  }, 100);
  return () => {
    clearInterval(timer);
  };
};

/** Readings of a microphone nothing comes into. */
const noVoice: WatchLevel = () => none;

/**
 * The reader's controls: a speaker's microphone with its level, or a listener's hand, each named by what a press does
 * now, then a reaction, the settings of the sound, and leaving.
 */
function Controls({ speaker, on = false }: { speaker: boolean; on?: boolean }) {
  const [pressed, setPressed] = useState(on);
  const toggle = () => {
    setPressed((p) => !p);
  };
  return (
    <RoomControls label="Room controls" end={<RoomControl icon="leave" label="Leave" onPress={none} />}>
      {speaker ? (
        <RoomControl
          icon="microphone"
          label={pressed ? "Unmute" : "Mute"}
          on={pressed}
          level={pressed ? undefined : steadyVoice}
          onPress={toggle}
        />
      ) : (
        <RoomControl icon="hand" label={pressed ? "Lower hand" : "Raise hand"} on={pressed} onPress={toggle} />
      )}
      <RoomControl icon="react" label="React" onPress={none} />
      <RoomControl icon="display" label="Sound settings" onPress={none} />
    </RoomControls>
  );
}

/** Reactions held at a moment of their rise, Unicode and custom emoji, so that a shot shows them. */
const held: readonly Reaction[] = [
  { id: "a", emoji: "👏" },
  { id: "e", emoji: custom("sparkle") },
  { id: "c", emoji: "❤️" },
  { id: "b", emoji: custom("party") },
  { id: "d", emoji: "🔥" },
];

/** The room: its title, its stage under reactions held mid-rise, its listeners, and the reader's controls. */
function Room({ speaker }: { speaker: boolean }) {
  return (
    <Column>
      <Stack gap="entry-room">
        <RoomTitle icon="☕" name="Morning coffee chat" count={{ shown: "20", label: "20 in the room" }} />
        <Stack gap="entry-line">
          <GroupHeading>Speakers</GroupHeading>
          <PreviewStill>
            <ReactionFlow reactions={held} onDone={none}>
              <Stage />
            </ReactionFlow>
          </PreviewStill>
        </Stack>
        <Stack gap="entry-line">
          <GroupHeading>Listeners</GroupHeading>
          <Listeners />
        </Stack>
        <Controls speaker={speaker} />
      </Stack>
    </Column>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Voice chat", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The whole room, the reader on its stage: the speakers under the reactions, the listeners, a speaker's controls. */
export const RoomAsSpeaker: Story = { render: () => <Room speaker /> };

/** The whole room, the reader among its listeners: a listener's controls. */
export const RoomAsListener: Story = { render: () => <Room speaker={false} /> };

/**
 * The stage's tiles: the host speaking (ringed, its halo swelling; still with reduced motion), a co-host with the
 * microphone off, a speaker without an image who speaks, and a name cut to its tile.
 */
export const StageTiles: Story = {
  render: () => (
    <Column>
      <Stage />
    </Column>
  ),
};

/** The listeners' compact tiles: two hands raised, a co-host who listens. */
export const ListenerTiles: Story = {
  render: () => (
    <Column>
      <Listeners />
    </Column>
  ),
};

/**
 * Reactions over the stage, held at a moment of their rise at three heights, the highest fading, Unicode and custom
 * emoji, in lanes from the stage's end.
 */
export const Reactions: Story = {
  render: () => (
    <Column>
      <PreviewStill>
        <ReactionFlow reactions={held} onDone={none}>
          <Stage />
        </ReactionFlow>
      </PreviewStill>
    </Column>
  ),
};

/** Reactions rising over the stage as they arrive, each once; with reduced motion they fade in and out in place. */
export const ReactionsMoving: Story = {
  render: function Render() {
    const [reactions, done] = useReactions(500);
    return (
      <Column>
        <ReactionFlow reactions={reactions} onDone={done}>
          <Stage />
        </ReactionFlow>
      </Column>
    );
  },
};

/**
 * Rooms as lines of a list: with an icon emoji and the faces of who speaks; a custom emoji; none, the room's glyph in
 * its place; a name long enough to wrap; and a room no one speaks in yet.
 */
export const RoomLines: Story = {
  render: () => (
    <Column>
      <RowList label="Voice chat rooms">
        <RowItem>
          <RoomLine
            href="/voice/1"
            icon="☕"
            name="Morning coffee chat"
            caption="Hosted by Mika"
            count={{ shown: "20", label: "20 in the room" }}
            speakers={[
              { name: "Mika", src: images.dusk },
              { name: "Ren", src: images.snow },
              { name: "Sora", src: images.logo },
              { name: "Aoi" },
            ]}
          />
        </RowItem>
        <RowItem>
          <RoomLine
            href="/voice/2"
            icon={custom("party")}
            name="Release party for v0.2"
            caption="Hosted by Ren"
            count={{ shown: "48", label: "48 in the room" }}
            speakers={[{ name: "Ren", src: images.snow }]}
          />
        </RowItem>
        <RowItem>
          <RoomLine
            href="/voice/3"
            name="A room with a name long enough to wrap onto a second line, and then to be cut at the end of it"
            caption="Hosted by Sora with a display name that is long too"
            count={{ shown: "3", label: "3 in the room" }}
            speakers={[
              { name: "Sora", src: images.logo },
              { name: "Mika", src: images.dusk },
            ]}
          />
        </RowItem>
        <RowItem>
          <RoomLine
            href="/voice/4"
            icon="🎧"
            name="Quiet listening"
            caption="Hosted by Aoi"
            count={{ shown: "1", label: "1 in the room" }}
          />
        </RowItem>
      </RowList>
    </Column>
  ),
};

/**
 * A speaker's controls: the microphone on, named Mute, its level under its glyph; then off, knocked out and crossed out,
 * named Unmute; then going on, a spinner in its glyph's place; a reaction, the sound settings, and leaving apart: four, which a phone's 320 px holds, each narrower and its name wrapping.
 */
export const SpeakerControls: Story = {
  render: () => (
    <Column>
      <Stack gap="entry-room">
        <Controls speaker />
        <Controls speaker on />
        <RoomControls label="Room controls" end={<RoomControl icon="leave" label="Leave" onPress={none} />}>
          <RoomControl icon="microphone" label="Turning on the microphone…" busy onPress={none} />
        </RoomControls>
      </Stack>
    </Column>
  ),
};

/**
 * A listener's controls: Raise hand; then raised, knocked out, named Lower hand; then let speak, Speak the main action;
 * a reaction, the sound settings, and leaving apart.
 */
export const ListenerControls: Story = {
  render: () => (
    <Column>
      <Stack gap="entry-room">
        <Controls speaker={false} />
        <Controls speaker={false} on />
        <RoomControls label="Room controls" end={<RoomControl icon="leave" label="Leave" onPress={none} />}>
          <RoomControl icon="microphone" label="Speak" main onPress={none} />
        </RoomControls>
      </Stack>
    </Column>
  ),
};

/**
 * Tiles a press does nothing on (a listener's view of the room, before a host's menu): no control, nothing pressed or
 * focused, the same look at rest.
 */
export const TilesWithoutActions: Story = {
  render: () => (
    <Column>
      <ParticipantGrid label="Speakers" size="stage">
        <ParticipantTile name="Mika" src={images.dusk} size="stage" role="Host" speaking="Speaking" />
        <ParticipantTile name="Ren" src={images.snow} size="stage" muted="Microphone off" />
        <ParticipantTile name="Aoi Tanaka" size="stage" hand="Hand raised" />
      </ParticipantGrid>
    </Column>
  ),
};

/**
 * A host's tile of a participant with a raised hand, the trigger of the menu of what the host may do with them, open
 * as a popover: let speak and dismiss the hand, the co-host and the hand-over, then removing them, last and apart.
 */
export const TileWithHostMenu: Story = {
  render: () => (
    <Column>
      <div style={{ minHeight: rem(420) }}>
        <ParticipantGrid label="Listeners" size="listener">
          <MenuSurface
            trigger={<ParticipantTile name="Ren" src={images.snow} size="listener" hand="Hand raised" onPress={none} />}
            label="Actions for Ren"
            placement="bottom start"
            open
          >
            <MenuGroup>
              <MenuItem id="grant" icon="microphone">
                Let speak
              </MenuItem>
              <MenuItem id="dismiss" icon="declineHand">
                Dismiss the raised hand
              </MenuItem>
              <MenuItem id="cohost" icon="members">
                Make co-host
              </MenuItem>
              <MenuItem id="hand-over" icon="room">
                Make host…
              </MenuItem>
            </MenuGroup>
            <MenuGroup>
              <MenuItem id="remove" icon="leave">
                Remove from the room…
              </MenuItem>
            </MenuGroup>
          </MenuSurface>
          <ParticipantTile name="Kai" size="listener" onPress={none} />
        </ParticipantGrid>
      </div>
    </Column>
  ),
};

/**
 * The head of a room for its host: the title, and Manage the room, open as a popover (a sheet on a phone): its
 * settings and invitations, then End the room…, last and apart.
 */
export const RoomMenuOpen: Story = {
  render: () => (
    <Column>
      <div style={{ minHeight: rem(320) }}>
        <Row align="start" gap="entry-caption">
          <Box grow>
            <RoomTitle icon="☕" name="Morning coffee chat" count={{ shown: "12", label: "12 people" }} />
          </Box>
          <Box rigid>
            <MenuSurface
              trigger={
                <Button size="timeline" touch>
                  Manage the room
                </Button>
              }
              label="Manage the room"
              placement="bottom end"
              open
            >
              <MenuGroup>
                <MenuItem id="settings" icon="settings">
                  Room settings
                </MenuItem>
                <MenuItem id="invitations" icon="invite">
                  Invitations
                </MenuItem>
              </MenuGroup>
              <MenuGroup>
                <MenuItem id="end" icon="leave">
                  End the room…
                </MenuItem>
              </MenuGroup>
            </MenuSurface>
          </Box>
        </Row>
      </div>
    </Column>
  ),
};

/** The confirmation of ending a room, in the flow of the page as the modal would place it. */
export const EndRoomConfirmation: Story = {
  render: () => (
    <Column>
      <ConfirmDialog
        layer={false}
        title="End the room?"
        cancel="Cancel"
        confirm="End the room"
        onCancel={none}
        onConfirm={none}
      >
        Everyone in it leaves. This cannot be undone.
      </ConfirmDialog>
    </Column>
  ),
};

/** A room's title without how many are in it, as a visitor's page and an ended room's show it. */
export const TitleWithoutCount: Story = {
  render: () => (
    <Column>
      <RoomTitle icon="☕" name="Morning coffee chat" />
    </Column>
  ),
};

/** The controls while one cannot be pressed (the microphone while the call connects). */
export const ControlsDisabled: Story = {
  render: () => (
    <Column>
      <Box>
        <RoomControls label="Room controls" end={<RoomControl icon="leave" label="Leave" onPress={none} />}>
          <RoomControl icon="microphone" label="Mute" isDisabled />
          <RoomControl icon="react" label="React" onPress={none} />
        </RoomControls>
      </Box>
    </Column>
  ),
};

/**
 * The card's words, in en or ja by the story's locale: the app's catalog (appcomponents room.open_now, room.hosted_by,
 * room.speaking, room.count, room.join, room.ended); the posts' texts are samples.
 */
function useCardWords() {
  const ja = useLocale().locale.startsWith("ja");
  return ja
    ? {
        started: "通話のルームを開きました。話しに来てください。",
        shared: "このルーム、いま盛り上がっています。",
        live: "開催中",
        hostedBy: (host: string) => `ホスト: ${host}`,
        speaking: "話しています",
        count: (n: number) => ({ shown: String(n), label: `${String(n)} 人が参加中` }),
        join: "参加する",
        ended: "終了",
      }
    : {
        started: "Started a voice chat room. Come and talk.",
        shared: "This room is lively right now.",
        live: "Open now",
        hostedBy: (host: string) => `Hosted by ${host}`,
        speaking: "speaking",
        count: (n: number) => ({ shown: String(n), label: `${String(n)} in the room` }),
        join: "Join",
        ended: "Ended",
      };
}

const longHost = "Bartholomew-Maximilian Featherstonehaugh-Cholmondeley";

/** A post with the card after its text and before its actions, where a link card would be. */
function CardPost({
  author,
  src,
  text,
  children,
}: {
  author: string;
  src?: string | undefined;
  text: string;
  children: ReactNode;
}) {
  const id = useId();
  return (
    <Entry labelledBy={id}>
      <Byline
        avatar={<Avatar name={author} src={src} size="post" decorative />}
        name={author}
        nameId={id}
        handle={`@${author.toLowerCase()}`}
        href={`/@${author.toLowerCase()}`}
        end={<Stamp glyph={{ icon: "public", label: "Public" }} date={ago(600_000)} />}
      />
      <p className="m-0">{text}</p>
      {children}
      <ActionRow end={<IconButton icon="more" label="More" />}>
        <IconButton icon="reply" label="Reply" />
        <IconButton icon="boost" label="Boost" />
        <IconButton icon="favourite" label="Favourite" />
        <IconButton icon="bookmark" label="Bookmark" />
      </ActionRow>
    </Entry>
  );
}

/** The posts of a timeline with a room's card. */
function CardPosts() {
  const w = useCardWords();
  return (
    <Stack gap="feed">
      <CardPost author="Mika" src={images.dusk} text={w.started}>
        <RoomCard
          href="/voice/1"
          icon="☕"
          name="Morning coffee chat"
          live={w.live}
          host={{ name: "Mika", src: images.dusk }}
          hostedBy={w.hostedBy("Mika")}
          speakers={[{ name: "Ren", src: images.snow }, { name: "Sora", src: images.logo }, { name: "Aoi" }]}
          speaking={w.speaking}
          count={w.count(20)}
          join={w.join}
        />
      </CardPost>
      <CardPost author="Ren" src={images.snow} text={w.shared}>
        <RoomCard
          href="/voice/2"
          icon={custom("party")}
          name="リリースパーティー v0.2 と、その後の長い長い反省会、および次のマイルストーンについての雑談の部屋"
          live={w.live}
          host={{ name: longHost }}
          hostedBy={w.hostedBy(longHost)}
          speakers={[{ name: "Ren", src: images.snow }]}
          speaking={w.speaking}
          count={w.count(48)}
          join={w.join}
        />
      </CardPost>
      <CardPost author="Aoi" text={w.started}>
        <RoomCard
          href="/voice/3"
          name="Quiet listening"
          live={w.live}
          host={{ name: "Aoi" }}
          hostedBy={w.hostedBy("Aoi")}
          speaking={w.speaking}
          count={w.count(1)}
          join={w.join}
        />
      </CardPost>
      <CardPost author="Mika" src={images.dusk} text={w.started}>
        <RoomCard icon="🎧" name="Late night radio" ended={w.ended} />
      </CardPost>
      <CardPost author="Ren" src={images.snow} text={w.shared}>
        <RoomCard
          icon={custom("party")}
          name="A room with a name long enough to wrap onto a second line, and then to be cut at the end of it"
          ended={w.ended}
        />
      </CardPost>
    </Stack>
  );
}

/**
 * A room as the card of a post that links to it (ADR-0100 §17), after the text and before the actions: open with its
 * icon emoji, its host and three other speakers (one a logo on transparency); open with a custom emoji, a long ja name
 * and a long host's name; open with no icon and the host alone; ended; and ended with a long name.
 */
export const RoomCards: Story = {
  render: () => (
    <Column>
      <CardPosts />
    </Column>
  ),
};

/**
 * What the call goes through, over the room's controls: a line alone, one with what a press does about it, one the
 * reader closes, and one that wraps, on a surface of their own.
 */
export const Lines: Story = {
  render: () => (
    <Column>
      <StatusLines
        closeLabel="Close"
        lines={[
          { key: "connection", words: "Reconnecting…" },
          {
            key: "held",
            words: "Your browser is holding the sound back.",
            action: { label: "Hear the room", onPress: none },
          },
          {
            key: "input",
            words: "The microphone you chose was disconnected. The call uses the system default now.",
            onClose: none,
          },
        ]}
      />
    </Column>
  ),
};

/** Those who raised a hand, the first raised first, one with a name too long for a phone's line. */
const raised: readonly { name: string; src?: string }[] = [
  { name: "Ren", src: images.snow },
  { name: "Alexandria Montgomery-Whitfield", src: images.dusk },
  { name: "Yui" },
  { name: "Kenji", src: images.logo },
  { name: "Donaudampfschifffahrtsgesellschaftskapitänin" },
  { name: "Emi", src: images.dusk },
  { name: "Taro" },
  { name: "Saki", src: images.snow },
];

/** The band over hands that a press answers a moment later, as the server would. */
function Band({ count, settled = [], open }: { count: number; settled?: readonly RaisedHand[]; open?: boolean }) {
  const [hands, setHands] = useState<readonly RaisedHand[]>(() => [
    ...settled,
    ...raised.slice(settled.length, count).map(({ name, src }) => ({
      key: name,
      name,
      src,
      grantName: `Let speak: ${name}`,
      declineName: `Decline: ${name}`,
    })),
  ]);
  const [clear] = useState(() => () => {
    setHands((all) => all.filter((h) => h.became === undefined));
  });
  const change = (key: string, now: Partial<RaisedHand>) => {
    setHands((all) => all.map((h) => (h.key === key ? { ...h, ...now } : h)));
  };
  return (
    <RaisedHands
      label="Raised hands"
      counted={(n) => `${String(n)} ${n === 1 ? "hand" : "hands"} raised`}
      more={(n) => `${String(n)} more`}
      fold="Show less"
      grant="Let speak"
      decline="Decline"
      hands={hands}
      onAnswer={(key, granted) => {
        change(key, { going: granted ? "grant" : "decline" });
        setTimeout(() => {
          change(key, { going: undefined, became: granted ? "Can speak now" : "Declined" });
        }, 600);
      }}
      onSettled={clear}
      defaultOpen={open}
    />
  );
}

/** One hand up: how many, and who, with both answers. */
export const HandRaised: Story = {
  render: () => (
    <Column>
      <Band count={1} />
    </Column>
  ),
};

/** Four hands up: the first raised, and what unfolds the others. A press answers, and the next takes the place after a while. */
export const HandsRaised: Story = {
  render: () => (
    <Column>
      <Band count={4} />
    </Column>
  ),
};

/** Unfolded: five rows and a half of eight, a long name on two lines, one too long for its line cut at its end. */
export const HandsUnfolded: Story = {
  render: () => (
    <Column>
      <Band count={8} open />
    </Column>
  ),
};

/** Unfolded, three settled in their place (let speak, declined, lowered by themselves), an answer on its way. */
export const HandsAnswered: Story = {
  render: () => (
    <Column>
      <Band
        count={6}
        open
        settled={["Can speak now", "Declined", "Hand lowered", undefined].map((became, i) => {
          const { name, src } = raised[i] ?? { name: "" };
          return {
            key: name,
            name,
            src,
            became,
            going: became === undefined ? "grant" : undefined,
            grantName: `Let speak: ${name}`,
            declineName: `Decline: ${name}`,
          };
        })}
      />
    </Column>
  ),
};

/** The microphone's level: a steady voice, someone talking (one length with reduced motion), nothing heard, muted. */
export const Level: Story = {
  render: () => (
    <Column>
      <Stack gap="entry-room">
        <MicrophoneLevel watch={steadyVoice} on />
        <MicrophoneLevel watch={movingVoice} on />
        <MicrophoneLevel watch={noVoice} on />
        <MicrophoneLevel watch={steadyVoice} on={false} />
      </Stack>
    </Column>
  ),
};

/** The check of the microphone under its choice: it hears the reader; nothing comes in; it is off. */
export const Check: Story = {
  render: () => {
    const mute = (words: string) => (
      <Button size="timeline" touch onPress={none}>
        {words}
      </Button>
    );
    return (
      <Column>
        <Stack gap="entry-room">
          <MicrophoneCheck watch={steadyVoice} on control={mute("Mute")}>
            Your microphone picks up your voice.
          </MicrophoneCheck>
          <MicrophoneCheck watch={noVoice} on control={mute("Mute")}>
            Nothing is picked up now. If this stays while you speak, choose another microphone.
          </MicrophoneCheck>
          <MicrophoneCheck watch={noVoice} on={false} control={mute("Unmute")}>
            Your microphone is off.
          </MicrophoneCheck>
        </Stack>
      </Column>
    );
  },
};
