// SPDX-License-Identifier: AGPL-3.0-only

// Why the reader's call ended, on every screen but the room's own, which says it in its place (room.tsx): a toast in
// the shell's dock, until it is closed, leads to the room or the room's page said it (ADR-0100 §5, §6; a host removed the reader, they joined on
// another device, the room ended, the connection was lost).

import { voiceRoomPath } from "@my/app-components";
import { Toast, useLocale } from "@my/design-system";
import { stringsIn } from "../locale";
import { dismissRoomEnd, useRoomEnd, type RoomEnd } from "./room-end";

type T = ReturnType<typeof stringsIn>["t"];

/**
 * Whether the call ended since the reader can no longer be in the room, for a reason they are not told; a server of an
 * earlier version says `blocked`, which the reader must not learn (ADR-0100 §18).
 */
export const isUnavailableEnd = ({ reason }: RoomEnd["end"]): boolean =>
  reason === "unavailable" || reason === "blocked";

/** The sentence that says why the call in a room ended. */
export function endSentence({ room, end }: RoomEnd, t: T): string {
  const kind = ["removed", "replaced", "ended", "lost"].includes(end.kind) ? end.kind : "other";
  return t("voice.end", { kind, reason: isUnavailableEnd(end) ? "unavailable" : end.reason, room });
}

/** The toast of the call that ended, unless the reader is on its room's page (`pathname`); `onOpen` opens the room. */
export function CallEnds({ pathname, onOpen }: { pathname: string; onOpen: (href: string) => void }) {
  const { t } = stringsIn(useLocale().locale);
  const end = useRoomEnd();
  if (end === null || end.seen) return null;
  const href = voiceRoomPath(end.roomId);
  if (pathname === href) return null;
  return (
    <Toast
      action={t("voice.end_open")}
      onAction={() => {
        // The room's page says it again, in its place.
        onOpen(href);
      }}
      closeLabel={t("voice.end_close")}
      onClose={dismissRoomEnd}
    >
      {endSentence(end, t)}
    </Toast>
  );
}
