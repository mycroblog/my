// SPDX-License-Identifier: AGPL-3.0-only

// The composer's opening for what the share page was handed (share.ts): the post it answers is read by its ID, or
// looked up by its URL (@my/app-data), and the composer opens once that is settled. A post that cannot be had (not
// there, not for the reader, a refusal, the limit of fetches, no answer) never keeps the composer shut: it opens as a
// new post with the text.

import { useStatus, useStatusAt } from "@my/app-data";
import type { Handed } from "./model";
import { fillOf, type Shared } from "./share";

/**
 * The opening of the composer for `shared`, to open as it is (adding the opener's `onLeft`): a reply to or a quote of
 * the post it answers once found, a new post when it answers none or that post cannot be had; undefined while the
 * post is read.
 */
export function useSharedOpening(shared: Shared): Handed | undefined {
  const to = shared.to;
  const byId = useStatus(to?.by === "id" ? to.value : undefined);
  const byUri = useStatusAt(to?.by === "uri" ? to.value : undefined);
  const fill = fillOf(shared);
  if (to === undefined) return { kind: "handed", target: { kind: "new" }, fill };
  const found = to.by === "id" ? byId : byUri;
  // A boost is answered as the post it shows.
  const post = found.status && (found.status.boost ?? found.status);
  if (post !== undefined) return { kind: "handed", target: { kind: to.kind, id: post.id }, fill };
  if (found.failed) return { kind: "handed", target: { kind: "new" }, fill };
  return undefined;
}
