// SPDX-License-Identifier: AGPL-3.0-only

// The names of the keyboard shortcuts of a post and of a timeline, by the action's ID, as the list of shortcuts and
// the settings that change their keys say them; and the headings they stand under.

import { useLocale } from "@my/design-system";
import { stringsIn } from "./locale";
import type { MessageId } from "./messages.gen";

const post = {
  "post.open": "post.open_shortcut",
  "post.reply": "post.reply",
  "post.boost": "post.boost",
  "post.quote": "post.quote",
  "post.favourite": "post.favourite",
  "post.react": "post.react",
  "post.bookmark": "post.bookmark",
  "post.author": "post.author_shortcut",
  "post.warning": "post.warning_shortcut",
  "post.media": "post.media_shortcut",
  "post.more": "post.more_shortcut",
} as const satisfies Record<string, MessageId>;

const timeline = {
  "timeline.next": "column.next",
  "timeline.previous": "column.previous",
} as const satisfies Record<string, MessageId>;

/** A group of shortcuts: its heading, and the name of each action. */
export type ActionNames<Id extends string> = { heading: string; names: Readonly<Record<Id, string>> };

/** The names of the shortcuts of a post and of a timeline, in the reader's language. */
export function usePostActionNames(): {
  post: ActionNames<keyof typeof post>;
  timeline: ActionNames<keyof typeof timeline>;
} {
  const { t } = stringsIn(useLocale().locale);
  const named = <Id extends string>(ids: Readonly<Record<Id, MessageId>>) =>
    Object.fromEntries(Object.entries<MessageId>(ids).map(([id, name]) => [id, t(name)])) as Record<Id, string>;
  return {
    post: { heading: t("post.shortcuts"), names: named(post) },
    timeline: { heading: t("column.shortcuts"), names: named(timeline) },
  };
}
