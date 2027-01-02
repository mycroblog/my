// SPDX-License-Identifier: AGPL-3.0-only

// What the settings' two screens with an appeal share, the one of a moderators' action (account-action.tsx) and the
// one of a post the automated review refused (refused-post.tsx): a text someone wrote, what came of sending, what was
// written and not sent, and the question before the reader leaves an appeal written and not sent.

import { Box, ConfirmDialog, ModalPresence, SettingsResult, Stack, useLocale } from "@my/design-system";
import { useRef, type ReactNode } from "react";
import { stringsIn } from "../locale";
import { useFocusOnArrival } from "./parts";

/** The address of the server's About page, where its contact is: the one the frame's footer leads to. */
export const aboutPath = "/about";

/** A text someone wrote under what names it: the reader's appeal, the moderators' answer. */
export function Written({ label, children }: { label: string; children: string }) {
  return (
    <Stack gap="hair">
      <Box as="p" text="caption" tone="muted">
        {label}
      </Box>
      <Box as="p" dir="auto" keeps="lines" breaks="anywhere">
        {children}
      </Box>
    </Stack>
  );
}

/**
 * What came of sending the appeal (that it was sent, or why the server refused it): a status that comes with its
 * words and takes the focus the form's button left, as the settings' other results that take the focus do
 * (`SettingsResult`). It is read as the focus reaches it, once: words put into a live region that was there, which
 * then takes the focus, may be read twice.
 */
export function AppealResult({ children }: { children: ReactNode }) {
  const said = useRef<HTMLParagraphElement>(null);
  useFocusOnArrival(said);
  return (
    <SettingsResult ref={said}>
      <Box as="span" breaks="phrase">
        {children}
      </Box>
    </SettingsResult>
  );
}

/** What the reader wrote and did not send, once there is no form to hold it: it stays to be read and copied. */
export function Unsent({ children }: { children: string }) {
  const { t } = stringsIn(useLocale().locale);
  return (
    <Stack gap="hair">
      <Written label={t("settings.account.appeal.unsent")}>{children}</Written>
      <Box as="p" text="caption" tone="muted" breaks="phrase">
        {t("settings.account.appeal.unsent.about")}
      </Box>
    </Stack>
  );
}

/** The reader held back as they leave an appeal written and not sent: to stay, or to leave with what they wrote lost. */
export type Leaving = { readonly onStay: () => void; readonly onLeave: () => void };

/** The question whether to leave without sending the appeal, while the reader is held back (`leaving`). */
export function LeaveAppeal({ leaving }: { leaving: Leaving | undefined }) {
  const { t } = stringsIn(useLocale().locale);
  return (
    <ModalPresence>
      {leaving !== undefined && (
        <ConfirmDialog
          key="leave"
          title={t("settings.account.appeal.leave.title")}
          cancel={t("settings.account.appeal.leave.cancel")}
          confirm={t("settings.account.appeal.leave.confirm")}
          onCancel={leaving.onStay}
          onConfirm={leaving.onLeave}
        >
          {t("settings.account.appeal.leave.text")}
        </ConfirmDialog>
      )}
    </ModalPresence>
  );
}
