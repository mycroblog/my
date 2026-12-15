// SPDX-License-Identifier: AGPL-3.0-only

// The intents page, at /intent: the Activity Intents this server's WebFinger advertises (FEP-3b86), which another
// server's remote follow or reply button opens (@my/app-features' parseIntent reads its query, as the address wrote
// it). `reply` leads to the share page replying to the post (/share?replyUri=…). `follow` looks the account up, as the
// search does, and leads to its profile, with its follow button; one not found says so, with Search for it and Go to
// Home, on the bare page the share page is. A reader without a session signs in first and comes back to it. A query
// with neither is the app's not-found screen.

import { accountPath } from "@my/app-components";
import { useInstance, useRemoteAccount } from "@my/app-data";
import { parseIntent } from "@my/app-features";
import { createFileRoute, getRouteApi, redirect, useLocation, useRouter } from "@tanstack/react-router";
import { useEffect } from "react";
import { useStrings } from "../locale";
import { NotFound } from "../shell/not-found";
import { homePath } from "../shell/places";
import { accountQuery, intentPath, queryOf, SharePage, sharePath, shareTitle, type ShareState } from "../shell/share";
import { useDocumentTitle } from "../shell/title";
import { signInReturningTo } from "../sign-in";

export const Route = createFileRoute("/intent")({
  beforeLoad: ({ context }) => {
    const intent = parseIntent(queryOf(context.query()));
    if (intent?.kind === "reply")
      // eslint-disable-next-line typescript/only-throw-error -- a redirect is thrown, as the router asks
      throw redirect({ href: `${sharePath}?replyUri=${encodeURIComponent(intent.uri)}`, replace: true });
    if (intent?.kind === "follow" && context.data === null)
      // eslint-disable-next-line typescript/only-throw-error -- a redirect is thrown, as the router asks
      throw redirect({ href: signInReturningTo(`${intentPath}${context.query()}`), replace: true });
  },
  component: Intent,
  staticData: { scroll: "top" },
});

const route = getRouteApi("/intent");

function Intent() {
  // Read again as the query changes.
  useLocation({ select: (l) => l.searchStr });
  const intent = parseIntent(queryOf(route.useRouteContext().query()));
  if (intent?.kind !== "follow") return <NotFound />;
  return <Follow acct={intent.acct} />;
}

/** The account of `acct` looked up: its profile in this page's place once found, else that it was not found. */
function Follow({ acct }: { acct: string }) {
  const t = useStrings();
  const router = useRouter();
  const { config } = route.useRouteContext();
  const instance = useInstance();
  const { account, failed } = useRemoteAccount(acct);
  const state: ShareState = { kind: failed ? "account-not-found" : "follow-looking-up", account: acct };
  useDocumentTitle(shareTitle(t, state));
  useEffect(() => {
    if (account !== undefined) void router.navigate({ href: accountPath(account), replace: true });
  }, [account, router]);
  return (
    <SharePage
      state={state}
      instance={instance}
      serverName={config.instanceName}
      onHome={() => {
        void router.navigate({ href: homePath });
      }}
      onSearch={() => {
        void router.navigate({ to: "/search", search: { q: accountQuery(acct) } });
      }}
    />
  );
}
