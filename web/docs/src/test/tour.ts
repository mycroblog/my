// SPDX-License-Identifier: AGPL-3.0-only

// The landing page's renderers (src/tour.tsx) for their tests, with the names of every scene and every locale the
// site draws them in.

import { mock } from "bun:test";
import * as mykit from "../../../../pkg/mykit/ts/src/index";
import type { SceneName } from "../tour";
import { translationLocales } from "../translations";

// The web app's parts ask for the client library by its package's name, which resolves to its sources under a
// condition (`@mycroblog/source`) that the site's build sets and its tests' command does not: name the sources here,
// before the renderers load.
mock.module("@mycroblog/mykit", () => mykit);

export const { renderClosing, renderHero, renderSection, renderTiles } = await import("../tour");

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
