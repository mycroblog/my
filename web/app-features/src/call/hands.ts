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

/** An answer to a raised hand: let them speak, or decline it. */
export type HandAnswer = "grant" | "dismiss";

/** What became of a hand: the reader let its owner speak or declined it, or it went down without the reader. */
type HandBecame = "granted" | "declined" | "other";

/** A row of the band: one raise of one person's hand. */
export type HandRow = {
  /** This raise's own: a hand raised again is another row. */
  readonly key: string;
  readonly participant: VoiceRoomParticipant;
  /** The reader's answer, from the press until it did not go through. */
  readonly answer: HandAnswer | null;
  /** What became of it; null while it is up. */
  readonly became: HandBecame | null;
};

const becameOf = (answer: HandAnswer | null): HandBecame =>
  answer === null ? "other" : answer === "grant" ? "granted" : "declined";

/**
 * The rows after the room changed to have the hands `up` (`raisedHands`): a hand that is up keeps its row, one that
 * went down says what became of it in its place, and one that rose comes at the end. `newKey` names a new row. The
 * same rows when nothing changed.
 */
export function rowsAfter(
  rows: readonly HandRow[],
  up: readonly VoiceRoomParticipant[],
  newKey: () => string,
): readonly HandRow[] {
  const kept = new Set<string>();
  const next = rows.map((row): HandRow => {
    if (row.became !== null) return row;
    const now = up.find((p) => p.account.id === row.participant.account.id);
    if (now === undefined || roseAgain(row.participant.hand_raised_at, now.hand_raised_at))
      return { ...row, became: becameOf(row.answer) };
    kept.add(now.account.id);
    return now === row.participant ? row : { ...row, participant: now };
  });
  const risen = up.filter((p) => !kept.has(p.account.id));
  if (risen.length === 0 && next.every((row, i) => row === rows[i])) return rows;
  return [...next, ...risen.map((participant) => ({ key: newKey(), participant, answer: null, became: null }))];
}

/** The rows once the reader answered the hand of `accountId`, or (`null`) once the answer did not go through. */
export function rowsAnswered(
  rows: readonly HandRow[],
  accountId: string,
  answer: HandAnswer | null,
): readonly HandRow[] {
  // The newest raise of theirs: the one the answer was for.
  const at = rows.findLastIndex((row) => row.participant.account.id === accountId);
  return rows.map((row, i) => {
    if (i !== at) return row;
    // It went down before the answer failed: not by the answer.
    if (row.became !== null) return answer === null && row.became !== "other" ? { ...row, became: "other" } : row;
    return { ...row, answer };
  });
}
