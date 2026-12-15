// SPDX-License-Identifier: AGPL-3.0-only

// What the loaders of the closure's routes read: in a module apart from the screens, whose code loads only when one
// opens, since the app loads the loaders with the page.

import { loadAdminClosure, loadClosureCheck, type AppData } from "@my/app-data";

/** Reads the closure and what closing would end, for the route's loader. */
export const loadClosureClose = (data: AppData): Promise<void> => loadClosureCheck(data);

/** Reads the closure, for the route's loader. */
export const loadClosure = (data: AppData): Promise<void> => loadAdminClosure(data);
