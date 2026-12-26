// SPDX-License-Identifier: AGPL-3.0-only

// Whether a reader keeps the composer on the timelines (#4214): off with no choice kept, or on, kept on this device alone, as
// the colour scheme is, so that it survives a reload and reaches every open tab of the app; the page's root says
// nothing of it. Bun has no browser, so each test gets one of its own: a storage the tabs share, the window's events
// and a document whose root would show an attribute put on it.

import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import { keepComposerOnScreen, readComposerOnScreen, watchComposerOnScreen } from "./composer-on-screen";

const key = "my:composer-on-screen";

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
      if (on) held.set(key, "on");
      else held.delete(key);
      says(key, oldValue, on ? "on" : null);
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
  keepComposerOnScreen(false);
  for (const [name, descriptor] of before)
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else Reflect.deleteProperty(globalThis, name);
});

describe("the choice is kept on this device", () => {
  test("with nothing kept, the composer is not kept on Home", () => {
    expect(readComposerOnScreen()).toBe(false);
  });

  test("on, kept in the browser's storage, is read as on, as after a reload", () => {
    browser.held.set(key, "on");

    expect(readComposerOnScreen()).toBe(true);
  });

  test("a value it does not know reads as off", () => {
    for (const value of ["off", "true", "1", "ON", "yes", ""]) {
      browser.held.set(key, value);

      expect([value, readComposerOnScreen()]).toEqual([value, false]);
    }
  });

  test("on is kept in the browser's storage as `on`, and read again from it", () => {
    keepComposerOnScreen(true);

    expect(browser.held.get(key)).toBe("on");
    expect(readComposerOnScreen()).toBe(true);
  });

  test("off forgets the choice: nothing is left in the storage", () => {
    keepComposerOnScreen(true);

    keepComposerOnScreen(false);

    expect(browser.held.has(key)).toBe(false);
    expect(readComposerOnScreen()).toBe(false);
  });

  test("it keeps nothing else, and says nothing on the page's root", () => {
    keepComposerOnScreen(true);

    expect([...browser.held.keys()]).toEqual([key]);
    expect(browser.rootSays()).toEqual([]);

    keepComposerOnScreen(false);

    expect([...browser.held.keys()]).toEqual([]);
    expect(browser.rootSays()).toEqual([]);
  });
});

describe("watching the choice", () => {
  test("a choice kept in this tab is heard at once, until the watcher stops", () => {
    let heard = 0;
    const stop = watchComposerOnScreen(() => {
      heard += 1;
    });

    keepComposerOnScreen(true);
    expect(heard).toBe(1);

    stop();
    keepComposerOnScreen(false);
    expect(heard).toBe(1);
  });

  test("each watcher hears it, and one that stops leaves the other listening", () => {
    const heard: string[] = [];
    const stopFirst = watchComposerOnScreen(() => heard.push("first"));
    const stopSecond = watchComposerOnScreen(() => heard.push("second"));

    keepComposerOnScreen(true);
    stopFirst();
    keepComposerOnScreen(false);
    stopSecond();

    expect(heard).toEqual(["first", "second", "second"]);
  });

  test("a choice another tab keeps is heard here, and read as the other tab kept it", () => {
    const heard: boolean[] = [];
    const stop = watchComposerOnScreen(() => heard.push(readComposerOnScreen()));

    browser.otherTabKeeps(true);
    browser.otherTabKeeps(false);
    stop();
    browser.otherTabKeeps(true);

    expect(heard).toEqual([true, false]);
  });

  test("a storage emptied from another tab is heard, and read as off", () => {
    keepComposerOnScreen(true);
    const heard: boolean[] = [];
    const stop = watchComposerOnScreen(() => heard.push(readComposerOnScreen()));

    browser.otherTabClears();
    stop();

    expect(heard).toEqual([false]);
  });

  test("what another tab keeps under another key is not heard", () => {
    let heard = 0;
    const stop = watchComposerOnScreen(() => {
      heard += 1;
    });

    browser.otherTabKeepsElse("my:motion", "reduce");
    stop();

    expect(heard).toBe(0);
  });
});
