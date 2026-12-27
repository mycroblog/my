// SPDX-License-Identifier: AGPL-3.0-only

// An app the reader registered, at /settings/apps/{id}, a screen under the settings' Apps (ADR-0090 §1): its client
// ID, a new secret, the way to a token of it, its trust policies, its settings and deleting it. Back, in its head, goes to Apps. Without a
// session it asks the reader to sign in. The screen that issues its token (settings.apps.$id_.token.tsx) is a route
// of its own.

import { loadOwnAppTrusts, OwnApp, useOwnAppTitle, type SettingsSubProps } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { SettingsUnder } from "../shell/settings";

export const Route = createFileRoute("/settings/apps/$id")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadOwnAppTrusts(data, params.id));
  },
  component: AppScreen,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/settings/apps/$id");

/** The screen of the app the address names. */
function Screen(props: SettingsSubProps) {
  const { id } = route.useParams();
  return <OwnApp key={id} id={id} {...props} />;
}

/** The screen under the app's name, for a signed-in reader, whose apps alone are read. */
function Titled() {
  const { id } = route.useParams();
  return <SettingsUnder entry="apps" title={useOwnAppTitle(id)} signedIn Screen={Screen} />;
}

function AppScreen() {
  const { data } = route.useRouteContext();
  // Without a session nothing of the reader's is read: the title is the settings' own.
  return data === null ? <SettingsUnder entry="apps" title="" signedIn={false} Screen={Screen} /> : <Titled />;
}
