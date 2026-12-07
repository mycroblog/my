// SPDX-License-Identifier: AGPL-3.0-only

// The screen of an address the app has no screen for, or whose query names nothing it can show (/intent without an
// intent): its own heading inside the shell.

import { FeedNotice } from "@my/design-system";
import { useStrings } from "../locale";
import { ScreenHeading } from "./heading";

export function NotFound() {
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.not_found")}</ScreenHeading>
      <FeedNotice>{t("app.not_found")}</FeedNotice>
    </>
  );
}
