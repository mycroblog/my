// SPDX-License-Identifier: AGPL-3.0-only

// Where the composer is kept on the screen (ADR-0110 §11): for a reader who chose it on this device (@my/platform's
// composer-on-screen.ts), from `tablet`, on the Home timeline alone. There the composer stands at the head of the main
// column (routes/home.tsx), and New post only gives it the caret (shell.tsx); on every other screen, on a phone, and
// for a reader who did not choose it, the app is as without the choice.

import { readComposerOnScreen, watchComposerOnScreen } from "@my/platform";
import { useSyncExternalStore } from "react";
import { useNarrowViewport } from "./viewport";

/** The screen the composer is kept on: Home, whose route draws it (routes/home.tsx). */
const screen = "/home";

/** Whether the composer is kept on the screen where the reader is: they chose it, and the viewport is no phone's. */
export function useKeepsComposer(): boolean {
  const chosen = useSyncExternalStore(watchComposerOnScreen, readComposerOnScreen, () => false);
  const narrow = useNarrowViewport();
  return chosen && !narrow;
}

/** Whether the screen at `pathname` is the one the composer is kept on. */
export const holdsComposer = (pathname: string): boolean => pathname === screen;
