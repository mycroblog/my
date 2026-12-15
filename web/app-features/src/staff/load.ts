// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the administration's own routes read: in a module apart from the screens, whose code loads only
// when one opens, since the app loads the loaders with the page.

import {
  loadAdminLoginProviders,
  loadAdminOAuthClients,
  loadAdminRelays,
  loadAdminRules,
  loadAdminSettings,
  loadOAuthHostDenials,
  oAuthClientRegistrations,
  type AppData,
  type OAuthClientRegistration,
} from "@my/app-data";
import type { StaffSearch } from "./entries";
import { cursorOf } from "./address";

/** Reads the texts, for the route's loader of a document's page. */
export const loadAdminDocument = (data: AppData): Promise<void> => loadAdminSettings(data);

/** Reads the providers, for the routes' loaders. */
export const loadLoginProviders = (data: AppData): Promise<void> => loadAdminLoginProviders(data);

/** The way of registration the address's query keeps the list to; every way where it names none. */
export const registrationOf = (search: StaffSearch): OAuthClientRegistration | undefined =>
  oAuthClientRegistrations.find((r) => r === search["registration"]);

/** Reads the page of the apps the address asks for, for the loader. */
export const loadOAuthApps = (data: AppData, search: StaffSearch): Promise<void> =>
  loadAdminOAuthClients(data, { registration: registrationOf(search), cursor: cursorOf(search) });

/** Reads the page of the denied hosts the address asks for, for the route's loader. */
export const loadOAuthHosts = (data: AppData, search: StaffSearch): Promise<void> =>
  loadOAuthHostDenials(data, cursorOf(search));

/** Reads the relays, for the routes' loaders. */
export const loadRelays = (data: AppData): Promise<void> => loadAdminRelays(data);

/** Reads the rules, for the routes' loaders. */
export const loadRules = (data: AppData): Promise<void> => loadAdminRules(data);
