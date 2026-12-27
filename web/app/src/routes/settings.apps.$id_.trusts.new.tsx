// SPDX-License-Identifier: AGPL-3.0-only

// Adding a trust policy to an app the reader registered, at /settings/apps/{id}/trusts/new, a screen under that app's
// (ADR-0090 §20). Back, in its head, goes to the app's screen, as does a policy added; a login provider that confirms
// the reader sends them back here. Without a session it asks the reader to sign in.

import { appsPaths, AppTrustForm, loadAppTrustForm, useAppsTitle, type SettingsSubProps } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { SettingsUnder } from "../shell/settings";

export const Route = createFileRoute("/settings/apps/$id_/trusts/new")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadAppTrustForm(data, params.id));
  },
  component: TrustFormScreen,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/settings/apps/$id_/trusts/new");

/** The form for the app the address names. */
function Screen(props: SettingsSubProps) {
  const { id } = route.useParams();
  return <AppTrustForm key={id} id={id} {...props} />;
}

function TrustFormScreen() {
  const { data } = route.useRouteContext();
  const { id } = route.useParams();
  return (
    <SettingsUnder
      entry="apps"
      under={appsPaths.app(id)}
      title={useAppsTitle("trust")}
      signedIn={data !== null}
      Screen={Screen}
    />
  );
}
