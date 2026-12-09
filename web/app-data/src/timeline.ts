// SPDX-License-Identifier: AGPL-3.0-only
// The home timeline: the query a route's loader reads and the hook its column calls.
import {
  infiniteQueryOptions,
  useInfiniteQuery,
  type InfiniteData,
  type UseInfiniteQueryOptions,
} from "@tanstack/react-query";
import type { AppData } from "./app-data";
import { firstPageAgain, readFirstPageAgain } from "./paged";
import { useAppData } from "./provider";
import { showList, useShadow } from "./shadow";
import { retryStream } from "./stream-retry";
import type { Status, StatusPage } from "./statuses";
import { retryingOf } from "./reads";

/**
 * The home timeline, newest first, a page per cursor. Its key is the one openapi-react-query gives the operation, so
 * that a write marks it with the same key as every other query of the API. A route's loader reads it as ADR-0028 §6
 * says: `queryClient.infiniteQuery({ ...homeTimelineQuery(data), staleTime: Infinity })`.
 */
export function homeTimelineQuery({ api, queries }: AppData) {
  return infiniteQueryOptions({
    queryKey: queries.queryOptions("get", "/timelines/home").queryKey,
    queryFn: async ({ pageParam, signal }): Promise<StatusPage> => {
      // The client rejects an error answer, so data is set whenever it resolves.
      const { data } = await api.GET("/timelines/home", {
        params: { query: pageParam === undefined ? {} : { cursor: pageParam } },
        signal,
      });
      if (data === undefined) throw new Error("app-data: the home timeline answered without a page");
      return data;
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => nextCursor(page),
  });
}

/** The cursor of the page after page; undefined on the last page. */
function nextCursor(page: StatusPage): string | undefined {
  return page.next_cursor === undefined || page.next_cursor === "" ? undefined : page.next_cursor;
}

/** What a column of the home timeline shows and can ask for. */
export type HomeTimeline = {
  /**
   * The statuses of the pages fetched so far as they show (shadow.ts), newest first, each post once (`oncePerPost`);
   * empty until the first page arrives.
   */
  readonly statuses: readonly Status[];
  /** `pending` until the first page arrives, `error` when it failed, then `success`. */
  readonly status: "pending" | "error" | "success";
  /** The failure of the last fetch (a ProblemError or NetworkError of mykit), or null. */
  readonly error: Error | null;
  /** Whether there is a page after the last one fetched. */
  readonly hasNextPage: boolean;
  /** Whether the next page is being fetched. */
  readonly isFetchingNextPage: boolean;
  /** Whether the fetch of a page after the first failed (`status` is then `error`, with the pages fetched before). */
  readonly failedNextPage: boolean;
  /** Fetches the next page; does nothing while one is being fetched or when there is none. */
  readonly fetchNextPage: () => void;
  /** Fetches the timeline again from its first page: the reader's try again after the first page failed. */
  readonly refetch: () => void;
  /** The first page, which failed, is read again (`refetch`): from Try again until that read ends. */
  readonly retrying: boolean;
  /**
   * Reads the timeline's newest again, which the reader at its top asked for (a pull): its first page alone, in place
   * of every page fetched, and the stream again where the server refused it. It resolves once the page arrived or
   * failed. The timelines have it; an event's board, read as one, does not.
   */
  readonly refresh?: (() => Promise<void>) | undefined;
  /**
   * Whether the first page is being read again behind the statuses shown (a screen opened on what the cache held, a
   * write that marked it stale, a pull), not a next page.
   */
  readonly refreshing?: boolean | undefined;
};

/** A public timeline of the instance: its local posts, or the posts it knows from every server. */
export type PublicTimelineKind = "local" | "federated";

/**
 * A public timeline of the instance, newest first, a page per cursor, keyed as its operation; a reader without a
 * session reads it while the instance shows it to everyone. A route's loader reads it as the home timeline's.
 */
export function publicTimelineQuery({ api, queries }: AppData, kind: PublicTimelineKind) {
  const path = kind === "local" ? "/timelines/local" : "/timelines/federated";
  return infiniteQueryOptions({
    queryKey: queries.queryOptions("get", path).queryKey,
    queryFn: async ({ pageParam, signal }): Promise<StatusPage> => {
      const { data } = await api.GET(path, {
        params: { query: pageParam === undefined ? {} : { cursor: pageParam } },
        signal,
      });
      if (data === undefined) throw new Error(`app-data: the ${kind} timeline answered without a page`);
      return data;
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => nextCursor(page),
  });
}

/**
 * The timeline of a hashtag (its name without `#`), newest first, a page per cursor: its public posts, and its local
 * ones for a reader signed in. A route's loader reads it as the home timeline's.
 */
export function tagTimelineQuery({ api, queries }: AppData, hashtag: string) {
  const init = { params: { path: { hashtag } } };
  return infiniteQueryOptions({
    queryKey: queries.queryOptions("get", "/timelines/tag/{hashtag}", init).queryKey,
    queryFn: async ({ pageParam, signal }): Promise<StatusPage> => {
      const { data } = await api.GET("/timelines/tag/{hashtag}", {
        params: { path: { hashtag }, query: pageParam === undefined ? {} : { cursor: pageParam } },
        signal,
      });
      if (data === undefined) throw new Error("app-data: the hashtag's timeline answered without a page");
      return data;
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => nextCursor(page),
  });
}

/**
 * The timeline of the reader's list of `id`, newest first, a page per cursor: the home timeline's posts by the list's
 * members (ADR-0013 §13).
 */
export function listTimelineQuery({ api, queries }: AppData, id: string) {
  const init = { params: { path: { id } } };
  return infiniteQueryOptions({
    queryKey: queries.queryOptions("get", "/timelines/list/{id}", init).queryKey,
    queryFn: async ({ pageParam, signal }): Promise<StatusPage> => {
      const { data } = await api.GET("/timelines/list/{id}", {
        params: { path: { id }, query: pageParam === undefined ? {} : { cursor: pageParam } },
        signal,
      });
      if (data === undefined) throw new Error("app-data: the list's timeline answered without a page");
      return data;
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => nextCursor(page),
  });
}

/** The posts the reader bookmarked, the newest bookmark first, a page per cursor. */
export function bookmarksQuery({ api, queries }: AppData) {
  return infiniteQueryOptions({
    queryKey: queries.queryOptions("get", "/bookmarks").queryKey,
    queryFn: async ({ pageParam, signal }): Promise<StatusPage> => {
      const { data } = await api.GET("/bookmarks", {
        params: { query: pageParam === undefined ? {} : { cursor: pageParam } },
        signal,
      });
      if (data === undefined) throw new Error("app-data: the bookmarks answered without a page");
      return data;
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => nextCursor(page),
  });
}

/** The posts the reader favourited, the newest favourite first, a page per cursor. */
export function favouritesQuery({ api, queries }: AppData) {
  return infiniteQueryOptions({
    queryKey: queries.queryOptions("get", "/favourites").queryKey,
    queryFn: async ({ pageParam, signal }): Promise<StatusPage> => {
      const { data } = await api.GET("/favourites", {
        params: { query: pageParam === undefined ? {} : { cursor: pageParam } },
        signal,
      });
      if (data === undefined) throw new Error("app-data: the favourites answered without a page");
      return data;
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => nextCursor(page),
  });
}

/** The ID of the post a status shows: the post it boosts, else its own. */
export const shownPostOf = (status: Status): string => (status.boost ?? status).id;

/**
 * A timeline shows each post once, as Mastodon does: of the statuses that show the same post (the post and the boosts
 * of it, or two boosts of it), only the first of `statuses` stands, the latest in a timeline newest first, across
 * every page loaded. It is worked out from the statuses as they show, so that the original shows again where a later
 * boost of it is gone. Each status that stands keeps its own ID, the key of its entry: the drop of an older copy
 * changes no other entry's key and takes no other entry's focus. An older copy drops only when a later one goes in
 * above it, which a shown streamed timeline puts off until the reader asks for its new posts (arrivals.ts, `moves`).
 * It returns `statuses` itself when nothing drops.
 */
export function oncePerPost(statuses: readonly Status[]): readonly Status[] {
  const seen = new Set<string>();
  const once = statuses.filter((status) => {
    const post = shownPostOf(status);
    if (seen.has(post)) return false;
    seen.add(post);
    return true;
  });
  return once.length === statuses.length ? statuses : once;
}

/** A timeline's column of the query `options`, each post once (`oncePerPost`). */
function useTimelineColumn<Key extends readonly unknown[]>(
  options: UseInfiniteQueryOptions<StatusPage, Error, InfiniteData<StatusPage>, Key, string | undefined>,
): HomeTimeline {
  const data = useAppData();
  const query = useInfiniteQuery(options);
  const show = useShadow();
  return {
    statuses: oncePerPost(showList(show, query.data?.pages.flatMap((page) => page.items) ?? [])),
    status: query.status,
    error: query.error,
    hasNextPage: query.hasNextPage,
    isFetchingNextPage: query.isFetchingNextPage,
    failedNextPage: query.isFetchNextPageError,
    refreshing: firstPageAgain(query),
    fetchNextPage: () => {
      if (query.hasNextPage && !query.isFetchingNextPage) void query.fetchNextPage();
    },
    refetch: () => {
      void query.refetch();
    },
    retrying: retryingOf(query) && !query.isFetchingNextPage,
    refresh: () => {
      retryStream(data);
      return readFirstPageAgain(data.queryClient, options.queryKey);
    },
  };
}

/** The home timeline of the viewer, for its column. */
export function useHomeTimeline(): HomeTimeline {
  return useTimelineColumn(homeTimelineQuery(useAppData()));
}

/** A public timeline of the instance, for its column. */
export function usePublicTimeline(kind: PublicTimelineKind): HomeTimeline {
  return useTimelineColumn(publicTimelineQuery(useAppData(), kind));
}

/** The timeline of a hashtag, for its column. */
export function useTagTimeline(hashtag: string): HomeTimeline {
  return useTimelineColumn(tagTimelineQuery(useAppData(), hashtag));
}

/** The timeline of the reader's list of `id`, for its column. */
export function useListTimeline(id: string): HomeTimeline {
  return useTimelineColumn(listTimelineQuery(useAppData(), id));
}

/**
 * The posts the reader bookmarked, for their column: a post whose bookmark the reader takes back leaves it at once, as
 * it shows (shadow.ts).
 */
export function useBookmarks(): HomeTimeline {
  const column = useTimelineColumn(bookmarksQuery(useAppData()));
  return { ...column, statuses: column.statuses.filter((s) => (s.boost ?? s).bookmarked !== false) };
}

/**
 * The posts the reader favourited, for their column: a post whose favourite the reader takes back (or trades for a
 * reaction) leaves it at once, as it shows (shadow.ts).
 */
export function useFavourites(): HomeTimeline {
  const column = useTimelineColumn(favouritesQuery(useAppData()));
  return { ...column, statuses: column.statuses.filter((s) => (s.boost ?? s).favourited !== false) };
}
