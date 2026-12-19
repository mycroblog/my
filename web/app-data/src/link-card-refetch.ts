// SPDX-License-Identifier: AGPL-3.0-only
// The link card of one URL as a holder of `manage_domains` has it fetched again (ADR-0062): the card the server keeps of
// it, and where the last refetch asked of it is, read again while that waits. A card read after a refetch ended takes the
// place of the one on the cached posts that show it.
import { ProblemError, type components } from "@mycroblog/mykit";
import { skipToken, useQuery } from "@tanstack/react-query";
import type { AppData } from "./app-data";
import { useAppData } from "./provider";
import { shadowStatus } from "./shadow";
import { oneOf, type StaffOne } from "./staff-reads";
import { cachedCopies } from "./statuses";

/** The link card the server keeps of a URL that a post links, and the last refetch asked of it. */
export type AdminLinkCard = components["schemas"]["AdminLinkCard"];
/** A refetch of a link card: where it is, and why it failed. */
export type LinkCardRefetch = components["schemas"]["LinkCardRefetch"];

/** The most characters of a URL the server takes. */
export const linkCardURLLimit = 2048;

/**
 * How often a card is read again while its refetch waits: every 3 seconds during the first minute after it was asked
 * for, or after the time the server tries again, then every 30 seconds.
 */
const soonMs = 3_000;
const soonForMs = 60_000;
const laterMs = 30_000;

/** When a card is read again for `refetch`: not before the server tries again, and never once it ended. */
function readAgainAfter(refetch: LinkCardRefetch | undefined): number | false {
  if (refetch?.state !== "waiting") return false;
  const since = Date.now() - Date.parse(refetch.retry_at ?? refetch.requested_at);
  // A request made in the future is the clock of a device behind the server's.
  if (since < 0) return refetch.retry_at === undefined ? soonMs : Math.max(-since, soonMs);
  return since < soonForMs ? soonMs : laterMs;
}

/** Whether `error` says that the same read fails again: the URL is no post's any more, or not the reader's to read. */
const ends = (error: unknown) => error instanceof ProblemError && [400, 403, 404].includes(error.status);

/** Puts the card of `read`, whose refetch ended, in place of the one on every cached post that shows it. */
function showRefetched(data: AppData, { url, card, refetch }: AdminLinkCard): void {
  if (refetch === undefined || refetch.state === "waiting") return;
  const ids = new Set<string>();
  for (const copy of cachedCopies(data.queryClient)) if (copy.card?.link_url === url) ids.add(copy.id);
  for (const id of ids)
    shadowStatus(
      data,
      id,
      ({ card: was, ...status }) => {
        // An edit may have changed the link of the post meanwhile.
        const shown = was?.link_url === url ? card : was;
        return shown === undefined ? status : { ...status, card: shown };
      },
      "card",
    ).confirm();
}

/** The card of `url`. */
const cardQuery = (data: AppData, url: string) => ({
  queryKey: data.queries.queryOptions("get", "/admin/link_cards", { params: { query: { url } } }).queryKey,
  queryFn: async ({ signal }: { signal: AbortSignal }): Promise<AdminLinkCard> => {
    const { data: read } = await data.api.GET("/admin/link_cards", { params: { query: { url } }, signal });
    if (read === undefined) throw new Error("app-data: the link card of a URL answered without the card");
    showRefetched(data, read);
    return read;
  },
});

/** Reads the card of `url`, for a route's loader. */
export async function loadAdminLinkCard(data: AppData, url: string): Promise<void> {
  await data.queryClient.query(cardQuery(data, url)).catch(() => undefined);
}

/**
 * The card of `url`, `missing` when no post has it as its link card's (nor can have it: a URL the server does not
 * take); nothing is asked without a URL. While its refetch waits it is read again (`readAgainAfter`), also after a read
 * that failed for a passing reason, while a screen shows it: a page out of sight reads nothing, and reads it as it
 * comes back.
 */
export function useAdminLinkCard(url: string | undefined): StaffOne<AdminLinkCard> {
  const { queryKey, queryFn } = cardQuery(useAppData(), url ?? "");
  const query = useQuery({
    queryKey,
    queryFn: url === undefined ? skipToken : queryFn,
    refetchInterval: ({ state }) => !ends(state.error) && readAgainAfter(state.data?.refetch),
    refetchOnWindowFocus: ({ state }) => {
      const refetch = state.data?.refetch;
      const due = refetch?.retry_at === undefined || Date.parse(refetch.retry_at) <= Date.now();
      return refetch?.state === "waiting" && due && !ends(state.error) ? "always" : false;
    },
  });
  const one = oneOf(query);
  const error: unknown = query.error;
  const refused = error instanceof ProblemError && error.status === 400;
  return { ...one, missing: one.missing || refused };
}

/**
 * Asks the server to fetch the card of a URL again, for a screen; the card it answers with is what the screen shows of
 * the URL from then on. Rejects with the server's problem: a 404 for the URL of no post's card, a 422 while link cards
 * are off.
 */
export function useRefetchLinkCard(): (url: string) => Promise<void> {
  const data = useAppData();
  return async (url) => {
    const { data: card } = await data.api.POST("/admin/link_cards/refetch", { body: { url } });
    if (card === undefined) throw new Error("app-data: a refetch of a link card answered without the card");
    const { queryKey } = cardQuery(data, url);
    await data.queryClient.cancelQueries({ queryKey });
    data.queryClient.setQueryData(queryKey, card);
  };
}
