// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { keyboardInset, watchKeyboardInset } from "./keyboard-inset";

/** A phone of 800 px whose viewport, focus and time the test sets. */
function phone() {
  const events = { viewport: new Set<() => void>(), leave: new Set<() => void>(), back: new Set<() => void>() };
  const timers = new Set<() => void>();
  const hear = (listeners: Set<() => void>) => (l: () => void) => {
    listeners.add(l);
    return () => listeners.delete(l);
  };
  const viewport = {
    height: 800,
    offsetTop: 0,
    scale: 1,
    addEventListener: (_: string, l: () => void) => events.viewport.add(l),
    removeEventListener: (_: string, l: () => void) => events.viewport.delete(l),
  };
  const state = { writing: false, placed: 0 };
  const heard: { bottom: number; top: number }[] = [];
  const stop = watchKeyboardInset((inset) => heard.push(inset), {
    viewport: viewport as never,
    layoutHeight: () => 800,
    writing: () => state.writing,
    onLeave: hear(events.leave),
    onReturn: hear(events.back),
    placeAgain: () => {
      state.placed += 1;
      viewport.offsetTop = 0;
    },
    after: (_, l) => hear(timers)(l),
  });
  const fire = (name: keyof typeof events) => {
    for (const l of events[name]) l();
  };
  const settle = () => {
    for (const l of [...timers]) l();
    timers.clear();
  };
  return { viewport, state, heard, stop, fire, settle, events, timers };
}

test("the keyboard covers the layout height the visual viewport lost under its offset, never below 0", () => {
  const at = (height: number, offsetTop: number) => keyboardInset(800, { height, offsetTop, scale: 1 }, true);
  expect(at(800, 0)).toEqual({ bottom: 0, top: 0 });
  expect(at(500, 0)).toEqual({ bottom: 300, top: 0 });
  expect(at(500, 100)).toEqual({ bottom: 200, top: 100 });
  expect(at(900, 0)).toEqual({ bottom: 0, top: 0 });
});

test("no height is the keyboard's with no field focused, nor from a viewport without a height", () => {
  expect(keyboardInset(800, { height: 300, offsetTop: 0, scale: 1 }, false)).toEqual({ bottom: 0, top: 0 });
  expect(keyboardInset(800, { height: 0, offsetTop: 0, scale: 1 }, true)).toEqual({ bottom: 0, top: 0 });
});

test("where a reader has panned to in a zoomed page is not an offset", () => {
  expect(keyboardInset(800, { height: 400, offsetTop: 200, scale: 2 }, false).top).toBe(0);
});

test("it tells the inset at once and on each change, and stops when asked", () => {
  const p = phone();
  p.state.writing = true;
  p.viewport.height = 480;
  p.fire("viewport");
  p.fire("viewport");
  expect(p.heard).toEqual([
    { bottom: 0, top: 0 },
    { bottom: 320, top: 0 },
  ]);
  p.fire("leave");
  p.stop();
  expect([p.events.viewport.size, p.events.leave.size, p.events.back.size, p.timers.size]).toEqual([0, 0, 0, 0]);
});

test("a size and an offset left after the field lost the focus are given back, without an event of the viewport", () => {
  const p = phone();
  p.state.writing = true;
  Object.assign(p.viewport, { height: 480, offsetTop: 60 });
  p.fire("viewport");
  expect(p.heard.at(-1)).toEqual({ bottom: 260, top: 60 });
  p.state.writing = false;
  p.fire("leave");
  p.settle();
  expect(p.state.placed).toBe(1);
  expect(p.heard.at(-1)).toEqual({ bottom: 0, top: 0 });
});

test("the focus that goes to another field keeps the keyboard's height and moves nothing", () => {
  const p = phone();
  p.state.writing = true;
  Object.assign(p.viewport, { height: 480, offsetTop: 60 });
  p.fire("viewport");
  p.fire("leave");
  p.settle();
  expect(p.state.placed).toBe(0);
  expect(p.heard.at(-1)).toEqual({ bottom: 260, top: 60 });
});

test("it is measured again when the reader comes back, at once and once settled", () => {
  const p = phone();
  p.state.writing = true;
  p.viewport.height = 480;
  p.fire("back");
  expect(p.heard.at(-1)).toEqual({ bottom: 320, top: 0 });
  p.viewport.height = 800;
  p.settle();
  expect(p.heard.at(-1)).toEqual({ bottom: 0, top: 0 });
});

test("without a visual viewport it tells nothing", () => {
  const heard: unknown[] = [];
  watchKeyboardInset((inset) => heard.push(inset), { viewport: null })();
  expect(heard).toEqual([]);
});
