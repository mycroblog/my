// SPDX-License-Identifier: AGPL-3.0-only

// The reader's latest notifications, compact, for the column beside the main one (ADR-0086 §18): the newest few of the
// same list the notifications' screen reads (its cache shared), each its kind's glyph and sentence, a link to where it
// leads, when it came, and its unread mark against the read marker, or, for an announcement, while it is unread;
// following one reads it. While they load, when there are none, and when they failed, the side column's placeholder
// says so (`SectionNote`), the failed with its Try again. It never asks for Web Push.

import { notificationPath } from "@my/app-components";
import { useAnnouncementUnread, useNotificationReads, useNotifications } from "@my/app-data";
import { RelativeTime, SectionLine, SectionList, SectionNote, useLocale } from "@my/design-system";
import { stringsIn } from "../locale";
import { catalog } from "../messages.gen";
import { glyphOf, sentenceOf } from "./kinds";

const known = (id: string) => id in catalog.source;

/** The reader's `count` latest notifications; `instance` is the server's name, which the notices of the server say. */
export function LatestNotifications({ instance, count = 5 }: { instance: string; count?: number }) {
  const { t } = stringsIn(useLocale().locale);
  const { items, status, refetch, refreshing } = useNotifications("all");
  const reads = useNotificationReads();
  const announcementUnread = useAnnouncementUnread();
  if (status === "pending") return <SectionNote state="loading" shape="notice" label={t("notifications.loading")} />;
  // A next page the notifications' screen failed to read leaves the newest here as they were.
  if (status === "error" && items.length === 0)
    return (
      <SectionNote state="failed" text={t("notifications.failed")} onRetry={refetch} retrying={refreshing === true} />
    );
  if (items.length === 0) return <SectionNote state="empty" icon="notifications" text={t("notifications.empty")} />;
  return (
    <SectionList>
      {items.slice(0, count).map((n) => {
        const unread = announcementUnread(n) ?? reads.unread(n.id);
        return (
          <SectionLine
            key={n.id}
            href={notificationPath(n)}
            icon={glyphOf(n.type)}
            title={sentenceOf(n, t, instance, known)}
            caption={<RelativeTime date={n.created_at} />}
            unread={unread ? t("notifications.unread") : undefined}
            onPress={() => {
              reads.read(n.id);
            }}
          />
        );
      })}
    </SectionList>
  );
}
