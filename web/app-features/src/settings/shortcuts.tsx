// SPDX-License-Identifier: AGPL-3.0-only

// Keyboard shortcuts, the entry of the settings at /settings/shortcuts: whether the shortcuts that are characters alone
// act (WCAG 2.1.4), kept on this device alone and applied at once (@my/platform's character-keys.ts). The list of the
// shortcuts holds the same switch, for a reader without an account.

import { SettingsScreen, SettingsSection, useLocale } from "@my/design-system";
import { keepCharacterKeys, readCharacterKeys, watchCharacterKeys } from "@my/platform";
import { useSyncExternalStore } from "react";
import { stringsIn } from "../locale";
import { Toggle } from "./controls";
import type { SettingsEntryProps } from "./entries";

const page = "/settings/shortcuts";

/** The screen of the keyboard shortcuts. */
export function ShortcutSettings({ back }: SettingsEntryProps) {
  const { t } = stringsIn(useLocale().locale);
  const on = useSyncExternalStore(watchCharacterKeys, readCharacterKeys, () => true);
  return (
    <SettingsScreen icon="shortcuts" title={t("settings.entry.shortcuts")} back={back}>
      <SettingsSection heading={t("settings.shortcuts.keys")}>
        <Toggle
          page={page}
          label={t("settings.shortcuts.characters")}
          about={t("settings.shortcuts.characters.about")}
          on={on}
          onChange={(chosen) => {
            keepCharacterKeys(chosen);
            return Promise.resolve();
          }}
        />
      </SettingsSection>
    </SettingsScreen>
  );
}
