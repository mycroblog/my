// SPDX-License-Identifier: AGPL-3.0-only

// Whether the shortcuts that are characters act on this device (#4353): they do with no choice kept, and off is kept on
// this device alone, so that it survives a reload and reaches every open tab of the app. Bun has no browser, so each
// test gets one of its own: a storage the tabs share and the window's events.

import { afterEach, beforeEach, expect, test } from "bun:test";
import { keepCharacterKeys, readCharacterKeys, watchCharacterKeys } from "./character-keys";

const key = "my:character-keys";

/** The globals a test's browser replaces, as they were before it. */
const replaced = ["window", "document", "localStorage", "addEventListener", "removeEventListener"];
const before = new Map(replaced.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));

/** The browser of a test: its storage, its window's events, and what the page's root was given. */
let browser: ReturnType<typeof install>;

function install() {
  const held = new Map<string, string>();
  const storage = {
    get length() {
      return held.size;
    },
    key: (index: number) => [...held.keys()][index] ?? null,
    getItem: (name: string) => held.get(name) ?? null,
    setItem: (name: string, value: string) => {
      held.set(name, value);
    },
    removeItem: (name: string) => {
      held.delete(name);
    },
    clear: () => {
      held.clear();
    },
  };
  const events = new EventTarget();
  // The root keeps every attribute it is given, through `setAttribute` or `dataset`.
  const attributes = new Map<string, string>();
  const dataset = new Proxy<Record<string, string>>(
    {},
    {
      get: (_target, member) => (typeof member === "string" ? attributes.get(`data-${member}`) : undefined),
      set: (_target, member, value) => {
        attributes.set(`data-${String(member)}`, String(value));
        return true;
      },
      deleteProperty: (_target, member) => {
        attributes.delete(`data-${String(member)}`);
        return true;
      },
    },
  );
  const root = {
    dataset,
    getAttribute: (attribute: string) => attributes.get(attribute) ?? null,
    setAttribute: (attribute: string, value: string) => {
      attributes.set(attribute, value);
    },
    removeAttribute: (attribute: string) => {
      attributes.delete(attribute);
    },
    hasAttribute: (attribute: string) => attributes.has(attribute),
  };
  const globals: Record<string, unknown> = {
    window: globalThis,
    document: { documentElement: root, defaultView: globalThis },
    localStorage: storage,
    addEventListener: events.addEventListener.bind(events),
    removeEventListener: events.removeEventListener.bind(events),
  };
  for (const [name, value] of Object.entries(globals))
    Object.defineProperty(globalThis, name, { configurable: true, writable: true, value });
  /** Says a change of the storage the tabs share as the browser says it to the tabs that did not make it. */
  const says = (changed: string | null, oldValue: string | null, newValue: string | null) => {
    events.dispatchEvent(
      Object.assign(new Event("storage"), {
        key: changed,
        oldValue,
        newValue,
        storageArea: storage,
        url: "https://my.example/settings/display",
      }),
    );
  };
  return {
    held,
    /** The attributes the page's root was given. */
    rootSays: () => [...attributes.keys()],
    /** Another tab of the app keeps the choice `on`: the storage the tabs share, and its event here. */
    otherTabKeeps(on: boolean) {
      const oldValue = held.get(key) ?? null;
      if (on) held.delete(key);
      else held.set(key, "off");
      says(key, oldValue, on ? null : "off");
    },
    /** Another tab keeps something else of the app's under `other`. */
    otherTabKeepsElse(other: string, value: string) {
      const oldValue = held.get(other) ?? null;
      held.set(other, value);
      says(other, oldValue, value);
    },
    /** The storage is emptied from another tab, which the browser says with no key. */
    otherTabClears() {
      held.clear();
      says(null, null, null);
    },
  };
}

beforeEach(() => {
  browser = install();
});

afterEach(() => {
  // What the module keeps between tests is the choice: back to none.
  keepCharacterKeys(true);
  for (const [name, descriptor] of before)
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else Reflect.deleteProperty(globalThis, name);
});

test("they act with nothing kept, and with a value it does not know", () => {
  expect(readCharacterKeys()).toBe(true);
  browser.held.set(key, "on");
  expect(readCharacterKeys()).toBe(true);
});

test("off is kept in the browser's storage alone, and on forgets the choice", () => {
  keepCharacterKeys(false);
  expect(readCharacterKeys()).toBe(false);
  expect([...browser.held]).toEqual([[key, "off"]]);

  keepCharacterKeys(true);
  expect(readCharacterKeys()).toBe(true);
  expect([...browser.held]).toEqual([]);
});

test("a choice is heard from this tab and from another, until the watcher stops", () => {
  const heard: boolean[] = [];
  const stop = watchCharacterKeys(() => heard.push(readCharacterKeys()));

  keepCharacterKeys(false);
  browser.otherTabKeeps(true);
  browser.otherTabKeeps(false);
  browser.otherTabClears();
  browser.otherTabKeepsElse("my:motion", "reduce");
  stop();
  keepCharacterKeys(false);

  expect(heard).toEqual([false, true, false, true]);
});
