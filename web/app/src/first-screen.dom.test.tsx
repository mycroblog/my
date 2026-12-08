// SPDX-License-Identifier: AGPL-3.0-only

// A timeline's first screen first (#3723): a column that shows draws the entries of its first screen, then the rest;
// a screen that brings back the position it was left at, as the browser's Back does, draws its column whole at once,
// so that the entry the position stands on is there, and the position comes back as before. How the column draws in
// each case is the column's test (app-components, column.dom.test.tsx).

import { expect, onTestFinished, test } from "bun:test";
import { waitFor, within } from "@testing-library/react";
import { renderApp, type TestApp } from "./test/app";
import { feedOf } from "./test/posts";

/**
 * Counts, from now until the test ends, each time a feed of the page started or stopped being marked drawing (its
 * entries drawn in two steps), whichever turn it came in.
 */
function drawingMarks(): { count: () => number } {
  let marks = 0;
  const observer = new MutationObserver((records) => {
    marks += records.length;
  });
  observer.observe(document.body, { subtree: true, attributes: true, attributeFilter: ["data-feed-drawing"] });
  onTestFinished(() => {
    observer.disconnect();
  });
  return {
    count: () => {
      marks += observer.takeRecords().length;
      return marks;
    },
  };
}

/** The entries of the home timeline, once it is drawn. */
const entries = async () => within(await feedOf("Home timeline")).getAllByRole("article");

/** Opens the home timeline from /lists as a place of the navigation, its posts in the cache. */
async function homeAgain(app: TestApp) {
  await app.navigate("/lists");
  await app.navigate("/home");
}

test("a timeline opened again from another place draws its first screen first, then the rest", async () => {
  const app = await renderApp("/");
  const all = (await entries()).length;
  expect(all).toBeGreaterThan(Math.ceil(window.innerHeight / 150) + 1);

  const marks = drawingMarks();
  await homeAgain(app);

  expect(marks.count()).toBeGreaterThan(0);
  expect(await entries()).toHaveLength(all);
});

test("going back to a timeline scrolled down brings back its position, its column drawn whole at once", async () => {
  const app = await renderApp("/");
  const before = await entries();
  // The simulation lays nothing out: the last entry stands for the one at the top of the view, past the first screen.
  const atTop = before.at(-1)?.getAttribute("aria-posinset");
  expect(atTop).toBe(String(before.length));
  const top = 300;
  try {
    window.scrollTo(0, top);
    window.dispatchEvent(new Event("scroll"));
    await app.navigate("/lists");
    window.scrollTo(0, 0);
    const marks = drawingMarks();

    await app.back();

    expect(app.path()).toBe("/home");
    expect(marks.count()).toBe(0);
    const after = await entries();
    expect(after).toHaveLength(before.length);
    expect(after.at(-1)?.getAttribute("aria-posinset")).toBe(atTop);
    await waitFor(() => {
      if (window.scrollY !== top) throw new Error(`test: the page is at ${String(window.scrollY)}, not ${String(top)}`);
    });
  } finally {
    window.scrollTo(0, 0);
  }
});
