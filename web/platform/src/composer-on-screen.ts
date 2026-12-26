// SPDX-License-Identifier: AGPL-3.0-only

// Whether the reader keeps the post composer on the screen on this device (ADR-0028 §18, the device's state;
// ADR-0110 §11), kept beside the colour scheme (theme.ts), the motion (motion.ts) and the size of a post's pictures
// (picture-size.ts): off unless chosen. It is kept on the device, not with the account, since it is about this
// device's width, and nothing of it goes to the server. The app reads it where it places the composer (from `tablet`,
// on Home); the choice of another tab of the app reaches this one too.

import { readDeviceValue, writeDeviceValue } from "./device-values";

/** The device's key of the choice, by which another tab's change is told too (the `storage` event). */
const key = "my:composer-on-screen";

/** Whether the reader chose, on this device, to keep the composer on the screen; not when nothing is kept. */
export function readComposerOnScreen(): boolean {
  return readDeviceValue(key) === "on";
}

const listeners = new Set<() => void>();

/** Keeps the choice on this device, and tells who watches it, here and in the app's other tabs. */
export function keepComposerOnScreen(on: boolean): void {
  writeDeviceValue(key, on ? "on" : null);
  for (const listener of listeners) listener();
}

/** Calls `listener` when the choice changes, here or in another tab of the app; returns the call that stops it. */
export function watchComposerOnScreen(listener: () => void): () => void {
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
