// SPDX-License-Identifier: AGPL-3.0-only

// The placeholder of a screen's read that loads or failed, in a section of the screen: the staff's screens and the
// finance screens draw theirs with it.

import { Placeholder, type PlaceholderShape } from "@my/design-system";

/**
 * In place of what a read shows, in a section of the screen: its skeletons (of `shape`, rows where left out) from the
 * start of the load, labelled `loading`; or `failed`, with the slot's Try again, busy while the read is asked again
 * (`retrying`, the read's own), during which the failed state stays though the read's status is `pending` again.
 */
export function ReadPlaceholder({
  status,
  loading,
  failed,
  retry,
  retrying,
  shape = "row",
}: {
  status: "pending" | "error";
  loading: string;
  failed: string;
  retry: () => void;
  retrying: boolean;
  shape?: PlaceholderShape | undefined;
}) {
  if (status === "error" || retrying)
    return <Placeholder place="section" state="failed" text={failed} retrying={retrying} onRetry={retry} />;
  return <Placeholder place="section" state="loading" label={loading} shape={shape} />;
}
