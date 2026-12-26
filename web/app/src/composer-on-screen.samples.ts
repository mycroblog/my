// SPDX-License-Identifier: AGPL-3.0-only

// The device of a reader who keeps the composer on the screen (ADR-0110 §11), as a story starts with it and ends
// without it: the choice @my/platform's composer-on-screen.ts keeps on the device, set before the story renders.

/** The device's key of the choice, and what it holds while the reader keeps the composer on the screen. */
const chosenKey = "my:composer-on-screen";
const chosen = "on";

/** The `beforeEach` of a story on such a device: makes the choice, and returns what takes it back. */
export const keepsComposerOnScreen = () => {
  localStorage.setItem(chosenKey, chosen);
  return () => {
    localStorage.removeItem(chosenKey);
  };
};
