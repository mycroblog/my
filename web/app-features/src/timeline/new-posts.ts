// SPDX-License-Identifier: AGPL-3.0-only

// The policy of the new posts of a shown timeline (ADR-0013 §2–§8): with `timeline_auto_insert` on, a post that
// arrives goes in at once, unless the reader is in the feed (focus or a selection inside it, WCAG 2.2.2), when it is
// held until they leave it. At the top the reader sees it come in; away from it, the feed keeps their place and the
// button counts the posts that went in above since they left the top, until they come back to it. With the setting
// off, every post is held until the reader presses the button; and so is every post until the reader's preferences
// are read, so that nothing moves under a reader who chose to hold them. Once the setting is known to be on, what was
// held meanwhile goes in as an arrival does. After a break (a reconnection, or more held than join those loaded), the
// first page is read again at once at the top, else when the reader presses the button. A boost of a post loaded, which
// takes that post to the top from where the reader may be reading it (a timeline shows each post once, the latest
// copy: @my/app-data's oncePerPost), never goes in by itself, even at the top: it waits for the press, with what
// arrives after it, so that the post the reader just boosted stays where they pressed it. The button tells how many are
// held or went in above; the feed takes the reader to the top and the focus to the heading. A pull at the top (a phone's)
// reads the first page again, which brings every post held with the rest, and the button has nothing more to tell.

import { usePreferences, useTimelineArrivals, type Arrival, type StreamedTimeline } from "@my/app-data";
import { useLocale } from "@my/design-system";
import { useEffect, useEffectEvent, useState } from "react";
import { stringsIn } from "../locale";

/** Where the reader is: the setting, whether the feed's top is in view, and whether they are in the feed. */
type Reading = { readonly autoInsert: boolean; readonly atTop: boolean; readonly inside: boolean };

/**
 * Whether what arrived goes into the timeline now: a post unless it pauses, and a break only at the top. A boost that
 * moves a post loaded to the top (`moves`) never goes in by itself: it waits for the reader's press.
 */
export function takesNow(arrival: Arrival, { autoInsert, atTop, inside }: Reading): boolean {
  if (!autoInsert || inside) return false;
  if (arrival.kind === "statuses") return arrival.moves !== true;
  return atTop;
}

/** What the button tells: how many posts it brings or went in above, and whether posts may have been missed. */
type NewPostsCount = { readonly count: number; readonly gap: boolean };

/** What a streamed timeline's column hears and tells of its new posts. */
type NewPosts = {
  onTopChange: (atTop: boolean) => void;
  onReaderChange: (inside: boolean) => void;
  told: NewPostsCount | undefined;
  onPress: () => void;
  refresh: () => Promise<void>;
};

/**
 * The policy of the new posts of a streamed timeline (the home timeline, or a list's) with the setting `autoInsert`:
 * what its feed hears, what its button tells (undefined while it has nothing to tell), and what a press does.
 */
function useNewPosts(timeline: StreamedTimeline, autoInsert: boolean): NewPosts {
  const [atTop, setAtTop] = useState(true);
  const [inside, setInside] = useState(false);
  // The posts that went in above since the reader left the top.
  const [above, setAbove] = useState(0);
  const goIn = (arrival: Arrival, reading: Reading) => {
    const now = takesNow(arrival, reading);
    if (now && arrival.kind === "statuses" && !reading.atTop) setAbove((n) => n + arrival.count);
    return now;
  };
  const arrivals = useTimelineArrivals(timeline, (arrival) => goIn(arrival, { autoInsert, atTop, inside }));
  const { statuses, gap } = arrivals.held;
  const count = above + statuses.length;
  /** Puts in what is held, as one arrival, when the policy takes it from a reader where `reading` says they are. */
  const takeHeld = (reading: Reading) => {
    if ((gap || statuses.length > 0) && goIn(arrivals.arrival(), reading)) void arrivals.take();
  };
  // The setting on, where it was off or not known yet: what was held meanwhile goes in.
  const turnedOn = useEffectEvent(() => {
    takeHeld({ autoInsert: true, atTop, inside });
  });
  useEffect(() => {
    if (autoInsert) turnedOn();
  }, [autoInsert]);
  return {
    onTopChange: (top) => {
      setAtTop(top);
      if (top) setAbove(0);
    },
    onReaderChange: (now) => {
      setInside(now);
      // Leaving the feed puts in what was held while the reader was in it.
      if (!now) takeHeld({ autoInsert, atTop, inside: false });
    },
    told: count > 0 || gap ? { count, gap } : undefined,
    onPress: () => {
      setAbove(0);
      void arrivals.take();
    },
    refresh: () => {
      setAbove(0);
      return arrivals.refresh();
    },
  };
}

/**
 * What the column of a streamed timeline takes for its new posts, by the reader's `timeline_auto_insert`, and as with
 * it off until their preferences are read: what its feed hears, its button, worded, and what a pull at its top reads.
 * A visitor (`signedIn` false) has no preferences to read.
 */
export function useNewPostsColumn(timeline: StreamedTimeline, signedIn = true) {
  const { t } = stringsIn(useLocale().locale);
  const autoInsert = usePreferences(signedIn)?.timeline_auto_insert ?? false;
  const { onTopChange, onReaderChange, told, onPress, refresh } = useNewPosts(timeline, autoInsert);
  const label =
    told === undefined
      ? undefined
      : told.count > 0
        ? t("timeline.new_posts", { count: told.count })
        : t("timeline.new_posts_missed");
  return { onTopChange, onReaderChange, refresh, newPosts: label === undefined ? undefined : { label, onPress } };
}
