// SPDX-License-Identifier: AGPL-3.0-only

// A timeline's column: its posts one under another in a feed of @my/design-system, a space apart on the page's one
// surface, with the feed's keys and its scroll of a post the keyboard focuses to the top. Given its `states`, it shows
// through the placeholder slot that the first posts load, that they failed (with Try again), that there are none, or
// that a filter left none, and under the posts that more load or failed to (with a retry); near the end it asks for
// more. It fetches nothing: it takes a timeline in the shape of @my/app-data's (`useHomeTimeline()`), which a
// feature passes on as it is, and each post's action goes to `onAction`. `moveFocus` moves the focus between the posts
// of the column it is in, which the column's shortcuts of the next and the previous post use. The feed keeps the
// reader's place as posts go in above; when they go in, and what the new posts' button says, is the feature's. Pulled
// down at its top on a phone, it reads its newest again (`refresh`), once its first posts are there; while its first
// page is read again behind the posts it shows (`refreshing`), the pull's mark shows at its top, at every width.
// `ListColumn` is the same column of any list (the notifications, a profile's posts), each item drawn by its feature.
// A column that shows draws the entries of the first screen at once and the rest right after, behind what is shown, so
// that a change of screen shows as soon as it can; while the rest is not drawn, it asks for no more. A screen that brings
// back a position it was left at draws them all at once (`useRestoringPosition`).

import {
  Feed,
  FeedItem,
  FeedNotice,
  moveFeedFocus,
  Placeholder,
  TextButton,
  useAction,
  useLocale,
  useRestoringPosition,
  type FeedProps,
  type NewItems,
  type PlaceholderEmpty,
  type PlaceholderShape,
} from "@my/design-system";
import { stringsIn } from "./locale";
import { Post, type PostAction, type PostProps } from "./post";
import type { PostStatus } from "./status";
import { startTransition, useEffect, useState, type ComponentType, type ReactNode } from "react";

/** The shortest an entry stands, in CSS px: the first screen's entries are as many as fill the viewport at that height. */
const shortestEntry = 150;

/** How many entries the first screen of a column shows at most: the viewport's height over the shortest entry, and one. */
const firstScreen = () => Math.ceil(window.innerHeight / shortestEntry) + 1;

/** A timeline as the column reads it: the shape of what @my/app-data's timeline hooks return. */
export type ColumnTimeline = {
  /** The statuses fetched so far, newest first. */
  readonly statuses: readonly PostStatus[];
  /** `pending` until the first page arrives, `error` when it failed, then `success`. */
  readonly status: "pending" | "error" | "success";
  /** The failure of the last fetch, or null. */
  readonly error: Error | null;
  readonly hasNextPage: boolean;
  readonly isFetchingNextPage: boolean;
  /** Whether the fetch of a page after the first failed; `status` is then `error` too, with the pages fetched before. */
  readonly failedNextPage: boolean;
  /** Fetches the next page; nothing while one is being fetched or when there is none. */
  readonly fetchNextPage: () => void;
  /** Fetches the timeline again from its first page, after the first page failed. */
  readonly refetch: () => void;
  /**
   * Reads the timeline's newest again, when the reader pulls the column down at its top on a phone; it resolves once
   * they arrived or failed. Left out, the column cannot be pulled.
   */
  readonly refresh?: (() => Promise<unknown>) | undefined;
  /**
   * Whether the timeline's first page is being read again behind the posts shown, not a next page: the pull's mark
   * shows at the column's top. Left out, the column never says so.
   */
  readonly refreshing?: boolean | undefined;
};

export type ColumnProps = ColumnTimeline & {
  /** The timeline's name, for assistive technology. */
  label: string;
  /** What the reader asked of a post. */
  onAction?: ((action: PostAction) => void) | undefined;
  /** The rest of a post's props, by its status: whether the reader wrote it, its vote in flight. */
  postProps?: ((status: PostStatus) => Omit<PostProps, "status" | "onAction">) | undefined;
  /**
   * What draws each post, given its props: `Post` by default, or a feature's component around it that keeps a state of
   * the post's own (its translation).
   */
  postAs?: ComponentType<PostProps> | undefined;
  /** Hears whether the column's top is in view, when that changes. */
  onTopChange?: ((atTop: boolean) => void) | undefined;
  /** Hears whether the reader is in the column (focus or a selection inside it), when that changes. */
  onReaderChange?: ((inside: boolean) => void) | undefined;
  /** The new posts' button over the column's top, which the feature words; left out while it has nothing to tell. */
  newPosts?: NewItems | undefined;
} & (
    | {
        /**
         * What the column says in each of its states, through the placeholder slot, its skeletons posts': the
         * timeline's empty state, and its filtered sentence while a filter is applied; the posts' words for the rest
         * unless given.
         */
        states: ColumnPostStates;
        empty?: undefined;
      }
    | {
        states?: undefined;
        /**
         * Deprecated: what the column says when the timeline has no posts, a notice the screen drew; a plain line by
         * default. Pass `states` instead; this goes once no screen passes it.
         */
        empty?: ReactNode;
      }
  );

/** A timeline's states: its own empty state and filtered sentence, and the posts' words where it gives none. */
export type ColumnPostStates = Partial<Omit<ColumnStates, "empty">> & Pick<ColumnStates, "empty">;

/**
 * Moves the focus from `from` (a post of a column, or something inside one) to the next post (1) or the previous one
 * (-1), and scrolls that post to the top of the view; returns whether it moved.
 */
export const moveFocus = (from: Element | null, step: 1 | -1, options: { repeat?: boolean } = {}): boolean =>
  moveFeedFocus(from, step, options);

/**
 * The keys of the next and the previous post (timeline.next, timeline.previous), while focus is on a post or inside
 * one; at either end the key goes on to the page. A widget inside a post that takes the same key (a menu's arrows)
 * keeps it. A feed a feature lays out itself (a thread) places them as `FeedKeys`.
 */
function Moves() {
  const { t } = stringsIn(useLocale().locale);
  const groupLabel = t("column.shortcuts");
  useAction("timeline.next", ({ repeat }) => moveFocus(document.activeElement, 1, { repeat }), {
    scope: "focus",
    label: t("column.next"),
    groupLabel,
  });
  useAction("timeline.previous", ({ repeat }) => moveFocus(document.activeElement, -1, { repeat }), {
    scope: "focus",
    label: t("column.previous"),
    groupLabel,
  });
  return null;
}

export { Moves as FeedKeys };

/**
 * What a list's column says in each of its states. The first items' loading, their failure, an empty list and one
 * emptied by a filter take the placeholder slot in the column's place; more items loading or failing to, a line under
 * the items.
 */
export type ColumnStates = {
  /** What loads, for assistive technology, while the first items load ("Loading notifications…"). */
  readonly loading: string;
  /** Under the items, while more of them load. */
  readonly loadingMore: string;
  /** What could not be loaded, when the first items failed; the slot's own Try again follows it. */
  readonly failed: string;
  /** Under the items, when more of them failed to load; Try again follows it. */
  readonly failedMore: string;
  /** The list has no items: its glyph, its one sentence, and its main action where it has one. */
  readonly empty: PlaceholderEmpty;
  /**
   * Set while a filter or a search is applied: the sentence said in place of `empty` when it leaves no item, which
   * says how to see all, with no glyph or action.
   */
  readonly filtered?: string | undefined;
};

/** Deprecated: what a list's column said as lines of its own; pass `ColumnStates` instead. */
export type ListWords = {
  readonly loading: string;
  readonly loadingMore: string;
  readonly failed: string;
  readonly failedMore: string;
  readonly empty: string;
};

/** How a list's column is told what to say: its states, or, deprecated, the words and the notice of old. */
type ListSaying =
  | {
      /** What the column says in each of its states, through the placeholder slot. */
      states: ColumnStates;
      /** The shape of the list's entries, which the skeletons of its loading take. */
      shape: PlaceholderShape;
      words?: undefined;
      empty?: undefined;
    }
  | {
      states?: undefined;
      shape?: undefined;
      /**
       * Deprecated: what the column says while it loads, fails, or has nothing, as lines; the posts' words by default.
       * Pass `states` and `shape` instead; this goes once no screen passes it.
       */
      words?: ListWords | undefined;
      /**
       * Deprecated: what the column says when the list is empty, a notice the screen drew; a plain line of `words` by
       * default. Pass `states` instead; this goes once no screen passes it.
       */
      empty?: ReactNode;
    };

export type ListColumnProps<T> = Omit<ColumnTimeline, "statuses"> & {
  /** The list's name, for assistive technology. */
  label: string;
  /** The items fetched so far, in the list's order. */
  items: readonly T[];
  /** An item's key, unique in the list: what it shows (a post's id). */
  keyOf: (item: T) => string;
  /** An item's entry. */
  children: (item: T) => ReactNode;
} & ListSaying &
  Pick<FeedProps, "onTopChange" | "onReaderChange" | "newItems" | "onEntryClick">;

/**
 * What stands at the end of a list's column, from its state, through the placeholder slot: the first items' loading
 * from the very start of the load, kept as one element until it ends (the slot's delay runs once); their failure,
 * which Try again keeps, busy, while the first page is read again; an empty list, or one a filter emptied; and the line
 * of more items loading or failing to under the items.
 */
function ListEnd({
  states,
  shape,
  count,
  status,
  hasNextPage,
  isFetchingNextPage,
  failedNextPage,
  fetchNextPage,
  refetch,
  refreshing,
}: { states: ColumnStates; shape: PlaceholderShape; count: number } & Omit<
  ColumnTimeline,
  "statuses" | "error" | "refresh"
>) {
  const { t } = stringsIn(useLocale().locale);
  if (status === "pending") return <Placeholder place="column" state="loading" shape={shape} label={states.loading} />;
  if (status === "error" && !failedNextPage)
    return (
      <Placeholder
        place="column"
        state="failed"
        text={states.failed}
        onRetry={refetch}
        // A first page read again after it failed: the failed state stays, its Try again busy.
        retrying={refreshing === true}
      />
    );
  if (isFetchingNextPage) return <FeedNotice>{states.loadingMore}</FeedNotice>;
  if (failedNextPage && hasNextPage)
    return (
      <FeedNotice alert action={<TextButton onPress={fetchNextPage}>{t("column.retry")}</TextButton>}>
        {states.failedMore}
      </FeedNotice>
    );
  if (count > 0) return undefined;
  if (states.filtered !== undefined) return <Placeholder place="column" state="filtered" text={states.filtered} />;
  return <Placeholder place="column" state="empty" {...states.empty} />;
}

/**
 * A list's column: its entries in a feed, as a timeline's column shows its posts, with the same states of loading,
 * failures and an empty list, in the list's own words.
 */
export function ListColumn<T>({
  label,
  items,
  keyOf,
  children,
  status,
  // The column says that a page failed, not why: `error` is kept out of what goes on to the feed.
  error: _error,
  hasNextPage,
  isFetchingNextPage,
  failedNextPage,
  fetchNextPage,
  refetch,
  refresh,
  refreshing,
  states,
  shape,
  words,
  empty,
  ...feed
}: ListColumnProps<T>) {
  const { t } = stringsIn(useLocale().locale);
  // The first screen's entries when the column shows, then all of them from a render of their own behind what is shown;
  // from then on every change draws at once.
  const restoring = useRestoringPosition();
  const [whole, setWhole] = useState(restoring);
  useEffect(() => {
    if (!whole)
      startTransition(() => {
        setWhole(true);
      });
  }, [whole]);
  const drawn = whole ? items : items.slice(0, firstScreen());
  const all = drawn.length === items.length;
  const say = words ?? {
    loading: t("column.loading"),
    loadingMore: t("column.loading_more"),
    failed: t("column.failed"),
    failedMore: t("column.failed_more"),
    empty: t("column.empty"),
  };
  const failedMore = failedNextPage && !isFetchingNextPage;
  const retry = (onPress: () => void) => <TextButton onPress={onPress}>{t("column.retry")}</TextButton>;
  const end =
    states !== undefined ? (
      <ListEnd
        states={states}
        shape={shape}
        count={items.length}
        status={status}
        hasNextPage={hasNextPage}
        isFetchingNextPage={isFetchingNextPage}
        failedNextPage={failedNextPage}
        fetchNextPage={fetchNextPage}
        refetch={refetch}
        refreshing={refreshing}
      />
    ) : status === "pending" ? (
      <FeedNotice>{say.loading}</FeedNotice>
    ) : status === "error" && !failedNextPage ? (
      <FeedNotice alert action={retry(refetch)}>
        {say.failed}
      </FeedNotice>
    ) : isFetchingNextPage ? (
      <FeedNotice>{say.loadingMore}</FeedNotice>
    ) : failedMore && hasNextPage ? (
      <FeedNotice alert action={retry(fetchNextPage)}>
        {say.failedMore}
      </FeedNotice>
    ) : items.length === 0 ? (
      (empty ?? <FeedNotice>{say.empty}</FeedNotice>)
    ) : undefined;
  // After a failure it asks again only when the reader tries again, never by itself.
  const asks = status === "success" && hasNextPage && !failedNextPage && all;
  return (
    <Feed
      label={label}
      count={drawn.length}
      more={status !== "success" || hasNextPage}
      busy={status === "pending" || isFetchingNextPage}
      drawing={!all}
      onNearEnd={asks ? fetchNextPage : undefined}
      onPull={status === "pending" ? undefined : refresh}
      refreshing={refreshing}
      end={end}
      {...feed}
    >
      <Moves />
      {drawn.map((item, i) => {
        const key = keyOf(item);
        return (
          <FeedItem key={key} id={key} position={i + 1}>
            {children(item)}
          </FeedItem>
        );
      })}
    </Feed>
  );
}

export function Column({
  statuses,
  onAction,
  postProps,
  postAs: Shown = Post,
  newPosts,
  states,
  empty,
  ...rest
}: ColumnProps) {
  const { t } = stringsIn(useLocale().locale);
  // Its states in the posts' words but for what the timeline says of its own (its empty state, a filter).
  const saying =
    states === undefined
      ? { empty }
      : {
          states: {
            loading: t("column.loading"),
            loadingMore: t("column.loading_more"),
            failed: t("column.failed"),
            failedMore: t("column.failed_more"),
            ...states,
          },
          shape: "post" as const,
        };
  return (
    <ListColumn {...rest} {...saying} items={statuses} keyOf={(s) => s.id} newItems={newPosts}>
      {(s) => <Shown {...postProps?.(s)} status={s} onAction={onAction} />}
    </ListColumn>
  );
}
