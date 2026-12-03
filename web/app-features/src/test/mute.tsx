// SPDX-License-Identifier: AGPL-3.0-only

// A mute for a time for its tests (#3657): the title over the lengths a mute asks for, in the catalog's words of a
// locale, so a test finds the menu that says it as the reader reads it.

import { useMuteForTitle } from "@my/app-components";
import { I18nProvider } from "@my/design-system";
import { renderToStaticMarkup } from "react-dom/server";

function Title() {
  return useMuteForTitle();
}

/** The title of the lengths of a mute, in `locale`. */
export function muteForTitle(locale = "en"): string {
  return renderToStaticMarkup(
    <I18nProvider locale={locale}>
      <Title />
    </I18nProvider>,
  );
}

/** The lengths a mute offers, in their order, as the reader reads them in English. */
export const muteLengths = ["Until you unmute", "1 hour", "1 day", "7 days", "30 days"] as const;
