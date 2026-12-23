// SPDX-License-Identifier: AGPL-3.0-only
// What the reader has the browser do to their microphone in the calls of this device (ADR-0101 §7): the device keeps
// what they turned off, since it depends on its microphone and its speakers; everything is on until they do.
import { readDeviceValue, writeDeviceValue } from "@my/platform";
import { fullProcessing, type MicrophoneProcessing } from "@my/rtc";

/** The device's key of the kinds of processing turned off, separated by spaces. */
const offKey = "my:microphone-processing-off";

/** The kinds of processing, in the order they show. */
export const processingKinds = ["noiseSuppression", "autoGainControl", "echoCancellation"] as const;
type ProcessingKind = (typeof processingKinds)[number];

/** The processing the reader chose on this device. */
export function keptProcessing(): MicrophoneProcessing {
  const off = (readDeviceValue(offKey) ?? "").split(" ");
  const kept: Record<ProcessingKind, boolean> = { ...fullProcessing };
  for (const kind of processingKinds) if (off.includes(kind)) kept[kind] = false;
  return kept;
}

/** Keeps `processing` as the reader's choice on this device. */
export function keepProcessing(processing: MicrophoneProcessing): void {
  const off = processingKinds.filter((kind) => !processing[kind]);
  writeDeviceValue(offKey, off.length === 0 ? null : off.join(" "));
}
