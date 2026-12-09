// SPDX-License-Identifier: AGPL-3.0-only

// The upcoming events the reader sees, at /events, a place of the menu (ADR-0161 §9, FR-951): the server's order, the
// nearest start first, an event a line that leads to its page; a cancelled one stays where the server lists it,
// marked. Show more asks for the next page. Only this server's people see events: the API answers nothing else. Over
// them, the list's heading, and at its end, for a reader who may create events (FR-940), the way to the form that
// creates one.

import { EventListLine, eventNewPath } from "@my/app-components";
import { eventsQuery, useEvents, useMayCreateEvents, type AppData } from "@my/app-data";
import {
  IconLink,
  Placeholder,
  RowItem,
  RowList,
  ScreenTitle,
  ShowMore,
  Stack,
  useAddedFocus,
} from "@my/design-system";
import type { ReactNode } from "react";
import { useEventStrings, type T } from "./parts";

/** What the list's loader reads: its first page, from the cache unless a write marked it stale. */
export async function loadEvents(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...eventsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** The list of the upcoming events, and the way to create one where the reader may. */
export function EventsScreen(): ReactNode {
  const t = useEventStrings();
  const { may } = useMayCreateEvents();
  return (
    <Stack gap="entry-room">
      {/* The list's one action, at its heading's end, so that its empty state carries none. */}
      <ScreenTitle
        glyph="events"
        actions={may === true ? <IconLink href={eventNewPath} icon="add" label={t("events.create")} /> : undefined}
      >
        {t("events.list")}
      </ScreenTitle>
      <Events t={t} />
    </Stack>
  );
}

/** The events, or what stands in their place: that they load, failed, or are none. */
function Events({ t }: { t: T }): ReactNode {
  const list = useEvents();
  const added = useAddedFocus(list.items.length);
  if (list.status === "pending")
    return <Placeholder place="section" state="loading" shape="row" label={t("events.loading")} />;
  if (list.items.length === 0)
    return list.status === "error" ? (
      <Placeholder
        place="section"
        state="failed"
        text={t("events.failed")}
        onRetry={list.refetch}
        retrying={list.refreshing === true}
      />
    ) : (
      <Placeholder place="section" state="empty" icon="events" text={t("events.empty")} />
    );
  const now = Date.now();
  return (
    <Stack gap="entry-room">
      <RowList label={t("events.list")}>
        {list.items.map((event, i) => (
          <RowItem key={event.id} itemRef={added.item(i)}>
            <EventListLine event={event} now={now} />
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
