// SPDX-License-Identifier: AGPL-3.0-only

// The links of the landing page's components (DocLinks.astro, TourSection.astro) to the site's documents.
// starlight-links-validator does not see the links of a component, so a document without a page fails the build here.

import { getEntry } from "astro:content";
import { isPublished, siteLink, slugOf } from "./published";
import { localeOf, localeSegment } from "./translations";

/**
 * The URL of the document at the repository path `path` (or a file of sitePages), from the landing page at `pathname`:
 * the page of that page's locale, which is the English page where the locale has no translation. Read from the URL, not
 * Starlight's route, since the llms-full.txt of the site renders the landing page outside a route. An address outside
 * the site (`https:`) stays as it is.
 */
export async function landingLink(path: string, pathname: string): Promise<string> {
  if (/^[a-z][a-z0-9+.-]*:/i.test(path)) return path;
  if (isPublished(path) && (await getEntry("docs", slugOf(path))) === undefined) {
    throw new Error(`the landing page links ${path}, which has no page`);
  }
  const translation = localeOf(pathname);
  return siteLink(path, translation === undefined ? undefined : localeSegment(translation));
}

/**
 * Whether the landing page is rendered as words alone, for the plain-text forms of the site (src/llms-txt.ts), which
 * render it outside a route: a scene is a picture, and says nothing there.
 */
export const wordsAlone = (pathname: string): boolean => pathname.endsWith(".txt");
