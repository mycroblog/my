// SPDX-License-Identifier: AGPL-3.0-only
// The sound of a raised hand (ADR-0100 §5): for the host and the co-hosts of the call's room alone, on whichever
// screen they are, once for a burst, on until they turn it off on this device. Which hands are new to them is the
// call's to say (voice-call.ts `onHandRaised`), and playing is the app's: this only says when.
import { readDeviceValue, writeDeviceValue } from "@my/platform";
import { useEffect } from "react";
import { useVoiceCall } from "./calls";
import type { VoiceCall } from "./voice-call";

/** The device's key of the sound, kept only while it is off. */
const soundKey = "my:hand-sound";

/** Whether a raised hand sounds on this device. */
export function handSoundOn(): boolean {
  return readDeviceValue(soundKey) !== "off";
}

/** Turns the sound of a raised hand on or off on this device. */
export function keepHandSound(on: boolean): void {
  writeDeviceValue(soundKey, on ? null : "off");
}

/** How long after a hand rose the next ones are silent, in ms: a burst sounds once. */
const handSoundQuiet = 3_000;

/**
 * Calls `play`, with the output of sound the call plays on, when a hand rises that the reader may answer, the sound is
 * on, and none rose in the moments before; until the function it returns is called.
 */
function watchHandSound(call: VoiceCall, play: (output: string) => void): () => void {
  let last = Number.NEGATIVE_INFINITY;
  return call.onHandRaised(({ at }) => {
    const quiet = at - last >= handSoundQuiet;
    // A burst that goes on stays one sound.
    last = at;
    if (quiet && handSoundOn()) play(call.outputDevice);
  });
}

/** Calls `play` for the hands raised in the reader's call that sound on this device, on every screen. */
export function useHandSounds(play: (output: string) => void): void {
  const call = useVoiceCall();
  useEffect(() => (call === null ? undefined : watchHandSound(call, play)), [call, play]);
}
