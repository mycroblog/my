// SPDX-License-Identifier: AGPL-3.0-only

// The screen at an entry's address, /settings/<path> (ADR-0110 §5): the entry's, headed by the way back to the menu
// where the menu does not stand beside it; an address that names no entry the reader is shown says so once, in a
// notice whose link leads to all the settings (`SettingsMissing`), which the app also places at the address of a
// screen under such an entry. Each screen is a chunk of its own, which the entry's route fetches. They are named here
// and not in the list of entries (entries.tsx), which the app's shell reads: what names a chunk is built anew with
// it, and what imports that too.

import { BackButton, useLocale } from "@my/design-system";
import { stringsIn } from "../locale";
import { screenChunk, type ScreenChunk } from "../screen-chunk";
import { useShownEntries, type SettingsEntryProps, type SettingsPath } from "./entries";
import { SettingsMissing } from "./missing";

/** The screen of each entry: a `SettingsScreen` of the design system, headed by the entry's glyph and name. */
const screens: Readonly<Record<SettingsPath, ScreenChunk<SettingsEntryProps>>> = {
  profile: screenChunk(() => import("./profile").then((m) => m.ProfileSettings)),
  display: screenChunk(() => import("./display").then((m) => m.DisplaySettings)),
  shortcuts: screenChunk(() => import("./shortcuts").then((m) => m.ShortcutSettings)),
  notifications: screenChunk(() => import("./notifications").then((m) => m.NotificationSettings)),
  voice: screenChunk(() => import("./voice").then((m) => m.VoiceSettings)),
  events: screenChunk(() => import("./events").then((m) => m.EventSettings)),
  "custom-emojis": screenChunk(() => import("./custom-emojis").then((m) => m.CustomEmojiSettings)),
  supporter: screenChunk(() => import("./supporter").then((m) => m.SupporterSettings)),
  relationships: screenChunk(() => import("./relationships").then((m) => m.RelationshipSettings)),
  filters: screenChunk(() => import("./filters").then((m) => m.FilterSettings)),
  security: screenChunk(() => import("./security/security").then((m) => m.SecuritySettings)),
  apps: screenChunk(() => import("./apps/apps").then((m) => m.AppsSettings)),
  invites: screenChunk(() => import("./invites/invites").then((m) => m.InvitesSettings)),
  account: screenChunk(() => import("./account").then((m) => m.AccountSettings)),
};

/** The same, by an address's path, which may name no entry. */
const screenOf = new Map<string, ScreenChunk<SettingsEntryProps>>(Object.entries(screens));

/** Fetches the code of the screen of the entry at `path`, for its route to wait for; nothing to wait for once it is here. */
export const fetchSettingsEntry = (path: string): Promise<void> | undefined => screenOf.get(path)?.load();

/** Fetches the code of every entry's screen, for the tests. */
export const fetchEverySettingsEntry = async (): Promise<void> => {
  await Promise.all(Object.values(screens).map(async (screen) => screen.load()));
};

export type SettingsEntryScreenProps = Omit<SettingsEntryProps, "back"> & {
  /** The last part of the address. */
  entry: string;
  /** Goes back to the menu. */
  onBack: () => void;
};

export function SettingsEntryScreen({ entry, onBack, ...given }: SettingsEntryScreenProps) {
  const { t } = stringsIn(useLocale().locale);
  const found = useShownEntries().find((e) => e.path === entry);
  const Screen = screenOf.get(entry);
  if (found === undefined || Screen === undefined) return <SettingsMissing />;
  return <Screen back={<BackButton onPress={onBack}>{t("settings.back")}</BackButton>} {...given} />;
}
