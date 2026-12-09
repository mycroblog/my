// SPDX-License-Identifier: AGPL-3.0-only

// Try again of a failed load, as the placeholder slot shows it: from the press until the load ends, the failed state
// stays with its button busy, and never turns back to the skeletons, though the load starts over.

import { useState } from "react";

/**
 * The press of a failed load's Try again (`onRetry`, which runs `retry`), and whether it runs (`retrying`). A read that
 * says so itself gives `reading` (its `retrying`: whether the read that failed is asked again), which is then the
 * answer: a read that fails again stays failed, so only the read knows that its fetch ended. Without it, from the press
 * until `loading` has turned false again after it, or until the promise `retry` returns settles.
 */
export function useRetrying(
  loading: boolean,
  retry: () => unknown,
  reading?: boolean,
): { retrying: boolean; onRetry: () => void } {
  const [retrying, setRetrying] = useState(false);
  const [wasLoading, setWasLoading] = useState(loading);
  // The load ended (the reader sees what it read, or that it failed again): Try again runs no more.
  if (wasLoading !== loading) {
    setWasLoading(loading);
    if (!loading) setRetrying(false);
  }
  if (reading !== undefined)
    return {
      retrying: reading,
      onRetry: () => {
        void retry();
      },
    };
  const onRetry = () => {
    setRetrying(true);
    const run = retry();
    const ended = () => {
      setRetrying(false);
    };
    if (run instanceof Promise) void run.then(ended, ended);
  };
  return { retrying, onRetry };
}
