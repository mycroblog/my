// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, expect, test } from "bun:test";
import { runsOnAppleMobile, runsOnMobile } from "./device";

const real = Object.getOwnPropertyDescriptor(globalThis, "navigator");
afterEach(() => {
  if (real === undefined) Reflect.deleteProperty(globalThis, "navigator");
  else Object.defineProperty(globalThis, "navigator", real);
});

test.each([
  ["an iPhone", { platform: "iPhone", maxTouchPoints: 5 }, true, true],
  ["an iPad that says it is a Mac", { platform: "MacIntel", maxTouchPoints: 5 }, true, true],
  ["a Mac", { platform: "MacIntel", maxTouchPoints: 0 }, false, false],
  [
    "an Android phone",
    { platform: "Linux armv81", maxTouchPoints: 5, userAgent: "Mozilla/5.0 (Linux; Android 15; Pixel 8)" },
    false,
    true,
  ],
  [
    "a Windows laptop with a touch screen",
    { platform: "Win32", maxTouchPoints: 10, userAgent: "Mozilla/5.0 (Windows NT 10.0)" },
    false,
    false,
  ],
  ["no browser", undefined, false, false],
] as const)("%s", (_, navigator, apple, mobile) => {
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: navigator });
  expect([runsOnAppleMobile(), runsOnMobile()]).toEqual([apple, mobile]);
});
