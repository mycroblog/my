// SPDX-License-Identifier: AGPL-3.0-only

// What the loader of the theme's routes reads: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { loadAdminTheme, type AppData } from "@my/app-data";

/** Reads the theme, for the route's loader. */
export const loadTheme = (data: AppData): Promise<void> => loadAdminTheme(data);
