// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder of a screen's read that loads or failed, in a section of the screen: the staff's screens and the
// finance screens draw theirs with it.

import { Placeholder, type PlaceholderShape } from "@my/design-system";
import { useState } from "react";

/**
 * In place of what a read shows, in a section of the screen: its skeletons (of `shape`, rows where left out) from the
 * start of the load, labelled `loading`; or `failed`, with the slot's Try again, which keeps the failed state, busy,
 * until the read settles again.
 */
export function ReadPlaceholder({
  status,
  loading,
  failed,
  retry,
  shape = "row",
}: {
  status: "pending" | "error";
  loading: string;
  failed: string;
  retry: () => void;
  shape?: PlaceholderShape | undefined;
}) {
  const [retrying, setRetrying] = useState(false);
  const [last, setLast] = useState(status);
  // A read again that failed again ends the retry: Try again is pressable once more.
  if (status !== last) {
    setLast(status);
    if (status === "error") setRetrying(false);
  }
  if (status === "error" || retrying)
    return (
      <Placeholder
        place="section"
        state="failed"
        text={failed}
        retrying={retrying}
        onRetry={() => {
          setRetrying(true);
          retry();
        }}
      />
    );
  return <Placeholder place="section" state="loading" label={loading} shape={shape} />;
}
