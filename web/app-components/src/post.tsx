// SPDX-License-Identifier: AGPL-3.0-only

// A post of a timeline (#2981's anatomy), drawn from a status as the API gives it (status.ts) with the parts of
// @my/design-system and the one content renderer: the context line (who boosted it, or whom it replies to), the author
// header (the avatar, the name with the visibility and the time at the end, and "edited" after the time of an edited
// post, which opens its edit history, over the handle), the text, or a content warning over it (an article: its card,
// or on its page the article in full, its author's line, title and summary, cover and text, ADR-0160), the poll (open to the
// reader's vote, else its results), the media (covered while sensitive; a picture opens the media viewer, which the
// post holds open), or else one card, of the voice chat room, the event, the post or the profile of this server it links to
// (page-cards.tsx) or of its first link, the quoted post as a reduced preview, the emoji reactions, the
// translate line, and the actions (reply, boost with its menu of boost and quote, favourite, react, and more at the
// end, whose menu holds Show thread, which opens the post's own page, but on that page, and edit, delete and redraft
// on one's own post), whose keys
// (post.open, post.reply, post.boost, post.quote, post.favourite, post.react, post.bookmark, post.author, post.warning,
// post.media, post.more) act while focus is inside it. A screen may add a line of its own
// over it (`context`: pinned, or the heading of a thread's replies), lines under the reactions (`details`: a focused
// post's date and counts), and a line after the actions (`after`: a thread's fold), inside its surface. Its author's name leads to their profile and its time to the post's own page (paths.ts), as a click or a tap on its text does
// outside the text's links, wherever the time is its link (not on that page, where `details` says it). It shows its
// extent by a surface only while hovered or focused (Entry), and while a pointer is over it or a touch holds it its
// animated avatar, emoji and GIFs move even when the app moves less. A post that the reader's keyword filters matched
// (`filtered`, ADR-0157 §10) is folded whole under the line that names the filters, which the reader shows; a quoted
// post that they matched is folded alone (post-filter.tsx). A post of an event's board (ADR-0161 §17) has the board's
// glyph in place of the visibility's, no bookmark in its more menu and, as any post whose boost and quote are both
// denied the reader, no boost menu.
// It fetches nothing and keeps no state of the server's: each action is a callback, and what the action changes comes
// back in the next status.

import {
  ActionRow,
  ArticleCard,
  ArticleCover,
  ArticleParts,
  ArticleText,
  ArticleTitle,
  Avatar,
  Byline,
  CaptionLine,
  CaptionName,
  Chip,
  ChipRow,
  CustomEmoji,
  Disclosure,
  Embed,
  EmojiPicker,
  EmojiPickerPopover,
  EmojiPickerSheet,
  Entry,
  IconButton,
  LinkAction,
  LinkCard,
  LivePart,
  MediaGrid,
  MediaViewer,
  MenuButton,
  MenuGroup,
  MenuItem,
  ModalPresence,
  preloadEmojiPicker,
  Stack,
  Stamp,
  TextButton,
  useAction,
  useArticleKind,
  useLocale,
  type ArticleCoverImage,
  type EmojiPickerProps,
  type IconName,
  type MediaItem,
} from "@my/design-system";
import { Component, useId, useState, type ReactNode } from "react";
import { AccountName as Name, handleOf, nameOf, sentenceHandleOf } from "./account";
import { format } from "./format";
import { languageName, stringsIn } from "./locale";
import type { MessageId } from "./messages.gen";
import { PostAccountCard, PostEventCard, PostStatusCard } from "./page-cards";
import { accountPath, statusPath } from "./paths";
import { PollBox, PollChoices, PollFoot, PollResults } from "./poll";
import { EmojiText, excerptHtml, PostContent, type CardPage } from "./post-content";
import { FilterFold } from "./post-filter";
import type {
  PostArticle,
  PostCard,
  PostEvent,
  PostMedia,
  PostReaction,
  PostStatus,
  PostTranslation,
  PostVisibility,
} from "./status";
import { roomCardDrawn, VoiceRoomCard } from "./voice-room";

/** What the reader asked of a post, on the status it shows (a boost's boosted status). */
export type PostAction =
  | {
      type:
        | "reply"
        | "boost"
        | "quote"
        | "favourite"
        | "react"
        | "translate"
        | "original"
        | "copy-link"
        | "open-original"
        | "share"
        | "bookmark"
        | "mute-thread"
        | "pin"
        | "edit"
        | "delete"
        | "redraft"
        | "history";
      id: string;
    }
  | { type: "reaction"; id: string; name: string }
  | { type: "vote"; id: string; poll: string; choices: number[] };

/** A submenu shown in the place of a post's more menu: its head's title, its items, and what puts the menu back. */
export type PostSubmenu = { title: string; items: ReactNode; onBack: () => void };

export type PostProps = {
  /** The status, as the API gives it; a boost shows the status it boosts. */
  status: PostStatus;
  /** The reader wrote it: its more menu edits and deletes instead of acting on its author. */
  own?: boolean | undefined;
  /** The post in the reader's language, shown in place of its text while given. */
  translation?: PostTranslation | undefined;
  /** The post may be translated into the reader's language: it offers to. */
  translatable?: boolean | undefined;
  /**
   * Its translation is on its way: true, or the share (0 to 1) of the model the browser's translator is downloading
   * before it translates.
   */
  translating?: boolean | number | undefined;
  /** Why the last translation asked for failed, and where asking again goes, when it may succeed. */
  translationFailure?: TranslationFailure | undefined;
  /** What the reader asked of it. */
  onAction?: ((action: PostAction) => void) | undefined;
  /**
   * A reader without an account: the actions that need one (reply, boost, quote, favourite, react, bookmark) lead to
   * the sign-in with the post they were pressed on, in place of `onAction`; the others (translating, the post's link,
   * sharing) stay `onAction`'s. The actions show as for anyone, but those on the author (`authorMenu`), which the
   * screen gives no visitor.
   */
  signIn?: ((status: PostStatus) => void) | undefined;
  /** A line of the screen's own over the post, inside it (that it is pinned): a `CaptionLine`. */
  context?: ReactNode;
  /** The screen's own lines under the body, before the actions (a focused post's date and counts). */
  details?: ReactNode;
  /**
   * The visibility and the time at the end of the author's line, the time a link to the post's own page, as its text
   * is; false where `details` says them in full (on that page), and there neither leads to it.
   */
  stamp?: boolean | undefined;
  /** The screen's own line after the actions, inside it (a fold of the posts that follow it in a thread). */
  after?: ReactNode;
  /** The choices of the reader's vote in its poll while the vote is in flight. */
  voting?: readonly number[] | undefined;
  /** The emoji picker the react action opens; without one, react is `onAction`'s. */
  picker?: PostPicker | undefined;
  /**
   * Where the reader's own posts are told apart (a conversation of direct messages): what says it is theirs ("You"),
   * in the handle's place.
   */
  self?: string | undefined;
  /** How its link card shows (the reader's preference): the image above the text, or a square beside it. */
  cardSize?: "large" | "small" | undefined;
  /**
   * An article in full, on its page: its text, under its author's line, its title and summary, and its cover; without
   * it, an article shows as its card.
   */
  reading?: ReactNode;
  /**
   * Its line of whom it replies to; false where the screen shows that already (a reply under the article it answers,
   * on the article's page, and a post of a conversation of direct messages).
   */
  replyingTo?: boolean | undefined;
  /**
   * The groups of the more menu that act on another's post's author and its server (`MenuGroup`s), after the post's
   * own; the screen's, which answers them.
   */
  authorMenu?: ReactNode;
  /**
   * A submenu of `authorMenu`'s, shown in the more menu's place while given (how long to mute the author): its head's
   * title, its items, and `onBack`, what puts the menu back, which back and the menu's closing call.
   */
  authorSub?: PostSubmenu | undefined;
  /**
   * What it holds back is shown at first: the post that its filters fold and its content warning open, and its
   * sensitive media, its card's image and a sensitive article's cover and text uncovered; folded and covered by
   * default. The reader hides each again.
   */
  defaultShown?: boolean | undefined;
  /**
   * The media viewer is open at first, at the picture of this index among its pictures (images, GIFs and videos);
   * closed by default.
   */
  defaultViewing?: number | undefined;
  /** Its more menu is open at first, before any press; closed by default. */
  defaultMenuOpen?: boolean | undefined;
  /**
   * It is shown as a moderator reviews it (a post a report points at): its text, its media and its translation, with
   * none of its reactions and actions, which act as the reader would and not as the review does.
   */
  review?: boolean | undefined;
};

/**
 * The emoji picker as the app gives it: the emoji (the reader's frequent ones, the server's, Unicode's), their search,
 * the strings, and where it opens, which the app decides by the viewport: a sheet on a phone, titled with `title` and
 * closed by `closeLabel`'s button, else a popover beside the react button.
 */
export type PostPicker = Omit<EmojiPickerProps, "onSelect" | "current" | "fill" | "defaultQuery" | "autoFocus"> & {
  sheet: boolean;
  title: string;
  closeLabel: string;
  /** Asked for when the react button is hovered, focused or pressed: the emoji are loaded before the picker opens. */
  preload?: (() => void) | undefined;
  /** Told when the picker opens. */
  onOpen?: (() => void) | undefined;
  /** The picker is open at first, before any press, and `onOpen` is not told of it; closed by default. */
  defaultOpen?: boolean | undefined;
};

/**
 * Why a translation failed: over the reader's or the server's monthly limit, a visibility the server's provider may
 * not receive, a language it does not translate, the provider down, or the browser's translator unable to.
 */
export type TranslationFailure = {
  reason: "limit" | "visibility" | "language" | "failed" | "browser";
  /**
   * Where another press goes, when it may succeed: to the browser's translator after the server refused
   * (`browser`), or to the server again, whose provider may answer (`server`); false when nothing may.
   */
  retry: "browser" | "server" | false;
};

const failures: Record<TranslationFailure["reason"], MessageId> = {
  limit: "post.translation_limit",
  visibility: "post.translation_visibility",
  language: "post.translation_language",
  failed: "post.translation_failed",
  browser: "post.translation_browser",
};

type T = ReturnType<typeof stringsIn>["t"];

// Each visibility's glyph, and the name it says for assistive technology.
const visibilities: Record<PostVisibility, { icon: IconName; label: MessageId }> = {
  public: { icon: "public", label: "post.visibility.public" },
  local: { icon: "local", label: "post.visibility.local" },
  unlisted: { icon: "unlisted", label: "post.visibility.unlisted" },
  private: { icon: "followers", label: "post.visibility.private" },
  direct: { icon: "direct", label: "post.visibility.direct" },
};

/** What a post for neighbors is called, as the glyph of its visibility says it. */
export function useNeighborsName(): string {
  return stringsIn(useLocale().locale).t("post.visibility.local");
}

/** Whether `status` is a post of an event's board, which never leaves it. */
const isBoardPost = (status: PostStatus) => status.event_board !== undefined;

/** Who reads a post, as its glyph says it: the board's for a post of an event's board, else its visibility's. */
export const audienceOf = (status: PostStatus): { icon: IconName; label: MessageId } =>
  isBoardPost(status) ? { icon: "board", label: "post.board" } : visibilities[status.visibility];

/** Whether the reader may neither boost nor quote `status`: a post of a board, or one whose author denies both. */
const unboosted = (status: PostStatus) =>
  isBoardPost(status) || (status.permissions?.announce === "denied" && status.permissions.quote === "denied");

/** A language tag that is known, for a lang attribute. */
const known = (tag: string) => (tag === "und" || tag === "" ? undefined : tag);

/** The context line: who boosted it, or whom it replies to; none for a post that is neither. */
function Context({
  status,
  shown,
  t,
  lang,
  replyingTo,
}: {
  status: PostStatus;
  shown: PostStatus;
  t: T;
  lang: string;
  replyingTo: boolean;
}) {
  if (status.boost !== undefined)
    return (
      <CaptionLine icon="boost" lang={lang} oneLine>
        {format(t, "post.boosted_by", {
          name: (
            <CaptionName>
              <Name account={status.account} />
            </CaptionName>
          ),
        })}
      </CaptionLine>
    );
  const to = shown.in_reply_to_account_id;
  if (to === undefined || !replyingTo) return null;
  const who = to === shown.account.id ? shown.account : shown.mentions.find((m) => m.id === to);
  if (who === undefined) return null;
  return (
    <CaptionLine icon="reply" lang={lang}>
      {format(t, "post.replying_to", { handle: <bdi dir="ltr">{sentenceHandleOf(who)}</bdi> })}
    </CaptionLine>
  );
}

/**
 * The media: each one's preview rendition (a video's or a sound's poster), the file itself, its kind and its length,
 * with its description (translated, while the post is) as its text. An image without either rendition is left out.
 */
function mediaItems(media: readonly PostMedia[], translation: PostTranslation | undefined): MediaItem[] {
  return media.flatMap((m) => {
    const src = m.preview_url ?? (m.type === "image" ? m.url : undefined);
    if (src === undefined && m.type === "image") return [];
    const alt = translation?.media_attachments.find((a) => a.id === m.id)?.description ?? m.description ?? "";
    return [
      {
        id: m.id,
        src: src ?? "",
        alt,
        kind: m.type,
        href: m.url,
        duration: m.meta?.duration,
        width: m.meta?.width,
        height: m.meta?.height,
        blurhash: m.blurhash,
      },
    ];
  });
}

const isPicture = (m: MediaItem) => m.kind === "image" || m.kind === "gifv" || m.kind === "video";

/**
 * A part of a post that may fail on its own: an error while it draws leaves nothing in its place, and `onFail` hears of
 * it.
 */
class Contained extends Component<{ children: ReactNode; onFail?: (() => void) | undefined }, { failed: boolean }> {
  override state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  override componentDidCatch() {
    this.props.onFail?.();
  }
  override render() {
    return this.state.failed ? null : this.props.children;
  }
}

/** Whether a post has room for a card: it has no media, poll or quote (ADR-0062 §1, ADR-0100 §17). */
const bare = (status: PostStatus) =>
  status.media_attachments.length === 0 && status.poll === undefined && status.quote?.quoted_status === undefined;

/**
 * The page of this server a post draws the card of, in place of its link card: the room, the event, the post or the
 * profile its text links to (ADR-0062 §21, ADR-0100 §17), of which the server gives one at most.
 */
function drawnPage(status: PostStatus): CardPage | undefined {
  if (!bare(status)) return undefined;
  const { voice_room: room, event, linked_status: linked, linked_account: account } = status;
  if (room !== undefined && roomCardDrawn(room)) return { kind: "room", id: room.id };
  if (event !== undefined) return { kind: "event", id: event.id };
  if (linked !== undefined) return { kind: "status", id: linked.id };
  if (account !== undefined) return { kind: "account", id: account.id, acct: account.acct, domain: account.domain };
  return undefined;
}

/** The link card a post draws: its card, when it has room for one and draws no page of this server. */
const drawnCard = (status: PostStatus) => (bare(status) && drawnPage(status) === undefined ? status.card : undefined);

/**
 * A link card as a post shows it (ADR-0062 §8), its author on an inline avatar: the one drawing of the API's card, for a
 * post and for where the staff look at a card alone.
 */
export function PostLinkCard({
  card,
  size = "large",
  sensitive = false,
  defaultShown = false,
}: {
  card: PostCard;
  size?: "large" | "small" | undefined;
  sensitive?: boolean | undefined;
  defaultShown?: boolean | undefined;
}) {
  const author = card.author;
  const image = card.image;
  return (
    <LinkCard
      href={card.url}
      title={card.title}
      description={card.description}
      site={card.site_name}
      size={size}
      sensitive={sensitive}
      defaultShown={defaultShown}
      lang={card.language}
      image={
        image === undefined
          ? undefined
          : {
              src: image.url,
              width: image.width,
              height: image.height,
              alt: image.description,
              blurhash: image.blurhash,
            }
      }
      author={
        author === undefined
          ? undefined
          : {
              name: nameOf(author),
              shown: (
                <>
                  <Avatar name={nameOf(author)} src={author.avatar?.small.url} size="inline" decorative />
                  <bdi>
                    <Name account={author} />
                  </bdi>
                </>
              ),
            }
      }
    />
  );
}

/** The card of an event a post links to, over or not by the moment the post is drawn. */
function EventCard({ event, kind }: { event: PostEvent; kind: string }) {
  const [now] = useState(() => Date.now());
  return <PostEventCard event={event} now={now} kind={kind} />;
}

/**
 * The one card of a post without media, a poll or a quote: that of the page of this server it links to, else its link
 * card (ADR-0062 §1, §21). A card that fails to draw (a page's data the card cannot take) leaves the post without it,
 * never breaks the post (§8).
 */
function Card({ status, size, defaultShown }: { status: PostStatus; size: "large" | "small"; defaultShown: boolean }) {
  const { t } = stringsIn(useLocale().locale);
  const articleKind = useArticleKind();
  const sensitive = status.sensitive ?? false;
  const { voice_room: room, event, linked_status: linked, linked_account: account } = status;
  const kind = drawnPage(status)?.kind;
  if (kind === "room" && room !== undefined) return <VoiceRoomCard room={room} />;
  if (kind === "event" && event !== undefined) return <EventCard event={event} kind={t("page_card.event")} />;
  if (kind === "status" && linked !== undefined)
    return (
      <PostStatusCard
        status={linked}
        kind={linked.title === undefined ? t("page_card.post") : articleKind}
        withheld={t("page_card.sensitive_media")}
        size={size}
        sensitive={sensitive}
        defaultShown={defaultShown}
      />
    );
  if (kind === "account" && account !== undefined)
    return <PostAccountCard account={account} kind={t("page_card.profile")} />;
  const card = drawnCard(status);
  if (card === undefined) return null;
  return <PostLinkCard card={card} size={size} sensitive={sensitive} defaultShown={defaultShown} />;
}

/** An article's cover as the design system draws it; none without a cover or its size. */
function coverOf(article: PostArticle): ArticleCoverImage | undefined {
  const cover = article.cover;
  const src = cover?.url ?? cover?.preview_url;
  const width = cover?.meta?.width;
  const height = cover?.meta?.height;
  if (cover === undefined || src === undefined || width === undefined || height === undefined) return undefined;
  return { src, width, height, alt: cover.description, blurhash: cover.blurhash };
}

/**
 * The quoted post, one level deep: its author on one line, its text, and its images as small previews. Its time is
 * the link to its screen (an article's, for an article), which reaches over the whole quote; the links of its text
 * stand over that one and keep their own targets.
 */
function Quote({ status }: { status: PostStatus }) {
  const name = useId();
  return (
    <Embed lang={known(status.language)}>
      <Byline
        compact
        avatar={
          <Avatar name={nameOf(status.account)} src={status.account.avatar?.small.url} size="inline" decorative />
        }
        name={<Name account={status.account} />}
        nameId={name}
        handle={handleOf(status.account)}
        end={<Stamp date={status.created_at} href={statusPath(status)} reach />}
      />
      <PostContent
        html={excerptHtml(status)}
        emojis={status.emojis}
        mentions={status.mentions}
        tags={status.tags}
        reached
        lang={known(status.language)}
      />
      <MediaGrid
        items={mediaItems(status.media_attachments, undefined)}
        size="preview"
        sensitive={status.sensitive ?? false}
      />
    </Embed>
  );
}

/** The quoted post, folded alone under the line of the filters it matched, when it matched any. */
function QuoteFold({ status, defaultShown }: { status: PostStatus; defaultShown: boolean }) {
  const [shown, setShown] = useState(defaultShown);
  const filtered = status.filtered ?? [];
  if (filtered.length === 0) return <Quote status={status} />;
  return (
    <FilterFold filtered={filtered} shown={shown} onShownChange={setShown}>
      <Quote status={status} />
    </FilterFold>
  );
}

/** How long until `end` as the platform says it in `lang`, narrow, in whole units: "in 2d", "2日後". */
function timeUntil(end: Date, now: Date, lang: string): string {
  const minutes = Math.max(1, Math.floor((end.getTime() - now.getTime()) / 60_000));
  const rtf = new Intl.RelativeTimeFormat(lang, { numeric: "always", style: "narrow" });
  if (minutes < 60) return rtf.format(minutes, "minute");
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return rtf.format(hours, "hour");
  return rtf.format(Math.floor(hours / 24), "day");
}

/**
 * The poll (FR-112): open to the reader, its options to choose and Vote; voted, ended or the reader's own, its results,
 * each option's share unless its author hides them until it ends. Its line says who voted and when it ends.
 */
function Poll({
  status,
  translation,
  own,
  voting,
  t,
  lang,
  act,
}: {
  status: PostStatus;
  translation: PostTranslation | undefined;
  own: boolean;
  voting: readonly number[] | undefined;
  t: T;
  lang: string;
  act: Act;
}) {
  const [chosen, setChosen] = useState<number[]>([]);
  const poll = status.poll;
  if (poll === undefined) return null;
  const title = (i: number, text: string) => (
    <EmojiText text={translation?.poll_options?.[i] ?? text} emojis={status.emojis} />
  );
  const answered = poll.expired || (poll.voted ?? false) || own;
  const people =
    poll.voters_count === undefined
      ? t("post.poll_votes", { count: poll.votes_count })
      : t("post.poll_voters", { count: poll.voters_count });
  const hidden = poll.options.some((o) => o.votes_count === undefined);
  const when = poll.expired
    ? t("post.poll_ended")
    : poll.expires_at === undefined
      ? undefined
      : t("post.poll_ends", { time: timeUntil(new Date(poll.expires_at), new Date(), lang) });
  const line = (parts: (string | undefined)[]) => parts.filter((p) => p !== undefined);
  if (!answered) {
    const picked = voting ?? chosen;
    return (
      <PollBox label={t("post.poll")}>
        <PollChoices
          label={t("post.poll_options")}
          multiple={poll.multiple}
          items={poll.options.map((o, i) => ({ key: String(i), label: title(i, o.title) }))}
          chosen={picked}
          onChange={setChosen}
          disabled={voting !== undefined}
        />
        <PollFoot
          vote={{
            label: t("post.poll_vote"),
            disabled: picked.length === 0,
            busy: voting !== undefined,
            onPress: () => {
              act({ type: "vote", id: status.id, poll: poll.id, choices: chosen });
            },
          }}
          parts={line([poll.multiple ? t("post.poll_several") : undefined, people, when])}
        />
      </PollBox>
    );
  }
  const total = poll.multiple ? (poll.voters_count ?? poll.votes_count) : poll.votes_count;
  const percent = new Intl.NumberFormat(lang, { style: "percent", maximumFractionDigits: 0 });
  const most = Math.max(...poll.options.map((o) => o.votes_count ?? 0));
  const mine = poll.own_votes ?? [];
  return (
    <PollBox label={t("post.poll")}>
      <PollResults
        multiple={poll.multiple}
        mineLabel={t("post.poll_mine")}
        items={poll.options.map((o, i) => {
          const value = o.votes_count === undefined ? undefined : total === 0 ? 0 : o.votes_count / total;
          return {
            key: String(i),
            label: title(i, o.title),
            share: value === undefined ? undefined : { value, text: percent.format(value) },
            mine: mine.includes(i),
            leading: poll.expired && most > 0 && o.votes_count === most,
          };
        })}
      />
      <PollFoot parts={line([hidden ? t("post.poll_hidden") : undefined, people, when])} />
    </PollBox>
  );
}

/** A reaction's emoji: a custom one as its image, a Unicode one as text. */
const glyphOf = (r: PostReaction) =>
  r.emoji === undefined ? (
    r.name
  ) : (
    <CustomEmoji shortcode={r.emoji.shortcode} url={r.emoji.url} staticUrl={r.emoji.static_url} />
  );

/** The emoji reactions (FR-116): a chip per emoji with its count, the reader's own knocked out. */
function Reactions({ status, t, lang, act }: { status: PostStatus; t: T; lang: string; act: Act }) {
  if (status.reactions.length === 0) return null;
  return (
    <ChipRow label={t("post.reactions")} lang={lang}>
      {status.reactions.map((r) => {
        const emoji = r.emoji === undefined ? r.name : `:${r.emoji.shortcode}:`;
        const mine = r.me ?? false;
        return (
          <Chip
            key={r.name}
            glyph={glyphOf(r)}
            count={r.count}
            pressed={mine}
            label={t(mine ? "post.reaction_mine" : "post.reaction", { emoji, count: r.count })}
            onPress={() => {
              act({ type: "reaction", id: status.id, name: r.name });
            }}
          />
        );
      })}
    </ChipRow>
  );
}

/**
 * The translate line, in one place under the text whatever its state, which assistive technology hears change: the
 * translation's note and Show original; else the translation on its way, a spinner in the glyph's place (with the
 * browser's model downloading, how much has come, which assistive technology hears by quarters); else why it failed,
 * in the text's color, with Try again when the server may answer next time, or Translate in this browser when the
 * browser takes over; else Translate, while the post may be translated; else nothing.
 */
function TranslateLine({
  translation,
  translatable,
  translating,
  failure,
  t,
  lang,
  on,
}: {
  translation: PostTranslation | undefined;
  translatable: boolean;
  translating: boolean | number;
  failure: TranslationFailure | undefined;
  t: T;
  lang: string;
  on: (type: "translate" | "original") => () => void;
}) {
  const line = () => {
    if (translation !== undefined)
      return (
        <CaptionLine
          icon="translate"
          lang={lang}
          action={<TextButton onPress={on("original")}>{t("post.original")}</TextButton>}
        >
          {holdEnd(translatedNote(translation, t, lang), lang)}
        </CaptionLine>
      );
    if (translating !== false) {
      if (typeof translating !== "number")
        return (
          <CaptionLine icon="translate" lang={lang} busy>
            {t("post.translating")}
          </CaptionLine>
        );
      const percent = new Intl.NumberFormat(lang, { style: "percent", maximumFractionDigits: 0 });
      // Assistive technology hears the download start, then each quarter, never each percent.
      const step = Math.floor(Math.min(1, Math.max(0, translating)) * 4) / 4;
      return (
        <CaptionLine
          icon="translate"
          lang={lang}
          busy
          spoken={t("post.translation_downloading", { percent: percent.format(step) })}
        >
          {t("post.translation_downloading", { percent: percent.format(translating) })}
        </CaptionLine>
      );
    }
    if (failure !== undefined) {
      const reason = t(failures[failure.reason]);
      // Over the limit with nothing else to try, the reader learns when they may again.
      const text =
        failure.reason === "limit" && failure.retry === false
          ? `${reason} ${t("post.translation_next_month")}`
          : reason;
      return (
        <CaptionLine
          icon="error"
          lang={lang}
          alert
          action={
            failure.retry === false ? undefined : (
              <TextButton onPress={on("translate")}>
                {t(failure.retry === "browser" ? "post.translation_in_browser" : "post.translation_retry")}
              </TextButton>
            )
          }
        >
          {failure.retry === false ? text : holdEnd(text, lang)}
        </CaptionLine>
      );
    }
    if (translatable)
      return (
        <CaptionLine
          icon="translate"
          lang={lang}
          action={<TextButton onPress={on("translate")}>{t("post.translate")}</TextButton>}
        />
      );
    return null;
  };
  return <LivePart>{line()}</LivePart>;
}

/**
 * A caption's text with its last word unbroken (word joiners between its characters), so that the middle dot held to
 * it before an action never takes part of a word to the next line ("翻訳 ·", not "翻 / 訳 ·").
 */
function holdEnd(text: ReactNode, lang: string): ReactNode {
  if (Array.isArray(text)) {
    const pieces: ReactNode[] = [...(text as ReactNode[])];
    pieces[pieces.length - 1] = holdEnd(pieces.at(-1), lang);
    return pieces;
  }
  if (typeof text !== "string") return text;
  const words = [...new Intl.Segmenter(lang, { granularity: "word" }).segment(text)];
  const last = words.findLastIndex((w) => w.isWordLike === true);
  if (last < 0) return text;
  const start = words[last]?.index ?? 0;
  const characters = new Intl.Segmenter(lang, { granularity: "grapheme" }).segment(text.slice(start));
  return text.slice(0, start) + Array.from(characters, (c) => c.segment).join("⁠");
}

/** The note of a translation: the language it was written in and the provider, as far as they are known. */
function translatedNote(translation: PostTranslation, t: T, lang: string): ReactNode {
  const source = known(translation.source_language);
  const name = source === undefined ? undefined : languageName(source, lang);
  // A provider's name is a proper name, and a language's is the platform's: both isolated, in their own direction.
  const language = name === undefined ? undefined : <bdi>{name}</bdi>;
  // The provider's name never breaks inside, and keeps the word before it ("by LibreTranslate").
  const provider =
    translation.provider === undefined ? undefined : <bdi>{translation.provider.name.replaceAll(" ", " ")}</bdi>;
  if (language !== undefined && provider !== undefined)
    return format(t, "post.translated_from_by", { language, provider }, ["provider"]);
  if (provider !== undefined) return format(t, "post.translated_by", { provider }, ["provider"]);
  if (language !== undefined) return format(t, "post.translated_from", { language });
  return t("post.translated");
}

type Act = (action: PostAction) => void;

/** The actions that need an account, which a reader without one is led to sign in for. */
const needsAccount: ReadonlySet<PostAction["type"]> = new Set([
  "reply",
  "boost",
  "quote",
  "favourite",
  "react",
  "reaction",
  "bookmark",
  "mute-thread",
  "pin",
  "edit",
  "delete",
  "redraft",
  "vote",
]);

/**
 * The more menu: what reaches the post (its link, its original page when it came from another server, sharing it),
 * the bookmark (none on a post of a board), Show thread, which opens the post's own page (`page`, none on that page),
 * and the thread's mute, then for one's own edit (none with a poll) and its pin
 * to the profile or the pin's taking back (none on a direct post, which cannot be pinned), and apart and last delete
 * and delete-and-redraft, which ask first; an article is never redrafted, since the composer writes posts.
 */
function MoreItems({
  status,
  own,
  page,
  t,
  act,
}: {
  status: PostStatus;
  own: boolean;
  page: string | undefined;
  t: T;
  act: Act;
}) {
  const item = (type: Exclude<PostAction["type"], "reaction" | "vote">, icon: IconName, label: string, on = false) => (
    <MenuItem
      id={type}
      icon={icon}
      on={on}
      onAction={() => {
        act({ type, id: status.id });
      }}
    >
      {label}
    </MenuItem>
  );
  const bookmarked = status.bookmarked ?? false;
  const muted = status.muted;
  const edits = status.poll === undefined;
  const pins = status.visibility !== "direct";
  return (
    <>
      <MenuGroup>
        {item("copy-link", "link", t("post.copy_link"))}
        {status.account.acct.includes("@") && item("open-original", "open", t("post.open_original"))}
        {item("share", "share", t("post.share"))}
      </MenuGroup>
      <MenuGroup>
        {!isBoardPost(status) &&
          item("bookmark", "bookmark", t(bookmarked ? "post.unbookmark" : "post.bookmark"), bookmarked)}
        {page !== undefined && (
          <MenuItem id="show-thread" icon="thread" href={page}>
            {t("post.show_thread")}
          </MenuItem>
        )}
        {/* Only a reader with an account is told whether the thread is muted, and mutes it. */}
        {muted !== undefined &&
          item("mute-thread", "mute", t(muted ? "post.unmute_thread" : "post.mute_thread"), muted)}
      </MenuGroup>
      {own && (
        <>
          {/* The server edits no post with a poll: its votes belong to the poll as posted. */}
          {(edits || pins) && (
            <MenuGroup>
              {edits && item("edit", "edit", t("post.edit"))}
              {pins && item("pin", "pin", t(status.pinned === true ? "post.unpin" : "post.pin"))}
            </MenuGroup>
          )}
          <MenuGroup>
            {status.article === undefined && item("redraft", "redraft", t("post.redraft"))}
            {item("delete", "delete", t("post.delete"))}
          </MenuGroup>
        </>
      )}
    </>
  );
}

/**
 * The key the picker tells the reader's own reaction by: a Unicode emoji without its skin tone, or a custom one's
 * `:shortcode:`.
 */
const keyOf = (r: PostReaction) =>
  r.shortcode === undefined ? r.name.replace(/[\u{1F3FB}-\u{1F3FF}]/gu, "") : `:${r.shortcode}:`;

/** How a key of the focused post is declared. */
type Keyed = { scope: "focus"; label: string; groupLabel: string };

/** An action a held key runs once, on its first press: one that answers a post, or turns something on and off. */
const once =
  (run: () => unknown) =>
  ({ repeat }: { repeat: boolean }) =>
    repeat ? undefined : run();

/**
 * The react action: with a picker, it opens it (a popover beside the button, or a sheet on a phone, as the app says),
 * the reader's own reaction knocked out in it; picking an emoji reacts with it (moving the reader's reaction there, or
 * taking it back if it was theirs) and closes it. Without one, it asks the screen.
 */
function ReactAction({
  status,
  t,
  act,
  picker,
  keyed,
}: {
  status: PostStatus;
  t: T;
  act: Act;
  picker: PostPicker | undefined;
  /** How the key of the action is declared, for the label it is listed by. */
  keyed: (label: string) => Keyed;
}) {
  const [open, setOpen] = useState(picker?.defaultOpen ?? false);
  // The key does what a press of the button does: it opens the picker, or asks the screen.
  const keys = useAction(
    "post.react",
    once(() => {
      if (picker === undefined) act({ type: "react", id: status.id });
      else {
        picker.preload?.();
        picker.onOpen?.();
        setOpen(true);
      }
    }),
    keyed(t("post.react")),
  );
  if (picker === undefined)
    return (
      <IconButton
        icon="react"
        label={t("post.react")}
        onPress={() => {
          act({ type: "react", id: status.id });
        }}
        {...keys}
      />
    );
  const { sheet, title, closeLabel, preload, onOpen, defaultOpen: _, ...rest } = picker;
  const show = (shown: boolean) => {
    if (shown) onOpen?.();
    setOpen(shown);
  };
  const mine = status.reactions.find((r) => r.me === true);
  // A post takes one reaction, so a pick closes the picker even with Shift held (ADR-0051 §6).
  const content = (
    <EmojiPicker
      {...rest}
      fill={sheet}
      autoFocus
      current={mine === undefined ? undefined : keyOf(mine)}
      onSelect={(emoji, text) => {
        act({ type: "reaction", id: status.id, name: "image" in emoji ? emoji.key.slice(1, -1) : text });
        setOpen(false);
      }}
    />
  );
  // The picker's code and its emoji are fetched as the reader reaches for the button, before it opens.
  const warm = () => {
    preloadEmojiPicker();
    preload?.();
  };
  const button = (
    <IconButton
      icon="react"
      label={t("post.react")}
      onHoverStart={warm}
      onFocus={warm}
      onPressStart={warm}
      {...keys}
      {...(sheet
        ? {
            onPress: () => {
              show(true);
            },
          }
        : {})}
    />
  );
  if (sheet)
    return (
      <>
        {button}
        <EmojiPickerSheet
          open={open}
          onClose={() => {
            setOpen(false);
          }}
          title={title}
          closeLabel={closeLabel}
        >
          {content}
        </EmojiPickerSheet>
      </>
    );
  return (
    <EmojiPickerPopover label={t("post.react")} trigger={button} open={open} onOpenChange={show}>
      {content}
    </EmojiPickerPopover>
  );
}

/**
 * The actions: reply, boost (a menu of boost and quote, with its count and on state; none where the reader may do
 * neither), favourite and react, more.
 */
function Actions({
  status,
  own,
  page,
  t,
  lang,
  act,
  picker,
  authorMenu,
  authorSub,
  defaultMenuOpen,
  onWarning,
  onMedia,
}: {
  status: PostStatus;
  own: boolean;
  /** The post's own page, where Show thread leads; none on that page. */
  page: string | undefined;
  t: T;
  lang: string;
  act: Act;
  picker: PostPicker | undefined;
  authorMenu: ReactNode;
  authorSub: PostSubmenu | undefined;
  defaultMenuOpen: boolean;
  /** Shows or folds what its content warning covers; none without a warning. */
  onWarning: (() => void) | undefined;
  /** Opens its media, or uncovers it first; none while there is no media in sight. */
  onMedia: (() => void) | undefined;
}) {
  const on = (type: "reply" | "boost" | "quote" | "favourite" | "bookmark") => () => {
    act({ type, id: status.id });
  };
  const boosted = status.boosted ?? false;
  // A post the reader may neither boost nor quote (a board's) has no boost menu, and its key does nothing.
  const boosts = !unboosted(status);
  // A boost or a quote of a post whose author approves the reader's by hand says so in the menu, before it is sent.
  const waits = {
    announce: status.permissions?.announce === "pending",
    quote: status.permissions?.quote === "pending",
  };
  const handle = sentenceHandleOf(status.account);
  const [moreOpen, setMoreOpen] = useState(defaultMenuOpen);
  // The author's submenu stands in the menu's place; one's own post has none.
  const sub = own ? undefined : authorSub;
  // The keys of the focused post: each does at once what its control or its menu's item does, and more opens the menu.
  // A key whose action the post does not offer does nothing.
  // The help lists them once for every post, under the post's group.
  const groupLabel = t("post.shortcuts");
  const keyed = (label: string): Keyed => ({ scope: "focus", label, groupLabel });
  const none = () => false;
  const reply = useAction("post.reply", once(on("reply")), keyed(t("post.reply")));
  const boost = useAction("post.boost", boosts ? once(on("boost")) : none, keyed(t("post.boost")));
  useAction("post.quote", boosts ? once(on("quote")) : none, keyed(t("post.quote")));
  const favourite = useAction("post.favourite", once(on("favourite")), keyed(t("post.favourite")));
  useAction("post.bookmark", isBoardPost(status) ? none : once(on("bookmark")), keyed(t("post.bookmark")));
  useAction("post.warning", onWarning === undefined ? none : once(onWarning), keyed(t("post.warning_shortcut")));
  useAction("post.media", onMedia === undefined ? none : once(onMedia), keyed(t("post.media_shortcut")));
  const more = useAction(
    "post.more",
    () => {
      setMoreOpen(true);
    },
    keyed(t("post.more_shortcut")),
  );
  return (
    <ActionRow
      lang={lang}
      end={
        <MenuButton
          icon="more"
          label={t("post.more")}
          open={moreOpen}
          onOpenChange={(open) => {
            setMoreOpen(open);
            // A menu that closed opens again on its own items.
            if (!open) sub?.onBack();
          }}
          sub={sub && { title: sub.title, onBack: sub.onBack }}
          {...more}
        >
          {sub?.items ?? (
            <>
              <MoreItems status={status} own={own} page={page} t={t} act={act} />
              {!own && authorMenu}
            </>
          )}
        </MenuButton>
      }
    >
      <IconButton icon="reply" label={t("post.reply")} count={status.replies_count} onPress={on("reply")} {...reply} />
      {boosts && (
        <MenuButton
          icon="boost"
          label={t("post.boost")}
          count={status.boosts_count}
          pressed={boosted}
          align="start"
          {...boost}
        >
          <MenuGroup>
            <MenuItem
              id="boost"
              icon="boost"
              on={boosted}
              onAction={on("boost")}
              about={!boosted && waits.announce ? t("post.boost_waits", { handle }) : undefined}
            >
              {t(boosted ? "post.unboost" : "post.boost")}
            </MenuItem>
            <MenuItem
              id="quote"
              icon="quote"
              onAction={on("quote")}
              about={waits.quote ? t("post.quote_waits", { handle }) : undefined}
            >
              {t("post.quote")}
            </MenuItem>
          </MenuGroup>
        </MenuButton>
      )}
      <IconButton
        icon="favourite"
        label={t("post.favourite")}
        count={status.favourites_count}
        pressed={status.favourited ?? false}
        onPress={on("favourite")}
        {...favourite}
      />
      <ReactAction status={status} t={t} act={act} picker={picker} keyed={keyed} />
      <LinkAction id="post.open" href={page} label={t("post.open_shortcut")} groupLabel={groupLabel} />
      <LinkAction
        id="post.author"
        href={accountPath(status.account)}
        label={t("post.author_shortcut")}
        groupLabel={groupLabel}
      />
    </ActionRow>
  );
}

export function Post({
  status,
  own = false,
  translation,
  translatable = false,
  translating = false,
  translationFailure,
  onAction,
  signIn,
  context,
  details,
  stamp = true,
  after,
  voting,
  picker,
  cardSize = "large",
  reading,
  replyingTo = true,
  self,
  authorMenu,
  authorSub,
  defaultShown = false,
  defaultViewing,
  defaultMenuOpen = false,
  review = false,
}: PostProps) {
  const { t, lang } = stringsIn(useLocale().locale);
  const name = useId();
  const shown = status.boost ?? status;
  // The filters the post matched are the row's: a boost carries those of the post it boosts. They fold the post whole
  // under their line, who boosted it, its author and its actions too, and leave the screen's own lines (`context`,
  // `after`); the reader shows it, and folds it again.
  const filtered = status.filtered ?? [];
  const [unfolded, setUnfolded] = useState(defaultShown);
  const fold = useId();
  const folded = filtered.length > 0 && !unfolded;
  const act: Act = (action) => {
    if (signIn !== undefined && needsAccount.has(action.type)) signIn(shown);
    else onAction?.(action);
  };
  const textLang = known(translation?.language ?? shown.language);
  const cw = translation?.spoiler_text || shown.spoiler_text;
  const quoted = shown.quote?.quoted_status;
  const on = (type: "translate" | "original" | "history") => () => {
    act({ type, id: shown.id });
  };
  const translateLine = (
    <TranslateLine
      translation={translation}
      translatable={translatable}
      translating={translating}
      failure={translationFailure}
      t={t}
      lang={lang}
      on={on}
    />
  );
  // A post behind a content warning has its translate line in the warning's band, under the warning, in one place
  // folded or open, so that the warning can be translated before it is opened; any other, under its text.
  const translates =
    translation !== undefined || translating !== false || translationFailure !== undefined || translatable;
  // The media viewer, open at one of the post's pictures; the modal gives the focus back to what opened it.
  const [viewing, setViewing] = useState<number | null>(defaultViewing ?? null);
  const media = mediaItems(shown.media_attachments, translation);
  const pictures = media.filter(isPicture);
  const sensitive = shown.sensitive ?? false;
  // Whether what its warning folds shows, and its sensitive media, which its keys show too (post.warning, post.media).
  const [unwarned, setUnwarned] = useState(defaultShown);
  const [uncovered, setUncovered] = useState(defaultShown);
  // The key of its media does what a press on the first picture does: covered, it is uncovered, and then it opens.
  // Media a folded warning covers is out of sight, so the key leaves it there.
  const inSight = shown.article === undefined && media.length > 0 && (!cw || unwarned);
  let onMedia: (() => void) | undefined;
  if (inSight && sensitive && !uncovered)
    onMedia = () => {
      setUncovered(true);
    };
  else if (inSight && pictures.length > 0)
    onMedia = () => {
      setViewing(0);
    };
  // The card stands for the link that ends the text, which is left out; a card that fails to draw gives it back.
  const drawn = drawnPage(shown);
  const card = drawnCard(shown);
  const cardKey = drawn === undefined ? card?.url : `${drawn.kind}:${drawn.id}`;
  const [failedCard, setFailedCard] = useState<string>();
  const cardFailed = cardKey !== undefined && cardKey === failedCard;
  // Where its time leads, its text and Show thread of its more menu lead too; a moderator's review of it leads nowhere.
  const page = stamp && !review ? statusPath(shown) : undefined;
  const content = (
    <>
      <Stack gap="entry-line">
        <PostContent
          html={translation?.content ?? shown.content}
          emojis={shown.emojis}
          mentions={shown.mentions}
          tags={shown.tags}
          lang={textLang}
          cardLink={cardFailed ? undefined : card?.link_url}
          cardPage={cardFailed ? undefined : drawn}
          opens={page}
        />
        {!cw && translateLine}
      </Stack>
      <Poll status={shown} translation={translation} own={own} voting={voting} t={t} lang={lang} act={act} />
      <MediaGrid
        items={media}
        sensitive={sensitive}
        shown={uncovered}
        onShownChange={setUncovered}
        onOpen={(index) => {
          setViewing(index);
        }}
      />
      <Contained
        key={cardKey}
        onFail={() => {
          setFailedCard(cardKey);
        }}
      >
        <Card status={shown} size={cardSize} defaultShown={defaultShown} />
      </Contained>
      {quoted !== undefined && <QuoteFold status={quoted} defaultShown={defaultShown} />}
    </>
  );
  const viewer = (
    <ModalPresence>
      {viewing !== null && (
        <MediaViewer
          items={pictures}
          index={viewing}
          onIndexChange={setViewing}
          onClose={() => {
            setViewing(null);
          }}
        />
      )}
    </ModalPresence>
  );
  const byline = (
    <Byline
      avatar={
        <Avatar
          name={nameOf(shown.account)}
          src={shown.account.avatar?.small.url}
          animatedSrc={shown.account.avatar?.animated?.small.url}
          size="post"
          decorative
        />
      }
      name={<Name account={shown.account} />}
      nameId={name}
      handle={handleOf(shown.account)}
      href={accountPath(shown.account)}
      self={own ? self : undefined}
      end={
        stamp ? (
          <Stamp
            glyph={{ icon: audienceOf(shown).icon, label: t(audienceOf(shown).label) }}
            date={shown.created_at}
            href={statusPath(shown)}
            edited={
              shown.edited_at === undefined
                ? undefined
                : { text: t("post.edited"), label: t("post.edited_mark"), onPress: on("history") }
            }
          />
        ) : undefined
      }
    />
  );
  const article = shown.article;
  const cover = article === undefined ? undefined : coverOf(article);
  // What its warning folds: a post's text and media, or on its page a sensitive article's cover and text.
  const warns = article === undefined ? Boolean(cw) : reading !== undefined && sensitive;
  // An article in a list is its card, in place of a post's text; on its page, its head and its text, a sensitive
  // article's cover and text folded under one line, its title and summary shown.
  let body: ReactNode;
  if (article !== undefined && reading === undefined)
    body = (
      <ArticleCard
        href={statusPath(shown)}
        title={article.title}
        summary={article.summary}
        cover={cover}
        sensitive={sensitive}
        defaultShown={defaultShown}
        lang={textLang}
      />
    );
  else if (article !== undefined) {
    const coverPart = cover !== undefined && <ArticleCover cover={cover} folded={sensitive} />;
    const text = (
      <ArticleText lang={textLang} folded={sensitive}>
        {reading}
      </ArticleText>
    );
    body = (
      <ArticleParts>
        {byline}
        <ArticleTitle title={article.title} summary={article.summary} lang={textLang} />
        {sensitive ? (
          <Disclosure
            summary={t("post.article_sensitive")}
            icon="hidden"
            expanded={unwarned}
            onExpandedChange={setUnwarned}
          >
            <Stack gap="entry" lang={textLang}>
              {coverPart}
              {text}
            </Stack>
          </Disclosure>
        ) : (
          <>
            {coverPart}
            {text}
          </>
        )}
      </ArticleParts>
    );
  } else
    body = (
      <>
        {byline}
        {cw ? (
          <Disclosure
            summary={
              translates ? (
                <Stack gap="entry-line" lang={textLang}>
                  <span>
                    <EmojiText text={cw} emojis={shown.emojis} />
                  </span>
                  {translateLine}
                </Stack>
              ) : (
                <EmojiText text={cw} emojis={shown.emojis} />
              )
            }
            icon="hidden"
            expanded={unwarned}
            onExpandedChange={setUnwarned}
          >
            <Stack gap="entry" lang={textLang}>
              {content}
            </Stack>
          </Disclosure>
        ) : (
          content
        )}
      </>
    );
  const post = (
    <>
      <Context status={status} shown={shown} t={t} lang={lang} replyingTo={replyingTo} />
      {article !== undefined && reading === undefined && byline}
      {body}
      {!review && <Reactions status={shown} t={t} lang={lang} act={act} />}
      {details}
      {!review && (
        <Actions
          status={shown}
          own={own}
          page={page}
          t={t}
          lang={lang}
          act={act}
          picker={signIn === undefined ? picker : undefined}
          authorMenu={authorMenu}
          authorSub={authorSub}
          defaultMenuOpen={defaultMenuOpen}
          onWarning={
            warns
              ? () => {
                  setUnwarned(!unwarned);
                }
              : undefined
          }
          onMedia={onMedia}
        />
      )}
    </>
  );
  return (
    // Folded, the line of its filters names the entry, in its author's place.
    <Entry lang={known(shown.language)} labelledBy={folded ? fold : name} movesWhileHovered>
      {context}
      {filtered.length === 0 ? (
        post
      ) : (
        <FilterFold filtered={filtered} id={fold} shown={unfolded} onShownChange={setUnfolded}>
          <Stack gap="entry">{post}</Stack>
        </FilterFold>
      )}
      {after}
      {viewer}
    </Entry>
  );
}
