// SPDX-License-Identifier: AGPL-3.0-only

// Where the composer is kept on the screen (ADR-0110 §11): for a signed-in reader who chose it on this device
// (@my/platform's composer-on-screen.ts), from `tablet`, on every timeline: Home, the local and federated timelines, a
// list's and a hashtag's. There the composer stands at the head of the main column (TimelineComposer, in each
// timeline's screen), and New post only gives it the caret (shell.tsx); on every other screen, on a phone, and for a
// reader who did not choose it, the app is as without the choice.

import { useInstance } from "@my/app-data";
import { StandingComposer } from "@my/app-features";
import { readComposerOnScreen, watchComposerOnScreen } from "@my/platform";
import { useRouter } from "@tanstack/react-router";
import { useSyncExternalStore } from "react";
import { useNarrowViewport } from "./viewport";

/** Whether the composer is kept on the timelines: the reader chose it, and the viewport is no phone's. */
function useKeepsComposer(): boolean {
  const chosen = useSyncExternalStore(watchComposerOnScreen, readComposerOnScreen, () => false);
  const narrow = useNarrowViewport();
  return chosen && !narrow;
}

/** Whether the composer is kept on the screen at `pathname`, for a signed-in reader. */
export function useHoldsComposer(pathname: string): boolean {
  const keeps = useKeepsComposer();
  const offered = useInstance()?.timelines;
  if (!keeps) return false;
  if (pathname === "/local") return offered?.local !== "off";
  if (pathname === "/public") return offered?.federated !== "off";
  return pathname === "/home" || /^\/(lists|tags)\/[^/]+$/.test(pathname);
}

/**
 * The composer at the head of a timeline, where it is kept, for a signed-in reader. A timeline other than Home may not
 * list what is posted from it, so the notice of the post opens it.
 */
export function TimelineComposer({ home = false }: { home?: boolean }) {
  const router = useRouter();
  if (!useKeepsComposer()) return null;
  return (
    <StandingComposer
      onShow={
        home
          ? undefined
          : (href) => {
              void router.navigate({ href });
            }
      }
    />
  );
}
