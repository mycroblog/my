// SPDX-License-Identifier: AGPL-3.0-only
// The link card of one URL as a holder of `manage_domains` has it fetched again (ADR-0062): the card the server keeps of
// it, and where the last refetch asked of it is, read again every few seconds while that waits.
import type { components } from "@mycroblog/mykit";
import { skipToken, useQuery } from "@tanstack/react-query";
import type { AppData } from "./app-data";
import { useAppData } from "./provider";
import { oneOf, type StaffOne } from "./staff-reads";

/** The link card the server keeps of a URL that a post links, and the last refetch asked of it. */
export type AdminLinkCard = components["schemas"]["AdminLinkCard"];
/** A refetch of a link card: where it is, and why it failed. */
export type LinkCardRefetch = components["schemas"]["LinkCardRefetch"];

/** The most characters of a URL the server takes. */
export const linkCardURLLimit = 2048;

/** How often a card is read again while its refetch waits. */
const waitingRefetchMs = 3_000;

/** The card of `url`. */
const cardQuery = ({ queries }: AppData, url: string) =>
  queries.queryOptions("get", "/admin/link_cards", { params: { query: { url } } });

/** Reads the card of `url`, for a route's loader. */
export async function loadAdminLinkCard(data: AppData, url: string): Promise<void> {
  await data.queryClient.query(cardQuery(data, url)).catch(() => undefined);
}

/** The card of `url`, `missing` when no post has it as its link card's; nothing is asked without a URL. */
export function useAdminLinkCard(url: string | undefined): StaffOne<AdminLinkCard> {
  const query = cardQuery(useAppData(), url ?? "");
  return oneOf(
    useQuery({
      ...query,
      queryFn: url === undefined ? skipToken : query.queryFn,
      refetchInterval: (q) => (q.state.data?.refetch?.state === "waiting" ? waitingRefetchMs : false),
    }),
  );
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
