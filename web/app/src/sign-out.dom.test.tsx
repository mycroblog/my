// SPDX-License-Identifier: AGPL-3.0-only

// A tab whose session is over without a sign-out of its own (#4072): one that follows a sign-out made in another tab,
// and one whose session the server ended. It left for the start by a load of the page; where that page has not come
// 10 s later, the app says over whatever it shows that the reader is signed out and offers to open the page again, with
// no way back to a screen whose data is gone. What each way empties is sign-out.test.ts; the tab that signs out,
// settings.dom.test.tsx; two tabs on a network that stalls, web/e2e/specs/settings.spec.ts.

import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, test } from "bun:test";
import { followSignOut, leaveEndedSession } from "./sign-out";
import { heldWaitsOf, main, renderApp, type TestApp } from "./test/app";
import { newPost } from "./test/composer";
import { fakeApp, withoutToken } from "./test/server";

/** How long the app waits for the page it left for. */
const pageLimit = 10_000;

/** The ways a session ends under a tab that did not end it. The test's `leave` loads nothing, as a page that stalls. */
const ways = [
  {
    way: "a sign-out made in another tab",
    on: () => fakeApp(),
    end: ({ data }: TestApp, leave: (href: string) => void) => {
      followSignOut({ data, leave });
      return Promise.resolve();
    },
  },
  {
    way: "a session the server ended",
    on: () => withoutToken(fakeApp()),
    end: ({ data }: TestApp, leave: (href: string) => void) => leaveEndedSession({ data, leave }),
  },
] as const;

/** What the app says over the screen, by role alone: its title is the copy's. */
const offers = () => screen.queryAllByRole("alertdialog");

/** The one dialog that offers the page, once it does. */
const offer = async () => {
  const open = await screen.findByRole("button", { name: "Open the page" });
  const dialog = offers().find((dialog) => dialog.contains(open));
  if (dialog === undefined) throw new Error("test: the button to open the page is in no dialog");
  return { dialog, open };
};

for (const { way, on, end } of ways)
  describe(`after ${way}`, () => {
    /** The app at `at`, once `before` was done there, with its session over and the page it left for not loaded. */
    async function ended(at: string, before: (app: TestApp) => Promise<unknown> = () => Promise.resolve()) {
      const app = await renderApp(at, { on: on() });
      await before(app);
      const limit = heldWaitsOf(pageLimit);
      const left: string[] = [];
      await end(app, (href) => {
        left.push(href);
      });
      expect(left).toEqual(["/"]);
      return {
        app,
        /** Where the app asked to go, by whichever `leave` it was given. */
        left: () => [...left, ...app.left()],
        limitPasses: () =>
          waitFor(() => {
            if (limit.pass() === 0) throw new Error("test: the app began no wait for the page yet");
          }),
      };
    }

    // The screens of a timeline, of the settings, of one post and of a form.
    for (const at of ["/", "/notifications", "/settings/display", "/settings/profile/edit"])
      test(`at ${at}, a page that does not load in 10 s is offered again, says that the reader is signed out, and opens it`, async () => {
        const { app, left, limitPasses } = await ended(at);
        // Until then nothing covers the screen.
        expect(offers()).toHaveLength(0);

        await limitPasses();

        const { dialog, open } = await offer();
        expect(offers()).toHaveLength(1);
        expect(within(dialog).getByRole("heading").textContent).toMatch(/signed out/i);
        await app.user.click(open);
        await waitFor(() => {
          expect(left()).toEqual(["/", "/"]);
        });
        expect(app.fake.revocations).toEqual([]);
      });

    test("the offer has no Cancel and no Close, and neither Escape nor a press outside it leads back", async () => {
      const { app, left, limitPasses } = await ended("/notifications");
      await limitPasses();
      await offer();

      await app.user.keyboard("{Escape}");
      await app.user.click(document.body);

      const { dialog } = await offer();
      expect(
        within(dialog)
          .getAllByRole("button")
          .map((button) => button.getAttribute("aria-label") ?? button.textContent),
      ).toEqual(["Open the page"]);
      expect(left()).toEqual(["/"]);
    });

    test("a page that stalls again is offered again", async () => {
      const { app, left, limitPasses } = await ended("/notifications");
      await limitPasses();
      await app.user.click((await offer()).open);
      await limitPasses();

      await app.user.click((await offer()).open);

      await waitFor(() => {
        expect(left()).toEqual(["/", "/", "/"]);
      });
    });

    // Each dialog the reader may have open, whose own focus and whose way to keep the rest out of reach must not keep
    // the offer out of reach.
    for (const { what, at, opened } of [
      {
        what: "the composer, with a post begun",
        at: "/notifications",
        opened: async (app: TestApp) => {
          const { text } = await newPost(app);
          await app.user.click(text);
          await app.user.paste("half a thought");
        },
      },
      {
        what: "the confirmation of leaving a form unsaved",
        at: "/settings/profile/edit",
        opened: async (app: TestApp) => {
          const name = await main().findByRole("textbox", { name: "Display name" });
          await app.user.click(name);
          await app.user.paste("Snow");
          await app.user.click(main().getByRole("button", { name: "Profile and privacy" }));
          await screen.findByRole("alertdialog", { name: "Leave without saving?" });
        },
      },
      {
        what: "the confirmation of signing out",
        at: "/settings?sign_out=true",
        opened: () => screen.findByRole("alertdialog", { name: "Sign out of this browser?" }),
      },
    ])
      test(`over ${what}, the offer is within reach and opens the page`, async () => {
        const { app, left, limitPasses } = await ended(at, opened);
        await limitPasses();

        const { dialog, open } = await offer();
        // Nothing around the offer keeps it from the pointer, the keyboard or a screen reader, and the focus is in it.
        expect(open.closest("[inert], [aria-hidden='true']") === null).toBe(true);
        await waitFor(() => {
          if (!dialog.contains(document.activeElement)) throw new Error("test: the focus is not in the offer");
        });
        await app.user.keyboard("{Escape}");
        await app.user.click((await offer()).open);

        await waitFor(() => {
          expect(left()).toEqual(["/", "/"]);
        });
      });
  });

test("a session that goes on is offered nothing, however long the app is open", async () => {
  const limit = heldWaitsOf(pageLimit);
  await renderApp("/notifications");

  limit.pass();
  await new Promise((turn) => setTimeout(turn, 0));

  expect(offers()).toHaveLength(0);
  expect(screen.queryAllByRole("button", { name: "Open the page" })).toHaveLength(0);
});
