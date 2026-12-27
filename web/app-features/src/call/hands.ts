// SPDX-License-Identifier: AGPL-3.0-only
// The raised hands of a voice chat room for its host and co-hosts (ADR-0100 §5): whose they are to answer, in which
// order, and the rows of the band over the room's controls, which keep what became of a hand in its place until the
// band takes them away. It holds no React: the call reads the first part for the sound and the shell's bar
// (voice-call.ts), the room's page the second (room.tsx).
import type { VoiceRoom, VoiceRoomParticipant } from "@my/app-data";

/** Whether the reader is the host or a co-host of the room, who answer its raised hands. */
export function runsRoom(self: VoiceRoomParticipant | undefined): boolean {
  return self !== undefined && (self.hosting || self.cohosting);
}

/** Whether the reader, as the host or a co-host of the room, may act on `target` (ADR-0100 §5). */
export function mayActOn(self: VoiceRoomParticipant | undefined, target: VoiceRoomParticipant): boolean {
  return self !== undefined && runsRoom(self) && target.account.id !== self.account.id && !target.hosting;
}

/** When a hand rose; after every other where the server does not say (one from before `hand_raised_at`). */
function roseAt({ hand_raised_at: at }: VoiceRoomParticipant): number {
  const ms = at === undefined ? Number.NaN : Date.parse(at);
  return Number.isNaN(ms) ? Number.POSITIVE_INFINITY : ms;
}

/**
 * The participants whose raised hand the reader may answer, the first raised first; those whose time the server does
 * not say last, in the room's order. None for a reader who neither hosts nor co-hosts.
 */
export function raisedHands(room: VoiceRoom, self: VoiceRoomParticipant | undefined): readonly VoiceRoomParticipant[] {
  return room.participants
    .filter((p) => p.hand_raised && mayActOn(self, p))
    .toSorted((a, b) => {
      const [first, second] = [roseAt(a), roseAt(b)];
      return first === second ? 0 : first - second;
    });
}

/**
 * Whether `now` is another raise than `before`, of one person whose hand was up both times: the time differs, where
 * the server says it both times.
 */
export function roseAgain(before: string | undefined, now: string | undefined): boolean {
  return before !== undefined && now !== undefined && before !== now;
}

/** One raise of a hand: whose, and when, where the server says it. */
export type Raise = { readonly id: string; readonly at: string | undefined };

/** Whether the hand of `raise` is up in `room` since then. */
export function isStillUp(room: VoiceRoom, { id, at }: Raise): boolean {
  return room.participants.some((p) => p.account.id === id && p.hand_raised && !roseAgain(at, p.hand_raised_at));
}

/** An answer to a raised hand: let them speak, or decline it. */
export type HandAnswer = "grant" | "dismiss";

/**
 * What became of a hand: the reader let its owner speak or declined it, as the server took it, or it went down
 * otherwise (its owner, another host, or the reader's answer after one of these).
 */
type HandBecame = "granted" | "declined" | "other";

/** A row of the band: one raise of one person's hand. */
export type HandRow = {
  /** This raise's own: a hand raised again is another row. */
  readonly key: string;
  readonly participant: VoiceRoomParticipant;
  /** The reader's answer, from the press until it did not go through. */
  readonly answer: HandAnswer | null;
  /** The server took the reader's answer. */
  readonly taken: boolean;
  /** The hand is down: the row says what became of it once no answer is on its way. */
  readonly down: boolean;
  /** What became of it; null while it is up, or its answer is on its way. */
  readonly became: HandBecame | null;
};

/** `row`, saying what became of its hand as far as the server and the room (`participants`) say it. */
function told(row: HandRow, participants: readonly VoiceRoomParticipant[]): HandRow {
  if (!row.down || (row.answer !== null && !row.taken)) return row;
  const owner = participants.find((p) => p.account.id === row.participant.account.id);
  const became =
    row.answer === "grant" && owner !== undefined
      ? "granted"
      : row.answer === "dismiss" && owner?.role !== "speaker"
        ? "declined"
        : "other";
  return became === row.became ? row : { ...row, became };
}

/**
 * The rows after the room changed to have the hands `up` (`raisedHands`) and the people `participants`: a hand that is
 * up keeps its row, one that went down says what became of it in its place, once an answer on its way arrived, and one
 * that rose comes at the end. `newKey` names a new row. The same rows when nothing changed.
 */
export function rowsAfter(
  rows: readonly HandRow[],
  up: readonly VoiceRoomParticipant[],
  participants: readonly VoiceRoomParticipant[],
  newKey: () => string,
): readonly HandRow[] {
  const kept = new Set<string>();
  const next = rows.map((row): HandRow => {
    if (row.down) return told(row, participants);
    const now = up.find((p) => p.account.id === row.participant.account.id);
    if (now === undefined || roseAgain(row.participant.hand_raised_at, now.hand_raised_at))
      return told({ ...row, down: true }, participants);
    kept.add(now.account.id);
    return now === row.participant ? row : { ...row, participant: now };
  });
  const risen = up.filter((p) => !kept.has(p.account.id));
  if (risen.length === 0 && next.every((row, i) => row === rows[i])) return rows;
  return [
    ...next,
    ...risen.map((participant) => ({
      key: newKey(),
      participant,
      answer: null,
      taken: false,
      down: false,
      became: null,
    })),
  ];
}

/** The rows once the reader answered the hand of `accountId` that is up. */
export function rowsAnswered(rows: readonly HandRow[], accountId: string, answer: HandAnswer): readonly HandRow[] {
  return rows.map((row) =>
    row.participant.account.id === accountId && !row.down ? { ...row, answer, taken: false } : row,
  );
}

/**
 * The rows once the server took the reader's answer to the hand of `accountId` (`taken`), or did not: what became of
 * the hand is the next `rowsAfter`'s to say.
 */
export function rowsSettled(rows: readonly HandRow[], accountId: string, taken: boolean): readonly HandRow[] {
  // The raise the answer was for, which another may have followed.
  const at = rows.findIndex((r) => r.participant.account.id === accountId && r.answer !== null && !r.taken);
  return rows.map((row, i) => (i !== at ? row : taken ? { ...row, taken } : { ...row, answer: null }));
}
