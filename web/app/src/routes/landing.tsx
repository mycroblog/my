// SPDX-License-Identifier: AGPL-3.0-only

// The landing page at an address of its own, /landing, for everyone, signed in or not and on a one-person server too:
// what a visitor sees at / (shell/landing.tsx), which / does not show a signed-in reader. It stands without the shell
// (__root.tsx).

import { createFileRoute } from "@tanstack/react-router";
import { Landing } from "../shell/landing";

export const Route = createFileRoute("/landing")({
  component: LandingScreen,
  // A page of its own opens at its top.
  staticData: { scroll: "top" },
});

function LandingScreen() {
  const { data, config } = Route.useRouteContext();
  return <Landing serverName={config.instanceName} signedIn={data !== null} />;
}
