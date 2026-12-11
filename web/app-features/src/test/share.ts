// SPDX-License-Identifier: AGPL-3.0-only

// The device's share sheet and clipboard, for the tests of a screen's Share (#4055): neither simulation has a share
// sheet, and what happy-dom's clipboard answers is not the test's to choose. Each stand-in records what it was given,
// answers as the test says, and is gone when the test ends. The app's route tests have the same stand-in
// (web/app/src/test/share.ts): this package does not export its test helpers.

import { onTestFinished } from "bun:test";

/** How the share sheet answers: the reader shared, dismissed it, or it failed for another reason. */
export type SheetAnswer = "shared" | "dismissed" | "failed";

/** How the clipboard answers a write: it took the text, refused it, or the device has no clipboard. */
export type ClipboardAnswer = "copies" | "refuses" | "none";

/** What the device was given: the share sheet's data, and the clipboard's text, each in its order. */
export type SharedOnDevice = { sheet: ShareData[]; copied: string[] };

/**
 * Puts `value` in the navigator's `key` until the test ends; `undefined` leaves the navigator without it, as it is
 * where the simulation has none.
 */
function stand(key: "share" | "clipboard", value: unknown): void {
  // The browser's navigator, reached as a stub reaches it: only @my/platform reads the platform's globals in the app.
  const browser = Reflect.get(globalThis, "navigator") as object;
  if (value === undefined && !(key in browser)) return;
  Object.defineProperty(browser, key, { value, configurable: true, writable: true });
  onTestFinished(() => {
    Reflect.deleteProperty(browser, key);
  });
}

/**
 * A device with a share sheet that answers `sheet` (none when `undefined`) and a clipboard that answers `clipboard`,
 * until the test ends. Call it after the render: `userEvent.setup()` puts a clipboard of its own in the navigator's,
 * which the screen would write to instead.
 */
export function device({
  sheet,
  clipboard = "copies",
}: {
  sheet?: SheetAnswer;
  clipboard?: ClipboardAnswer;
}): SharedOnDevice {
  const seen: SharedOnDevice = { sheet: [], copied: [] };
  stand(
    "share",
    sheet === undefined
      ? undefined
      : (data: ShareData) => {
          seen.sheet.push(data);
          if (sheet === "dismissed") return Promise.reject(new DOMException("Share canceled", "AbortError"));
          if (sheet === "failed") return Promise.reject(new DOMException("Share failed", "NotAllowedError"));
          return Promise.resolve();
        },
  );
  stand(
    "clipboard",
    clipboard === "none"
      ? undefined
      : {
          writeText: (text: string) => {
            seen.copied.push(text);
            return clipboard === "refuses"
              ? Promise.reject(new DOMException("Write refused", "NotAllowedError"))
              : Promise.resolve();
          },
        },
  );
  return seen;
}
