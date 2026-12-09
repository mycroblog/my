// SPDX-License-Identifier: AGPL-3.0-only
// The accounts the server suggests the reader follow (FR-308): those the administrators feature, then those that
// posted lately, none the reader follows (`GET /accounts/suggestions`), each with the reader's relationship read in
// the same turn so that its follow shows at once. A one-person server suggests none (ADR-0152): it answers 404, which
// reads as no suggestion, and the screens that offer them leave them out there.
import { ProblemError } from "@mycroblog/mykit";
import { useQuery } from "@tanstack/react-query";
import { viewerQuery, type Account } from "./accounts";
import type { AppData } from "./app-data";
import { readRelationships } from "./follows";
import { instanceQuery } from "./instance";
import { offersNavigationPlace } from "./navigation-order";
import { useAppData } from "./provider";
import { retryingOf, statusOf } from "./reads";

/** The suggested accounts, with the reader's relationships with them in the cache. */
export function suggestionsQuery(data: AppData) {
  return {
    queryKey: [...data.queries.queryOptions("get", "/accounts/suggestions").queryKey, "relationships"] as const,
    queryFn: async ({ signal }: { signal: AbortSignal }): Promise<readonly Account[]> => {
      const answer = await data.api.GET("/accounts/suggestions", { signal }).catch((e: unknown) => {
        // A one-person server suggests no one.
        if (e instanceof ProblemError && e.status === 404) return { data: { items: [] } };
        throw e;
      });
      const accounts = (answer.data?.items ?? []).map((s) => s.account);
      await readRelationships(
        data,
        accounts.map((a) => a.id),
        signal,
      );
      return accounts;
    },
  };
}

/** What a screen shows of the suggestions: the accounts once read, whether they failed, and reading them again. */
export type Suggestions = {
  readonly items: readonly Account[];
  readonly status: "pending" | "error" | "success";
  readonly refetch: () => void;
  /** Whether they are read again after a failure: the reader's Try again runs. */
  readonly retrying: boolean;
};

/** The suggested accounts; nothing is asked while `enabled` is false. */
export function useSuggestions(enabled = true): Suggestions {
  const query = useQuery({ ...suggestionsQuery(useAppData()), enabled });
  return {
    items: query.data ?? [],
    status: statusOf(query),
    refetch: () => {
      void query.refetch();
    },
    retrying: retryingOf(query),
  };
}

/**
 * What Home's ways to start are made of (#3992), once settled: whether the reader follows no one, whether the server is
 * one person's, which of its public timelines it offers the reader (none on a one-person server), and the people it
 * suggests (none on a one-person server, or where their read failed).
 */
export type HomeStart = {
  readonly alone: boolean;
  readonly single: boolean;
  readonly local: boolean;
  readonly federated: boolean;
  readonly suggested: readonly Account[];
};

/**
 * Reads what Home starts from before it paints: the viewer, then, for a reader who follows no one (whose home is empty
 * or soon read to its end), the instance and the suggestions. A failure at any step is left to `useHomeStart`.
 */
export async function loadHomeStart(data: AppData): Promise<void> {
  const { queryClient } = data;
  const viewer = await queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
  if (viewer?.following_count !== 0) return;
  const instance = await queryClient.query({ ...instanceQuery(data), staleTime: Infinity }).catch(() => undefined);
  if (instance === undefined || instance.single_user) return;
  await queryClient.query({ ...suggestionsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/**
 * What Home's ways to start are made of, read once `asked` (the home timeline has nothing more to read); "pending"
 * until each read it depends on settled. A read that failed counts as offering the least: a failed viewer as one who
 * follows someone, failed suggestions as none, a failed instance as a server of more than one person with its
 * timelines.
 */
export function useHomeStart(asked: boolean): HomeStart | "pending" {
  const data = useAppData();
  const viewer = useQuery({ ...viewerQuery(data), enabled: asked });
  const instance = useQuery({ ...instanceQuery(data), enabled: asked });
  const single = instance.data?.single_user === true;
  const suggesting = asked && instance.status !== "pending" && !single;
  // A read that failed in the loader stays failed for this visit: Home does without it, and does not wait for a retry.
  const suggestions = useQuery({ ...suggestionsQuery(data), enabled: suggesting, retryOnMount: false });
  if (!asked || viewer.status === "pending" || instance.status === "pending") return "pending";
  if (suggesting && suggestions.status === "pending") return "pending";
  return {
    alone: viewer.data?.following_count === 0,
    single,
    local: !single && offersNavigationPlace("local", instance.data, true),
    federated: !single && offersNavigationPlace("federated", instance.data, true),
    suggested: suggestions.status === "success" ? suggestions.data : [],
  };
}
