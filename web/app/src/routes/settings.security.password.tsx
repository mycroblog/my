// SPDX-License-Identifier: AGPL-3.0-only

// The password, at /settings/security/password, a screen under the settings' Security (FR-002): changing it, or
// setting one for an account that has none; removing it is a row of Security itself. Back, in its head, goes to
// Security. Without a session it asks the reader to sign in.

import { loadSecuritySettings, SecurityPassword, useSecurityTitle } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { SettingsUnder } from "../shell/settings";

export const Route = createFileRoute("/settings/security/password")({
  loader: ({ context }) => {
    screenLoad(context, loadSecuritySettings);
  },
  component: PasswordScreen,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/settings/security/password");

function PasswordScreen() {
  const { data } = route.useRouteContext();
  return (
    <SettingsUnder
      entry="security"
      title={useSecurityTitle("password")}
      signedIn={data !== null}
      Screen={SecurityPassword}
    />
  );
}
