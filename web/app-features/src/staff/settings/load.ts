// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the routes of the server's settings read: in a module apart from the screens, whose code loads
// only when one opens, since the app loads the loaders with the page.

import { loadAdminBrands, loadAdminSettings, loadTranslationProviders, type AppData } from "@my/app-data";

/** Reads what the page of `topic` shows, for its route's loader. */
export async function loadAdminSettingsTopic(data: AppData, topic: string): Promise<void> {
  await (topic === "branding" ? loadAdminBrands(data) : loadAdminSettings(data));
}

/** Reads what the screen shows, for the route's loader. */
export async function loadTranslationSettings(data: AppData): Promise<void> {
  await Promise.all([loadAdminSettings(data), loadTranslationProviders(data)]);
}
