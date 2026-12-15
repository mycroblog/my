// SPDX-License-Identifier: AGPL-3.0-only

// The order of the navigation, at /settings/display/navigation, the screen under the settings' entry Display and
// posting (ADR-0110 §11) where the reader orders the places of the navigation, kept on this device. Its places are
// named as the navigation names them (shell/places.ts). Back goes to the entry. Without a session it asks the reader
// to sign in.

import { loadNavigationOrderScreen, NavigationOrderScreen, useNavigationOrderTitle } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { navOrderPlaces } from "../shell/places";
import { SignedOut } from "../shell/signed-out";
import { useBack } from "../shell/back";

export const Route = createFileRoute("/settings/display/navigation")({
  loader: ({ context }) => {
    screenLoad(context, loadNavigationOrderScreen);
  },
  component: NavigationOrderRoute,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/settings/display/navigation");

function NavigationOrderRoute() {
  const { data } = route.useRouteContext();
  const back = useBack("/settings/display");
  const title = useNavigationOrderTitle();
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{title}</ScreenHeading>
      {data === null ? <SignedOut /> : <NavigationOrderScreen onBack={back} places={navOrderPlaces(t)} />}
    </>
  );
}
