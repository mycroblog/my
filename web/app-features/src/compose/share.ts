// SPDX-License-Identifier: AGPL-3.0-only

// What the share page (/share) is handed in its address's query, as the composer opens with it: a public contract with
// the sites, bookmarklets and apps that link to it, so it reads these names and no others, by Misskey's names where
// they mean the same, and ignores any value that is no string.
//
// - `title`, `text`, `url`: the body, each trimmed and left out when empty: the title (left out when the text already
//   starts with it), the text, and the URL, each on a line of its own.
// - `visibility`: one of this server's visibilities; any other value is ignored.
// - `replyId` / `replyUri`: the post replied to, by its ID on this server or by its URL or ActivityPub id.
// - `quoteId` / `quoteUri`, and Misskey's `renoteId` / `renoteUri`: the post quoted, the same way.
//
// One post is answered at most: a reply over a quote, since a post is one or the other. Of one kind, the first given of
// its names in this order: `replyId`, `replyUri`; `quoteId`, `quoteUri`, `renoteId`, `renoteUri`: an ID names the post
// here without a fetch, as Misskey's share page reads it first. A post that cannot be found makes no other name
// answer in its place. No React and no server here: use-share.ts looks the post up.

import type { Visibility } from "@my/app-data";
import { visibilities, type Fill } from "./model";

/** The post a shared post answers: replied to or quoted, by its ID on this server or by its URL or ActivityPub id. */
export type SharedTo = { readonly kind: "reply" | "quote"; readonly by: "id" | "uri"; readonly value: string };

/** What the share page was handed: the body, the audience if a known one was given, and the post it answers if any. */
export type Shared = {
  readonly text: string;
  readonly visibility?: Visibility | undefined;
  readonly to?: SharedTo | undefined;
};

/** The names each kind of answer is read from, in the order the first given wins. */
const answers: readonly (readonly [SharedTo["kind"], SharedTo["by"], string])[] = [
  ["reply", "id", "replyId"],
  ["reply", "uri", "replyUri"],
  ["quote", "id", "quoteId"],
  ["quote", "uri", "quoteUri"],
  ["quote", "id", "renoteId"],
  ["quote", "uri", "renoteUri"],
];

/** The value of `name`, trimmed; none when it is no string, or empty. */
const read = (search: Readonly<Record<string, unknown>>, name: string): string | undefined => {
  const v = search[name];
  if (typeof v !== "string") return undefined;
  const trimmed = v.trim();
  return trimmed === "" ? undefined : trimmed;
};

/**
 * The body of a shared post: the title, the text and the URL, each on a line of its own and left out when empty, the
 * title left out too when the text already starts with it.
 */
export function sharedText(title: string | undefined, text: string | undefined, url: string | undefined): string {
  const t = title?.trim() ?? "";
  const body = text?.trim() ?? "";
  return [t !== "" && body.startsWith(t) ? "" : t, body, url?.trim() ?? ""].filter((p) => p !== "").join("\n");
}

/** What the share page's query (`search`, the route's search params) hands to the composer. */
export function parseShare(search: Readonly<Record<string, unknown>>): Shared {
  const visibility = read(search, "visibility");
  const known = visibilities.find((v) => v === visibility);
  const found = answers.find(([, , name]) => read(search, name) !== undefined);
  const value = found && read(search, found[2]);
  return {
    text: sharedText(read(search, "title"), read(search, "text"), read(search, "url")),
    ...(known === undefined ? {} : { visibility: known }),
    ...(found === undefined || value === undefined ? {} : { to: { kind: found[0], by: found[1], value } }),
  };
}

/** What the composer is filled with of `shared`. */
export const fillOf = (shared: Shared): Fill => ({ text: shared.text, visibility: shared.visibility });
