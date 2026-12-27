// SPDX-License-Identifier: AGPL-3.0-only

// What the reader learns of the people of an event or of a voice chat room beyond who is listed (ADR-0161 §18,
// ADR-0100 §18), each as one quiet line, never beside a person:
//
// - KnownPeopleNote: someone they block, or mute, is among them. It says that alone, never who nor how many, in one
//   sentence for both. It stands where the reader decides: over the answers of an event, over its date poll, over
//   Join in a room's foot; in the call, under the room's head. `useKnownPeopleWords` gives the same sentence to a
//   screen that says it in a live region as it becomes true.
// - UnlistedNote: some of them cannot be shown, without a reason. It ends the list it is about, a group's room under
//   its last row and never in the place of the first note, so that neither reads as the reason of the other.
//   `useUnlistedWords` gives the same sentence to the empty state of a list none of whose people can be shown.

import { Box, useLocale } from "@my/design-system";
import { stringsIn } from "./locale";

/** Where the people are: the attendees of an event, those who answered its date poll, or a voice chat room. */
export type KnownPeoplePlace = "event" | "poll" | "room";

/** What the server tells of them: the reader blocks, or mutes, someone among them; absent where it does not say. */
export type KnownPeople = {
  blocks?: boolean | undefined;
  mutes?: boolean | undefined;
};

const known = {
  event: "event.known_attendee",
  poll: "event.known_voter",
  room: "room.known_participant",
} as const;

/** The sentence that someone the reader blocks or mutes is there; null while no one is. */
export function useKnownPeopleWords(place: KnownPeoplePlace, { blocks, mutes }: KnownPeople): string | null {
  const { t } = stringsIn(useLocale().locale);
  if (blocks !== true && mutes !== true) return null;
  return t(known[place], { who: blocks !== true ? "mutes" : mutes !== true ? "blocks" : "both" });
}

/** That someone the reader blocks or mutes is there, before what the reader decides; nothing while no one is. */
export function KnownPeopleNote({ place, blocks, mutes }: KnownPeople & { place: KnownPeoplePlace }) {
  const words = useKnownPeopleWords(place, { blocks, mutes });
  if (words === null) return null;
  return (
    <Box as="p" text="body" tone="muted" breaks="phrase">
      {words}
    </Box>
  );
}

/** The sentence that some attendees, or some answers to a date poll, cannot be shown. */
export function useUnlistedWords(place: "event" | "poll"): string {
  return stringsIn(useLocale().locale).t("event.unlisted", { of: place });
}

/** That some of the people of a list cannot be shown, at the list's end. */
export function UnlistedNote({ place }: { place: "event" | "poll" }) {
  return (
    <Box as="p" text="caption" tone="muted" breaks="phrase">
      {useUnlistedWords(place)}
    </Box>
  );
}
