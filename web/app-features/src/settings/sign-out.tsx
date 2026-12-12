// SPDX-License-Identifier: AGPL-3.0-only

// The confirmation before the app signs the reader out of this browser (ADR-0090 §13: a confirmation alone, no
// password): the question, what signing out removes from the browser and what stays, and Cancel beside Sign out. While
// the sign-out is on its way the confirmation spins and the dialog stays; when it did not finish, the dialog says so
// in place of what it explained, and its button tries again. Signed out, the app leaves for a page that loads anew,
// and the confirmation spins until then; where that page has not come within `pageLimitMs`, the dialog says that the
// reader is signed out and its button opens the page again, with no Cancel: the screen under it has no session left.

import { Box, ConfirmDialog, useLocale } from "@my/design-system";
import { useEffect, useState } from "react";
import { stringsIn } from "../locale";

/** How long the page the app leaves for may take before the dialog offers to open it again. */
const pageLimitMs = 10_000;

export type SignOutDialogProps = {
  /** Cancel, Escape or a press outside: the reader stays signed in. */
  onCancel: () => void;
  /**
   * Signs the reader out and leaves the app, resolving once it was told to leave; rejects when the server did not end
   * the session. Called again after it resolved, it only leaves again.
   */
  signOut: () => Promise<void>;
  /** Over the page, or in the flow of a page (a story's specimen). */
  layer?: boolean | undefined;
};

export function SignOutDialog({ onCancel, signOut, layer }: SignOutDialogProps) {
  const { t } = stringsIn(useLocale().locale);
  const [state, setState] = useState<"asking" | "ending" | "failed" | "leaving" | "stuck">("asking");
  // The page goes away as the one the app left for comes: the dialog is still here only while it has not.
  useEffect(() => {
    if (state !== "leaving") return undefined;
    const timer = setTimeout(() => {
      setState("stuck");
    }, pageLimitMs);
    return () => {
      clearTimeout(timer);
    };
  }, [state]);
  const stuck = state === "stuck";
  return (
    <ConfirmDialog
      title={t(stuck ? "settings.sign_out.left.title" : "settings.sign_out.title")}
      cancel={t("settings.sign_out.cancel")}
      confirm={t(stuck ? "settings.sign_out.left.confirm" : "settings.sign_out.confirm")}
      busy={state === "ending" || state === "leaving"}
      onCancel={stuck ? undefined : onCancel}
      onConfirm={() => {
        setState(stuck ? "leaving" : "ending");
        signOut().then(
          () => {
            setState("leaving");
          },
          () => {
            setState("failed");
          },
        );
      }}
      layer={layer}
    >
      {state === "failed" || stuck ? (
        <Box as="span" role="alert" key={state}>
          {t(stuck ? "settings.sign_out.left.text" : "settings.sign_out.failed")}
        </Box>
      ) : (
        t("settings.sign_out.text")
      )}
    </ConfirmDialog>
  );
}
