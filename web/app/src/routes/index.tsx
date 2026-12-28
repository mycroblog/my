// SPDX-License-Identifier: AGPL-3.0-only

// The first address, /: a signed-in reader goes on to the first place of their order of the navigation (ADR-0110 §11),
// in this address's place in the history, so that Back does not return here. A visitor without a session sees the
// operator's profile on a one-person server (ADR-0152 §7), whose actions that need an account lead to the app's
// sign-in and back, as on the profile's own address; on any other server, the landing page, which stands without the
// shell (__root.tsx).

import { loadNavigationOrder, useInstance } from "@my/app-data";
import { Profile } from "@my/app-features";
import { createFileRoute, getRouteApi, redirect } from "@tanstack/react-router";
import { Landing } from "../shell/landing";
import { firstPlaceHref } from "../shell/places";
import { ProfileHeading } from "../shell/profile-heading";
import { useVisitorSignIn } from "../shell/visitor";

export const Route = createFileRoute("/")({
  beforeLoad: async ({ context }) => {
    if (context.data === null) return;
    // eslint-disable-next-line typescript/only-throw-error -- a redirect is thrown, as the router asks
    throw redirect({ href: firstPlaceHref(await loadNavigationOrder(context.data)), replace: true });
  },
  component: Visitor,
  // A visitor going back to the operator's profile is where they left it.
  staticData: { scroll: "back" },
});

const route = getRouteApi("/");

/** The first page of a visitor: the landing page, or a one-person server's operator's profile (ADR-0152 §7). */
function Visitor() {
  const { config } = route.useRouteContext();
  const operator = useInstance()?.single_user_account;
  const signIn = useVisitorSignIn(false);
  if (operator === undefined) return <Landing serverName={config.instanceName} />;
  return (
    <>
      <ProfileHeading acct={operator.acct} signedIn={false} />
      <Profile acct={operator.acct} signIn={signIn} />
    </>
  );
}
