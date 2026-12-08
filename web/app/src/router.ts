// SPDX-License-Identifier: AGPL-3.0-only

// The router (ADR-0025 §1, ADR-0028 §6): file-based routes from src/routes, compiled into routeTree.gen.ts by the
// TanStack Router plugin of vite.config.ts, and by scripts/routes.ts before tsc, the lint and the tests. TanStack
// Query is the one cache of server data, so the router keeps none of its own.

import type { AppData } from "@my/app-data";
import { routerTransitions } from "@my/design-system";
import { settleSkippedTransitions, supportsViewTransitions } from "@my/platform";
import { createBrowserHistory, createMemoryHistory, createRouter } from "@tanstack/react-router";
import type { RuntimeConfig } from "./config";
import type { ScreenScroll } from "./shell/scroll";
import { routeTree } from "./routeTree.gen";
import { navigationKind } from "./transitions";

/**
 * What every route reads: the session's data (null without a session), the instance's configuration, how the app is
 * left for a page that loads anew (`leave`: signing out), and the query of the address as it was written (`query`,
 * with its `?`), which the router's own search, parsed as JSON and written again, is not: it rounds an ID of 19
 * digits and makes a number of `text=2026`.
 */
export type RouterContext = {
  data: AppData | null;
  config: RuntimeConfig;
  leave: (href: string) => void;
  query: () => string;
};

export type AppRouterOptions = Omit<RouterContext, "leave" | "query"> & {
  /**
   * The path to start at in a history of the router's own, apart from the page's address (a screen's story);
   * without it the router follows the browser's history.
   */
  at?: string;
  /**
   * Leaves the app for `href`: a load of that page by default; a simulation of the app, which no page load may end,
   * gives its own.
   */
  leave?: (href: string) => void;
};

export function createAppRouter({
  data,
  config,
  at,
  leave = (href) => {
    location.assign(href);
  },
}: AppRouterOptions) {
  // A navigation that skips the previous one's transition leaves no unhandled rejection.
  settleSkippedTransitions();
  const history = at === undefined ? createBrowserHistory() : createMemoryHistory({ initialEntries: [at] });
  return createRouter({
    routeTree,
    context: { data, config, leave, query: () => history.location.search },
    history,
    // Every match is stale at once, so that a screen entered again runs its loader, which starts reading again what a
    // write marked stale (screen-load.ts). Not 0: a wall clock that steps back would make a match look fresh.
    defaultStaleTime: Number.NEGATIVE_INFINITY,
    defaultPreloadStaleTime: Number.NEGATIVE_INFINITY,
    // Every navigation moves the screen by its kind (transitions.ts).
    defaultViewTransition: routerTransitions(navigationKind, supportsViewTransitions()),
    // The page's position is the screens' (shell/scroll.ts): the router neither restores it nor resets it.
    scrollRestoration: () => false,
  });
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
  // What every route declares about itself.
  interface StaticDataRouteOption {
    /**
     * Whether the screen brings back the position it was left at, opens at the top, or brings it back on going back
     * alone (ADR-0025 §4, shell/scroll.ts).
     */
    scroll: ScreenScroll;
  }
}
