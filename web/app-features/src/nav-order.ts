// SPDX-License-Identifier: AGPL-3.0-only

// The order of the navigation as the editor of the design system holds it (`NavOrder`: the ids of the places and its
// divider in one list), for the two screens that order it: the reader's own order in the settings and the server's
// default in the administrator's. The glyph and the name of each place are the app's (its navigation names them), so
// both screens are given them by their route.

import type { NavigationOrder, NavigationPlace } from "@my/app-data";
import { navOrderDivider, type NavOrderPlace } from "@my/design-system";

/** Every place of the navigation as the editor shows it, its glyph and its name as the navigation's item has them. */
export type NavigationPlaces = readonly (NavOrderPlace & { readonly id: NavigationPlace })[];

/** `order` as the editor's list: the bar's places, the divider, then the menu's. */
export const navOrderIds = (order: NavigationOrder): string[] => [...order.bar, navOrderDivider, ...order.menu];

/** The order the editor's list `ids` writes, with the places of `places` alone. */
export function navigationOrderOf(ids: readonly string[], places: NavigationPlaces): NavigationOrder {
  const known = new Map(places.map((p) => [p.id as string, p.id]));
  const at = ids.indexOf(navOrderDivider);
  const placesIn = (part: readonly string[]) =>
    part.flatMap((id) => {
      const place = known.get(id);
      return place === undefined ? [] : [place];
    });
  return at < 0
    ? { bar: placesIn(ids), menu: [] }
    : { bar: placesIn(ids.slice(0, at)), menu: placesIn(ids.slice(at + 1)) };
}
