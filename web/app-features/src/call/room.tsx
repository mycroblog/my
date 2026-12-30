// SPDX-License-Identifier: AGPL-3.0-only

// A voice chat room's page, at /voice/{id} (ADR-0100 §5, §9, §10; ADR-0101 §7; FR-924, FR-930), for the listener:
//
// - Before joining: the room's title (its icon, its name, how many are in it of its maximum, marked once it is full),
//   who hosts it and its description, that it is full where it is, who is in it (the speakers on its stage, the
//   listeners under them), and Join, the screen's one action, at its foot under the sentence that joining shows the
//   reader's name in that list (and that it leaves the room the reader is in, if any), and why a join failed.
// - In it, the call of calls.ts: under the room's head and the notices of the room itself (more people in it than its
//   maximum, which was lowered), the participants as the room's stream has them, who talks ringed, the microphones off
//   and the raised hands marked, the reactions rising over the stage; and the room's foot (room-foot.tsx), at the
//   viewport's bottom however few are in the room: what the call goes through, the raised hands, and the reader's
//   controls. A speaker's own tile opens Stop speaking too. The first call on a phone opens with the warning of
//   background.tsx. The shell shows no call bar on this page: the room's controls are its own.
// - For its host and co-hosts (host.tsx): a participant's tile opens what they may do with them, the room's menu in
//   its head leads to its settings and invitations and ends it, and the host's Leave asks who hosts next or to end it
//   while others are in the room.
// - That someone the reader blocks or mutes is in the room, never who: over Join, and under the room's head in it. A
//   participant they block is shown as everyone is, with no mark (ADR-0100 §18).
// - For a reader who is not its host: More in its head (or the last group of a co-host's menu), which reports the room
//   and its host to the moderators (report.tsx), before joining and in it.
// - After the call: why the reader is no longer in it, when it was not their own doing (room-end.ts), over the room as
//   it is now, or over that it ended.
// - A room the reader does not see or that ended: what its summary says (ended, with its name where the server shows
//   it, or the call knew it). A visitor who is not signed in gets the summary alone, that only this server's people
//   join, and the sign-in that leads into the room.
//
// What changes while the page shows is said once, in the one polite live region the page keeps from the start (a new
// element of it each time); the lines shown say it again for the eye, and are no live region of their own. After a
// join the focus goes to the room's controls, and after a leave to Join, or to the way back where the room is gone.

import {
  KnownPeopleNote,
  nameOf,
  roomIcon,
  useHeadcount,
  useKnownPeopleWords,
  voiceInvitationsPath,
  voiceRoomSettingsPath,
} from "@my/app-components";
import {
  isVoiceLeaveRefused,
  useCustomEmojis,
  useInstance,
  useViewer,
  useVoiceRoom,
  useVoiceRoomEndedHere,
  useVoiceRoomSummary,
  type AppData,
  type VoiceRoom,
  type VoiceHostOperation,
  type VoiceRoomParticipant,
  type VoiceSelfOperation,
} from "@my/app-data";
import {
  BackButton,
  Box,
  Button,
  CustomEmoji,
  FeedNotice,
  FormAlert,
  FrameFoot,
  GroupHeading,
  ModalPresence,
  ParticipantGrid,
  ParticipantTile,
  Placeholder,
  ReactionFlow,
  RoomTitle,
  Row,
  ScreenHead,
  ScreenStack,
  Spoken,
  Stack,
  TextLink,
  useLocale,
  type Reaction,
} from "@my/design-system";
import { ProblemError } from "@mycroblog/mykit";
import { useEffect, useEffectEvent, useRef, useState, type ReactNode, type RefObject } from "react";
import { stringsIn } from "../locale";
import { ReportDialog } from "../report";
import { BackgroundWarning, warnsOfBackground } from "./background";
import { CallKey } from "./keys";
import { CallUnavailableError, useVoiceCall, useVoiceCallState } from "./calls";
import {
  causeOf,
  EndRoomDialog,
  failedWords,
  HostAskDialog,
  LeaveDialog,
  opKey,
  ParticipantMenu,
  RoomMenu,
  SelfMenu,
  type AskedOperation,
  type HostFailure,
} from "./host";
import { endSentence, isUnavailableEnd } from "./ends";
import { clearLeaveAsk, hostsOthers, useLeaveAsk } from "./leave-ask";
import { isStillUp, type Raise } from "./hands";
import { callLines, failedOf, type FailedAction } from "./lines";
import { RoomFoot, useHandBand, type HostPress } from "./room-foot";
import { joinRoom, sawRoomEnd, useRoomEnd, type RoomEnd } from "./room-end";
import type { ShownReaction, VoiceCall, VoiceCallState } from "./voice-call";

type T = ReturnType<typeof stringsIn>["t"];

/** The name of the room of `id` once it is known, for the screen's heading and the document's title. */
export function useVoiceRoomTitle(id: string, signedIn: boolean): string | undefined {
  const state = useVoiceCallState();
  const off = useVoiceOff();
  const inIt = state !== null && state.roomId === id;
  const { room } = useVoiceRoom(id, signedIn && !inIt && !off);
  const { summary } = useVoiceRoomSummary(id, !signedIn && !off);
  return inIt ? state.room.name : (room?.name ?? summary?.name);
}

/** Whether the voice chat is off on the server: its pages say so and show nothing else. */
export function useVoiceOff(): boolean {
  return useInstance()?.voice_enabled === false;
}

/**
 * A reaction's emoji as it is drawn: the custom emoji whose images came with it, which the picker may not list, else a
 * custom emoji of the picker by its `:shortcode:`, else the text.
 */
function useReactionEmoji(): (r: ShownReaction) => ReactNode {
  const custom = useCustomEmojis();
  return ({ emoji, custom: sent }) => {
    const code = /^:([\w+-]+):$/u.exec(emoji)?.[1];
    const found = sent ?? (code === undefined ? undefined : custom.find((e) => e.shortcode === code));
    return found === undefined ? (
      emoji
    ) : (
      <CustomEmoji shortcode={found.shortcode} url={found.url} staticUrl={found.static_url} />
    );
  };
}

/** Moves the focus into `place` (its first button) once `now` turns true: after the reader's join or leave. */
function useFocusInto(place: RefObject<HTMLElement | null>, now: boolean): void {
  useEffect(() => {
    if (now) place.current?.querySelector<HTMLElement>("button:not([disabled]), a[href]")?.focus();
  }, [place, now]);
}

/**
 * What the call knows of the participants beyond the room: who talks, whose microphone is on, who the reader is; the
 * call; and what the tiles do in it: a speaker's own stops speaking (`onListen`), another's does what the host and the
 * co-hosts may (`onHost`, and `onHostAsk` for what is asked first).
 */
type Live = {
  readonly state: VoiceCallState;
  readonly call?: VoiceCall | undefined;
  readonly onListen?: (() => void) | undefined;
  readonly onHost?: HostPress | undefined;
  readonly onHostAsk?: ((op: AskedOperation, target: VoiceRoomParticipant) => void) | undefined;
};

/**
 * The participants of `room`: the speakers on its stage, under the reactions while in the call, then the listeners, the reader first;
 * in the call, the tile of a participant the reader hosts or co-hosts for opens what they may do with them, and a
 * speaker's own opens Stop speaking.
 */
function Participants({ room, live, t }: { room: VoiceRoom; live: Live | undefined; t: T }) {
  const state = live?.state;
  const viewer = useViewer();
  const emojiOf = useReactionEmoji();
  const selfId = state?.self?.account.id ?? viewer?.id;
  const stage = room.participants.filter((p) => p.role === "speaker");
  // The reader first, whose own hand they look for.
  const listeners = room.participants
    .filter((p) => p.role === "listener")
    .toSorted((a, b) => Number(b.account.id === selfId) - Number(a.account.id === selfId));
  const tile = (p: VoiceRoomParticipant, size: "stage" | "listener") => {
    const own = p.account.id === selfId;
    const talking =
      state !== undefined &&
      ((own && state.microphone && state.talking.has(state.session)) ||
        (p.session !== undefined && state.talking.has(p.session)));
    const micOff =
      state !== undefined && p.role === "speaker" && (own ? !state.microphone : state.mics.get(p.account.id) !== true);
    const shown = {
      name: nameOf(p.account),
      src: p.account.avatar?.small.url,
      size,
      self: own ? t("voice.self") : undefined,
      role: p.hosting ? t("voice.role_host") : p.cohosting ? t("voice.role_cohost") : undefined,
      speaking: talking ? t("voice.speaking") : undefined,
      muted: micOff ? t("voice.mic_off") : undefined,
      hand: p.hand_raised ? t("voice.hand") : undefined,
    };
    if (live?.onListen === undefined || live.onHost === undefined || live.onHostAsk === undefined)
      return <ParticipantTile key={p.account.id} {...shown} />;
    if (own && p.role === "speaker")
      return <SelfMenu key={p.account.id} name={nameOf(p.account)} tile={shown} onListen={live.onListen} t={t} />;
    return (
      <ParticipantMenu
        key={p.account.id}
        room={room}
        self={state?.self}
        target={p}
        tile={shown}
        onAsk={live.onHostAsk}
        onRun={live.onHost}
        t={t}
      />
    );
  };
  const reactions: Reaction[] = (state?.reactions ?? []).map((r) => ({ id: String(r.id), emoji: emojiOf(r) }));
  const stageGrid = (
    <ParticipantGrid label={t("voice.speakers")} size="stage">
      {stage.map((p) => tile(p, "stage"))}
    </ParticipantGrid>
  );
  return (
    <>
      <Stack gap="entry-line">
        <GroupHeading>{t("voice.speakers")}</GroupHeading>
        {state === undefined ? (
          stageGrid
        ) : (
          // The call drops a reaction once it has shown its while.
          <ReactionFlow reactions={reactions} onDone={() => undefined}>
            {stageGrid}
          </ReactionFlow>
        )}
      </Stack>
      <Stack gap="entry-line">
        <GroupHeading>{t("voice.listeners")}</GroupHeading>
        {listeners.length === 0 ? (
          <Placeholder place="section" state="empty" icon="hear" text={t("voice.no_listeners")} />
        ) : (
          <ParticipantGrid label={t("voice.listeners")} size="listener">
            {listeners.map((p) => tile(p, "listener"))}
          </ParticipantGrid>
        )}
      </Stack>
    </>
  );
}

/**
 * The report of the room, for a reader who is not its host: what opens it, for the room's menu (none for its host),
 * and the panel while it is open.
 */
function useRoomReport(room: VoiceRoom): { onReport: (() => void) | undefined; dialog: ReactNode } {
  const viewer = useViewer()?.id;
  const [open, setOpen] = useState(false);
  const offered = viewer !== undefined && viewer !== room.host.id;
  return {
    onReport: offered
      ? () => {
          setOpen(true);
        }
      : undefined,
    dialog: (
      <ModalPresence>
        {open && (
          <ReportDialog
            key="report"
            subject={{ kind: "room", account: room.host, id: room.id, name: room.name }}
            onClose={() => {
              setOpen(false);
            }}
          />
        )}
      </ModalPresence>
    ),
  };
}

/** The back button to the rooms. */
function Back({ onBack, t }: { onBack: () => void; t: T }) {
  return <BackButton onPress={onBack}>{t("voice.back")}</BackButton>;
}

/**
 * The head of a room's page: back to the rooms, then its title with how many are in it of its maximum, and the room's
 * menu at its end.
 */
function Head({ room, onBack, menu, t }: { room: VoiceRoom; onBack: () => void; menu?: ReactNode; t: T }) {
  const count = useHeadcount(room.participants_count, room.max_participants);
  const title = <RoomTitle icon={roomIcon(room.icon)} name={room.name} count={count} />;
  return (
    <ScreenHead back={<Back onBack={onBack} t={t} />}>
      {menu === undefined || menu === null ? (
        title
      ) : (
        <Row align="start" gap="entry-caption">
          <Box grow>{title}</Box>
          <Box rigid>{menu}</Box>
        </Row>
      )}
    </ScreenHead>
  );
}

/**
 * Who hosts the room, while the host is not on its stage (whose tile says Host), and its description as the host
 * wrote it.
 */
function About({ room, t }: { room: VoiceRoom; t: T }) {
  const hostShown = room.participants.some((p) => p.hosting);
  if (hostShown && room.description === "") return null;
  return (
    <Stack gap="hair">
      {!hostShown && (
        <Box as="p" text="body" tone="muted" dir="auto">
          {t("voice.hosted_by", { host: nameOf(room.host) })}
        </Box>
      )}
      {room.description !== "" && (
        <Box as="p" text="body" keeps="lines" dir="auto">
          {room.description}
        </Box>
      )}
    </Stack>
  );
}

/**
 * What a room in the call says while more people are in it than its maximum, after its maximum was lowered; null
 * while it is not. Its host reads how to let new people join, while the maximum in force is the one they set (below
 * the server's), and the way to Room settings after it (`host`); everyone else, and the host under the server's lower
 * maximum, reads that no one was removed.
 */
function useOverMax(state: VoiceCallState | null, t: T): { words: string; host: boolean } | null {
  const serverMax = useInstance()?.voice_max_participants;
  if (state === null || state.room.participants_count <= state.room.max_participants) return null;
  const max = state.room.max_participants;
  const host = state.self?.hosting === true && serverMax !== undefined && max < serverMax;
  return { words: t("voice.over_max", { reader: host ? "host" : "other", max }), host };
}

/** That someone the reader blocks or mutes is in `room`, for the eye: the live region says it as it becomes true. */
function Known({ room }: { room: VoiceRoom }) {
  return <KnownPeopleNote place="room" blocks={room.blocks_participant} mutes={room.mutes_participant} />;
}

/** Why the reader is no longer in the room, for the eye: the live region says it to assistive technology. */
function Line({ children }: { children: string }) {
  return (
    <Box as="p" dir="auto">
      {children}
    </Box>
  );
}

/** Why a join failed, as the screen says it. */
type JoinFailure = "full" | "hosting" | "unavailable" | "other";

function joinFailureOf(error: unknown): JoinFailure {
  if (error instanceof CallUnavailableError) return "unavailable";
  if (error instanceof ProblemError && error.problem.type === "/api/v1/problems/voice-room-full") return "full";
  if (error instanceof ProblemError && error.problem.type === "/api/v1/problems/voice-hosting-elsewhere")
    return "hosting";
  return "other";
}

const joinWords = {
  full: "voice.join_full",
  hosting: "voice.join_hosting",
  unavailable: "voice.join_unavailable",
  other: "voice.join_failed",
} as const;

/** What a part of the page says once, in the page's live region. */
type Say = (words: string) => void;

/** The room before the reader joins it: who is in it, and Join at its foot. */
function BeforeJoin({
  data,
  room,
  end,
  focus,
  onBack,
  onJoined,
  say,
  t,
}: {
  data: AppData;
  room: VoiceRoom;
  end: RoomEnd | null;
  /** The reader left the room here: the focus goes to Join. */
  focus: boolean;
  onBack: () => void;
  onJoined: () => void;
  say: Say;
  t: T;
}) {
  const other = useVoiceCallState();
  const report = useRoomReport(room);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<JoinFailure | null>(null);
  const foot = useRef<HTMLDivElement>(null);
  useFocusInto(foot, focus);
  const join = () => {
    if (busy) return;
    setBusy(true);
    setFailure(null);
    // Inside the press: the call's sound starts there, or the browser holds it back until another.
    joinRoom(data, room.id)
      .then(onJoined, (error: unknown) => {
        const failed = joinFailureOf(error);
        setFailure(failed);
        say(t(joinWords[failed]));
      })
      .finally(() => {
        setBusy(false);
      });
  };
  return (
    <ScreenStack>
      <Head
        room={room}
        onBack={onBack}
        menu={
          <RoomMenu
            self={undefined}
            settingsHref={voiceRoomSettingsPath(room.id)}
            invitationsHref={voiceInvitationsPath(room.id)}
            onEnd={() => undefined}
            onReport={report.onReport}
            t={t}
          />
        }
        t={t}
      />
      {report.dialog}
      {end !== null && <Line>{endSentence(end, t)}</Line>}
      <About room={room} t={t} />
      {/* The room's state, before who is in it; Join stays, for a place someone may have just left. */}
      {room.participants_count >= room.max_participants && (
        <FormAlert regular announce={false}>
          {t("voice.join_full")}
        </FormAlert>
      )}
      <Participants room={room} live={undefined} t={t} />
      {!busy && <CallKey id="join" label={t("voice.join")} onPress={join} />}
      <FrameFoot>
        <div ref={foot}>
          {/* One group: its lines at the body's leading, as far apart as a group's parts are. */}
          <Stack gap="screen-field-gap">
            <Box as="p" text="body" dir="auto">
              {t("voice.join_note")}
            </Box>
            <Known room={room} />
            {other !== null && other.roomId !== room.id && (
              <Box as="p" text="body" tone="muted" dir="auto">
                {t("voice.join_moves", { room: other.room.name })}
              </Box>
            )}
            {/* The page's live region says it: the notice is for the eye. */}
            {failure !== null && (
              <FormAlert regular announce={false}>
                {t(joinWords[failure])}
              </FormAlert>
            )}
            {/* The screen's one action, the foot's whole width, where the thumb is. */}
            <Stack>
              <Button kind="primary" size="form" busy={busy} onPress={join}>
                {t("voice.join")}
              </Button>
            </Stack>
          </Stack>
        </div>
      </FrameFoot>
    </ScreenStack>
  );
}

/** A dialog of the host's over the room, and whom it is about. */
type Asking =
  { readonly kind: "leave" | "end" } | { readonly kind: AskedOperation; readonly target: VoiceRoomParticipant };

/** The room while the reader is in it: the call's participants, what it goes through, and the reader's controls. */
function InRoom({
  call,
  state,
  sheet,
  focus,
  onBack,
  onLeaving,
  say,
  t,
}: {
  call: VoiceCall;
  state: VoiceCallState;
  sheet: boolean;
  /** The reader joined here: the focus goes to the room's controls. */
  focus: boolean;
  onBack: () => void;
  /** The reader pressed Leave: the focus is to go to Join once the room shows without them. */
  onLeaving: () => void;
  say: Say;
  t: T;
}) {
  const { room, self } = state;
  const overMax = useOverMax(state, t);
  // Which of the reader's presses failed last, as the line names it.
  const [failed, setFailed] = useState<FailedAction | null>(null);
  const [hostFailed, setHostFailed] = useState<(HostFailure & { readonly hand?: Raise | undefined }) | null>(null);
  // An answer that failed is told while the hand it was about is up.
  if (hostFailed?.hand !== undefined && !isStillUp(room, hostFailed.hand)) setHostFailed(null);
  // The host's dialogs: who hosts next as they leave, ending the room, removing someone or handing the room over. The
  // call's bar of another screen asks for the first as it leads here (leave-ask.ts).
  const [asking, setAsking] = useState<Asking | null>(null);
  const askedFromBar = useLeaveAsk(room.id);
  const [warning, setWarning] = useState(warnsOfBackground);
  const report = useRoomReport(room);
  const leaving = asking?.kind === "leave" || (askedFromBar && asking === null);
  const controls = useRef<HTMLDivElement>(null);
  const connecting = state.phase === "connecting" || self === undefined;
  // Once the controls can be pressed: a disabled one takes no focus.
  useFocusInto(controls, focus && !connecting);
  const fail = (action: FailedAction) => {
    setFailed(action);
    say(t("voice.act_failed", { action }));
  };
  const act = (operation: VoiceSelfOperation) => {
    setFailed(null);
    return (operation === "speak" ? call.speak() : call.act(operation)).then(
      () => true,
      () => {
        fail(failedOf[operation]);
        return false;
      },
    );
  };
  const hostFail = (failure: HostFailure, hand?: Raise) => {
    setHostFailed({ ...failure, hand });
    say(failedWords(failure, t));
  };
  const band = useHandBand(room, self);
  // Whom the reader let speak: told until they speak, ask again, leave, or may speak no more.
  const [granted, setGranted] = useState<readonly string[]>([]);
  const waited = granted.filter((id) =>
    room.participants.some((p) => p.account.id === id && p.role === "listener" && !p.hand_raised),
  );
  if (waited.length !== granted.length) setGranted(waited);
  const forget = (id: string) => {
    setGranted((ids) => ids.filter((other) => other !== id));
  };
  const host = (op: VoiceHostOperation, target: VoiceRoomParticipant) => {
    const { id } = target.account;
    const name = nameOf(target.account);
    const answer = target.hand_raised && (op === "grant" || op === "dismiss") ? op : null;
    setHostFailed(null);
    if (answer !== null) band.answered(id, answer);
    call.host(id, op).then(
      () => {
        if (answer !== null) band.settled(id, true);
        if (op === "revoke") forget(id);
        if (op !== "grant") return;
        setGranted((ids) => [...ids.filter((other) => other !== id), id]);
        say(t("voice.host.hand_granted", { name }));
      },
      (error: unknown) => {
        if (answer !== null) band.settled(id, false);
        const hand = answer === null ? undefined : { id, at: target.hand_raised_at };
        // Its hand went down meanwhile: the row says that, and there is nothing to try again.
        if (hand !== undefined && !isStillUp(call.getState().room, hand)) return;
        hostFail({ op, name, cause: causeOf(error) }, hand);
      },
    );
  };
  const sayHands = useEffectEvent((count: number) => {
    say(t("voice.host.hands", { count }));
  });
  useEffect(
    () =>
      call.onHandRaised(({ count }) => {
        sayHands(count);
      }),
    [call],
  );
  /** The room's controls take the focus once a dialog has left: what it acted from may be gone with it. */
  const focusControls = () => {
    requestAnimationFrame(() => {
      controls.current?.querySelector<HTMLElement>("[data-room-control]:not([disabled])")?.focus();
    });
  };
  const leave = (end?: true) => {
    setFailed(null);
    // A host with others in the room chooses who hosts next, or ends it.
    if (end === undefined && hostsOthers(room, self)) {
      setAsking({ kind: "leave" });
      return;
    }
    onLeaving();
    call.leave(end === undefined ? undefined : { end }).catch((error: unknown) => {
      // Someone joined since the press: the host chooses who hosts next.
      if (isVoiceLeaveRefused(error)) setAsking({ kind: "leave" });
      else fail("leave");
    });
  };
  return (
    <ScreenStack
      busy={state.phase === "connecting"}
      foot={
        <FrameFoot keepsRoom>
          <div ref={controls}>
            <RoomFoot
              call={call}
              state={state}
              band={band}
              presses={{
                failed,
                hostFailed,
                granted: room.participants.filter((p) => waited.includes(p.account.id)),
                onCloseFailed: () => {
                  setFailed(null);
                },
                onCloseHostFailed: () => {
                  setHostFailed(null);
                },
                onCloseGranted: forget,
              }}
              sheet={sheet}
              onAct={act}
              onHost={host}
              onFailed={fail}
              say={say}
              onLeave={() => {
                leave();
              }}
              t={t}
            />
          </div>
        </FrameFoot>
      }
    >
      <Head
        room={room}
        onBack={onBack}
        menu={
          <RoomMenu
            self={self}
            settingsHref={voiceRoomSettingsPath(room.id)}
            invitationsHref={voiceInvitationsPath(room.id)}
            onEnd={() => {
              setAsking({ kind: "end" });
            }}
            onReport={report.onReport}
            t={t}
          />
        }
        t={t}
      />
      {report.dialog}
      <About room={room} t={t} />
      <Known room={room} />
      {overMax !== null && (
        <FormAlert
          regular
          announce={false}
          action={
            // The host's sentence leads to where the maximum is raised, as the room's menu does.
            overMax.host ? (
              <TextLink href={voiceRoomSettingsPath(room.id)}>{t("voice.settings.title")}</TextLink>
            ) : undefined
          }
        >
          {overMax.words}
        </FormAlert>
      )}
      <Participants
        room={room}
        live={{
          state,
          onListen: () => {
            setFailed(null);
            call.act("listen").then(
              () => {
                // The tile whose menu had the focus is a listener's now, with no menu.
                requestAnimationFrame(() => {
                  if (document.activeElement === document.body) focusControls();
                });
              },
              () => {
                fail("listen");
              },
            );
          },
          onHost: host,
          onHostAsk: (op, target) => {
            setAsking({ kind: op, target });
          },
        }}
        t={t}
      />
      <ModalPresence onExited={focusControls}>
        {warning && !leaving && asking === null && (
          <BackgroundWarning
            key="background"
            onClose={() => {
              setWarning(false);
            }}
          />
        )}
        {leaving && self !== undefined && (
          <LeaveDialog
            key="leave"
            call={call}
            room={room}
            self={self}
            onLeft={onLeaving}
            onClose={() => {
              setAsking(null);
              clearLeaveAsk();
            }}
            t={t}
          />
        )}
        {asking?.kind === "end" && (
          <EndRoomDialog
            key="end"
            end={() => call.endRoom()}
            onEnding={onLeaving}
            onClose={() => {
              setAsking(null);
            }}
            onFailed={() => {
              fail("end");
            }}
            t={t}
          />
        )}
        {(asking?.kind === "remove" || asking?.kind === "hand-over") && (
          <HostAskDialog
            key={asking.kind}
            call={call}
            op={asking.kind}
            target={asking.target}
            onDone={(outcome) => {
              const op = asking.kind;
              const name = nameOf(asking.target.account);
              setAsking(null);
              if (outcome === "done") say(t("voice.host.done", { op: opKey(op), name }));
              else if (outcome !== "cancelled") hostFail(outcome);
            }}
            t={t}
          />
        )}
      </ModalPresence>
    </ScreenStack>
  );
}

/** In a room's place while it loads: the skeletons of its rows. */
function RoomLoading({ t }: { t: T }) {
  return <Placeholder place="section" state="loading" shape="row" label={t("voice.loading")} />;
}

/** In a room's place when it could not be loaded, with the slot's Try again, busy while `retrying`. */
function RoomFailed({ refetch, retrying, t }: { refetch: () => void; retrying: boolean; t: T }) {
  return <Placeholder place="section" state="failed" text={t("voice.failed")} onRetry={refetch} retrying={retrying} />;
}

/**
 * A room the reader does not see, or that ended: that it ended, under its name where the call or the summary knows
 * it, and why the reader left it, if they did; or that it is not open to them, unless why they left says so.
 */
function Gone({
  id,
  end,
  focus,
  onBack,
  t,
}: {
  id: string;
  end: RoomEnd | null;
  focus: boolean;
  onBack: () => void;
  t: T;
}) {
  const endedHere = end?.end.kind === "ended";
  const { summary, error, refetch, retrying } = useVoiceRoomSummary(id, !endedHere);
  const head = useRef<HTMLDivElement>(null);
  useFocusInto(head, focus);
  const back = (
    <div ref={head}>
      <Back onBack={onBack} t={t} />
    </div>
  );
  if (!endedHere && summary === undefined && error === null)
    return (
      <ScreenStack busy>
        {back}
        <RoomLoading t={t} />
      </ScreenStack>
    );
  if (!endedHere && summary === undefined && !(error instanceof ProblemError && error.status === 404))
    return (
      <ScreenStack>
        {back}
        <RoomFailed refetch={refetch} retrying={retrying} t={t} />
      </ScreenStack>
    );
  const ended = endedHere || summary?.state === "ended";
  const name = end !== null && endedHere ? end.room : summary?.name;
  return (
    <ScreenStack>
      {ended && name !== undefined ? (
        <ScreenHead back={back}>
          <RoomTitle icon={endedHere ? undefined : roomIcon(summary?.icon)} name={name} />
        </ScreenHead>
      ) : (
        back
      )}
      {/* Why the room ended says that it ended; else the page says it alone. */}
      {end !== null && <Line>{endSentence(end, t)}</Line>}
      {!endedHere && (ended || end === null || !isUnavailableEnd(end.end)) && (
        <FeedNotice lead>{t(ended ? "voice.ended" : "voice.unavailable")}</FeedNotice>
      )}
    </ScreenStack>
  );
}

/** What the page did last that moves the focus: the reader joined, or left. */
type Moved = "joined" | "left" | null;

/**
 * The page's one polite live region, there from the start: what the call goes through now and what came of a press,
 * each a new element as it comes, so that it is read once.
 */
function Said({ status, told }: { status: readonly string[]; told: { words: string; n: number } | null }) {
  return (
    <div role="status">
      {status.map((words) => (
        <Spoken key={words}>{words}</Spoken>
      ))}
      {told !== null && <Spoken key={told.n}>{told.words}</Spoken>}
    </div>
  );
}

/**
 * The page of the room of `id` for a reader signed in: before they join, while they are in it, and once it ended or
 * when they do not see it. `sheet`: the emoji picker opens as a sheet (a phone's viewport), else as a popover;
 * `onBack` goes to the rooms.
 */
export function VoiceRoomScreen({
  data,
  id,
  sheet,
  onBack,
}: {
  /** The session's data, which a join is made on. */
  data: AppData;
  id: string;
  sheet: boolean;
  onBack: () => void;
}) {
  const { t } = stringsIn(useLocale().locale);
  const off = useVoiceOff();
  const call = useVoiceCall();
  const state = useVoiceCallState();
  const end = useRoomEnd(id);
  const [moved, setMoved] = useState<Moved>(null);
  const [told, setTold] = useState<{ words: string; n: number } | null>(null);
  const say: Say = (words) => {
    setTold((before) => ({ words, n: (before?.n ?? 0) + 1 }));
  };
  const inIt = call !== null && state !== null && state.roomId === id && state.end === null;
  // A room whose call ended with the room is gone, whatever the cache still holds of it.
  // A room the reader ended here is gone at once, whatever the next read says.
  const endedByReader = useVoiceRoomEndedHere(id);
  const endedHere = end?.end.kind === "ended";
  const { room, error, refetch, retrying } = useVoiceRoom(id, !off && !inIt && !endedHere && !endedByReader);
  const endSaid = end === null ? null : endSentence(end, t);
  useEffect(() => {
    if (end !== null) sawRoomEnd(end.roomId);
  }, [end]);
  const overMax = useOverMax(inIt ? state : null, t);
  const gone = endedHere || endedByReader || (error instanceof ProblemError && error.status === 404);
  const shown = inIt ? state.room : off || gone || error !== null ? undefined : room;
  const known = useKnownPeopleWords("room", { blocks: shown?.blocks_participant, mutes: shown?.mutes_participant });
  const status = [
    ...(endSaid === null || inIt ? [] : [endSaid]),
    ...(inIt ? callLines(state, t).map((line) => line.words) : []),
    ...(overMax === null ? [] : [overMax.words]),
    ...(known === null ? [] : [known]),
  ];
  const page = (() => {
    if (off) return <FeedNotice lead>{t("voice.off")}</FeedNotice>;
    if (inIt)
      return (
        <InRoom
          call={call}
          state={state}
          sheet={sheet}
          focus={moved === "joined"}
          onBack={onBack}
          onLeaving={() => {
            setMoved("left");
          }}
          say={say}
          t={t}
        />
      );
    if (gone) return <Gone id={id} end={end} focus={moved === "left"} onBack={onBack} t={t} />;
    if (error !== null)
      return (
        <ScreenStack>
          <RoomFailed refetch={refetch} retrying={retrying} t={t} />
        </ScreenStack>
      );
    if (room !== undefined)
      return (
        <BeforeJoin
          data={data}
          room={room}
          end={end}
          focus={moved === "left"}
          onBack={onBack}
          onJoined={() => {
            setMoved("joined");
          }}
          say={say}
          t={t}
        />
      );
    return (
      <ScreenStack busy>
        <RoomLoading t={t} />
      </ScreenStack>
    );
  })();
  return (
    <>
      <Said status={status} told={told} />
      {page}
    </>
  );
}

/**
 * The page of the room of `id` for a visitor who is not signed in, or of another server (ADR-0100 §9): the room's
 * summary where the server shows it (its name, and its host and description while it is open), never who is in it;
 * that only this server's people join, and the sign-in (`onSignIn`), which leads into the room.
 */
export function VoiceRoomVisitor({ id, onSignIn }: { id: string; onSignIn: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  const off = useVoiceOff();
  const { summary, error, refetch, retrying } = useVoiceRoomSummary(id, !off);
  if (off || (error instanceof ProblemError && error.status === 404))
    return <FeedNotice lead>{t(off ? "voice.off" : "voice.unavailable")}</FeedNotice>;
  if (summary === undefined)
    return (
      <ScreenStack busy={error === null}>
        {error === null ? <RoomLoading t={t} /> : <RoomFailed refetch={refetch} retrying={retrying} t={t} />}
      </ScreenStack>
    );
  const ended = summary.state === "ended";
  return (
    <ScreenStack>
      {summary.name !== undefined && (
        <Stack gap="hair">
          <RoomTitle icon={roomIcon(summary.icon)} name={summary.name} />
          {!ended && (
            <Box as="p" tone="muted" dir="auto">
              {summary.host === undefined
                ? t("voice.open_now")
                : t("voice.open_hosted_by", { host: nameOf(summary.host) })}
            </Box>
          )}
          {!ended && summary.description !== undefined && summary.description !== "" && (
            <Box as="p" keeps="lines" dir="auto">
              {summary.description}
            </Box>
          )}
        </Stack>
      )}
      {ended ? (
        <FeedNotice lead>{t("voice.ended")}</FeedNotice>
      ) : (
        <FrameFoot>
          <Stack gap="entry-line">
            <Box as="p">{t("voice.local_only")}</Box>
            <Stack>
              <Button kind="primary" size="form" onPress={onSignIn}>
                {t("voice.sign_in_join")}
              </Button>
            </Stack>
          </Stack>
        </FrameFoot>
      )}
    </ScreenStack>
  );
}
