// SPDX-License-Identifier: AGPL-3.0-only

// Which kind of device the page runs on, for what its system does to a page and no feature of the browser tells.

type Device = { platform?: string; maxTouchPoints?: number; userAgent?: string };

const device = () => (globalThis as unknown as { navigator?: Device }).navigator;

/** Whether the device is an iPhone or an iPad, in any browser. */
export function runsOnAppleMobile(): boolean {
  const { platform = "", maxTouchPoints = 0 } = device() ?? {};
  // An iPad says it is a Mac, with a touch screen that no Mac has.
  return /iphone|ipad|ipod/i.test(platform) || (/mac/i.test(platform) && maxTouchPoints > 1);
}

/** Whether the device runs iOS, iPadOS or Android, which stop a page in the background or behind the screen lock. */
export function runsOnMobile(): boolean {
  return runsOnAppleMobile() || /\bAndroid\b/.test(device()?.userAgent ?? "");
}
