// SPDX-License-Identifier: AGPL-3.0-only

// The home screen, at /: the home timeline of the signed-in reader, under a line that counts the unread announcements
// where no column beside it holds them (ADR-0125 §4). A visitor without a session sees the operator's profile on a
// one-person server (ADR-0152 §7), whose actions that need an account lead to the app's sign-in and back, as on the
// profile's own address; on any other server, the landing page takes the place of the shell (__root.tsx).

import { useInstance } from "@my/app-data";
import { HomeTimeline, loadHomeTimeline, Profile } from "@my/app-features";
import { createFileRoute } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { UnreadAnnouncements } from "../shell/around";
import { ScreenHeading } from "../shell/heading";
import { ProfileHeading } from "../shell/profile-heading";
import { useVisitorSignIn } from "../shell/visitor";

export const Route = createFileRoute("/")({
  loader: ({ context }) => {
    screenLoad(context, loadHomeTimeline);
  },
  component: Home,
  // A place of the navigation opens at its newest; going back to the home timeline, the reader is where they left it.
  staticData: { scroll: "back" },
});

/** The first page of a visitor of a one-person server: its operator's profile (ADR-0152 §7). */
function Visitor() {
  const operator = useInstance()?.single_user_account;
  const signIn = useVisitorSignIn(false);
  if (operator === undefined) return null;
  return (
    <>
      <ProfileHeading acct={operator.acct} signedIn={false} />
      <Profile acct={operator.acct} signIn={signIn} />
    </>
  );
}

function Home() {
  const { data } = Route.useRouteContext();
  const t = useStrings();
  if (data === null) return <Visitor />;
  return (
    <>
      <ScreenHeading>{t("app.home")}</ScreenHeading>
      <UnreadAnnouncements />
      <HomeTimeline />
    </>
  );
}
