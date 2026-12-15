// SPDX-License-Identifier: AGPL-3.0-only

// Signing out from the app (ADR-0090 §13, ADR-0028 §3), after a confirmation alone: the session ends on the server,
// through the web client's token revocation (@my/app-data), and only then what the session left in this browser goes:
// this tab's cache of server data, the language and time zone kept for the first paint (reader.tsx), what the tab
// kept of a form across a login provider's page (the account a move names), and every cache of the Service Worker,
// with the worker (it installs anew on the next load with a session). The app is then left for its start, which loads
// anew, signed out: the post still being written and the timelines live in the page alone, and go with it. Every other tab of the
// browser hears of it, empties its own cache of server data and what it kept of a form, and loads anew at the start
// too, with what was being written there. What the reader saved on the server (their drafts) stays.
// A call the reader is in leaves its room first, and ends with the session in every tab.
//
// Nothing that does not answer holds the reader on a screen that does nothing. Before the session ends, the call has
// `callLimitMs` to leave its room (the session's end ends it anyway), and the server as long as `endSession` waits,
// past which the confirmation says that it did not finish, to try again or to cancel. Once the session ended there is
// no way back: the caches and the worker have `cachesLimitMs` to go, and the app then leaves by a load that the
// network alone answers. While that load does not come, the confirmation offers it again, with no Cancel, and asking
// to sign out again only leaves again (`leaving`). A tab that leaves with no confirmation open, since the reader signed
// out in another tab or the server ended the session, has the same said and offered over whatever it shows
// (`SignedOutOffer`).
//
// When the app has no token to revoke with (the server had ended the token's family), the same is removed, but the
// session of the server's own sign-in pages may still live, with which the next Sign in would pass without a
// password: the app is left for the server's sign-in page, which shows that session with its Sign out, or the
// sign-in form when there is none. When the server does not take the revocation, or does not answer, nothing is
// removed, the reader goes on as before, and the confirmation says so. The settings' menu and the closed server's page
// both sign out this way.
//
// A session the server ended with what the reader did on a screen (revoking the server's own web client among the
// authorized apps, which ends every browser's) leaves the same way, with no question and no revocation, since
// nothing is left to revoke or to refuse: the same is removed, the other tabs follow, and the app starts again.
//
// Each of these ways leaves by a load of the page, and says first that the session is ending (`sessionEnding`): from
// then on a form with changes that are not saved holds the reader back no more (unsaved-guard.ts). The browser's own
// question before the unload would come after the session is gone, and staying would leave the form over a tab with
// no token and an emptied cache.

import { closeSession, endSession, type AppData, type SessionEnd } from "@my/app-data";
import { forgetConfirmationKept, leaveCallBeforeSignOut, SignedOutDialog, SignOutDialog } from "@my/app-features";
import { ModalPresence } from "@my/design-system";
import { clearCaches } from "@my/platform";
import { useRouter } from "@tanstack/react-router";
import { useSyncExternalStore } from "react";
import { atMost } from "./limit";
import { forgetChoice } from "./reader";
import type { RouterContext } from "./router";
import { serverSignInPath } from "./sign-in";

/** Where the app starts again once signed out. */
const startPath = "/";

/** How long a call may take to leave its room before the sign-out goes on without it. */
const callLimitMs = 3_000;

/** How long the caches and the worker may take to go, once the session ended, before the app leaves all the same. */
const cachesLimitMs = 3_000;

type Session = Pick<RouterContext, "data" | "config" | "leave">;

/** The data whose session is ending, each with the page that the app is leaving for, which loads anew. */
const leaving = new WeakMap<AppData, string>();

/**
 * The data whose session ended with no confirmation to say so in this tab, the reader signed out in another or the
 * server having ended it: the app itself offers the page it leaves for when that does not come (`SignedOutOffer`).
 */
const unannounced = new WeakSet<AppData>();

/** Who hears that a session joined `unannounced`. */
const announced = new Set<() => void>();

/**
 * Whether the session of `data` is ending, the app on its way out by a load of the page (signed out here or in
 * another tab, or the session ended by the server): nothing holds the reader on a screen from then on.
 */
export function sessionEnding(data: AppData | null): boolean {
  return data !== null && leaving.has(data);
}

/** Leaves the app for `href`, the session of `data` over: it is said to be ending first, so that nothing holds the unload. */
function leaveEnded({ data, leave }: Pick<Session, "data" | "leave">, href: string): void {
  if (data !== null) leaving.set(data, href);
  leave(href);
}

/** Leaves the app for its start, the session of `data` over with no confirmation open in this tab. */
function leaveUnannounced(session: Pick<Session, "data" | "leave">): void {
  leaveEnded(session, startPath);
  if (session.data === null) return;
  unannounced.add(session.data);
  for (const listener of announced) listener();
}

/** What the session left in this browser, which goes with it. */
async function removeKept(): Promise<void> {
  forgetChoice();
  forgetConfirmationKept();
  // A browser that refuses to delete a cache, or does not answer, keeps public files alone, which the next reader's
  // worker replaces.
  await atMost(cachesLimitMs, clearCaches());
}

/**
 * Signs the reader of `context` out and leaves the app: for its start, or for the server's sign-in page when there
 * was no token to end the server's session with. It resolves once the app was told to leave, which the page shows only
 * as the load comes; asked again after that, it leaves again for the same page and does nothing else. It rejects, with
 * nothing removed, when the server did not take the revocation or did not answer.
 */
async function signOut({ data, config, leave }: Session): Promise<void> {
  const left = data === null ? undefined : leaving.get(data);
  if (left !== undefined) {
    leave(left);
    return;
  }
  // The reader's call leaves its room while the session can still say so; its end would end the call anyway.
  await atMost(callLimitMs, leaveCallBeforeSignOut());
  let end: SessionEnd = "revoked";
  if (data === null) await removeKept();
  else end = await endSession(data, config.clientId, removeKept);
  leaveEnded({ data, leave }, end === "revoked" ? startPath : serverSignInPath);
}

/**
 * What a tab does when the reader signed out in another tab of the browser: it empties its cache of server data and
 * leaves for the app's start, which loads anew, signed out. The tab that signed out removed what the browser kept;
 * what this tab kept of a form across a provider's page is this tab's alone, and goes here.
 */
export function followSignOut({ data, leave }: Pick<RouterContext, "data" | "leave">): void {
  data?.queryClient.clear();
  forgetConfirmationKept();
  leaveUnannounced({ data, leave });
}

/**
 * Leaves the app as after signing out, for a session of `context` that the server has ended already, in every
 * browser. The token went with the session, so no revocation is sent: the session is closed in this browser (this
 * tab's token and cache of server data, what the browser kept), the other tabs hear that the reader signed out and
 * follow as after a sign-out (`followSignOut`), and the app is left for its start, which loads anew, signed out.
 */
export async function leaveEndedSession({ data, leave }: Pick<Session, "data" | "leave">): Promise<void> {
  if (data === null) await removeKept();
  else await closeSession(data, removeKept);
  leaveUnannounced({ data, leave });
}

/** The confirmation of signing out, over the page while `asking`; confirmed, it signs out and the app leaves. */
export function SignOutConfirm({ asking, onCancel }: { asking: boolean; onCancel: () => void }) {
  const { context } = useRouter().options;
  return (
    <ModalPresence>{asking && <SignOutDialog onCancel={onCancel} signOut={() => signOut(context)} />}</ModalPresence>
  );
}

const watchUnannounced = (listener: () => void) => {
  announced.add(listener);
  return () => {
    announced.delete(listener);
  };
};

/**
 * Over every screen, and over a dialog open on it: once the session of `data` ended with no confirmation in this tab
 * and the start has not come for a while, that the reader is signed out, with a button that opens the start again.
 */
export function SignedOutOffer({ data, leave }: Pick<RouterContext, "data" | "leave">) {
  const left = useSyncExternalStore(watchUnannounced, () => data !== null && unannounced.has(data));
  if (!left) return null;
  return (
    <SignedOutDialog
      open={() => {
        leave(startPath);
      }}
    />
  );
}
