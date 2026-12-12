// SPDX-License-Identifier: AGPL-3.0-only

// The auth entry (ADR-0028 §4, ADR-0090 §16): the sign-in, registration and consent screens, each a full page load of
// the Go server's shell (internal/interface/authpages) with the screen's data in its data block and the locale and
// direction on its <html>, under the shell's own Content-Security-Policy. It renders the screen and moves the focus to
// what the server refused, in the strings of its locale alone, and nothing else: no router, no session, no Service Worker; its forms post to the server.

import "@my/design-system/styles.css";
import "@my/design-system/emoji.css";
import "@my/design-system/noto-sans.css";
import "@my/design-system/cjk.css";
import { AuthScreen, parseAuthPage, type AuthPage } from "@my/app-features";
import { hasStrings, loadStrings } from "@my/app-features/strings";
import { claimPressableStyle, I18nProvider } from "@my/design-system";
import { StrictMode, useEffect } from "react";
import { createRoot } from "react-dom/client";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";
import { focusOnLoad } from "./focus";
import { atMost } from "./limit";

const page = parseAuthPage(document.getElementById("auth")?.textContent ?? null);
const locale = document.documentElement.lang || "en";
/** How long the strings may take before the page shows in en, until they come. */
const stringsLimitMs = 10_000;
// The strings of the page's locale before the first paint, the other locales' never; one that fails reads en.
const strings = loadStrings(locale);
await atMost(stringsLimitMs, strings);

/** The screen, which takes the focus to the server's refusal once it is on the page. */
function Entry({ page }: { page: AuthPage }) {
  useEffect(() => {
    focusOnLoad(document);
  }, []);
  return <AuthScreen page={page} wordmark={{ light: wordmarkLight, dark: wordmarkDark }} />;
}

const element = document.getElementById("root");
if (!element) throw new Error("the shell has no #root");
claimPressableStyle();
const root = createRoot(element);
const show = (shown: string) => {
  root.render(
    <StrictMode>
      <I18nProvider locale={shown}>
        <Entry page={page} />
      </I18nProvider>
    </StrictMode>,
  );
};
if (hasStrings(locale)) show(locale);
else {
  show("en");
  // Strings that come late: the screen turns to its locale in place, with what was typed in it.
  strings.then(
    () => {
      show(locale);
    },
    () => undefined,
  );
}
