// SPDX-License-Identifier: AGPL-3.0-only
// The reader's own marks on a status (ADR-0028 §7, §18): favourite, boost, bookmark, an emoji reaction, the mute of
// its thread (ADR-0158 §8) and the pin of the reader's own post to their profile, each set or taken back through the
// shadow. Every copy of the status shows the change at once, the server's answer replaces it,
// and a failed write takes it off, each in the fields of the mark's kind alone, and only for the latest write of that
// kind on the status. A user has one favourite or one reaction on a status, so setting one takes back the other, and
// the lists of who reacted to it are read again (reactions.ts). The
// write is a plain request (no outbox yet, #2892): a failure rejects with mykit's ProblemError or NetworkError.
import type { AppData } from "./app-data";
import { useAppData } from "./provider";
import { cachedStatus, changeStatus } from "./shadow";
import type { Status } from "./statuses";

/** A mark to set (`on`) or take back: a reaction names its emoji (a Unicode emoji, or a custom one's shortcode). */
export type StatusMark =
  | { readonly type: "favourite" | "boost" | "bookmark" | "mute" | "pin"; readonly on: boolean }
  | { readonly type: "reaction"; readonly name: string; readonly on: boolean };

/** The fields of a status that a mark changes. */
type Marks = Pick<
  Status,
  | "favourited"
  | "favourites_count"
  | "boosted"
  | "boosts_count"
  | "boost_approval"
  | "bookmarked"
  | "muted"
  | "pinned"
  | "reactions"
>;

/** The marks of a status, one it does not have as false; a boost waiting for its author's approval, when one does. */
const marksOf = (s: Status): Marks => ({
  favourited: s.favourited ?? false,
  favourites_count: s.favourites_count,
  boosted: s.boosted ?? false,
  boosts_count: s.boosts_count,
  ...(s.boost_approval === undefined ? {} : { boost_approval: s.boost_approval }),
  bookmarked: s.bookmarked ?? false,
  muted: s.muted ?? false,
  pinned: s.pinned ?? false,
  reactions: s.reactions,
});

/**
 * The status with the reader's boost set or taken back: counted at once, or waiting for its author's approval where
 * the reader's boosts wait for it (ADR-0155 §7), and no longer waiting once taken back.
 */
function boostMarked(s: Status, on: boolean): Status {
  if (on && s.permissions?.announce === "pending")
    return s.boost_approval === "pending" ? s : { ...s, boost_approval: "pending" };
  if (!on && s.boost_approval !== undefined) {
    const { boost_approval: _, ...rest } = s;
    return rest;
  }
  if ((s.boosted ?? false) === on) return s;
  return { ...s, boosted: on, boosts_count: Math.max(0, s.boosts_count + (on ? 1 : -1)) };
}

/** The reactions without the reader's own: its count one less, and gone at none. */
const withoutMine = (reactions: Status["reactions"]): Status["reactions"] =>
  reactions.flatMap((r) => (r.me !== true ? [r] : r.count > 1 ? [{ ...r, count: r.count - 1, me: false }] : []));

/** The reader's favourite taken back, if they had one. */
const unfavourited = (s: Status): Status =>
  s.favourited === true ? { ...s, favourited: false, favourites_count: Math.max(0, s.favourites_count - 1) } : s;

/** The status as it shows once the server took the mark. */
export function marked(s: Status, mark: StatusMark): Status {
  const step = (n: number) => Math.max(0, n + (mark.on ? 1 : -1));
  switch (mark.type) {
    case "favourite":
      if ((s.favourited ?? false) === mark.on) return s;
      return {
        ...s,
        favourited: mark.on,
        favourites_count: step(s.favourites_count),
        reactions: mark.on ? withoutMine(s.reactions) : s.reactions,
      };
    case "boost":
      return boostMarked(s, mark.on);
    case "bookmark":
      return (s.bookmarked ?? false) === mark.on ? s : { ...s, bookmarked: mark.on };
    case "mute":
      return (s.muted ?? false) === mark.on ? s : { ...s, muted: mark.on };
    case "pin":
      return (s.pinned ?? false) === mark.on ? s : { ...s, pinned: mark.on };
    case "reaction": {
      if (!mark.on) return s.reactions.some((r) => r.me === true) ? { ...s, reactions: withoutMine(s.reactions) } : s;
      if (s.reactions.some((r) => r.name === mark.name && r.me === true)) return s;
      const others = withoutMine(s.reactions);
      const reactions = others.some((r) => r.name === mark.name)
        ? others.map((r) => (r.name === mark.name ? { ...r, count: r.count + 1, me: true } : r))
        : [...others, { name: mark.name, count: 1, me: true }];
      return { ...unfavourited(s), reactions };
    }
  }
}

/** Sends the mark: the request of its type, set or taken back. */
async function send(data: AppData, id: string, mark: StatusMark): Promise<Status | undefined> {
  const params = { params: { path: { id } } };
  switch (mark.type) {
    case "favourite":
      return (
        mark.on
          ? await data.api.POST("/statuses/{id}/favourite", params)
          : await data.api.DELETE("/statuses/{id}/favourite", params)
      ).data;
    case "boost":
      return (
        mark.on
          ? await data.api.POST("/statuses/{id}/boost", params)
          : await data.api.DELETE("/statuses/{id}/boost", params)
      ).data;
    case "bookmark":
      return (
        mark.on
          ? await data.api.POST("/statuses/{id}/bookmark", params)
          : await data.api.DELETE("/statuses/{id}/bookmark", params)
      ).data;
    case "mute":
      return (
        mark.on
          ? await data.api.POST("/statuses/{id}/mute", params)
          : await data.api.DELETE("/statuses/{id}/mute", params)
      ).data;
    case "pin":
      return (
        mark.on
          ? await data.api.POST("/statuses/{id}/pin", params)
          : await data.api.DELETE("/statuses/{id}/pin", params)
      ).data;
    case "reaction":
      return (
        mark.on
          ? await data.api.PUT("/statuses/{id}/reaction", { ...params, body: { emoji: mark.name } })
          : await data.api.DELETE("/statuses/{id}/reaction", params)
      ).data;
  }
}

/**
 * The fields of a status each kind of mark sets: a favourite and a reaction share theirs, since setting one takes back
 * the other.
 */
const fieldsOf = (mark: StatusMark): readonly (keyof Marks)[] => {
  switch (mark.type) {
    case "favourite":
    case "reaction":
      return ["favourited", "favourites_count", "reactions"];
    case "boost":
      return ["boosted", "boosts_count", "boost_approval"];
    case "bookmark":
      return ["bookmarked"];
    case "mute":
      return ["muted"];
    case "pin":
      return ["pinned"];
  }
};

/** The marks of `s` among `fields`. */
const pick = (s: Status, fields: readonly (keyof Marks)[]): Partial<Marks> => {
  const all = marksOf(s);
  return Object.fromEntries(fields.map((f) => [f, all[f]]));
};

/**
 * Sets or takes back the reader's mark on the status with the ID given: every copy shows it at once, then as the
 * server answered; a failure takes it off and rejects. Each write shows only the fields of its kind of mark
 * (fieldsOf), keyed by them, so that marks of other kinds in flight on the same status keep what they show (the
 * server's answer to a favourite carries the boost as it was before a boost sent at the same time), and the answer to
 * an older write of a kind leaves the copies to the latest.
 */
export async function markStatus(data: AppData, id: string, mark: StatusMark): Promise<void> {
  const fields = fieldsOf(mark);
  await changeStatus(data, id, {
    key: fields.join(" "),
    change: (s) => marked(s, mark),
    send: () => send(data, id, mark),
    answered: (answer) => {
      if (answer?.id !== id) return undefined;
      const after = pick(answer, fields);
      return (s) => ({ ...s, ...after });
    },
  });
  // Who reacted changed with the reader's reaction, which a favourite also takes back: the lists are read again.
  if (mark.type === "reaction" || mark.type === "favourite")
    void data.queryClient.invalidateQueries({ predicate: (q) => reactorsOf(q.queryKey, id) });
  // The bookmarks are read again when they next open; one shown now leaves a post taken back at once (useBookmarks),
  // and keeps its place otherwise.
  if (mark.type === "bookmark")
    void data.queryClient.invalidateQueries({ queryKey: ["get", "/bookmarks"], refetchType: "none" });
  // So are the favourites, which a reaction also changes, since it takes back a favourite.
  if (mark.type === "favourite" || mark.type === "reaction")
    void data.queryClient.invalidateQueries({ queryKey: ["get", "/favourites"], refetchType: "none" });
  // A profile's pinned posts are read again, at once where they show.
  if (mark.type === "pin") void data.queryClient.invalidateQueries({ predicate: (q) => pinnedPosts(q.queryKey) });
}

/** Whether `key` is a list of an account's pinned posts (accountStatusesQuery of "pinned"). */
function pinnedPosts(key: readonly unknown[]): boolean {
  return key[1] === "/accounts/{id}/statuses" && key.at(-1) === "pinned";
}

/** Whether `key` is a list of the reactions to the status of `id` (statusReactorsQuery). */
function reactorsOf(key: readonly unknown[], id: string): boolean {
  if (key[1] !== "/statuses/{id}/reactions") return false;
  const init = key[2] as { params?: { path?: { id?: string } } } | undefined;
  return init?.params?.path?.id === id;
}

/** markStatus for the session of the nearest AppDataProvider, and the status a mark acts on as it shows. */
export function useStatusMarks(): {
  readonly mark: (id: string, mark: StatusMark) => Promise<void>;
  readonly cached: (id: string) => Status | undefined;
} {
  const data = useAppData();
  return { mark: (id, mark) => markStatus(data, id, mark), cached: (id) => cachedStatus(data, id) };
}
