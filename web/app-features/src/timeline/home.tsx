// SPDX-License-Identifier: AGPL-3.0-only

// The home timeline (ADR-0025 §2, §4): the column of @my/app-components fed by useHomeTimeline() of @my/app-data, and
// what a route's loader starts reading (ADR-0028 §6). Its new posts follow the policy of new-posts.ts,
// by the reader's `timeline_auto_insert`, held back until their preferences are read. A post's actions are answered as
// on every screen (post-actions.tsx).
//
// Where it has nothing to read, empty or read to its end, it leads on by the ways to start the decider picked (#3992,
// `home-first-run`, doors): under its sentence, the ways the server offers, the one to take first on the accent's fill.
// Find people leads while the server suggests someone, then the local and the federated timelines where it shows them,
// then writing a post; on a one-person server, writing a first post leads, then a search for someone the reader knows.

import { useState } from "react";
import { Column, nameOf } from "@my/app-components";
import {
  homeTimelineQuery,
  loadHomeStart,
  useHomeStart,
  useHomeTimeline,
  useInstance,
  type AppData,
  type HomeStart,
} from "@my/app-data";
import { useLocale, type PlaceholderDoor, type PlaceholderEmpty } from "@my/design-system";
import { stringsIn } from "../locale";
import { useCompose, usePostActions, usePostOwn, usePostPicker, usePostVoting } from "../post-actions";
import { TranslatablePost } from "../post-translation";
import { useNewPostsColumn } from "./new-posts";

type T = ReturnType<typeof stringsIn>["t"];

/**
 * What the route's loader reads: the home timeline's first page, from the cache unless a write marked it stale, and
 * what its ways to start are made of. A failure is left to the column, which shows it with a retry.
 */
export async function loadHomeTimeline(data: AppData): Promise<void> {
  await Promise.all([
    data.queryClient.infiniteQuery({ ...homeTimelineQuery(data), staleTime: Infinity }).catch(() => undefined),
    loadHomeStart(data),
  ]);
}

/** The case of the home timeline with nothing to read: empty for a reader who follows no one or someone, or read. */
type Case = "empty" | "following" | "end";

/**
 * The ways to start of `c`, the one to take first first: Find people while the server suggests someone, the public
 * timelines it shows the reader, writing a post (where the composer opens), and a search for someone known where
 * nothing else leads to people (a one-person server).
 */
function homeStartDoors(
  c: Case,
  start: HomeStart,
  { t, host, compose }: { t: T; host: string; compose: (() => void) | undefined },
): PlaceholderDoor[] {
  const [first, second] = start.suggested.map(nameOf);
  const count = start.suggested.length;
  const find: PlaceholderDoor[] =
    first === undefined
      ? []
      : [
          {
            href: "/people",
            icon: "follow",
            title: t("people.title"),
            hint: t("timeline.home_start_find_hint", { count, first, second: second ?? "", others: count - 2 }),
          },
        ];
  const local: PlaceholderDoor[] = start.local
    ? [
        {
          href: "/local",
          icon: "local",
          title: t("timeline.local"),
          hint: t("timeline.home_start_local_hint", { host }),
        },
      ]
    : [];
  const federated: PlaceholderDoor[] = start.federated
    ? [
        {
          href: "/public",
          icon: "federated",
          title: t("timeline.federated"),
          hint: t("timeline.home_start_federated_hint"),
        },
      ]
    : [];
  // A reader who follows no one, with nothing in their home, has written nothing yet: their own posts are in it.
  const firstPost = c === "empty" && start.alone;
  const write: PlaceholderDoor[] =
    compose === undefined
      ? []
      : [
          firstPost
            ? {
                onPress: compose,
                icon: "compose",
                title: t("timeline.home_start_write_first"),
                hint: t("timeline.home_start_write_first_hint"),
              }
            : {
                onPress: compose,
                icon: "compose",
                title: t("timeline.home_start_write"),
                hint: t("timeline.home_start_write_hint"),
              },
        ];
  const toPeople = [...find, ...local, ...federated];
  const search: PlaceholderDoor[] =
    toPeople.length === 0
      ? [
          {
            href: "/search",
            icon: "search",
            title: t("timeline.home_start_search"),
            hint: t("timeline.home_start_search_hint"),
          },
        ]
      : [];
  return [...toPeople, ...write, ...search];
}

/** The home timeline's column. */
export function HomeTimeline() {
  const { t } = stringsIn(useLocale().locale);
  const onAction = usePostActions();
  const votingOf = usePostVoting();
  const ownOf = usePostOwn();
  const picker = usePostPicker();
  const compose = useCompose();
  const newPosts = useNewPostsColumn("home");
  const instance = useInstance();
  const timeline = useHomeTimeline();
  // Its ways to start are read once nothing more is left to read, and the column waits for them as in its loading, so
  // that nothing arrives under its sentence once it shows. They are decided once, when first known, and hold while the
  // reader stays on Home: a later answer (the viewer read again, the suggestions) never changes them under a press.
  const ended = timeline.status === "success" && !timeline.hasNextPage;
  const live = useHomeStart(ended);
  const [decided, decide] = useState<HomeStart>();
  if (decided === undefined && live !== "pending") decide(live);
  const start = decided ?? (live === "pending" ? undefined : live);
  const empty = timeline.statuses.length === 0;
  const waits = ended && start === undefined;
  const words = {
    t,
    host: instance?.domain ?? "",
    compose:
      compose &&
      (() => {
        compose({ kind: "new" });
      }),
  };
  const stateOf = (c: Case, text: string): PlaceholderEmpty =>
    start === undefined
      ? { icon: "home", text }
      : { icon: "home", text, doors: homeStartDoors(c, start, words), doorsLabel: t("timeline.home_start") };
  const following = start !== undefined && !start.alone;
  return (
    <Column
      label={t("timeline.home")}
      {...timeline}
      {...(waits && empty ? { statuses: [], status: "pending" as const } : {})}
      {...newPosts}
      onAction={onAction}
      postProps={(s) => ({ voting: votingOf(s), own: ownOf(s), picker })}
      postAs={TranslatablePost}
      states={{
        empty: following
          ? stateOf("following", t("timeline.home_following_empty"))
          : stateOf("empty", t("timeline.home_empty")),
        end: start === undefined ? undefined : stateOf("end", t("timeline.home_end")),
      }}
    />
  );
}
