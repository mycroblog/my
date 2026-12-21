// SPDX-License-Identifier: AGPL-3.0-only

// The browser's media devices, for the audio of a call (ADR-0101 §7): @my/rtc takes them from here, since only this
// package reads navigator.

/** The media devices (the microphone and the outputs), or undefined where the browser gives none: outside HTTPS. */
export function mediaDevices(): MediaDevices | undefined {
  // The DOM's types say it is always there; outside a secure context it is undefined.
  const devices: MediaDevices | undefined = typeof navigator === "undefined" ? undefined : navigator.mediaDevices;
  return devices;
}

/**
 * A device of sound the browser names, an input or an output: its ID, and its label (empty until the site may use
 * the microphone).
 */
export type AudioDevice = { readonly id: string; readonly label: string };

async function audioDevices(kind: MediaDeviceKind): Promise<readonly AudioDevice[]> {
  const devices = mediaDevices();
  if (devices === undefined) return [];
  const all = await devices.enumerateDevices().catch((): MediaDeviceInfo[] => []);
  return all.filter((d) => d.kind === kind).map((d) => ({ id: d.deviceId, label: d.label }));
}

/** The inputs of sound there are now (the microphones); none where the browser gives none. */
export function audioInputs(): Promise<readonly AudioDevice[]> {
  return audioDevices("audioinput");
}

/** The outputs of sound there are now (the speakers, the headphones); none where the browser gives none. */
export function audioOutputs(): Promise<readonly AudioDevice[]> {
  return audioDevices("audiooutput");
}

/** Calls `onChange` when the media devices change (one plugged in or out), until the function it returns is called. */
export function watchMediaDevices(onChange: () => void): () => void {
  const devices = mediaDevices();
  devices?.addEventListener("devicechange", onChange);
  return () => {
    devices?.removeEventListener("devicechange", onChange);
  };
}
