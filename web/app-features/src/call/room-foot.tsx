// SPDX-License-Identifier: AGPL-3.0-only

// The foot of a voice chat room while the reader is in it (ADR-0100 §5, ADR-0101 §7), which stays in reach: over the
// room's controls, what the call goes through and what became of a press (lines.ts), a line each, with what a press
// does about it or its Close; for a host and the co-hosts, the band of who waits with a raised hand (hands.ts); then
// the controls: one that is the hand of a listener who asks, Speak once they may, and a speaker's microphone with its
// level; a reaction from the emoji picker of ADR-0091; the settings of the sound (sound-settings.tsx); and Leave.

import { nameOf } from "@my/app-components";
import type { VoiceHostOperation, VoiceRoom, VoiceRoomParticipant, VoiceSelfOperation } from "@my/app-data";
import {
  EmojiPicker,
  EmojiPickerPopover,
  EmojiPickerSheet,
  RaisedHands,
  RoomControl,
  RoomControls,
  Stack,
  StatusLines,
  useLocale,
  type PickerEmoji,
  type RoomControlProps,
  type StatusLine,
} from "@my/design-system";
import { useEffect, useState } from "react";
import { usePickerData, rememberReaction } from "../emoji/picker";
import { emojiStrings } from "../emoji/strings";
import type { stringsIn } from "../locale";
import { raisedHands, rowsAfter, rowsAnswered, rowsSettled, runsRoom, type HandAnswer, type HandRow } from "./hands";
import { failedWords, type HostFailure } from "./host";
import { CallKey } from "./keys";
import { callLines, type CallLineKey, type FailedAction } from "./lines";
import { SoundSettings } from "./sound-settings";
import type { VoiceCall, VoiceCallState } from "./voice-call";

type T = ReturnType<typeof stringsIn>["t"];

// --- The raised hands ---------------------------------------------------------------------------------------------

type Band = {
  readonly rows: readonly HandRow[];
  /** How many rows there were, which names the next. */ readonly made: number;
};

/** The band of the reader `self` once the room is `room`; the same one when nothing changed. */
function bandAfter(band: Band, room: VoiceRoom, self: VoiceRoomParticipant | undefined): Band {
  let made = band.made;
  const rows = rowsAfter(band.rows, raisedHands(room, self), room.participants, () => {
    made += 1;
    return `hand-${String(made)}`;
  });
  return rows === band.rows ? band : { rows, made };
}

const noHands: Band = { rows: [], made: 0 };

/** What the band shows, and what tells it of the reader's answers. */
export type HandBand = {
  readonly rows: readonly HandRow[];
  /** The reader answered the hand of `accountId`. */
  readonly answered: (accountId: string, answer: HandAnswer) => void;
  /** The server took that answer, or did not. */
  readonly settled: (accountId: string, taken: boolean) => void;
  /** Takes away the rows that say what became of a hand. */
  readonly clear: () => void;
};

/** The rows of the raised hands the reader answers in `room`, kept while the page shows it; none for the others. */
export function useHandBand(room: VoiceRoom, self: VoiceRoomParticipant | undefined): HandBand {
  const [band, setBand] = useState(noHands);
  const now = !runsRoom(self) ? (band.rows.length === 0 ? band : noHands) : bandAfter(band, room, self);
  if (now !== band) setBand(now);
  const [acts] = useState(() => ({
    answered: (accountId: string, answer: HandAnswer) => {
      setBand((b) => ({ ...b, rows: rowsAnswered(b.rows, accountId, answer) }));
    },
    settled: (accountId: string, taken: boolean) => {
      setBand((b) => ({ ...b, rows: rowsSettled(b.rows, accountId, taken) }));
    },
    clear: () => {
      setBand((b) =>
        b.rows.some((r) => r.became !== null) ? { ...b, rows: b.rows.filter((r) => r.became === null) } : b,
      );
    },
  }));
  return { rows: now.rows, ...acts };
}

/** The band of the raised hands over the controls. */
function Hands({ band, onHost, t }: { band: HandBand; onHost: HostPress; t: T }) {
  return (
    <RaisedHands
      label={t("voice.host.hands_name")}
      counted={(count) => t("voice.host.hands", { count })}
      more={(count) => t("voice.host.hands_more", { count })}
      fold={t("voice.host.hands_fold")}
      grant={t("voice.host.hand_answer", { op: "grant" })}
      decline={t("voice.host.hand_answer", { op: "dismiss" })}
      hands={band.rows.map(({ key, participant, answer, became }) => {
        const name = nameOf(participant.account);
        return {
          key,
          name,
          src: participant.account.avatar?.small.url,
          going: answer === null ? undefined : answer === "grant" ? "grant" : "decline",
          became: became === null ? undefined : t("voice.host.hand_became", { became }),
          grantName: t("voice.host.hand_answer_name", { op: "grant", name }),
          declineName: t("voice.host.hand_answer_name", { op: "dismiss", name }),
        };
      })}
      onAnswer={(key, granted) => {
        const row = band.rows.find((r) => r.key === key);
        if (row !== undefined) onHost(granted ? "grant" : "dismiss", row.participant);
      }}
      onSettled={band.clear}
    />
  );
}

/** Runs the reader's operation, as the host or a co-host, on `target`. */
export type HostPress = (op: VoiceHostOperation, target: VoiceRoomParticipant) => void;

/** Runs the reader's own operation, resolved to whether the server took it. */
export type SelfPress = (operation: VoiceSelfOperation) => Promise<boolean>;

// --- The controls -------------------------------------------------------------------------------------------------

/** The first control as it stands: how it shows, what a press does, and which key does the same. */
type First = {
  readonly key: "microphone" | "hand";
  readonly look: Omit<RoomControlProps, "onPress">;
  /** What a press does, resolved to whether it turned the microphone off or on. */
  readonly press: () => Promise<boolean>;
};

/** What the reader's first control is now: a speaker's microphone, Speak for a listener who may, else their hand. */
function firstOf(call: VoiceCall, state: VoiceCallState, onAct: SelfPress, t: T): First {
  const { room, self, micWanted, micPending, starting } = state;
  const isDisabled = state.phase === "connecting" || self === undefined;
  if (self?.role === "speaker")
    return {
      key: "microphone",
      look: {
        icon: "microphone",
        label: t(starting ? "voice.starting" : micWanted ? "voice.mute" : "voice.unmute"),
        on: !starting && !micWanted,
        isDisabled,
        busy: starting || (micPending && micWanted),
        level: state.microphone ? call.watchLevel : undefined,
        stands: "microphone",
      },
      press: () =>
        micPending
          ? Promise.resolve(false)
          : call.setMicrophone(!micWanted).then(
              () => true,
              () => false,
            ),
    };
  if (self !== undefined && room.can_speak)
    return {
      key: "microphone",
      look: {
        icon: "microphone",
        label: t(starting ? "voice.starting" : "voice.speak"),
        isDisabled,
        busy: starting,
        // It looks like a live microphone: once a host let them, it is the reader's next step.
        main: state.handAnswer === "granted" && room.speakers !== "everyone" && !starting,
        stands: "speak",
      },
      press: () => onAct("speak"),
    };
  const raised = self?.hand_raised === true;
  return {
    key: "hand",
    look: {
      icon: "hand",
      label: t(raised ? "voice.lower_hand" : "voice.raise_hand"),
      on: raised,
      isDisabled,
      // A declined hand leaves Raise hand where Lower hand stood.
      stands: state.handAnswer === "declined" ? "declined" : "hand",
    },
    press: async () => {
      await onAct(raised ? "lower-hand" : "raise-hand");
      return false;
    },
  };
}

/**
 * The reader's first control: a speaker's microphone with its level, Speak for a listener who may, else their hand. One
 * button through all of them, so that the focus stays on it as it turns from one into another. Its key, pressed with
 * the focus elsewhere, has it said that the microphone went off or on.
 */
function FirstControl({
  call,
  state,
  onAct,
  say,
  t,
}: {
  call: VoiceCall;
  state: VoiceCallState;
  onAct: SelfPress;
  say: (words: string) => void;
  t: T;
}) {
  const { key, look, press } = firstOf(call, state, onAct, t);
  return (
    <>
      {look.isDisabled !== true && look.busy !== true && (
        <CallKey
          id={key}
          label={look.label}
          onPress={() => {
            const mutes = state.self?.role === "speaker" && state.micWanted;
            void press().then((turned) => {
              if (turned) say(t("voice.microphone_said", { state: mutes ? "off" : "on" }));
            });
          }}
        />
      )}
      <RoomControl
        {...look}
        onPress={() => {
          void press();
        }}
      />
    </>
  );
}

/** The reaction control: it opens the emoji picker (a sheet on a phone, else a popover), and a pick is sent. */
function ReactControl({ call, sheet, t, onFailed }: { call: VoiceCall; sheet: boolean; t: T; onFailed: () => void }) {
  const { locale } = useLocale();
  const { preload, onOpen, ahead, ...picker } = usePickerData(locale);
  const [open, setOpen] = useState(false);
  useEffect(() => ahead(), [ahead]);
  const show = (shown: boolean) => {
    if (shown) {
      preload();
      onOpen();
    }
    setOpen(shown);
  };
  const pick = (emoji: PickerEmoji, shown: string, { keep }: { keep: boolean }) => {
    if (!keep) setOpen(false);
    rememberReaction("image" in emoji ? emoji.key.slice(1, -1) : shown);
    call.react(shown).catch(onFailed);
  };
  const label = t("voice.react");
  const content = <EmojiPicker {...picker} fill={sheet} autoFocus onSelect={pick} />;
  const key = (
    <CallKey
      id="react"
      label={label}
      onPress={() => {
        show(true);
      }}
    />
  );
  if (sheet)
    return (
      <>
        {key}
        <RoomControl
          icon="react"
          label={label}
          onPress={() => {
            show(true);
          }}
        />
        <EmojiPickerSheet
          open={open}
          onClose={() => {
            setOpen(false);
          }}
          title={label}
          closeLabel={emojiStrings(locale, []).sheet.close}
        >
          {content}
        </EmojiPickerSheet>
      </>
    );
  return (
    <>
      {key}
      <EmojiPickerPopover
        label={label}
        trigger={<RoomControl icon="react" label={label} />}
        open={open}
        onOpenChange={show}
        placement="top start"
      >
        {content}
      </EmojiPickerPopover>
    </>
  );
}

// --- The foot -----------------------------------------------------------------------------------------------------

/** What the page says of the reader's presses over the controls, until the next one or their Close. */
export type PressLines = {
  /** Which of the reader's presses failed last. */
  readonly failed: FailedAction | null;
  readonly hostFailed: HostFailure | null;
  /** Whom the reader let speak, until they do. */
  readonly granted: readonly VoiceRoomParticipant[];
  readonly onCloseFailed: () => void;
  readonly onCloseHostFailed: () => void;
  readonly onCloseGranted: (accountId: string) => void;
};

function linesOf(call: VoiceCall, state: VoiceCallState, presses: PressLines, t: T): readonly StatusLine[] {
  const closes: Partial<Record<CallLineKey, () => void>> = {
    input: () => {
      call.closeInputLost();
    },
    declined: () => {
      call.closeHandAnswer();
    },
  };
  const { failed, hostFailed, granted } = presses;
  return [
    ...callLines(state, t).map(({ key, words }): StatusLine => ({
      key,
      words,
      action:
        key === "held"
          ? {
              label: t("voice.hear_room"),
              onPress: () => {
                call.resumePlayback().catch(() => undefined);
              },
            }
          : undefined,
      onClose: closes[key],
    })),
    ...granted.map(({ account }): StatusLine => ({
      key: `granted-${account.id}`,
      words: t("voice.host.hand_granted", { name: nameOf(account) }),
      onClose: () => {
        presses.onCloseGranted(account.id);
      },
    })),
    ...(failed === null
      ? []
      : [{ key: "failed", words: t("voice.act_failed", { action: failed }), onClose: presses.onCloseFailed }]),
    ...(hostFailed === null
      ? []
      : [{ key: "host-failed", words: failedWords(hostFailed, t), onClose: presses.onCloseHostFailed }]),
  ];
}

/** What stands in the room's foot while the reader is in it. */
export function RoomFoot({
  call,
  state,
  band,
  presses,
  sheet,
  onAct,
  onHost,
  onFailed,
  say,
  onLeave,
  t,
}: {
  call: VoiceCall;
  state: VoiceCallState;
  band: HandBand;
  presses: PressLines;
  sheet: boolean;
  onAct: SelfPress;
  onHost: HostPress;
  onFailed: (action: FailedAction) => void;
  /** Has the page's live region say `words`. */
  say: (words: string) => void;
  onLeave: () => void;
  t: T;
}) {
  return (
    <Stack gap="screen-field-gap">
      <StatusLines lines={linesOf(call, state, presses, t)} closeLabel={t("voice.end_close")} />
      <Hands band={band} onHost={onHost} t={t} />
      <CallKey id="leave" label={t("voice.leave")} onPress={onLeave} />
      <RoomControls
        label={t("voice.controls")}
        end={<RoomControl icon="leave" label={t("voice.leave")} onPress={onLeave} />}
      >
        <FirstControl call={call} state={state} onAct={onAct} say={say} t={t} />
        <ReactControl
          call={call}
          sheet={sheet}
          t={t}
          onFailed={() => {
            onFailed("reaction");
          }}
        />
        <SoundSettings
          call={call}
          state={state}
          onStopFailed={() => {
            onFailed("listen");
          }}
          t={t}
        />
      </RoomControls>
    </Stack>
  );
}
