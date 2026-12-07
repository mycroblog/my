// SPDX-License-Identifier: AGPL-3.0-only

// The share page (/share) and the intents page (/intent), which another site's share button, a bookmarklet, an app or
// another server's remote follow or reply button opens, usually in a popup. A bare page outside the app's frame, one
// column in the page's middle at every width: the server's mark, the state as the heading, one line under it, then one
// primary full-width button and the secondaries under it. The composer is the app's own, over the page.
//
// The page's states: the post to answer looked up; the composer open over it; posted, or saved as a draft or scheduled,
// with Close window and Go to Home; the composer closed without posting, its text kept in the tab, with Back to your
// post; and, for /intent?follow=, the account looked up, or not found, with Search. A window the browser does not let
// the page close (a tab the reader opened) says so in place of the line, and Close window goes.

import type { Instance } from "@my/app-data";
import { parseIntent } from "@my/app-features";
import { Button, CaptionLine, FormActions, FormHead, FormPage, FormText, ServerMark, Stack } from "@my/design-system";
import { useEffect, useState, type ReactNode } from "react";
import { useStrings } from "../locale";
import { pageServer, wordmark } from "./pages";

/** The address of the share page. */
export const sharePath = "/share";

/** The address of the intents page. */
export const intentPath = "/intent";

/** The query of an address as its members, each the last of its name, as strings: never parsed as JSON. */
export const queryOf = (searchStr: string): Record<string, string> =>
  Object.fromEntries(new URLSearchParams(searchStr));

/**
 * Whether the screen at `pathname` with the query `searchStr` is the share or the intents page, which stand outside the
 * app's frame: /share, and /intent with an account to follow (one with no intent is the app's not-found screen, in
 * the frame; one with a post to reply to leads to /share).
 */
export const isSharePage = (pathname: string, searchStr: string) =>
  pathname === sharePath || (pathname === intentPath && parseIntent(queryOf(searchStr))?.kind === "follow");

/** What the post being written answers, or is: a new post, a reply or a quote. */
type Kind = "new" | "reply" | "quote";

/**
 * A state of the page: the post to answer looked up; the composer open; posted, saved (as a draft or scheduled), or
 * left without posting, each with whether the browser refused to close the window; the account to follow looked up,
 * or not found (`account` as the reader gave it).
 */
export type ShareState =
  | { readonly kind: "looking-up"; readonly answer: "reply" | "quote" }
  | { readonly kind: "composing"; readonly as: Kind }
  | { readonly kind: "posted" | "saved" | "left"; readonly refused: boolean }
  | { readonly kind: "follow-looking-up" | "account-not-found"; readonly account: string };

/** What the page's buttons do. */
export type ShareActions = {
  readonly onHome: () => void;
  readonly onClose?: (() => void) | undefined;
  readonly onBack?: (() => void) | undefined;
  readonly onSearch?: (() => void) | undefined;
};

/** A button of the page: its words, its weight, and what it does. */
type Action = {
  readonly label: string;
  readonly kind: "primary" | "secondary" | "quiet";
  readonly onPress: () => void;
};

/** The line under the heading: quiet, at the body's size when it is what the reader must do, or busy. */
type Line = { readonly text: ReactNode; readonly as: "quiet" | "body" | "busy" };

/** The character standing for the account's handle in its sentence, which React draws apart. */
const slot = "\u{E000}";

/** How an account the reader gave shows: a handle with its `@`, a URL as it is. */
const shownAccount = (account: string) => (/^https?:/iu.test(account) ? account : `@${account}`);

/** The app's strings. */
type T = ReturnType<typeof useStrings>;

/** The page's title in `state`: its heading, and the document's title, which the route sets. */
export const shareTitle = (t: T, state: ShareState): string => says(t, state, { onHome: () => undefined }).title;

/** What the page shows in `state`: its heading, the line under it, and its buttons, at most one of them primary. */
function says(t: T, state: ShareState, actions: ShareActions): { title: string; line?: Line; buttons: Action[] } {
  const home = (kind: Action["kind"]): Action => ({ label: t("app.share_home"), kind, onPress: actions.onHome });
  const close = (kind: Action["kind"]): Action[] =>
    actions.onClose === undefined ? [] : [{ label: t("app.share_close"), kind, onPress: actions.onClose }];
  const refusedLine: Line = { text: t("app.share_close_refused"), as: "body" };
  switch (state.kind) {
    case "looking-up":
      return {
        title: t("app.share_title", { kind: state.answer }),
        line: { text: t("app.share_looking_up", { kind: state.answer }), as: "busy" },
        buttons: [home("quiet")],
      };
    case "composing":
      return { title: t("app.share_title", { kind: state.as }), buttons: [] };
    case "posted":
    case "saved":
      return {
        title: t(state.kind === "posted" ? "app.share_posted" : "app.share_saved"),
        line: state.refused
          ? refusedLine
          : { text: t(state.kind === "posted" ? "app.share_posted_where" : "app.share_saved_where"), as: "quiet" },
        buttons: state.refused ? [home("primary")] : [...close("primary"), home("secondary")],
      };
    case "left":
      return {
        title: t("app.share_left"),
        line: state.refused ? refusedLine : { text: t("app.share_left_kept"), as: "quiet" },
        buttons: [
          ...(actions.onBack === undefined
            ? []
            : [{ label: t("app.share_back"), kind: "primary" as const, onPress: actions.onBack }]),
          home("secondary"),
          ...(state.refused ? [] : close("secondary")),
        ],
      };
    case "follow-looking-up":
      return {
        title: t("app.intent_follow_title"),
        line: { text: t("app.intent_follow_looking_up", { account: shownAccount(state.account) }), as: "busy" },
        buttons: [home("quiet")],
      };
    case "account-not-found": {
      // The handle apart from the sentence around it, whole and in its own direction.
      const [before = "", after = ""] = t("app.intent_account_not_found_why", { account: slot }).split(slot);
      return {
        title: t("app.intent_account_not_found"),
        line: {
          text: (
            <>
              {before}
              <strong>
                <bdi>{shownAccount(state.account)}</bdi>
              </strong>
              {after}
            </>
          ),
          as: "quiet",
        },
        buttons: [
          ...(actions.onSearch === undefined
            ? []
            : [{ label: t("app.intent_search"), kind: "primary" as const, onPress: actions.onSearch }]),
          home("secondary"),
        ],
      };
    }
  }
}

/** The handle or URL the search is opened with for an account not found. */
export const accountQuery = shownAccount;

/**
 * The share and intents page in `state`, for the server of `instance` (named `serverName` until it answered), its
 * buttons doing `actions`. The route titles the document (`shareTitle`).
 */
export function SharePage({
  state,
  instance,
  serverName,
  ...actions
}: { state: ShareState; instance: Instance | undefined; serverName: string } & ShareActions) {
  const { title, line, buttons } = says(useStrings(), state, actions);
  return (
    <FormPage wordmark={wordmark}>
      <Stack gap="form-page-gap">
        <ServerMark server={pageServer(instance, serverName)} wordmark={wordmark} size="line" />
        <FormHead title={title}>
          {line?.as === "busy" ? (
            <CaptionLine icon="search" busy>
              {line.text}
            </CaptionLine>
          ) : (
            line !== undefined && (
              <FormText muted={line.as === "quiet"} role="status">
                {line.text}
              </FormText>
            )
          )}
        </FormHead>
      </Stack>
      {buttons.length > 0 && (
        <FormActions>
          {buttons.map((b) => (
            <Button key={b.label} kind={b.kind} onPress={b.onPress}>
              {b.label}
            </Button>
          ))}
        </FormActions>
      )}
    </FormPage>
  );
}

/** How long the page waits for the window to close before it says the browser refused. */
const closeWaitMs = 500;

/**
 * Closes the window (`close`); `refused` once it is still open a moment after, as a browser leaves open a window the
 * page did not open itself.
 */
export function useCloseWindow(): { refused: boolean; close: () => void } {
  const [asked, setAsked] = useState(0);
  const [refused, setRefused] = useState(false);
  useEffect(() => {
    if (asked === 0) return undefined;
    window.close();
    const timer = setTimeout(() => {
      if (!window.closed) setRefused(true);
    }, closeWaitMs);
    return () => {
      clearTimeout(timer);
    };
  }, [asked]);
  return {
    refused,
    close: () => {
      setAsked((n) => n + 1);
    },
  };
}
