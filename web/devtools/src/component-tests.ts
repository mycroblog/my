// SPDX-License-Identifier: AGPL-3.0-only

// What a component test needs once a DOM is registered (ADR-0171 §4): the preloads happy-dom.ts and jsdom.ts load it
// after they registered theirs, since React, Testing Library and Motion look for `document` when they are loaded. It
// loads the preload of the strings of the package the tests run in (src/test/every-locale.ts), when it has one.

import { afterEach } from "bun:test";
import { existsSync } from "node:fs";
import { join } from "node:path";
import { cleanup } from "@testing-library/react";
import { MotionGlobalConfig } from "motion/react";

// React warns about an update outside act() only where this says the tests wrap theirs, as Testing Library does.
(globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

// Neither simulation has an animation engine: Motion finishes every animation at once, so what leaves is gone.
MotionGlobalConfig.skipAnimations = true;

// Neither simulation reads media. A file given to a video or an audio element as its `src` fails as in a browser that
// cannot decode it, so that what waits for its first frame goes on without one.
const mediaSrc = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, "src");
Object.defineProperty(HTMLMediaElement.prototype, "src", {
  ...mediaSrc,
  set(this: HTMLMediaElement, value: string) {
    mediaSrc?.set?.call(this, value);
    if (value.startsWith("blob:")) queueMicrotask(() => this.dispatchEvent(new Event("error")));
  },
});

/** The most of a node's markup a failed expectation prints. */
const shownMarkup = 2000;

// A node a failed expectation prints is its markup. Without this, bun prints a node as an object, through every
// property it reaches: the DOM's own state and React's fiber tree, the whole document behind it. That took tens of
// seconds on a screen of the app, a time in which no timer runs, the test's timeout neither, so that a `waitFor`
// whose first try failed on a node waited that long for its next.
Object.defineProperty(Node.prototype, Symbol.for("nodejs.util.inspect.custom"), {
  configurable: true,
  value(this: Node): string {
    const markup = this instanceof Element ? this.outerHTML : this.nodeName;
    return markup.length > shownMarkup ? `${markup.slice(0, shownMarkup)}…` : markup;
  },
});

// Each test starts from an empty document. React Aria's announcer lives on the body, outside what Testing Library
// renders, and keeps what a test announced; its logs are emptied as its own clearAnnouncer does, the node left in place
// for the next test's announcements.
afterEach(() => {
  cleanup();
  for (const log of document.querySelectorAll("[data-live-announcer] [role='log']")) log.replaceChildren();
});

const everyLocale = join(process.cwd(), "src/test/every-locale.ts");
if (existsSync(everyLocale)) await import(everyLocale);
