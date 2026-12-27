// SPDX-License-Identifier: AGPL-3.0-only
import { expect, test } from "bun:test";
import type { VoiceRoomParticipant } from "@my/app-data";
import { fakeData } from "../test/feature";
import { rowsAfter, rowsAnswered, rowsSettled, type HandAnswer, type HandRow } from "./hands";

/** Two listeners of the fake's room with their hands up, and the band that shows them. */
async function band() {
  const { fake, data } = fakeData();
  const { data: room } = await data.api.GET("/voice/rooms/{id}", { params: { path: { id: fake.voice.roomId(2) } } });
  const [a, b] = (room?.participants ?? []).slice(1, 3).map((p, i): VoiceRoomParticipant => ({
    ...p,
    role: "listener",
    hand_raised: true,
    hand_raised_at: `2026-01-01T00:00:0${String(i)}Z`,
  }));
  if (a === undefined || b === undefined) throw new Error("test: the fake's room 2 has fewer than three participants");
  let made = 0;
  /** The rows once the room has the people `now`. */
  const after = (rows: readonly HandRow[], now: readonly VoiceRoomParticipant[]) =>
    rowsAfter(
      rows,
      now.filter((p) => p.hand_raised),
      now,
      () => String((made += 1)),
    );
  return { a, b, after, rows: after([], [a, b]) };
}

const lowered = (p: VoiceRoomParticipant): VoiceRoomParticipant => ({ ...p, hand_raised: false });
const speaking = (p: VoiceRoomParticipant): VoiceRoomParticipant => ({ ...lowered(p), role: "speaker" });
const became = (rows: readonly HandRow[]) => rows.map((row) => row.became);

test("a room that changed nothing of the hands gives the same rows", async () => {
  const { a, b, after, rows } = await band();
  expect(after(rows, [a, b])).toBe(rows);
});

test("a hand that went down with no answer of the reader says so in its place, and one raised again is a row at the end", async () => {
  const { a, b, after, rows } = await band();
  const again = after(rows, [{ ...a, hand_raised_at: "2026-01-01T00:01:00Z" }, b]);
  expect(became(again)).toEqual(["other", null, null]);
  expect(again.map((row) => row.participant.account.id)).toEqual([a.account.id, b.account.id, a.account.id]);
  expect(new Set(again.map((row) => row.key)).size).toBe(3);
});

test("a row says let speak or declined once the server took the answer, unless the room says otherwise", async () => {
  const { a, b, after, rows } = await band();
  const cases: [HandAnswer, boolean, VoiceRoomParticipant, HandRow["became"]][] = [
    ["grant", true, lowered(a), "granted"],
    ["grant", true, speaking(a), "granted"],
    ["grant", false, lowered(a), "other"],
    ["dismiss", true, lowered(a), "declined"],
    ["dismiss", true, speaking(a), "other"],
    ["dismiss", false, lowered(a), "other"],
  ];
  for (const [answer, taken, now, says] of cases) {
    const answered = rowsAnswered(rows, a.account.id, answer);
    // The room is told first: the row waits for the answer.
    const down = after(answered, [now, b]);
    expect(became(down)).toEqual([null, null]);
    expect(became(after(rowsSettled(down, a.account.id, taken), [now, b]))).toEqual([says, null]);
    // The answer comes first: the hand is still up.
    const settled = rowsSettled(answered, a.account.id, taken);
    expect(became(after(settled, [a, b]))).toEqual([null, null]);
    expect(became(after(settled, [now, b]))).toEqual([says, null]);
  }
});

test("an answer is of the raise it was pressed for, not of the next one of the same person", async () => {
  const { a, b, after, rows } = await band();
  const people = [{ ...a, hand_raised_at: "2026-01-01T00:01:00Z" }, b];
  const again = after(rowsAnswered(rows, a.account.id, "dismiss"), people);
  const settled = after(rowsSettled(again, a.account.id, true), people);
  expect(became(settled)).toEqual(["declined", null, null]);
  expect(settled[2]?.answer).toBeNull();
});
