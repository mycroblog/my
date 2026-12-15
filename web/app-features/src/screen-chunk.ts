// SPDX-License-Identifier: AGPL-3.0-only

// A screen fetched as a chunk of its own, for a route that shows one of many (the entries of the settings and of the
// staff's screens): its loader fetches the code beside the screen's data and the route waits for it, as the router does
// for the chunk of the route's own component, so that it is there once the screen shows. As with the router's, a fetch
// that failed is the screen's to throw, and the next opening of the route fetches again.

import { createElement, use, type ComponentType, type ReactNode } from "react";

/** A screen whose code `load` fetches: undefined once it is there; a failure is kept for the screen to throw. */
export type ScreenChunk<P> = ((props: P) => ReactNode) & { readonly load: () => Promise<void> | undefined };

/** The screen that `fetch` fetches. */
export function screenChunk<P extends object>(fetch: () => Promise<ComponentType<P>>): ScreenChunk<P> {
  let screen: ComponentType<P> | undefined;
  let loading: Promise<void> | undefined;
  let failed: { readonly error: unknown } | undefined;
  const load = () => {
    if (screen !== undefined) return undefined;
    failed = undefined;
    return (loading ??= fetch().then(
      (fetched) => {
        screen = fetched;
      },
      (error: unknown) => {
        failed = { error };
        loading = undefined;
      },
    ));
  };
  const show = (props: P): ReactNode => {
    if (failed !== undefined) throw failed.error;
    if (screen === undefined) {
      const fetching = load();
      if (fetching !== undefined) use(fetching);
    }
    return screen === undefined ? null : createElement(screen, props);
  };
  return Object.assign(show, { load });
}
