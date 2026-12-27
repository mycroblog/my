// SPDX-License-Identifier: AGPL-3.0-only

// The cards of the pages of this server that a post links to (ADR-0062 §21), one per post, where its link card would
// be: an event, a post or an article, and a profile, each from the part of the API's StatusEvent, StatusLinkedStatus
// and Account it reads, whose shapes are written here: the package depends on no API client. They are the design
// system's PageCard. The words of what a page is come in a prop (`kind`).

import { Avatar, EventTime, PageCard, useLocale } from "@my/design-system";
import { AccountName, handleOf, isUnavailable, nameOf } from "./account";
import { plainText } from "./diff";
import { useEventWhen } from "./event-time";
import { stringsIn } from "./locale";
import { accountPath, eventPath, statusPath } from "./paths";
import type { PostAccount, PostCard } from "./status";

/** The event a post links to, as its card reads it (the API's StatusEvent), which never tells where it is. */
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

/** An account at the end of a card, on an inline avatar; one the reader may not see is said so, in words alone. */
function useAuthor(account: PostAccount) {
  const { t } = stringsIn(useLocale().locale);
  if (isUnavailable(account)) return { shown: t("event.by.unavailable") };
  return {
    name: nameOf(account),
    shown: (
      <>
        <Avatar name={nameOf(account)} src={account.avatar?.small.url} size="inline" decorative />
        <bdi>
          <AccountName account={account} />
        </bdi>
      </>
    ),
  };
}

/**
 * An event: its title, when it is in the reader's zone and, where the event's is another, in the event's own, and who
 * organizes it; cancelled, or ended at `now`, it says so and its title and time are muted.
 */
export function PostEventCard({ event, now, kind }: { event: PostEvent; now: number; kind: string }) {
  const { t } = stringsIn(useLocale().locale);
  const when = useEventWhen(event);
  const author = useAuthor(event.organizer);
  const polled = event.state === "unscheduled";
  const over =
    event.state === "canceled" ? "canceled" : !polled && Date.parse(event.ends_at) <= now ? "ended" : undefined;
  return (
    <PageCard
      href={eventPath(event.id)}
      kind={kind}
      state={over === undefined ? undefined : { kind: over, label: t("event.state", { state: over }) }}
      title={event.title}
      time={polled ? t("event.date_polled") : <EventTime {...when} />}
      author={author}
    />
  );
}

/**
 * A post, by the start of its text, or an article, by its title and its summary, with one picture at most, and who
 * wrote it at the end: a preview, not a quote. A content warning stands for the text; sensitive media are said to be
 * kept back (`withheld`), unless the warning says it already. `sensitive` is the linking post's: its card's picture is
 * covered, as a link card's is.
 */
export function PostStatusCard({
  status,
  kind,
  withheld,
  size = "large",
  sensitive = false,
}: {
  status: PostLinkedStatus;
  kind: string;
  withheld: string;
  size?: "large" | "small" | undefined;
  sensitive?: boolean | undefined;
}) {
  const image = status.image;
  const warned = status.content_warning !== undefined;
  return (
    <PageCard
      href={statusPath(status)}
      kind={kind}
      title={status.title}
      warning={status.content_warning}
      text={status.excerpt}
      withheld={status.sensitive && !warned ? withheld : undefined}
      author={useAuthor(status.account)}
      lang={status.language}
      size={size}
      sensitive={sensitive}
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
    />
  );
}

/** A profile: its avatar beside its name and its whole handle, and the start of its bio under them. */
export function PostAccountCard({ account, kind }: { account: PostLinkedAccount; kind: string }) {
  return (
    <PageCard
      href={accountPath(account)}
      kind={kind}
      lead={<Avatar name={nameOf(account)} src={account.avatar?.small.url} size="preview" decorative />}
      title={<AccountName account={account} />}
      handle={handleOf(account)}
      text={plainText(account.note)}
    />
  );
}
