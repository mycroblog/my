// SPDX-License-Identifier: AGPL-3.0-only

// In a screen's place, at an address of the settings that names none the reader is shown.

import { FeedNotice, TextLink, useLocale } from "@my/design-system";
import { stringsIn } from "../locale";

/**
 * In a screen's place, at an address of the settings that names no screen the reader is shown (no entry, or a screen
 * under an entry they do not have): it says so once, with the link to all the settings.
 */
export function SettingsMissing() {
  const { t } = stringsIn(useLocale().locale);
  return (
    <FeedNotice alert lead action={<TextLink href="/settings">{t("settings.not_found.all")}</TextLink>}>
      {t("settings.not_found")}
    </FeedNotice>
  );
}
