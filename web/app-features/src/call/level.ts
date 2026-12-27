// SPDX-License-Identifier: AGPL-3.0-only
// How loud the reader's microphone hears them, as a level a bar shows: from the level a voice starts at, under which a
// room's noise shows nothing, to a loud voice, by the ear's measure (the logarithm of the RMS).
import { talkingThreshold } from "@my/rtc";

/** The level (RMS, 0–1) that fills the bar: a voice close to the microphone, through its gain control. */
const loud = 0.3;

/** The share of the bar (0–1) that the level `rms` fills. */
export function voiceShare(rms: number): number {
  if (!(rms > talkingThreshold)) return 0;
  return Math.min(1, Math.log(rms / talkingThreshold) / Math.log(loud / talkingThreshold));
}
