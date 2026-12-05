// SPDX-License-Identifier: AGPL-3.0-only

// The reader's motion choice (#3797): kept on this device alone, as the colour scheme is, so that it survives a
// reload and reaches every open tab of the app; and the motion the app then makes, the choice or, while it follows the
// device, the device's prefers-reduced-motion. Bun has no browser, so each test gets one of its own: a storage the
// tabs share, the device's media query, the window's events and a document whose root the choice is put on.

import { afterEach, beforeEach, describe, expect, test } from "bun:test";
import {
  followMotionChoice,
  keepMotionChoice,
  readMotionChoice,
  reducesMotion,
  watchMotionChoice,
  type MotionChoice,
} from "./motion";

const key = "my:motion";
const deviceQuery = "(prefers-reduced-motion: reduce)";

/** The globals a test's browser replaces, as they were before it. */
const replaced = ["window", "document", "localStorage", "matchMedia", "addEventListener", "removeEventListener"];
const before = new Map(replaced.map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]));

/** The device's media query of reduced motion, whose answer the test sets and which says when it changes. */
class DeviceQuery extends EventTarget {
  readonly media = deviceQuery;
  onchange: ((event: Event) => void) | null = null;
  private readonly device: { reduce: boolean };
  constructor(device: { reduce: boolean }) {
    super();
    this.device = device;
  }
  get matches(): boolean {
    return this.device.reduce;
  }
  addListener(listener: () => void): void {
    this.addEventListener("change", listener);
  }
  removeListener(listener: () => void): void {
    this.removeEventListener("change", listener);
  }
}

/** A query of anything else, which never matches. */
class OtherQuery extends EventTarget {
  readonly matches = false;
  onchange = null;
  readonly media: string;
  constructor(media: string) {
    super();
    this.media = media;
  }
  addListener(): void {}
  removeListener(): void {}
}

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
    /** The root's `data-motion`, or null without one. */
    motion: () => attributes.get("data-motion") ?? null,
  };
}

/** The browser of a test: its storage, its device, its window's events, and the page of this tab. */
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
  const device = { reduce: false };
  const query = new DeviceQuery(device);
  const events = new EventTarget();
  const shown = page();
  const globals: Record<string, unknown> = {
    window: globalThis,
    document: shown.doc,
    localStorage: storage,
    matchMedia: (media: string) => (media === deviceQuery ? query : new OtherQuery(media)),
    addEventListener: events.addEventListener.bind(events),
    removeEventListener: events.removeEventListener.bind(events),
  };
  for (const [name, value] of Object.entries(globals))
    Object.defineProperty(globalThis, name, { configurable: true, writable: true, value });
  return {
    held,
    page: shown,
    /** Sets whether the device asks for reduced motion, and says so as the device does. */
    deviceReduces(reduce: boolean) {
      device.reduce = reduce;
      const change = Object.assign(new Event("change"), { matches: reduce, media: deviceQuery });
      query.dispatchEvent(change);
      query.onchange?.(change);
    },
    /** Another tab of the app keeps `choice` (null: forgets it): the storage the tabs share, and its event here. */
    otherTabKeeps(choice: MotionChoice | null) {
      const oldValue = held.get(key) ?? null;
      if (choice === null) held.delete(key);
      else held.set(key, choice);
      const event = Object.assign(new Event("storage"), {
        key,
        oldValue,
        newValue: choice,
        storageArea: storage,
        url: "https://my.example/settings/display",
      });
      events.dispatchEvent(event);
    },
  };
}

beforeEach(() => {
  browser = install();
});

afterEach(() => {
  // What the module keeps between tests is the choice: back to the device's.
  keepMotionChoice("system");
  for (const [name, descriptor] of before)
    if (descriptor) Object.defineProperty(globalThis, name, descriptor);
    else Reflect.deleteProperty(globalThis, name);
});

describe("the choice is kept on this device", () => {
  test("with nothing kept, it follows the device", () => {
    expect(readMotionChoice()).toBe("system");
  });

  test("a choice is kept in the browser's storage, and read again from it as after a reload", () => {
    keepMotionChoice("reduce");
    expect(browser.held.get(key)).toBe("reduce");
    expect(readMotionChoice()).toBe("reduce");

    keepMotionChoice("full");
    expect(browser.held.get(key)).toBe("full");

    // A reload: the storage alone holds what the reader chose.
    browser.held.set(key, "reduce");
    expect(readMotionChoice()).toBe("reduce");
  });

  test("following the device again forgets the choice", () => {
    keepMotionChoice("full");

    keepMotionChoice("system");

    expect(browser.held.has(key)).toBe(false);
    expect(readMotionChoice()).toBe("system");
  });

  test("a value it does not know follows the device", () => {
    browser.held.set(key, "sometimes");

    expect(readMotionChoice()).toBe("system");
  });
});

describe("the motion the app makes", () => {
  test("following the device, it is the device's", () => {
    expect(reducesMotion()).toBe(false);

    browser.deviceReduces(true);

    expect(reducesMotion()).toBe(true);
  });

  test("reduce reduces it on a device that asks for no less motion", () => {
    keepMotionChoice("reduce");

    expect(reducesMotion()).toBe(true);
  });

  test("don't reduce moves on a device that asks for reduced motion", () => {
    browser.deviceReduces(true);

    keepMotionChoice("full");

    expect(reducesMotion()).toBe(false);
  });
});

describe("watching the choice", () => {
  test("a choice kept in this tab is heard at once, until the watcher stops", () => {
    let heard = 0;
    const stop = watchMotionChoice(() => {
      heard += 1;
    });

    keepMotionChoice("reduce");
    expect(heard).toBe(1);

    stop();
    keepMotionChoice("full");
    expect(heard).toBe(1);
  });

  test("a choice another tab keeps is heard here, and read as the other tab kept it", () => {
    const heard: MotionChoice[] = [];
    const stop = watchMotionChoice(() => heard.push(readMotionChoice()));

    browser.otherTabKeeps("reduce");
    browser.otherTabKeeps(null);
    stop();
    browser.otherTabKeeps("full");

    expect(heard).toEqual(["reduce", "system"]);
  });
});

describe("the page's root says the motion", () => {
  test("it says the device's while the choice follows the device", () => {
    followMotionChoice(browser.page.doc);
    expect(browser.page.motion()).toBe("full");

    browser.deviceReduces(true);
    expect(browser.page.motion()).toBe("reduce");

    browser.deviceReduces(false);
    expect(browser.page.motion()).toBe("full");
  });

  test("a choice kept in a reload's storage applies from the first", () => {
    browser.held.set(key, "reduce");

    followMotionChoice(browser.page.doc);

    expect(browser.page.motion()).toBe("reduce");
  });

  test("a choice kept in this tab applies at once", () => {
    followMotionChoice(browser.page.doc);

    keepMotionChoice("reduce");
    expect(browser.page.motion()).toBe("reduce");

    browser.deviceReduces(true);
    keepMotionChoice("full");
    expect(browser.page.motion()).toBe("full");

    keepMotionChoice("system");
    expect(browser.page.motion()).toBe("reduce");
  });

  test("a choice kept in another tab applies in this one", () => {
    followMotionChoice(browser.page.doc);

    browser.otherTabKeeps("reduce");
    expect(browser.page.motion()).toBe("reduce");

    browser.deviceReduces(true);
    browser.otherTabKeeps("full");
    expect(browser.page.motion()).toBe("full");

    browser.otherTabKeeps(null);
    expect(browser.page.motion()).toBe("reduce");
  });

  test("while the reader chose, the device's change leaves the root as the choice says", () => {
    keepMotionChoice("full");
    followMotionChoice(browser.page.doc);

    browser.deviceReduces(true);

    expect(browser.page.motion()).toBe("full");
  });
});
