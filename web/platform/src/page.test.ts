// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { watchPageReturn } from "./page";

/**
 * A page of its own: its document and window, whose visibility the test sets, and how many times the reader came
 * back to it as watchPageReturn tells.
 */
function fakePage() {
  const doc = new EventTarget();
  const win = new EventTarget();
  const s = { visible: true, returns: 0 };
  const stop = watchPageReturn(
    () => {
      s.returns += 1;
    },
    doc,
    win,
    () => s.visible,
  );
  const show = (visible: boolean) => {
    s.visible = visible;
    doc.dispatchEvent(new Event("visibilitychange"));
  };
  const focus = () => win.dispatchEvent(new Event("focus"));
  return { s, stop, show, focus };
}

test("the reader comes back when the page becomes visible, not when it is hidden", () => {
  const { s, stop, show } = fakePage();
  show(false);
  expect(s.returns).toBe(0);
  show(true);
  expect(s.returns).toBe(1);
  stop();
});

test("the reader comes back when the page's window gets the focus", () => {
  const { s, stop, focus } = fakePage();
  focus();
  expect(s.returns).toBe(1);
  stop();
});

test("once stopped, neither the page becoming visible nor the focus calls the listener", () => {
  const { s, stop, show, focus } = fakePage();
  stop();
  show(false);
  show(true);
  focus();
  expect(s.returns).toBe(0);
});
