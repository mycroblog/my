// SPDX-License-Identifier: AGPL-3.0-only

// The follow requests to the reader (FR-302), on a screen of their own apart from what waits for their approval
// (waiting.tsx): over the notifications, a row counts them, above the row of what waits, and opens the screen; on it,
// under its title with a back control to the notifications, each account that asks, with Decline beside Approve, which
// once answered say what the reader answered, in place. A request's own notification is a plain line of the feed,
// answered here alone.

import { AccountLine, followRequestsPath } from "@my/app-components";
import {
  followRequestCountQuery,
  followRequestsQuery,
  useAnswerFollowRequest,
  useFollowRequestCount,
  useFollowRequests,
  useStillAsking,
  useListedRelationship,
  type Account,
  type AppData,
} from "@my/app-data";
import {
  BackButton,
  Button,
  OpenRow,
  Placeholder,
  ScreenStack,
  ScreenTitle,
  ShowMore,
  StateText,
  useAddedFocus,
  useLocale,
} from "@my/design-system";
import { useEffect, useRef } from "react";
import { stringsIn } from "../locale";

type T = ReturnType<typeof stringsIn>["t"];

/**
 * What the screen's route reads: the first page of the requests, from the cache unless a write marked it stale. A
 * failure is left to the screen.
 */
export async function loadFollowRequests(data: AppData): Promise<void> {
  await data.queryClient.infiniteQuery({ ...followRequestsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What the notifications' loader also reads: the count of the follow requests, for the row over them. */
export async function loadFollowRequestCount(data: AppData): Promise<void> {
  await data.queryClient.query({ ...followRequestCountQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** The row over the notifications that counts the follow requests and opens their screen; none at 0. */
export function FollowRequestsRow({ t }: { t: T }) {
  const count = useFollowRequestCount();
  if (count === undefined || count === 0) return null;
  return (
    <OpenRow href={followRequestsPath} icon="follow" title={t("notifications.follow_requests_count", { count })} />
  );
}

/**
 * Decline beside Approve; once answered (the account no longer asks), what the reader answered, which takes the focus
 * of the button pressed (gone with it), so that a screen reader reads the answer. A press while the server answers
 * does nothing.
 */
function Answers({ account, t }: { account: Account; t: T }) {
  const relationship = useListedRelationship(account.id);
  const answer = useAnswerFollowRequest();
  const sending = useRef(false);
  const pressed = useRef(false);
  const result = useRef<HTMLSpanElement>(null);
  const answered = relationship !== undefined && !relationship.requested_by;
  useEffect(() => {
    if (answered && pressed.current) {
      pressed.current = false;
      result.current?.focus();
    }
  }, [answered]);
  if (relationship === undefined) return null;
  if (answered)
    return (
      <StateText ref={result}>
        {t(relationship.followed_by ? "notifications.approved" : "notifications.declined")}
      </StateText>
    );
  const on = (accept: boolean) => () => {
    if (sending.current) return;
    sending.current = true;
    pressed.current = true;
    answer(account.id, accept)
      .catch(() => {
        pressed.current = false;
      })
      .finally(() => {
        sending.current = false;
      });
  };
  return (
    <>
      <Button size="timeline" onPress={on(false)}>
        {t("notifications.decline")}
      </Button>
      <Button size="timeline" kind="primary" onPress={on(true)}>
        {t("notifications.approve")}
      </Button>
    </>
  );
}

/**
 * The screen of the follow requests, newest first, back to the notifications at its top: a row per account that asks,
 * then a line that they load, that they failed (with Try again), that there are none, or Show more.
 */
export function FollowRequests({ onBack }: { onBack: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  const requests = useFollowRequests();
  const { items, status } = requests;
  const added = useAddedFocus(items.length);
  // The title counts those that still wait: one answered here leaves the count, though its row stays.
  const asking = useStillAsking(items);
  const end =
    status === "pending" ? (
      <Placeholder place="section" state="loading" shape="row" label={t("notifications.follow_requests_loading")} />
    ) : status === "error" && !requests.failedNextPage ? (
      <Placeholder
        place="section"
        state="failed"
        text={t("notifications.follow_requests_failed")}
        onRetry={requests.refetch}
        retrying={requests.refreshing === true}
      />
    ) : items.length === 0 ? (
      <Placeholder place="section" state="empty" icon="follow" text={t("notifications.follow_requests_empty")} />
    ) : (
      <ShowMore
        more={requests.hasNextPage}
        busy={requests.isFetchingNextPage}
        failed={requests.failedNextPage}
        onPress={added.press(requests.fetchNextPage)}
      />
    );
  return (
    <ScreenStack busy={status === "pending"}>
      <ScreenTitle
        glyph="follow"
        count={status === "success" && asking > 0 ? String(asking) : undefined}
        back={<BackButton onPress={onBack}>{t("notifications.label")}</BackButton>}
      >
        {t("notifications.follow_requests")}
      </ScreenTitle>
      {items.map((a, i) => (
        <AccountLine key={a.id} account={a} end={<Answers account={a} t={t} />} itemRef={added.item(i)} />
      ))}
      {end}
    </ScreenStack>
  );
}
