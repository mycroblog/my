// SPDX-License-Identifier: AGPL-3.0-only
// What the reader is told of their call in a voice chat room, each a sentence under a key of its own (ADR-0100 §5):
// the lines over the room's controls show them (room-foot.tsx), and the page's live region says them as they come
// (room.tsx).
import { nameOf } from "@my/app-components";
import type { VoiceSelfOperation } from "@my/app-data";
import type { stringsIn } from "../locale";
import type { VoiceCallState } from "./voice-call";

type T = ReturnType<typeof stringsIn>["t"];

/**
 * What a line of the call is about: the connection, the sound the browser holds back, a host who muted the reader, the
 * microphone refused, the chosen one gone, and the reader's raised hand, up or answered.
 */
export type CallLineKey = "connection" | "held" | "muted" | "refused" | "input" | "hand" | "granted" | "declined";

export type CallLine = { readonly key: CallLineKey; readonly words: string };

/**
 * Whether the microphone's settings are the reader's to make: they speak, may speak, or asked to with a raised hand.
 */
export function usesMicrophone({ self, room }: VoiceCallState): boolean {
  return self?.role === "speaker" || room.can_speak || self?.hand_raised === true;
}

/** What the call goes through now, and what the reader was told of their raised hand. */
export function callLines(state: VoiceCallState, t: T): readonly CallLine[] {
  const { self, handAnswer } = state;
  const lines: CallLine[] = [];
  if (state.phase === "connecting") lines.push({ key: "connection", words: t("voice.connecting") });
  else if (state.phase === "reconnecting" || state.connection === "reconnecting" || state.connection === "lost")
    lines.push({ key: "connection", words: t("voice.reconnecting") });
  if (state.playbackBlocked) lines.push({ key: "held", words: t("voice.hear_held") });
  if (state.mutedBy !== null && !state.micWanted) {
    const by = state.room.participants.find((p) => p.account.id === state.mutedBy);
    lines.push({
      key: "muted",
      words: by === undefined ? t("voice.muted_by_someone") : t("voice.muted_by", { name: nameOf(by.account) }),
    });
  }
  if (state.micFailure !== null)
    lines.push({ key: "refused", words: t("voice.mic_failed", { reason: state.micFailure }) });
  if (state.inputLost && usesMicrophone(state)) lines.push({ key: "input", words: t("voice.input_lost") });
  if (self?.role === "listener" && self.hand_raised) lines.push({ key: "hand", words: t("voice.hand_up") });
  if (handAnswer === "granted") lines.push({ key: "granted", words: t("voice.hand_granted") });
  if (handAnswer === "declined") lines.push({ key: "declined", words: t("voice.hand_declined") });
  return lines;
}

/** A press of the reader's in the room that did not finish, as `voice.act_failed` names it. */
export type FailedAction = "speak" | "listen" | "raise" | "lower" | "leave" | "reaction" | "end";

export const failedOf: Readonly<Record<VoiceSelfOperation, FailedAction>> = {
  speak: "speak",
  listen: "listen",
  "raise-hand": "raise",
  "lower-hand": "lower",
};
