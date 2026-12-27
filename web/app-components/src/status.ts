// SPDX-License-Identifier: AGPL-3.0-only

// The data a post is drawn from: the part of the client API's Status (pkg/mykit/ts, `components["schemas"]["Status"]`)
// that the post reads, with the API's own field names and types, so that a Status as the API sends it, or as
// @my/app-data keeps it, is a PostStatus as it is. The package depends on no API client; the shapes are written here.

import type { ContentEmoji } from "./post-content";

/** Who may see a post (the API's Visibility). */
export type PostVisibility = "public" | "local" | "unlisted" | "private" | "direct";

/** An account, as a status embeds it (the API's Account). */
export type PostAccount = {
  id: string;
  /** The username, without the domain; empty for a remote account without a confirmed handle. */
  username: string;
  /** The username for a local account, `username@domain` for a remote one. */
  acct: string;
  domain: string;
  /** The display name; empty when the account has none. */
  display_name: string;
  /** The custom emoji of the display name. */
  emojis: readonly ContentEmoji[];
  /**
   * The avatar's renditions; omitted when there is none. `animated`, the moving ones of an animated avatar, absent for
   * a still one.
   */
  avatar?: { small: { url: string }; animated?: { small: { url: string } } | undefined } | undefined;
  /**
   * True for an account the reader may not see that a field names all the same (an event's organizer): its texts are
   * empty, and it leads to no profile.
   */
  unavailable?: boolean | undefined;
};

/** A hashtag of a status (the API's StatusTag). */
export type PostTag = {
  /** The hashtag as written, without `#`. */
  name: string;
  /** The links of the text that are this hashtag on the server it came from, as the text has them. */
  links?: readonly string[] | undefined;
};

/** An attached media file (the API's MediaAttachment). */
export type PostMedia = {
  id: string;
  type: "image" | "gifv" | "video" | "audio" | "unknown";
  /** The alternative text; absent when there is none. */
  description?: string | undefined;
  url?: string | undefined;
  preview_url?: string | undefined;
  /** Its size and, for a video or a sound, its length in seconds. */
  meta?: { width?: number | undefined; height?: number | undefined; duration?: number | undefined } | undefined;
  /** The blurhash of its picture, drawn in its place while it is sensitive and covered. */
  blurhash?: string | undefined;
};

/** The card of the first link in a status (the API's LinkCard, ADR-0062 §8). */
export type PostCard = {
  url: string;
  /** The link of the post that the card was made from, normalized: a link to it that ends the text is left out. */
  link_url?: string | undefined;
  title: string;
  /** Empty when the page has none. */
  description: string;
  /** The site's name, or the host of `url`. */
  site_name: string;
  language?: string | undefined;
  /** The image through the media proxy, with the size of the original and its own description. */
  image?:
    | { url: string; width: number; height: number; blurhash?: string | undefined; description?: string | undefined }
    | undefined;
  /** The page's author, as their server confirms them. */
  author?: PostAccount | undefined;
};

/** The emoji before a room's name (the API's VoiceRoomIcon): a Unicode emoji, or a custom emoji with its image. */
export type RoomIcon = {
  name: string;
  emoji?: { shortcode: string; url: string; static_url: string } | undefined;
};

/**
 * The voice chat room of the first link in a status's text to a room of this server, as the reader saw it when the
 * status was read (the API's StatusVoiceRoom, ADR-0100 §17); its host, speakers and count only while it is open.
 */
export type PostVoiceRoom = {
  id: string;
  state: "open" | "ended";
  name: string;
  icon?: RoomIcon | undefined;
  host?: PostAccount | undefined;
  /** Up to three of its speakers other than its host, in the order they joined. */
  speakers?: readonly PostAccount[] | undefined;
  /** How many are in it, the host included. */
  participants_count?: number | undefined;
};

/** The reactions to a post with one emoji (the API's StatusReaction). */
export type PostReaction = {
  /** The Unicode emoji, or the name of a custom one. */
  name: string;
  /** The shortcode of a custom emoji; omitted for a Unicode emoji. */
  shortcode?: string | undefined;
  /** The custom emoji with its image; omitted for a Unicode emoji. */
  emoji?: ContentEmoji | undefined;
  count: number;
  /** Whether the reader reacted with it. */
  me?: boolean | undefined;
};

/** A poll of a status (the API's Poll). */
export type PostPoll = {
  id: string;
  /** When it ends, as an ISO 8601 date-time; omitted when it has no end. */
  expires_at?: string | undefined;
  /** Whether it has ended: it takes no votes and shows its results. */
  expired: boolean;
  /** Whether a vote may choose several options. */
  multiple: boolean;
  /** The votes, one per chosen option. */
  votes_count: number;
  /** The accounts that voted; omitted when unknown. */
  voters_count?: number | undefined;
  /** The options in order, each with its votes, omitted while its author hides them until it ends. */
  options: readonly { title: string; votes_count?: number | undefined }[];
  /** Whether the reader voted. */
  voted?: boolean | undefined;
  /** The indexes of the options the reader voted for. */
  own_votes?: readonly number[] | undefined;
};

/** The event a post links to, as its card reads it (the API's StatusEvent); it never tells where it is. */
export type PostEvent = {
  id: string;
  title: string;
  starts_at: string;
  ends_at: string;
  time_zone: string;
  state: "unscheduled" | "scheduled" | "canceled";
  organizer: PostAccount;
};

/** The post or the article a post links to, as its card reads it (the API's StatusLinkedStatus). */
export type PostLinkedStatus = {
  id: string;
  account: PostAccount;
  /** The title of an article; absent for any other post. */
  title?: string | undefined;
  /** The content warning: the excerpt is then empty and the image absent. */
  content_warning?: string | undefined;
  /** The start of the text, or an article's summary, as plain text; empty for none. */
  excerpt: string;
  language?: string | undefined;
  /** Its media are marked sensitive: the image is then absent. */
  sensitive: boolean;
  image?: PostCard["image"];
};

/** The profile a post links to, as its card reads it (the API's Account). */
export type PostLinkedAccount = PostAccount & {
  /** The bio, as the server's sanitized HTML; empty for none. The card shows it as plain text. */
  note: string;
};

/** An account a status mentions (the API's StatusMention). */
export type PostMention = { id: string; username: string; acct: string; url: string };

/** A keyword filter of the reader's that a status matched (the API's FilterResult), as far as its fold names it. */
export type PostFiltered = { filter: { id: string; title: string } };

/** Whether the reader may interact with a status in one way (the API's InteractionPermission). */
type PostPermission = "allowed" | "pending" | "denied";

/** A status (the API's Status), as a post draws it. */
export type PostStatus = {
  id: string;
  account: PostAccount;
  /** The text as the server rendered and sanitized it. */
  content: string;
  /** The content warning; empty when there is none. */
  spoiler_text: string;
  /** The media are sensitive: covered until the reader shows them. */
  sensitive?: boolean | undefined;
  /** The card of its first link; none with media or a quote. */
  card?: PostCard | undefined;
  /** The voice chat room its text links to, for a reader of this server who sees it; drawn in place of `card`. */
  voice_room?: PostVoiceRoom | undefined;
  /** The event of this server its text links to, for a reader who sees it; drawn in place of `card`. */
  event?: PostEvent | undefined;
  /** The post or the article of this server its text links to, for a reader who sees it; drawn in place of `card`. */
  linked_status?: PostLinkedStatus | undefined;
  /** The account whose profile its text links to, not as a mention, for a reader who sees it; drawn in place of `card`. */
  linked_account?: PostLinkedAccount | undefined;
  visibility: PostVisibility;
  /** The BCP 47 tag of the text's language; `und` when it is unknown. */
  language: string;
  in_reply_to_account_id?: string | undefined;
  /** When it was posted, as an ISO 8601 date-time. */
  created_at: string;
  /** When its author last edited it, as an ISO 8601 date-time; none for a post never edited. */
  edited_at?: string | undefined;
  /** The status this one boosts: what the post shows, `account` being who boosted it. */
  boost?: PostStatus | undefined;
  media_attachments: readonly PostMedia[];
  mentions: readonly PostMention[];
  /** The hashtags of the text; absent for a status that does not come from the API. */
  tags?: readonly PostTag[] | undefined;
  /**
   * The reader's keyword filters that it matched where it is shown, which fold it (ADR-0157 §10); a boost carries
   * those of the status it boosts, and a quoted status its own.
   */
  filtered?: readonly PostFiltered[] | undefined;
  /** The custom emoji of the text and the content warning. */
  emojis: readonly ContentEmoji[];
  replies_count: number;
  boosts_count: number;
  favourites_count: number;
  reactions: readonly PostReaction[];
  favourited?: boolean | undefined;
  boosted?: boolean | undefined;
  bookmarked?: boolean | undefined;
  /** Whether it is pinned to its author's profile; given only to its author. */
  pinned?: boolean | undefined;
  /** Whether the reader muted the thread the post is in (ADR-0158 §8); none for a reader without an account. */
  muted?: boolean | undefined;
  /**
   * The approval of this reply, by the author of the post it replies to, while it is not given: given only to the
   * reply's author, whom alone a `pending` reply shows to.
   */
  approval?: "pending" | "rejected" | undefined;
  /** The approval of the reader's boost of it by its author, while it is not given. */
  boost_approval?: "pending" | "rejected" | undefined;
  /**
   * What the reader may do with it, of each kind: at once (`allowed`), once its author approves (`pending`), or not;
   * none for a reader without a session.
   */
  permissions?: { reply: PostPermission; announce: PostPermission; quote: PostPermission } | undefined;
  /** The status it quotes, shown one level deep. */
  quote?: { state: string; quoted_status?: PostStatus | undefined } | undefined;
  /** Its poll, whose options may hold custom emoji of `emojis`. */
  poll?: PostPoll | undefined;
  /** What makes it an article (ADR-0160): its `content` is the article's text, empty in a list. */
  article?: PostArticle | undefined;
  /** The event whose board it is posted on (ADR-0161 §17); none for any other post. */
  event_board?: { event_id: string } | undefined;
};

/** An article's title, summary and cover (the API's StatusArticle); the summary is never a content warning. */
export type PostArticle = {
  /** Empty only for an article from another server that has none. */
  title: string;
  summary: string;
  cover?: PostMedia | undefined;
};

/** A post in the reader's language (the API's StatusTranslation). */
export type PostTranslation = {
  /** The language of the translation. */
  language: string;
  /** The language translated from; `und` when it is not known. */
  source_language: string;
  content: string;
  spoiler_text: string;
  /** The alternative text of the media that has any, in the language of the translation. */
  media_attachments: readonly { id: string; description: string }[];
  /** The titles of the poll's options in order; empty when it has no poll. */
  poll_options?: readonly string[] | undefined;
  provider?: { name: string } | undefined;
};
