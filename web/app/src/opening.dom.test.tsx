// SPDX-License-Identifier: AGPL-3.0-only

// What the reader sees while the app asks the server for its session (#4072): nothing for the first 10 s, then a page
// with Try again, which asks anew; whichever answer comes first opens the app, once. A server that fails at once, and
// one under maintenance, open the app as they did, with no such page. That the request given up leaves the session and
// the tabs alone is the data's (app-data, session.test.ts); the app on a server whose answer is held, a test in a
// browser (web/e2e/specs/opening.spec.ts).

import { I18nProvider } from "@my/design-system";
import type { AppData } from "@my/app-data";
import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, test } from "bun:test";
import type { ReactNode } from "react";
import { openingLimitMs, openInSight } from "./opening";
import { heldWaitsOf } from "./test/app";
import { fakeApp } from "./test/server";

/** Lets what is on its way settle: the promises, and React's effects. */
const settle = () =>
  act(async () => {
    for (let i = 0; i < 5; i++) await new Promise((turn) => setTimeout(turn, 0));
  });

/** A request of the app for its session, which the test answers. */
type Asked = { resolve: (data: AppData | null) => void; reject: (error: Error) => void; signal: AbortSignal };

/** An app that opens on a server the test answers for, request by request. */
function opening({ maintenance = false } = {}) {
  const limit = heldWaitsOf(openingLimitMs);
  const asked: Asked[] = [];
  const shown: ReactNode[] = [];
  const opened: (AppData | null | undefined)[] = [];
  const { rerender } = render(<I18nProvider locale="en">{null}</I18nProvider>);
  const result = openInSight({
    open: (signal) =>
      new Promise((resolve, reject) => {
        asked.push({ resolve, reject, signal });
      }),
    show: (page) => {
      shown.push(page);
      act(() => {
        rerender(<I18nProvider locale="en">{page}</I18nProvider>);
      });
    },
    underMaintenance: () => maintenance,
  });
  void result.then((data) => opened.push(data));
  return {
    asked,
    shown,
    /** What the app opened with, each time it did. */
    opened,
    user: userEvent.setup(),
    /** Lets the 10 s of the request under way pass. */
    limitPasses: async () => {
      expect(limit.pass()).toBe(1);
      await settle();
    },
    /** The `n`th request of the app, from 0. */
    request: (n: number) => {
      const answer = asked[n];
      if (answer === undefined) throw new Error(`test: the app asked ${String(asked.length)} times`);
      return answer;
    },
  };
}

const retry = () => screen.getByRole("button", { name: "Try again" });

test("a held request shows the page with Try again after 10 s, and nothing before", async () => {
  const app = opening();
  await settle();
  expect(openingLimitMs).toBe(10_000);
  expect(app.asked).toHaveLength(1);
  expect(app.shown).toHaveLength(0);

  await app.limitPasses();

  expect(retry()).toBeDefined();
  // The page says why, besides its button.
  expect(document.body.textContent.replace("Try again", "").trim()).not.toBe("");
  expect(app.opened).toEqual([]);
  // The request goes on: its answer may still come.
  expect(app.request(0).signal.aborted).toBe(false);
});

for (const [who, data] of [
  ["a signed-in reader", fakeApp().data],
  ["a visitor", null],
] as const)
  test(`an answer within the 10 s opens the app for ${who}, and no page is shown`, async () => {
    const app = opening();

    app.request(0).resolve(data);
    await settle();

    expect(app.opened).toEqual([data]);
    expect(app.shown).toHaveLength(0);
    expect(app.asked).toHaveLength(1);
  });

test("a late answer opens the app by itself, once, with no press of Try again", async () => {
  const app = opening();
  await app.limitPasses();
  const { data } = fakeApp();

  app.request(0).resolve(data);
  await settle();

  expect(app.opened).toHaveLength(1);
  expect(app.opened[0]).toBe(data);
  expect(app.asked).toHaveLength(1);
});

test("Try again asks once more, and its answer opens the app once, whatever becomes of the first request", async () => {
  const app = opening();
  await app.limitPasses();
  const { data } = fakeApp();

  await app.user.click(retry());
  await waitFor(() => {
    expect(app.asked).toHaveLength(2);
  });
  app.request(1).resolve(data);
  await settle();
  app.request(0).reject(new Error("test: the first request failed at last"));
  await settle();

  expect(app.opened).toHaveLength(1);
  expect(app.opened[0]).toBe(data);
  expect(app.asked).toHaveLength(2);
});

test("a second press while the server is asked anew asks no third time", async () => {
  const app = opening();
  await app.limitPasses();

  await app.user.dblClick(retry());
  await settle();

  expect(app.asked).toHaveLength(2);
});

test("a retry that is held too offers Try again once more after its own 10 s", async () => {
  const app = opening();
  await app.limitPasses();
  await app.user.click(retry());
  await waitFor(() => {
    expect(app.asked).toHaveLength(2);
  });

  await app.limitPasses();
  await app.user.click(retry());

  await waitFor(() => {
    expect(app.asked).toHaveLength(3);
  });
  const { data } = fakeApp();
  app.request(2).resolve(data);
  await settle();
  expect(app.opened).toHaveLength(1);
  expect(app.opened[0]).toBe(data);
});

// The app opens without knowing whether there is a session, and says itself that the server is out of reach, or shows
// the page of a server under maintenance.
for (const [what, maintenance] of [
  ["fails at once, as offline,", false],
  ["is under maintenance", true],
] as const)
  test(`a server that ${what} opens the app at once without an answer, with no page of the opening`, async () => {
    const app = opening({ maintenance });

    app.request(0).reject(new TypeError("Failed to fetch"));
    await settle();

    expect(app.opened).toEqual([undefined]);
    expect(app.shown).toHaveLength(0);
    expect(app.asked).toHaveLength(1);
  });

test("a retry that finds the server under maintenance leaves the opening's page for the app, which shows the maintenance", async () => {
  const app = opening({ maintenance: true });
  await app.limitPasses();
  await app.user.click(retry());
  await waitFor(() => {
    expect(app.asked).toHaveLength(2);
  });

  app.request(1).reject(new Error("test: 503"));
  await settle();

  expect(app.opened).toEqual([undefined]);
});

test("a retry that fails never leaves the reader without a way on: the app opens, or Try again works once more", async () => {
  const app = opening();
  await app.limitPasses();
  await app.user.click(retry());
  await waitFor(() => {
    expect(app.asked).toHaveLength(2);
  });

  app.request(1).reject(new TypeError("Failed to fetch"));
  await settle();

  if (app.opened.length === 0) {
    await app.user.click(retry());
    await waitFor(() => {
      expect(app.asked).toHaveLength(3);
    });
  } else expect(app.opened).toEqual([undefined]);
});
