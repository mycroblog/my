// SPDX-License-Identifier: AGPL-3.0-only

// The cards of the pages of this server that a post links to (ADR-0062 §21), one per post, where its link card would
// be: an event, a post or an article, and a profile, each from the status's `event`, `linked_status` and
// `linked_account` (status.ts). They are the design system's PageCard. The words of what a page is come in a prop
// (`kind`).

import { Avatar, EventTime, PageCard, useLocale } from "@my/design-system";
import { AccountName, handleOf, isUnavailable, nameOf } from "./account";
import { plainText } from "./diff";
import { useEventWhen } from "./event-time";
import { stringsIn } from "./locale";
import { accountPath, eventPath, statusPath } from "./paths";
import type { PostAccount, PostEvent, PostLinkedAccount, PostLinkedStatus } from "./status";

/** An account at the end of a card: its name, on an inline avatar. */
const face = (account: PostAccount) => (
  <>
    <Avatar name={nameOf(account)} src={account.avatar?.small.url} size="inline" decorative />
    <bdi>
      <AccountName account={account} />
    </bdi>
  </>
);

/**
 * An event: its title, when it is in the reader's zone and, where the event's is another, in the event's own, and who
 * organizes it; cancelled, or ended at `now`, it says so and its title and time are muted. An organizer the
 * reader may not see is said so, in words alone.
 */
export function PostEventCard({ event, now, kind }: { event: PostEvent; now: number; kind: string }) {
  const { t } = stringsIn(useLocale().locale);
  const when = useEventWhen(event);
  const { organizer } = event;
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
      author={
        isUnavailable(organizer)
          ? { shown: t("event.by.unavailable") }
          : { shown: face(organizer), name: nameOf(organizer), spoken: t("event.by", { name: nameOf(organizer) }) }
      }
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
  defaultShown = false,
}: {
  status: PostLinkedStatus;
  kind: string;
  withheld: string;
  size?: "large" | "small" | undefined;
  sensitive?: boolean | undefined;
  defaultShown?: boolean | undefined;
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
      author={{ shown: face(status.account), name: nameOf(status.account) }}
      lang={status.language}
      size={size}
      sensitive={sensitive}
      defaultShown={defaultShown}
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
