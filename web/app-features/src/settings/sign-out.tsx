// SPDX-License-Identifier: AGPL-3.0-only

// The confirmation before the app signs the reader out of this browser (ADR-0090 §13: a confirmation alone, no
// password): the question, what signing out removes from the browser and what stays, and Cancel beside Sign out. While
// the sign-out is on its way the confirmation spins and the dialog stays; when it did not finish, the dialog says so
// in place of what it explained, and its button tries again. Signed out, the app leaves for a page that loads anew,
// and the confirmation spins until then; where that page has not come within `pageLimitMs`, the dialog says that the
// reader is signed out and its button opens the page again, with no Cancel: the screen under it has no session left.
// An app that leaves for that page with no confirmation of its own (the reader signed out in another tab, or the server
// ended the session) shows the same dialog, from the same limit on (`SignedOutDialog`).

import { Box, ConfirmDialog, useLocale } from "@my/design-system";
import { useEffect, useEffectEvent, useState } from "react";
import { stringsIn } from "../locale";

/** How long the page the app leaves for may take before a dialog offers to open it again. */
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

/** Calls `onLate` when the page the app left for has not come within `pageLimitMs` of when `leaving` began. */
function usePageLimit(leaving: boolean, onLate: () => void) {
  const late = useEffectEvent(onLate);
  // The page goes away as the one the app left for comes: the dialog is still here only while it has not.
  useEffect(() => {
    if (!leaving) return undefined;
    const timer = setTimeout(() => {
      late();
    }, pageLimitMs);
    return () => {
      clearTimeout(timer);
    };
  }, [leaving]);
}

/**
 * The dialog once the reader is signed out and the page the app left for has not come: what is left is to open that
 * page (`onOpen`), and nothing to go back to. `opening`: it was asked for again, and is awaited.
 */
function leftDialog({
  locale,
  opening,
  onOpen,
  layer,
}: {
  locale: string;
  opening: boolean;
  onOpen: () => void;
  layer: boolean | undefined;
}) {
  const { t } = stringsIn(locale);
  return (
    <ConfirmDialog
      title={t("settings.sign_out.left.title")}
      cancel={t("settings.sign_out.cancel")}
      confirm={t("settings.sign_out.left.confirm")}
      busy={opening}
      onCancel={undefined}
      onConfirm={onOpen}
      layer={layer}
    >
      <Box as="span" role="alert" key="left">
        {t("settings.sign_out.left.text")}
      </Box>
    </ConfirmDialog>
  );
}

export function SignOutDialog({ onCancel, signOut, layer }: SignOutDialogProps) {
  const { locale } = useLocale();
  const { t } = stringsIn(locale);
  const [state, setState] = useState<"asking" | "ending" | "failed" | "leaving" | "stuck" | "opening">("asking");
  usePageLimit(state === "leaving" || state === "opening", () => {
    setState("stuck");
  });
  const end = (then: "leaving" | "opening") => {
    signOut().then(
      () => {
        setState(then);
      },
      () => {
        setState("failed");
      },
    );
  };
  if (state === "stuck" || state === "opening")
    return leftDialog({
      locale,
      opening: state === "opening",
      onOpen: () => {
        setState("opening");
        end("opening");
      },
      layer,
    });
  return (
    <ConfirmDialog
      title={t("settings.sign_out.title")}
      cancel={t("settings.sign_out.cancel")}
      confirm={t("settings.sign_out.confirm")}
      busy={state === "ending" || state === "leaving"}
      onCancel={onCancel}
      onConfirm={() => {
        setState("ending");
        end("leaving");
      }}
      layer={layer}
    >
      {state === "failed" ? (
        <Box as="span" role="alert" key="failed">
          {t("settings.sign_out.failed")}
        </Box>
      ) : (
        t("settings.sign_out.text")
      )}
    </ConfirmDialog>
  );
}

export type SignedOutDialogProps = {
  /** Opens the page the app left for once more. */
  open: () => void;
  /** Over the page, or in the flow of a page (a story's specimen). */
  layer?: boolean | undefined;
};

/**
 * What an app shows over its screen from when it left a session that is over, with no confirmation open: nothing while
 * the page it left for may still come, then the signed-out dialog, which opens that page again.
 */
export function SignedOutDialog({ open, layer }: SignedOutDialogProps) {
  const { locale } = useLocale();
  const [state, setState] = useState<"leaving" | "stuck" | "opening">("leaving");
  usePageLimit(state !== "stuck", () => {
    setState("stuck");
  });
  if (state === "leaving") return null;
  return leftDialog({
    locale,
    opening: state === "opening",
    onOpen: () => {
      setState("opening");
      open();
    },
    layer,
  });
}
