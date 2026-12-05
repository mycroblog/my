// SPDX-License-Identifier: AGPL-3.0-only

// How much the app moves on this device (ADR-0028 §18, the device's state), kept beside the colour scheme (theme.ts):
// as the device asks (`prefers-reduced-motion`), reduced, or in full whatever the device asks. It is kept on the device,
// not with the account. The app reduces its motion when the reader chose to, or when they follow the device and the
// device asks for less; the design system reads that from `<html data-motion>` ("reduce" or "full"), which
// `followMotionChoice` keeps up to date with the choice, here and in the app's other tabs, and with the device.

import { readDeviceValue, writeDeviceValue } from "./device-values";

/** The reader's choice of motion: the device's, reduced, or in full. */
export type MotionChoice = "system" | "reduce" | "full";

/** The device's key of the choice, by which another tab's change is told too (the `storage` event). */
const key = "my:motion";

const deviceQuery = "(prefers-reduced-motion: reduce)";

const isChoice = (value: string | null): value is MotionChoice =>
  value === "system" || value === "reduce" || value === "full";

/** The choice kept on this device; the device's own when none is kept. */
export function readMotionChoice(): MotionChoice {
  const kept = readDeviceValue(key);
  return isChoice(kept) ? kept : "system";
}

/** The device's question of whether it asks for reduced motion, where the browser can ask it. */
const deviceMedia = (): MediaQueryList | undefined =>
  typeof window.matchMedia === "function" ? window.matchMedia(deviceQuery) : undefined;

/** Whether the app reduces its motion now: the reader's choice, or the device's when they follow it. */
export function reducesMotion(): boolean {
  const choice = readMotionChoice();
  if (choice !== "system") return choice === "reduce";
  return deviceMedia()?.matches ?? false;
}

/** Puts on the document whether the app reduces its motion: `data-motion` on its root. */
function applyMotion(doc: Document): void {
  doc.documentElement.dataset["motion"] = reducesMotion() ? "reduce" : "full";
}

const listeners = new Set<() => void>();

/** Keeps `choice` on this device and applies it at once, here and in the app's other tabs. */
export function keepMotionChoice(choice: MotionChoice): void {
  writeDeviceValue(key, choice === "system" ? null : choice);
  applyMotion(document);
  for (const listener of listeners) listener();
}

/**
 * Calls `listener` when the choice changes, here or in another tab of the app (which this tab applies too, once
 * `followMotionChoice` runs); returns the call that stops it.
 */
export function watchMotionChoice(listener: () => void): () => void {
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

/**
 * Applies whether the app reduces its motion now, and again whenever the choice changes (here or in another tab) or the
 * device's own question does: the app's entry calls it before it renders.
 */
export function followMotionChoice(doc: Document = document): void {
  const apply = () => {
    applyMotion(doc);
  };
  apply();
  watchMotionChoice(apply);
  deviceMedia()?.addEventListener("change", apply);
}
