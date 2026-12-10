// SPDX-License-Identifier: AGPL-3.0-only

// The landing page's renderers (src/tour.tsx) for their tests, with the names of every scene and every locale the
// site draws them in.

import type { SceneName } from "../tour";
import { translationLocales } from "../translations";

export { renderClosing, renderHero, renderSection, renderTiles } from "../tour";

const named: Record<SceneName, true> = {
  talk: true,
  voice: true,
  event: true,
  fediverse: true,
  phone: true,
  moderation: true,
  supporters: true,
  books: true,
  scale: true,
  extend: true,
};

/** Every scene a section of the tour can draw, in the tour's order. */
export const scenes = Object.keys(named).filter((name): name is SceneName => name in named);

/** Every locale the site is published in: English, then its translations. */
export const locales: readonly string[] = ["en", ...translationLocales];
