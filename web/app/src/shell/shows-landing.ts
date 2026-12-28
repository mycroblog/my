// SPDX-License-Identifier: AGPL-3.0-only

// Whether the landing page is shown, apart from the page itself (landing.tsx), whose code only the routes that show it
// load: the root, which every page loads, asks this one.

import { useInstance } from "@my/app-data";
import { useRouterState } from "@tanstack/react-router";

/**
 * Whether the router shows the landing page: its own route (routes/landing.tsx), or, to a visitor of a server that is
 * not one person's, / (routes/index.tsx). It goes by the matches the router renders, not by its location, as the
 * welcome step's (`useShowsWelcome`): the page stays outside the frame until the next screen is there.
 */
export function useShowsLanding(signedIn: boolean): boolean {
  const operator = useInstance()?.single_user_account;
  const shown = useRouterState({ select: (state) => state.matches.at(-1)?.routeId });
  return shown === "/landing" || (shown === "/" && !signedIn && operator === undefined);
}
