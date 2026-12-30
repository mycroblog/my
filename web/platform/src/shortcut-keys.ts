// SPDX-License-Identifier: AGPL-3.0-only

// The keys the reader chose for the keyboard shortcuts on this device (ADR-0028 §18, the device's state), beside
// whether those that are characters act (character-keys.ts): the text the app writes and reads (`choicesText` and
// `parseChoices` of @my/design-system), of which this module knows nothing, null for none. It is kept on the device,
// since it is about its keyboard, and nothing of it goes to the server. The choice of another tab reaches this one too.

import { readDeviceValue, writeDeviceValue } from "./device-values";

/** The device's key of the choice, by which another tab's change is told too (the `storage` event). */
const key = "my:shortcut-keys";

/** What is kept of the keys the reader chose on this device; null when nothing is. */
export function readShortcutKeys(): string | null {
  return readDeviceValue(key);
}

const listeners = new Set<() => void>();

/** Keeps the choice on this device, and tells who watches it, here and in the app's other tabs. */
export function keepShortcutKeys(choices: string | null): void {
  writeDeviceValue(key, choices);
  for (const listener of listeners) listener();
}

/** Calls `listener` when the choice changes, here or in another tab of the app; returns the call that stops it. */
export function watchShortcutKeys(listener: () => void): () => void {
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
