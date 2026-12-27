// SPDX-License-Identifier: AGPL-3.0-only

// A trust policy of an app the reader registered, at /settings/apps/{id}/trusts/{trustId}, a screen under that app's
// (ADR-0090 §20): what it accepts and gives, its latest attempts, and deleting it. Back, in its head, goes to the app's
// screen. Without a session it asks the reader to sign in.

import { appsPaths, AppTrustScreen, loadOwnAppTrusts, useAppTrustTitle, type SettingsSubProps } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { SettingsUnder } from "../shell/settings";

export const Route = createFileRoute("/settings/apps/$id_/trusts/$trustId")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadOwnAppTrusts(data, params.id));
  },
  component: TrustScreen,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/settings/apps/$id_/trusts/$trustId");

/** The screen of the trust policy the address names. */
function Screen(props: SettingsSubProps) {
  const { id, trustId } = route.useParams();
  return <AppTrustScreen key={trustId} id={id} trustId={trustId} {...props} />;
}

/** The screen under the policy's name, for a signed-in reader, whose apps alone are read. */
function Titled() {
  const { id, trustId } = route.useParams();
  return (
    <SettingsUnder
      entry="apps"
      under={appsPaths.app(id)}
      title={useAppTrustTitle(id, trustId)}
      signedIn
      Screen={Screen}
    />
  );
}

function TrustScreen() {
  const { data } = route.useRouteContext();
  // Without a session nothing of the reader's is read: the title is the settings' own.
  return data === null ? <SettingsUnder entry="apps" title="" signedIn={false} Screen={Screen} /> : <Titled />;
}
