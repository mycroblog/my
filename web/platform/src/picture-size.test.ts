// SPDX-License-Identifier: AGPL-3.0-only

// How large a reader has a post's pictures drawn (#4213): Large, the size with no choice kept, or Small, kept on this
// device alone, as the colour scheme and the motion are, so that it survives a reload and reaches every open tab of the
// app; the page's root says Small, and says nothing for Large. Bun has no browser, so each test gets one of its own: a
// storage the tabs share, the window's events and a document whose root the choice is put on.

import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import {
  followPictureSizeChoice,
  keepPictureSizeChoice,
  readPictureSizeChoice,
  watchPictureSizeChoice,
  type PictureSizeChoice,
} from "./picture-size";

const key = "my:picture-size";

/** The globals a test's browser replaces, as they were before it. */
const replaced = ["window", "document", "localStorage", "addEventListener", "removeEventListener"];
const before = new Map(replaced.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));

/** A document whose root keeps its attributes, read and written as attributes or through `dataset`. */
function page() {
  const attributes = new Map<string, string>();
  const name = (member: string) => `data-${member.replace(/[A-Z]/g, (letter) => `-${letter.toLowerCase()}`)}`;
  const dataset = new Proxy<Record<string, string>>(
    {},
    {
      get: (_target, member) => (typeof member === "string" ? attributes.get(name(member)) : undefined),
      set: (_target, member, value) => {
        attributes.set(name(String(member)), String(value));
        return true;
      },
      deleteProperty: (_target, member) => {
        attributes.delete(name(String(member)));
        return true;
      },
      has: (_target, member) => typeof member === "string" && attributes.has(name(member)),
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
  const doc = { documentElement: root, defaultView: globalThis };
  return {
    doc: doc as unknown as Document,
    /** The root's `data-picture-size`, or null without one. */
    size: () => attributes.get("data-picture-size") ?? null,
  };
}

/** The browser of a test: its storage, its window's events, and the page of this tab. */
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
  const shown = page();
  const globals: Record<string, unknown> = {
    window: globalThis,
    document: shown.doc,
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
    page: shown,
    /** Another tab of the app keeps `choice`: the storage the tabs share, and its event here. */
    otherTabKeeps(choice: PictureSizeChoice) {
      const oldValue = held.get(key) ?? null;
      if (choice === "large") held.delete(key);
      else held.set(key, choice);
      says(key, oldValue, choice === "large" ? null : choice);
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
  keepPictureSizeChoice("large");
  for (const [name, descriptor] of before)
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else Reflect.deleteProperty(globalThis, name);
});

describe("the choice is kept on this device", () => {
  test("with nothing kept, the pictures are large", () => {
    expect(readPictureSizeChoice()).toBe("large");
  });

  test("small kept in the browser's storage is read as small, as after a reload", () => {
    browser.held.set(key, "small");

    expect(readPictureSizeChoice()).toBe("small");
  });

  test("a value it does not know reads as large", () => {
    for (const value of ["medium", "large", "SMALL", ""]) {
      browser.held.set(key, value);

      expect([value, readPictureSizeChoice()]).toEqual([value, "large"]);
    }
  });

  test("Small is kept in the browser's storage, and read again from it", () => {
    keepPictureSizeChoice("small");

    expect(browser.held.get(key)).toBe("small");
    expect(readPictureSizeChoice()).toBe("small");
  });

  test("Large forgets the choice: nothing is left in the storage", () => {
    keepPictureSizeChoice("small");

    keepPictureSizeChoice("large");

    expect(browser.held.has(key)).toBe(false);
    expect(readPictureSizeChoice()).toBe("large");
  });
});

describe("the page's root says the size", () => {
  test("keeping Small says it on this tab's page at once, and Large takes it away", () => {
    expect(browser.page.size()).toBeNull();

    keepPictureSizeChoice("small");
    expect(browser.page.size()).toBe("small");

    keepPictureSizeChoice("large");
    expect(browser.page.size()).toBeNull();
  });

  test("with nothing kept, a page that follows the choice says nothing", () => {
    const shown = page();

    followPictureSizeChoice(shown.doc);

    expect(shown.size()).toBeNull();
  });

  test("a choice kept in a reload's storage applies from the first", () => {
    browser.held.set(key, "small");
    const shown = page();

    followPictureSizeChoice(shown.doc);

    expect(shown.size()).toBe("small");
  });

  test("a value it does not know leaves the root without a word", () => {
    browser.held.set(key, "medium");
    const shown = page();

    followPictureSizeChoice(shown.doc);

    expect(shown.size()).toBeNull();
  });

  test("it follows this tab's page when it is given none", () => {
    browser.held.set(key, "small");

    followPictureSizeChoice();

    expect(browser.page.size()).toBe("small");
  });

  test("a choice kept in this tab applies to the page that follows it at once", () => {
    const shown = page();
    followPictureSizeChoice(shown.doc);

    keepPictureSizeChoice("small");
    expect(shown.size()).toBe("small");

    keepPictureSizeChoice("large");
    expect(shown.size()).toBeNull();
  });

  test("a choice kept in another tab applies in this one", () => {
    followPictureSizeChoice(browser.page.doc);

    browser.otherTabKeeps("small");
    expect(browser.page.size()).toBe("small");

    browser.otherTabKeeps("large");
    expect(browser.page.size()).toBeNull();
  });

  test("a storage emptied from another tab takes the size away here", () => {
    keepPictureSizeChoice("small");
    followPictureSizeChoice(browser.page.doc);

    browser.otherTabClears();

    expect(browser.page.size()).toBeNull();
  });
});

describe("watching the choice", () => {
  test("a choice kept in this tab is heard at once, until the watcher stops", () => {
    let heard = 0;
    const stop = watchPictureSizeChoice(() => {
      heard += 1;
    });

    keepPictureSizeChoice("small");
    expect(heard).toBe(1);

    stop();
    keepPictureSizeChoice("large");
    expect(heard).toBe(1);
  });

  test("a choice another tab keeps is heard here, and read as the other tab kept it", () => {
    const heard: PictureSizeChoice[] = [];
    const stop = watchPictureSizeChoice(() => heard.push(readPictureSizeChoice()));

    browser.otherTabKeeps("small");
    browser.otherTabKeeps("large");
    stop();
    browser.otherTabKeeps("small");

    expect(heard).toEqual(["small", "large"]);
  });

  test("a storage emptied from another tab is heard, and read as large", () => {
    keepPictureSizeChoice("small");
    const heard: PictureSizeChoice[] = [];
    const stop = watchPictureSizeChoice(() => heard.push(readPictureSizeChoice()));

    browser.otherTabClears();
    stop();

    expect(heard).toEqual(["large"]);
  });

  test("what another tab keeps under another key is not heard", () => {
    let heard = 0;
    const stop = watchPictureSizeChoice(() => {
      heard += 1;
    });

    browser.otherTabKeepsElse("my:motion", "reduce");
    stop();

    expect(heard).toBe(0);
  });
});
