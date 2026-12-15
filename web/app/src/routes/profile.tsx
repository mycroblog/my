// SPDX-License-Identifier: AGPL-3.0-only

// The reader's own profile, at /profile, a place of the navigation; the same profile as at its own address, /@user.
// Without a session it asks the reader to sign in.

import { loadOwnProfile, OwnProfile } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { ProfileHeading } from "../shell/profile-heading";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";

export const Route = createFileRoute("/profile")({
  loader: ({ context }) => {
    screenLoad(context, loadOwnProfile);
  },
  component: OwnProfileScreen,
  // A place of the navigation opens at its newest; going back to the profile, the reader is where they left it.
  staticData: { scroll: "back" },
});

const route = getRouteApi("/profile");

function OwnProfileScreen() {
  const { data } = route.useRouteContext();
  const t = useStrings();
  if (data === null)
    return (
      <>
        <ScreenHeading>{t("app.profile")}</ScreenHeading>
        <SignedOut />
      </>
    );
  return (
    <>
      <ProfileHeading acct={undefined} />
      <OwnProfile />
    </>
  );
}
