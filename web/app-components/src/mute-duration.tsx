// SPDX-License-Identifier: AGPL-3.0-only

// How long a mute of an account lasts, as the reader chooses it wherever they mute one (a profile's menu, a post's,
// the report's after step): until they unmute, or for an hour, a day, seven days or thirty days, after which the
// server ends it.

import { MenuGroup, MenuItem, useLocale } from "@my/design-system";
import { stringsIn } from "./locale";

const hour = 3600;
const day = 24 * hour;

/** The lengths of a mute, in seconds (the request's `duration`, 0 until unmuted), with their words. */
const lengths = [
  { duration: 0, words: "account.mute_for.until_unmuted" },
  { duration: hour, words: "account.mute_for.hour" },
  { duration: day, words: "account.mute_for.day" },
  { duration: 7 * day, words: "account.mute_for.days_7" },
  { duration: 30 * day, words: "account.mute_for.days_30" },
] as const;

/** A length of a mute the reader chose, in seconds, 0 until they unmute (`muteDurations`). */
export type MuteDuration = (typeof lengths)[number]["duration"];

/** The lengths of a mute the reader chooses among, in their order: until unmuted, then the fixed times, shortest first. */
export const muteDurations: readonly MuteDuration[] = lengths.map((l) => l.duration);

/** The head of the menu of a mute's lengths (a submenu's, the report's): what it asks. */
export function useMuteForTitle(): string {
  return stringsIn(useLocale().locale).t("account.mute_for.title");
}

/**
 * The items of a menu of a mute's lengths, in a group under `title` (the handle of the account a submenu mutes, as the
 * menu's groups of an account are; what a menu of its own asks), in the order of `muteDurations`, each
 * `mute-<seconds>`. Choosing one mutes for it (`onChoose`), and closes the menu.
 */
export function MuteDurationItems({ title, onChoose }: { title: string; onChoose: (duration: MuteDuration) => void }) {
  const { t } = stringsIn(useLocale().locale);
  return (
    <MenuGroup title={title}>
      {lengths.map(({ duration, words }) => (
        <MenuItem
          key={duration}
          id={`mute-${String(duration)}`}
          icon={duration === 0 ? "mute" : "time"}
          onAction={() => {
            onChoose(duration);
          }}
        >
          {t(words)}
        </MenuItem>
      ))}
    </MenuGroup>
  );
}
