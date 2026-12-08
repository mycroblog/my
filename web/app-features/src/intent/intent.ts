// SPDX-License-Identifier: AGPL-3.0-only

// What the intents page (/intent) is handed in its address's query: the Activity Intents of FEP-3b86 that this
// server's WebFinger advertises, a public contract with the remote follow and reply buttons of other servers.
//
// - `follow`: the account to follow, by its URL or ActivityPub id, or its handle (`user@host`, `@user@host` or
//   `acct:user@host`), looked up as the search does (app-data's `useRemoteAccount`).
// - `reply`: the post to reply to, by its URL or ActivityPub id, which the share page takes as its `replyUri`
//   (compose/share.ts).
//
// One intent at most: `follow` over `reply`, in the order WebFinger lists them; a `follow` that names no account
// leaves `reply` to answer. A value that is no string is ignored. No React and no server here.

import { remoteOf } from "@my/app-data";

/** What the intents page was handed: an account to follow, as the lookup takes it, or a post to reply to. */
export type Intent =
  { readonly kind: "follow"; readonly acct: string } | { readonly kind: "reply"; readonly uri: string };

/**
 * The account a `follow` names, as the lookup takes it: a URL as it is, a handle as `user@host` (`acct:` and a leading
 * `@` dropped); undefined for any other value.
 */
export function followOf(object: string): string | undefined {
  return remoteOf(object.trim().replace(/^acct:/iu, ""));
}

/** The intent the page's query (`search`, the route's search params) hands it; undefined for none. */
export function parseIntent(search: Readonly<Record<string, unknown>>): Intent | undefined {
  const { follow, reply } = search;
  const acct = typeof follow === "string" ? followOf(follow) : undefined;
  if (acct !== undefined) return { kind: "follow", acct };
  const uri = typeof reply === "string" ? reply.trim() : "";
  return uri === "" ? undefined : { kind: "reply", uri };
}
