// SPDX-License-Identifier: AGPL-3.0-only

// Whether the shortcuts that are characters alone (j, ?, g then h) act on this device (ADR-0028 §18, the device's
// state), kept beside the colour scheme (theme.ts) and the motion (motion.ts): they do unless the reader turned them
// off. It is kept on the device, not with the account, since it is about this device's keyboard and speech input, and
// nothing of it goes to the server. The choice of another tab of the app reaches this one too.

import { readDeviceValue, writeDeviceValue } from "./device-values";

/** The device's key of the choice, by which another tab's change is told too (the `storage` event). */
const key = "my:character-keys";

/** Whether the shortcuts that are characters act on this device; they do when nothing is kept. */
export function readCharacterKeys(): boolean {
  return readDeviceValue(key) !== "off";
}

const listeners = new Set<() => void>();

/** Keeps the choice on this device, and tells who watches it, here and in the app's other tabs. */
export function keepCharacterKeys(on: boolean): void {
  writeDeviceValue(key, on ? null : "off");
  for (const listener of listeners) listener();
}

/** Calls `listener` when the choice changes, here or in another tab of the app; returns the call that stops it. */
export function watchCharacterKeys(listener: () => void): () => void {
  listeners.add(listener);
  const fromElsewhere = (e: StorageEvent) => {
    if (e.key === key || e.key === null) listener();
  };
  window.addEventListener("storage", fromElsewhere);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", fromElsewhere);
  };
}
