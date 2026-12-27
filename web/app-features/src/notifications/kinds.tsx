// SPDX-License-Identifier: AGPL-3.0-only

// What each kind of notification shows (FR-205): its glyph, the sentence of its Web Push notification
// (notifications.kind.*, which reuses the server's words) with its values, and its shape. A notification about a post
// that speaks to the reader (a mention, a quote, a new post of an account they subscribe to) shows the post whole, the
// sentence over it; the others are the line of their kind, with the post they are about as its first words (the
// reader's, or a new one on an event's board), or the account and what the reader may do with it. A scheduled post
// that could not be published is named by its draft, read from the server: the start of its text (an article's
// title), else what it carries. A kind the client does not know reads as a new notification.

import { AccountName } from "@my/app-components";
import { useDraft, type NotificationItem, type NotificationType, type ServerDraft } from "@my/app-data";
import { SentenceName, type IconName } from "@my/design-system";
import type { ReactNode } from "react";
import { excerptOf } from "../excerpt";
import type { stringsIn } from "../locale";
import type { MessageId } from "../messages.gen";
import { formatParts } from "../slots";

type T = ReturnType<typeof stringsIn>["t"];

/** How a notification is drawn: the post whole, or the line of its kind. */
export type Shape = "post" | "line";

/** The glyph of every kind the client knows, by what it tells. */
const glyphs: Readonly<Record<NotificationType, IconName>> = {
  follow: "follow",
  follow_request: "followers",
  follow_accepted: "follow",
  mention: "reply",
  boost: "boost",
  favourite: "favourite",
  reaction: "react",
  quote: "quote",
  poll_closed: "poll",
  moderation_notice: "moderation",
  report_resolved: "moderation",
  admin_report: "report",
  admin_sign_up: "signUp",
  relationships_severed: "severed",
  appeal_decided: "moderation",
  admin_appeal: "appeal",
  admin_webhook_disabled: "webhookOff",
  admin_hook_failing: "reviewFailing",
  admin_domain_list_failing: "listFailing",
  admin_custom_emoji_request: "emojiCustom",
  custom_emoji_request_decided: "emojiCustom",
  supporter_payment_failed: "paymentFailed",
  supporter_subscription_ended: "supportEnded",
  supporter_plan_retired: "planRetired",
  account_moved: "moved",
  admin_account_moved: "moved",
  service_closure: "closure",
  admin_service_closure_due: "closure",
  supporter_service_closure: "closure",
  voice_room_started: "room",
  voice_room_invited: "room",
  admin_error_group: "errors",
  status: "subscribed",
  announcement: "announcements",
  admin_hook_appeal: "appeal",
  hook_appeal_decided: "moderation",
  auto_delete_limit: "autoDelete",
  scheduled_status_failed: "scheduleFailed",
  event_invited: "events",
  event_schedule_confirmed: "eventConfirmed",
  event_changed: "eventChanged",
  event_canceled: "eventCancelled",
  event_reminder: "eventReminder",
  event_started: "eventStarted",
  event_room_unavailable: "roomUnavailable",
  event_board_posted: "board",
  event_attendance_ended: "eventEnded",
  event_blocked_attendee: "events",
  reply_request: "reply",
  boost_request: "boost",
  quote_request: "quote",
  interaction_accepted: "accepted",
  interaction_rejected: "rejected",
};

/** The glyph of a kind; the bell for a kind newer than the client, which the server may already send. */
export const glyphOf = (type: NotificationType): IconName =>
  (glyphs as Readonly<Record<string, IconName | undefined>>)[type] ?? "notifications";

/** The kinds drawn as the post they are about, when the reader may see it. */
const postKinds: ReadonlySet<NotificationType> = new Set(["mention", "quote", "status"]);

export const shapeOf = (n: NotificationItem): Shape =>
  postKinds.has(n.type) && n.status !== undefined ? "post" : "line";

const day = 86_400_000;

/**
 * How the draft of a scheduled post names it in a sentence: the start of its text, or an article's title (`text`);
 * else the files it carries (`media`), its poll (`poll`), or nothing to name it by (`other`, a draft not read too).
 */
function draftValues(d: ServerDraft | undefined): Record<string, string | number> {
  const title = d?.article?.title.trim() ?? "";
  const text = title === "" ? excerptOf(d?.text ?? "") : title;
  if (text !== undefined) return { draft: "text", text, count: 0 };
  if (d !== undefined && d.media.length > 0) return { draft: "media", text: "", count: d.media.length };
  if (d?.poll !== undefined) return { draft: "poll", text: "", count: 0 };
  return { draft: "other", text: "", count: 0 };
}

/** The message of a kind, and the values it reads besides the account's name; `draft`, a failed schedule's. */
function messageOf(
  n: NotificationItem,
  instance: string,
  untitled: string,
  draft: ServerDraft | undefined,
): { id: MessageId; values: Record<string, string | number> } {
  const kind = (name: string) => `notifications.kind.${name}` as MessageId;
  // An attendance that ended names its event by its title alone: the reader no longer sees the event.
  const title = n.event?.title || n.event_title || untitled;
  switch (n.type) {
    case "announcement":
      return { id: kind("announcement"), values: { instance, title: n.announcement?.title ?? "" } };
    case "auto_delete_limit": {
      const limit = n.auto_delete_limit;
      const left = limit
        ? Math.max(0, Math.ceil((Date.parse(limit.enforce_from) - Date.parse(n.created_at)) / day))
        : 0;
      return { id: kind("auto_delete_limit"), values: { instance, days: limit?.max_age_days ?? 0, daysLeft: left } };
    }
    case "scheduled_status_failed":
      return {
        id: kind("scheduled_status_failed"),
        values: { instance, reason: n.scheduled_status_failure?.reason ?? "other", ...draftValues(draft) },
      };
    case "admin_error_group":
      return { id: kind(`admin_error_group_${n.error_group?.change ?? "created"}`), values: { instance } };
    case "service_closure":
      return { id: kind(`service_closure_${n.service_closure?.change ?? "announced"}`), values: { instance } };
    case "event_reminder": {
      const ms = n.event ? Date.parse(n.event.starts_at) - Date.parse(n.created_at) : 0;
      const [unit, size] = ms >= day ? ["day", day] : ms >= 3_600_000 ? ["hour", 3_600_000] : ["minute", 60_000];
      return { id: kind("event_reminder"), values: { title, unit, count: Math.max(1, Math.round(ms / size)) } };
    }
    default:
      if (n.type.startsWith("event_")) return { id: kind(n.type), values: { title } };
      return { id: kind(n.type), values: { instance } };
  }
}

/**
 * The sentence of a notification, the account's name drawn strong and isolated with its custom emoji; a kind with no
 * message of the catalog says that there is a new notification.
 */
export function sentenceOf(n: NotificationItem, t: T, instance: string, known: (id: string) => boolean): ReactNode {
  if (n.type === "scheduled_status_failed")
    return <FailedScheduleSentence n={n} t={t} instance={instance} known={known} />;
  return sentence(n, t, instance, known, undefined);
}

/** The sentence of a scheduled post that could not be published, named by its draft once that is read. */
function FailedScheduleSentence({
  n,
  t,
  instance,
  known,
}: {
  n: NotificationItem;
  t: T;
  instance: string;
  known: (id: string) => boolean;
}) {
  const draft = useDraft(n.scheduled_status_failure?.draft_id);
  return sentence(n, t, instance, known, draft);
}

function sentence(
  n: NotificationItem,
  t: T,
  instance: string,
  known: (id: string) => boolean,
  draft: ServerDraft | undefined,
): ReactNode {
  const untitled = t("notifications.untitled_event");
  const message = messageOf(n, instance, untitled, draft);
  const id = known(message.id) ? message.id : ("notifications.kind.other" as MessageId);
  const name = n.account ? (
    <SentenceName>
      <AccountName account={n.account} />
    </SentenceName>
  ) : (
    ""
  );
  return formatParts(t, id, message.values, { name });
}
