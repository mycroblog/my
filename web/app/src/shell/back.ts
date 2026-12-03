// SPDX-License-Identifier: AGPL-3.0-only

// An on-screen Back (ADR-0025 §3, §4) goes back as the browser's Back does: one step back in the history, which moves
// as a pop and leaves no entry behind. A screen opened with nothing before it (an address opened directly) has no step
// to take: its Back puts the screen it stands under in its place, marked as going back, so that it moves as a pop too
// (transitions.ts) and the browser's Back after it does not return to the screen left.

import { useCanGoBack, useRouter } from "@tanstack/react-router";

declare module "@tanstack/react-router" {
  interface HistoryState {
    /** The entry was put in place of a screen by its Back (useBack): it moves as a pop. */
    back?: boolean;
  }
}

/** The way back from a screen, to `parent` (its address) when there is no step back in the history. */
export function useBack(parent: string): () => void {
  const router = useRouter();
  const canGoBack = useCanGoBack();
  return () => {
    if (canGoBack) router.history.back();
    else void router.navigate({ href: parent, replace: true, state: (now) => ({ ...now, back: true }) });
  };
}
