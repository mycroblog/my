// SPDX-License-Identifier: AGPL-3.0-only
import { expect, test } from "bun:test";
import { talkingThreshold } from "@my/rtc";
import { voiceShare } from "./level";

test("the bar of a voice shows nothing up to the level a voice starts at, grows from there, and is full at a loud one", () => {
  for (const quiet of [0, talkingThreshold / 2, talkingThreshold, Number.NaN]) expect(voiceShare(quiet)).toBe(0);
  const louder = [0.03, 0.06, 0.12, 0.24].map(voiceShare);
  expect(louder[0]).toBeGreaterThan(0);
  expect([...louder].sort((a, b) => a - b)).toEqual(louder);
  // Twice as loud is the same step anywhere.
  expect((louder[2] ?? 0) - (louder[1] ?? 0)).toBeCloseTo((louder[1] ?? 0) - (louder[0] ?? 0));
  for (const loud of [0.3, 1]) expect(voiceShare(loud)).toBeCloseTo(1);
  expect(voiceShare(1)).toBeLessThanOrEqual(1);
});
