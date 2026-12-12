// SPDX-License-Identifier: AGPL-3.0-only

// The opening of the app's session (ADR-0090 §16) on a network that may hold the request without an answer. Nothing is
// drawn while the server answers in time. Past `openingLimitMs` the page says that the server has not answered yet,
// with a button that asks anew: not that the reader is signed out, which nobody knows, and with nothing the device keeps
// of them removed. What was asked goes on under it, so a slow answer opens the app all the same; a press of the button
// gives it up and asks again. A request that fails in time leaves the app signed out without knowing it, as a start
// offline does (main.tsx); one that fails later leaves the page as it is, unless the server said that it is under
// maintenance, which the app shows.

import type { AppData } from "@my/app-data";
import { FormPage, Placeholder } from "@my/design-system";
import type { ReactNode } from "react";
import { useStrings } from "./locale";
import { ReaderToBe } from "./reader";
import { wordmark } from "./shell/pages";

/** How long the server may take to say whether there is a session, and the strings to load, before the page shows. */
export const openingLimitMs = 10_000;

/** The page while the server has not said whether there is a session; `retrying` while it is asked anew. */
export function OpeningHeld({ onRetry, retrying }: { onRetry: () => void; retrying: boolean }) {
  const t = useStrings();
  return (
    <FormPage wordmark={wordmark}>
      <Placeholder place="column" state="failed" text={t("app.opening_held")} onRetry={onRetry} retrying={retrying} />
    </FormPage>
  );
}

export type Opening = {
  /** Asks the server for the session, until `signal` aborts (`openSession`). */
  open: (signal: AbortSignal) => Promise<AppData | null>;
  /** Draws the page in place of the app, under the I18nProvider of the browser's locale. */
  show: (page: ReactNode) => void;
  /** Whether the server answered that it is under maintenance. */
  underMaintenance: () => boolean;
};

/**
 * Opens the session with `open`: its data, null when the server said there is none, undefined when it could not say.
 * While the server does not answer, it shows the page that says so, and resolves only once the reader can go on.
 */
export function openInSight({ open, show, underMaintenance }: Opening): Promise<AppData | null | undefined> {
  return new Promise((resolve) => {
    let held = false;
    const draw = (retrying: boolean, retry: () => void) => {
      show(
        <ReaderToBe>
          <OpeningHeld onRetry={retry} retrying={retrying} />
        </ReaderToBe>,
      );
    };
    const ask = () => {
      const asked = new AbortController();
      const retry = () => {
        clearTimeout(timer);
        asked.abort(new Error("app: the session is asked for anew"));
        draw(true, () => undefined);
        ask();
      };
      const timer = setTimeout(() => {
        held = true;
        draw(false, retry);
      }, openingLimitMs);
      open(asked.signal).then(
        (opened) => {
          clearTimeout(timer);
          resolve(opened);
        },
        () => {
          // Given up for a newer request, which answers in its place.
          if (asked.signal.aborted) return;
          clearTimeout(timer);
          if (held && !underMaintenance()) draw(false, retry);
          else resolve(undefined);
        },
      );
    };
    ask();
  });
}
