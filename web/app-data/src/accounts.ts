// SPDX-License-Identifier: AGPL-3.0-only
// Accounts and the viewer's relationships with them (ADR-0028 §7): the account a profile shows, found by its handle,
// at once from the copy its posts carry and fetched again by its ID in the background, its posts, its featured hashtags, the viewer's own account, and the relationship that the viewer's writes change. A
// write puts the relationship the server answered into the cache, and marks what the change may reorder or recount:
// the account's counts, the home timeline, and the account's posts.
import { ProblemError, type components, type operations } from "@mycroblog/mykit";
import { useQuery, type Query, type QueryClient } from "@tanstack/react-query";
import type { AppData } from "./app-data";
import { pagedQuery, useFirstPageAgain, usePagedList, type PagedList } from "./paged";
import { useAppData } from "./provider";
import { showList, useShadow } from "./shadow";
import { copiesIn, type Status } from "./statuses";
import { retryingOf, useKeptError } from "./reads";
import type { RemoteLookup } from "./search";

/** An account of the client API. */
export type Account = components["schemas"]["Account"];

/** The viewer's relationship with an account. */
export type Relationship = components["schemas"]["Relationship"];

/** A hashtag an account features on its profile. */
export type FeaturedHashtag = components["schemas"]["FeaturedHashtag"];

/**
 * The account of a handle (`user` or `user@domain`), fetched from its server when this one does not know it yet; for
 * a reader without a session (`signedIn` false), whom the server fetches nothing for, only one it knows.
 */
export function accountQuery({ queries }: AppData, acct: string, signedIn = true) {
  return queries.queryOptions("get", "/accounts/lookup", { params: { query: { acct, resolve: signedIn } } });
}

/**
 * The account of `id`. Without data, its first data is the newest copy of the account the cache holds (cachedAccount),
 * as fetched when that copy was: it shows at once, and is fetched again in the background once it is stale (ADR-0028
 * §7). A copy without the follow counts (a post's author: the server counts them only in the account's own answers) is
 * stale at once, so that the counts follow it. A copy never replaces data the query holds.
 */
export function accountByIdQuery(data: AppData, id: string) {
  let copy: AccountCopy | undefined | null = null;
  const seed = () => (copy ??= newestCopy(data.queryClient, (a) => a.id === id));
  return {
    ...data.queries.queryOptions("get", "/accounts/{id}", { params: { path: { id } } }),
    initialData: () => seed()?.account,
    initialDataUpdatedAt: () => {
      const seeded = seed();
      return seeded?.account.followers_count === undefined ? 0 : seeded.at;
    },
  };
}

/** A copy of an account that a cached query holds, and when that query's data was fetched. */
type AccountCopy = { readonly account: Account; readonly at: number };

/** The accounts a query holds: an account's own data, and the author of each status it holds, boosted or quoted too. */
function* accountsIn(query: Query): Generator<Account> {
  const [method, path] = query.queryKey;
  if (method === "get" && (path === "/accounts/{id}" || path === "/accounts/lookup")) {
    // A search's lookup may hold what is no account (RemoteLookup).
    const found = query.state.data as Account | RemoteLookup | undefined;
    if (found !== undefined && found !== null && found !== "restricted") yield found;
    return;
  }
  for (const status of copiesIn(query)) yield status.account;
}

/** The copy of an account that `match` picks, from the query fetched last among those that hold one. */
function newestCopy(queryClient: QueryClient, match: (account: Account) => boolean): AccountCopy | undefined {
  let newest: AccountCopy | undefined;
  for (const query of queryClient.getQueryCache().getAll()) {
    const at = query.state.dataUpdatedAt;
    if (newest !== undefined && at <= newest.at) continue;
    for (const account of accountsIn(query))
      if (match(account)) {
        newest = { account, at };
        break;
      }
  }
  return newest;
}

/** Whether `account` is the account of a handle: `user` for a local account, `user@domain` for any. */
const hasHandle = (account: Account, acct: string) => {
  const handle = acct.toLowerCase();
  return account.acct.toLowerCase() === handle || `${account.username}@${account.domain}`.toLowerCase() === handle;
};

/** The newest copy of the account of a handle that the cache holds, from a post, its lookup, or itself; else undefined. */
export function cachedAccount(data: AppData, acct: string): Account | undefined {
  return newestCopy(data.queryClient, (a) => hasHandle(a, acct))?.account;
}

/**
 * What a route's loader reads of the account of a handle: nothing when the cache holds a copy of it, which the
 * account's query (accountByIdQuery) starts from, else its lookup; either again when a write marked it stale. It
 * rejects with the server's problem.
 */
export async function loadAccount(data: AppData, acct: string): Promise<Account> {
  const id = cachedAccount(data, acct)?.id;
  return id === undefined
    ? data.queryClient.query({ ...accountQuery(data, acct), staleTime: Infinity })
    : data.queryClient.query({ ...accountByIdQuery(data, id), staleTime: Infinity });
}

/** The viewer's own account. */
export function viewerQuery({ queries }: AppData) {
  return queries.queryOptions("get", "/accounts/verify_credentials");
}

/** The viewer's relationship with the account of `id`. */
export function relationshipQuery({ queries }: AppData, id: string) {
  return queries.queryOptions("get", "/accounts/relationships", { params: { query: { id: [id] } } });
}

/** The hashtags the account of `id` features. */
export function featuredHashtagsQuery({ queries }: AppData, id: string) {
  return queries.queryOptions("get", "/accounts/{id}/featured_tags", { params: { path: { id } } });
}

/**
 * Which of an account's posts a list holds: its posts without its replies, all of them, those with media or with a
 * link (each narrowed by the server, without replies; a boost counts by the post it boosts), its articles
 * (ADR-0160 §11), and its pinned posts.
 */
export type AccountPosts = "posts" | "replies" | "media" | "links" | "articles" | "pinned";

const postsQueries = {
  posts: { exclude_replies: true },
  replies: {},
  media: { exclude_replies: true, only_media: true },
  links: { exclude_replies: true, only_links: true },
  articles: { articles: true },
  pinned: { pinned: true },
} as const satisfies Record<AccountPosts, NonNullable<operations["listAccountStatuses"]["parameters"]["query"]>>;

const postsQuery = (kind: AccountPosts) => postsQueries[kind];

/** The posts of the account of `id`, newest first, of the kind given. */
export function accountStatusesQuery({ api, queries }: AppData, id: string, kind: AccountPosts) {
  const init = { params: { path: { id }, query: postsQuery(kind) } };
  return pagedQuery<Status>(
    [...queries.queryOptions("get", "/accounts/{id}/statuses", init).queryKey, kind],
    async (cursor, signal) => {
      const query = cursor === undefined ? init.params.query : { ...init.params.query, cursor };
      const { data } = await api.GET("/accounts/{id}/statuses", { params: { path: { id }, query }, signal });
      return data;
    },
  );
}

/**
 * The account of a handle, and its failure (a ProblemError of mykit): at once from a copy the cache holds, fetched
 * again by its ID in the background once stale (accountByIdQuery), else from its lookup; undefined until the server
 * answered, or without a handle. `missing` once the server says the account is not there (404 or 410: never was,
 * deleted, or deactivated, which it does not tell apart), even over a copy the cache held. Without a session
 * (`signedIn` false), the lookup finds only the accounts the server knows.
 */
export function useAccount(
  acct: string | undefined,
  signedIn = true,
): {
  account: Account | undefined;
  error: Error | null;
  missing: boolean;
  /** Reads it again (the reader's Try again after a failure). */
  refetch: () => void;
  /** Whether it is read again after a failure: the reader's Try again runs. */
  retrying: boolean;
} {
  const data = useAppData();
  const id = acct === undefined ? undefined : cachedAccount(data, acct)?.id;
  const byId = useQuery({ ...accountByIdQuery(data, id ?? ""), enabled: id !== undefined });
  const lookup = useQuery({
    ...accountQuery(data, acct ?? "", signedIn),
    enabled: acct !== undefined && id === undefined,
  });
  const query = id === undefined ? lookup : byId;
  const error = useKeptError(query);
  const missing = error instanceof ProblemError && (error.status === 404 || error.status === 410);
  const refetch = () => {
    void query.refetch();
  };
  return { account: query.data, error, missing, refetch, retrying: retryingOf(query) };
}

/** The viewer's own account, undefined until the server answered; not read while `enabled` is false (no session). */
export function useViewer(enabled = true): Account | undefined {
  return useQuery({ ...viewerQuery(useAppData()), enabled }).data;
}

/** The viewer's relationship with the account of `id`; undefined until the server answered, or without an id. */
export function useRelationship(id: string | undefined): Relationship | undefined {
  const data = useAppData();
  return useQuery({ ...relationshipQuery(data, id ?? ""), enabled: id !== undefined }).data?.items[0];
}

/** The most accounts one request of the relationships names (the `maxItems` of its `id`). */
const relationshipBatchMax = 40;

/**
 * How long the rows' reads of their relationships gather before one request asks for all of them: rows that come in a
 * burst, such as the follows the stream brings after an account moved here, cost a request per 40, not one each.
 */
const relationshipBatchMs = 500;

type RelationshipBatch = {
  readonly waiting: Map<
    string,
    Array<{ resolve: (r: { items: Relationship[] }) => void; reject: (e: unknown) => void }>
  >;
  timer: ReturnType<typeof setTimeout> | undefined;
};

const relationshipBatches = new WeakMap<AppData, RelationshipBatch>();

/** Asks for the relationships of the waiting rows, 40 accounts a request, and answers each row with its own. */
function flushRelationships(data: AppData, batch: RelationshipBatch): void {
  batch.timer = undefined;
  const waiting = [...batch.waiting];
  batch.waiting.clear();
  for (let i = 0; i < waiting.length; i += relationshipBatchMax) {
    const part = waiting.slice(i, i + relationshipBatchMax);
    data.api
      .GET("/accounts/relationships", { params: { query: { id: part.map(([id]) => id) } } })
      .then(({ data: answer }) => {
        const items = answer?.items ?? [];
        for (const [id, rows] of part) {
          const found = items.filter((r) => r.id === id);
          for (const row of rows) row.resolve({ items: found });
        }
      })
      .catch((error: unknown) => {
        for (const [, rows] of part) for (const row of rows) row.reject(error);
      });
  }
}

/** The relationship of `id` as one of the rows' gathered reads brings it (`relationshipBatchMs`). */
function loadListedRelationship(data: AppData, id: string): Promise<{ items: Relationship[] }> {
  let batch = relationshipBatches.get(data);
  if (batch === undefined) {
    batch = { waiting: new Map(), timer: undefined };
    relationshipBatches.set(data, batch);
  }
  const gathering = batch;
  return new Promise((resolve, reject) => {
    const rows = gathering.waiting.get(id) ?? [];
    rows.push({ resolve, reject });
    gathering.waiting.set(id, rows);
    gathering.timer ??= setTimeout(() => {
      flushRelationships(data, gathering);
    }, relationshipBatchMs);
  });
}

/**
 * The viewer's relationship with the account of `id` as a row of a list reads it on its own: it waits a moment and
 * goes with the reads of the other rows in one request (`relationshipBatchMs`), so that rows the stream adds in a
 * burst do not read one each. It shares its cache with `relationshipQuery`.
 */
export function listedRelationshipQuery(data: AppData, id: string) {
  return { ...relationshipQuery(data, id), queryFn: () => loadListedRelationship(data, id) };
}

/**
 * The viewer's relationship with the account of `id` in a row of a list whose pages read the relationships of their
 * accounts in one request (`readRelationships`): the list reads it again with its page, so the row reads it on its own
 * (`listedRelationshipQuery`) only when the cache has none, never because it is stale. Undefined until the server
 * answered.
 */
export function useListedRelationship(id: string): Relationship | undefined {
  const data = useAppData();
  return useQuery({ ...listedRelationshipQuery(data, id), refetchOnMount: false }).data?.items[0];
}

/** The hashtags the account of `id` features; empty until the server answered. */
export function useFeaturedHashtags(id: string): readonly FeaturedHashtag[] {
  return useQuery(featuredHashtagsQuery(useAppData(), id)).data?.items ?? [];
}

/** The posts of the account of `id` of the kind given, as they show; nothing is fetched while `enabled` is false. */
export function useAccountStatuses(id: string, kind: AccountPosts, enabled = true): PagedList<Status> {
  const options = accountStatusesQuery(useAppData(), id, kind);
  const paged = usePagedList(options, enabled);
  return { ...paged, items: showList(useShadow(), paged.items), refresh: useFirstPageAgain(options.queryKey) };
}

/**
 * What the viewer may do to their relationship with an account: follow it, block it, mute it, be notified of its new
 * posts (subscribe), hide the boosts of one they follow from their home and list timelines, each or its undoing, and
 * remove it from their followers.
 */
export type RelationshipChange =
  | "follow"
  | "unfollow"
  | "block"
  | "unblock"
  | "mute"
  | "unmute"
  | "subscribe"
  | "unsubscribe"
  | "hide-boosts"
  | "show-boosts"
  | "remove-follower";

/**
 * A mute for a time: how long it lasts, in seconds (at most a year), 0 until the viewer unmutes; a plain `mute` lasts
 * until they unmute too.
 */
export type TimedMute = { readonly mute: number };

async function send(
  { api }: AppData,
  id: string,
  change: RelationshipChange | TimedMute,
): Promise<Relationship | undefined> {
  const path = { params: { path: { id } } };
  // The request's type asks for hide_notifications, which the web client leaves at the server's default: hidden too.
  if (typeof change !== "string")
    return (
      await api.POST("/accounts/{id}/mute", { ...path, body: { hide_notifications: true, duration: change.mute } })
    ).data;
  switch (change) {
    case "subscribe":
      return (await api.POST("/accounts/{id}/subscribe", path)).data;
    case "unsubscribe":
      return (await api.DELETE("/accounts/{id}/subscribe", path)).data;
    case "remove-follower":
      return (await api.DELETE("/accounts/{id}/follower", path)).data;
    case "follow":
      return (await api.POST("/accounts/{id}/follow", path)).data;
    // A follow of an account the viewer follows already changes only the preferences its body names.
    case "hide-boosts":
    case "show-boosts":
      return (await api.POST("/accounts/{id}/follow", { ...path, body: { show_boosts: change === "show-boosts" } }))
        .data;
    case "unfollow":
      return (await api.DELETE("/accounts/{id}/follow", path)).data;
    case "block":
      return (await api.POST("/accounts/{id}/block", path)).data;
    case "unblock":
      return (await api.DELETE("/accounts/{id}/block", path)).data;
    case "mute":
      return (await api.POST("/accounts/{id}/mute", path)).data;
    case "unmute":
      return (await api.DELETE("/accounts/{id}/mute", path)).data;
  }
}

/**
 * How a write marks what it may change: `shown` reads the shown screens' lists now; `later` leaves them as they are
 * until they open again, so that what the reader pressed stays where it is (a post they muted the author of).
 */
export type Marking = "shown" | "later";

/** Puts a relationship the server answered into the cache, and marks what it may change. */
export async function cacheRelationship(
  data: AppData,
  relationship: Relationship,
  marking: Marking = "shown",
): Promise<void> {
  const { queryClient } = data;
  queryClient.setQueryData(relationshipQuery(data, relationship.id).queryKey, { items: [relationship] });
  await markAccountLists(queryClient, relationship.id, marking);
}

/**
 * Marks what a change of a relationship may change: the accounts with their counts and their lists of follows, the
 * timelines and the notifications, the lists of the accounts the viewer blocks and mutes, and the posts of the
 * account. The marks of screens not shown are read when one
 * opens; the shown ones are read now, or with `later` when they open again.
 */
export async function markAccountLists(queryClient: QueryClient, id: string, marking: Marking): Promise<void> {
  const refetchType = marking === "shown" ? "active" : "none";
  const lists = ["/accounts/{id}/followers", "/accounts/{id}/following", "/notifications", "/blocks", "/mutes"];
  await Promise.all([
    queryClient.invalidateQueries({ queryKey: ["get", "/accounts/lookup"] }),
    queryClient.invalidateQueries({ queryKey: ["get", "/accounts/{id}"] }),
    queryClient.invalidateQueries({
      predicate: ({ queryKey }) =>
        typeof queryKey[1] === "string" && (queryKey[1].startsWith("/timelines/") || lists.includes(queryKey[1])),
      refetchType,
    }),
    queryClient.invalidateQueries({
      predicate: ({ queryKey }) =>
        queryKey[1] === "/accounts/{id}/statuses" && JSON.stringify(queryKey[2]).includes(`"${id}"`),
      refetchType,
    }),
  ]);
}

/**
 * The changes that begin or end a block or a mute, which change what the events (ADR-0161 §18) and the voice chat
 * rooms (ADR-0100 §18) tell the viewer.
 */
const hides: ReadonlySet<RelationshipChange> = new Set(["block", "unblock", "mute", "unmute"]);

/**
 * Marks what a block or a mute, made or ended, changes of the events: which ones the viewer sees and lists, and what
 * each tells of its people. The shown ones are read now; a board only as `marking` says, since a post pressed on it
 * stays where it is. The voice chat rooms, which tell the same of theirs, are read as they open again.
 */
async function markGatherings(queryClient: QueryClient, marking: Marking): Promise<void> {
  const isBoard = (path: unknown) => path === "/events/{id}/board";
  await Promise.all([
    queryClient.invalidateQueries({
      predicate: ({ queryKey: [, path] }) =>
        typeof path === "string" && (path === "/events" || path.startsWith("/events/")) && !isBoard(path),
    }),
    queryClient.invalidateQueries({
      predicate: ({ queryKey: [, path] }) => isBoard(path),
      refetchType: marking === "shown" ? "active" : "none",
    }),
    queryClient.invalidateQueries({
      predicate: ({ queryKey: [, path] }) => typeof path === "string" && path.startsWith("/voice/rooms"),
      refetchType: "none",
    }),
  ]);
}

/**
 * Changes the viewer's relationship with the account of `id`, and resolves once the cache holds what the server
 * answered and the shown screens read what it marked (`marking`). It rejects with the server's problem.
 */
export async function changeRelationship(
  data: AppData,
  id: string,
  change: RelationshipChange | TimedMute,
  marking: Marking = "shown",
): Promise<void> {
  const relationship = await send(data, id, change);
  await Promise.all([
    relationship === undefined ? undefined : cacheRelationship(data, relationship, marking),
    typeof change !== "string" || hides.has(change) ? markGatherings(data.queryClient, marking) : undefined,
  ]);
}

/** Changes the viewer's relationship with an account, from a screen (`changeRelationship`). */
export function useChangeRelationship(): (
  id: string,
  change: RelationshipChange | TimedMute,
  marking?: Marking,
) => Promise<void> {
  const data = useAppData();
  return (id, change, marking) => changeRelationship(data, id, change, marking);
}

/** The most characters of the viewer's private note on an account (Unicode code points). */
export const accountNoteLimit = 2000;

/**
 * Writes the viewer's private note on the account of `id`; an empty note removes it. Resolves once the cache holds
 * the relationship the server answered, which carries the note; rejects with the server's problem.
 */
export async function writeAccountNote(data: AppData, id: string, note: string): Promise<void> {
  const path = { params: { path: { id } } };
  const relationship =
    note === ""
      ? (await data.api.DELETE("/accounts/{id}/note", path)).data
      : (await data.api.PUT("/accounts/{id}/note", { ...path, body: { note } })).data;
  if (relationship !== undefined)
    data.queryClient.setQueryData(relationshipQuery(data, relationship.id).queryKey, { items: [relationship] });
}

/** Writes the viewer's private note on an account, from a screen (`writeAccountNote`). */
export function useWriteAccountNote(): (id: string, note: string) => Promise<void> {
  const data = useAppData();
  return (id, note) => writeAccountNote(data, id, note);
}
