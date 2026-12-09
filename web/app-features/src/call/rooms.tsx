// SPDX-License-Identifier: AGPL-3.0-only

// The open voice chat rooms the reader sees (ADR-0100 §8, FR-928), in the server's order (the rooms of whom they
// follow first, then the fullest), each a line that leads to the room; Show more asks for the next page. Over them, the
// list's heading, and at its end, for a reader who may open rooms (FR-922), the way to the form that opens one. While
// the server has the voice chat off, the screen says so and reads nothing.

import { VoiceRoomLine, voiceOpenPath } from "@my/app-components";
import { useMayOpenVoiceRooms, voiceRoomsQuery, useVoiceRooms, type AppData } from "@my/app-data";
import {
  FeedNotice,
  IconLink,
  Placeholder,
  RowItem,
  RowList,
  ScreenTitle,
  ShowMore,
  Stack,
  useAddedFocus,
  useLocale,
} from "@my/design-system";
import type { ReactNode } from "react";
import { stringsIn } from "../locale";
import { useVoiceOff, voiceOn } from "./room";

/** What the list's loader reads: its first page, from the cache unless a write marked it stale; nothing while off. */
export async function loadVoiceRooms(data: AppData): Promise<void> {
  if (!(await voiceOn(data))) return;
  await data.queryClient.infiniteQuery({ ...voiceRoomsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** The list of the open voice chat rooms, and the way to open one where the reader may. */
export function VoiceRooms() {
  const { t } = stringsIn(useLocale().locale);
  const off = useVoiceOff();
  const may = useMayOpenVoiceRooms();
  if (off) return <FeedNotice lead>{t("voice.off")}</FeedNotice>;
  return (
    <Stack gap="entry-room">
      {/* The list's one action, at its heading's end, so that its empty state carries none. */}
      <ScreenTitle
        glyph="room"
        actions={may ? <IconLink href={voiceOpenPath} icon="add" label={t("voice.open")} /> : undefined}
      >
        {t("voice.rooms")}
      </ScreenTitle>
      <Rooms />
    </Stack>
  );
}

/** The rooms, or what stands in their place: that they load, failed, or are none. */
function Rooms(): ReactNode {
  const { t } = stringsIn(useLocale().locale);
  const list = useVoiceRooms();
  const added = useAddedFocus(list.items.length);
  if (list.status === "pending")
    return <Placeholder place="section" state="loading" shape="row" label={t("voice.rooms_loading")} />;
  if (list.items.length === 0)
    return list.status === "error" ? (
      <Placeholder
        place="section"
        state="failed"
        text={t("voice.rooms_failed")}
        onRetry={list.refetch}
        retrying={list.refreshing === true}
      />
    ) : (
      <Placeholder place="section" state="empty" icon="room" text={t("voice.rooms_empty")} />
    );
  return (
    <Stack gap="entry-room">
      <RowList label={t("voice.rooms")}>
        {list.items.map((room, i) => (
          <RowItem key={room.id} itemRef={added.item(i)}>
            <VoiceRoomLine room={room} />
          </RowItem>
        ))}
      </RowList>
      <ShowMore
        more={list.hasNextPage}
        busy={list.isFetchingNextPage}
        failed={list.failedNextPage}
        onPress={added.press(list.fetchNextPage)}
      />
    </Stack>
  );
}
