// SPDX-License-Identifier: AGPL-3.0-only

// The app under the I18nProvider of the browser's locale, which the entry places (ADR-0025 §3, §4): the server's data
// (the session's when there is a session, else a visitor's, which reads what the server shows everyone), the reader's
// language and time zone over everything it shows (reader.tsx), the keymap's shortcuts, named for the reader's
// keyboard, with the keys the reader chose on this device, those that are characters only while they keep them on, the router's screens, and over them, once the session ended elsewhere and the page the app left for does not
// come, what is left to do (sign-out.tsx). It holds no state and fetches nothing of its own.

import { AppDataProvider, type AppData } from "@my/app-data";
import { applyChoices, parseChoices, ShortcutProvider } from "@my/design-system";
import {
  keepCharacterKeys,
  namesCommandKey,
  readCharacterKeys,
  readShortcutKeys,
  watchCharacterKeys,
  watchShortcutKeys,
} from "@my/platform";
import { RouterProvider } from "@tanstack/react-router";
import { useMemo, useSyncExternalStore } from "react";
import { keymap } from "./keymap";
import { Reader } from "./reader";
import type { createAppRouter } from "./router";
import { SignedOutOffer } from "./sign-out";

const mac = namesCommandKey();

export function AppRoot({
  router,
  visitor,
  unasked = false,
}: {
  router: ReturnType<typeof createAppRouter>;
  visitor: AppData;
  /** The server could not say whether the browser has a session: the app shows as signed out without knowing it. */
  unasked?: boolean;
}) {
  const { data, leave } = router.options.context;
  const characters = useSyncExternalStore(watchCharacterKeys, readCharacterKeys, () => true);
  const chosen = useSyncExternalStore(watchShortcutKeys, readShortcutKeys, () => null);
  const inForce = useMemo(() => applyChoices(keymap, parseChoices(chosen)).keymap, [chosen]);
  return (
    <AppDataProvider data={data ?? visitor}>
      <Reader signedIn={data !== null} unasked={unasked}>
        <ShortcutProvider keymap={inForce} mac={mac} characters={{ on: characters, onChange: keepCharacterKeys }}>
          <RouterProvider router={router} />
        </ShortcutProvider>
        <SignedOutOffer data={data} leave={leave} />
      </Reader>
    </AppDataProvider>
  );
}
