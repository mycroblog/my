// SPDX-License-Identifier: AGPL-3.0-only

// The confirmation of signing out (#3198): it asks before the session ends, says what stays and what goes, and when
// the sign-out it was given does not finish it stays open, says so, and its button tries again. What signing out
// does (the token's revocation, what the browser forgets, where the app leaves for) is the app's, and its test.

import { expect, mock, onTestFinished, test } from "bun:test";
import { act, screen, waitFor, within } from "@testing-library/react";
import { fakeData, renderFeature } from "../test/feature";
import { SignedOutDialog, SignOutDialog } from "./sign-out";

/** The confirmation over a page, with a sign-out that ends as each of `ends` says, in turn. */
function asking(...ends: ("finishes" | "fails")[]) {
  const onCancel = mock(() => undefined);
  const signOut = mock(() =>
    ends.shift() === "fails" ? Promise.reject(new Error("test: the server did not answer")) : Promise.resolve(),
  );
  const user = renderFeature(fakeData().data, <SignOutDialog onCancel={onCancel} signOut={signOut} />);
  const dialog = screen.getByRole("alertdialog", { name: "Sign out of this browser?" });
  return { user, dialog, onCancel, signOut };
}

test("it asks whether to sign out of this browser, and says what stays and what is removed", () => {
  const { dialog, signOut } = asking();

  expect(dialog.textContent).toContain("Your other browsers and apps stay signed in.");
  expect(dialog.textContent).toContain("Drafts you saved stay.");
  // Close in its head, then the way out and the confirmation.
  expect(
    within(dialog)
      .getAllByRole("button")
      .map((button) => button.getAttribute("aria-label") ?? button.textContent),
  ).toEqual(["Close", "Cancel", "Sign out"]);
  expect(within(dialog).queryAllByRole("alert")).toHaveLength(0);
  // Nothing ends before the reader answers.
  expect(signOut).toHaveBeenCalledTimes(0);
});

for (const button of ["Cancel", "Close"])
  test(`${button} tells the page, and signs nobody out`, async () => {
    const { user, dialog, onCancel, signOut } = asking();

    await user.click(within(dialog).getByRole("button", { name: button }));

    expect(onCancel).toHaveBeenCalledTimes(1);
    expect(signOut).toHaveBeenCalledTimes(0);
  });

test("Sign out signs out, once", async () => {
  const { user, dialog, onCancel, signOut } = asking("finishes");

  await user.click(within(dialog).getByRole("button", { name: "Sign out" }));

  await waitFor(() => {
    expect(signOut).toHaveBeenCalledTimes(1);
  });
  expect(onCancel).toHaveBeenCalledTimes(0);
  expect(screen.queryAllByRole("alert")).toHaveLength(0);
});

test("a sign-out that does not finish keeps the confirmation open and says so, and Sign out tries again", async () => {
  const { user, signOut } = asking("fails", "finishes");

  await user.click(screen.getByRole("button", { name: "Sign out" }));

  const failed = await screen.findByRole("alert");
  expect(failed.textContent).toBe("Signing out did not finish, so this browser may still be signed in. Try again.");
  const dialog = screen.getByRole("alertdialog", { name: "Sign out of this browser?" });
  expect(dialog.contains(failed)).toBe(true);
  expect(signOut).toHaveBeenCalledTimes(1);

  await user.click(within(dialog).getByRole("button", { name: "Sign out" }));

  await waitFor(() => {
    expect(signOut).toHaveBeenCalledTimes(2);
  });
  await waitFor(() => {
    expect(screen.queryAllByRole("alert")).toHaveLength(0);
  });
});

/** How long the confirmation waits for the page that the sign-out leaves for, before it offers to open it again. */
const pageWait = 10_000;

/**
 * Keeps the waits of `pageWait` that begin from now until the test ends: `begun()` says how many are under way, and
 * `pass()` lets them come at once. Every other wait, Testing Library's among them, keeps its time.
 */
function heldPageWait() {
  const wait = globalThis.setTimeout;
  const giveUp = globalThis.clearTimeout;
  const held = new Map<unknown, () => void>();
  const holding = ((handler: () => void, ms?: number, ...rest: unknown[]) => {
    if (ms !== pageWait) return wait(handler, ms, ...rest);
    const timer = wait(() => undefined, 0);
    held.set(timer, handler);
    return timer;
  }) as typeof setTimeout;
  globalThis.setTimeout = Object.assign(holding, wait);
  globalThis.clearTimeout = ((timer?: Parameters<typeof clearTimeout>[0]) => {
    held.delete(timer);
    giveUp(timer);
  }) as typeof clearTimeout;
  onTestFinished(() => {
    globalThis.setTimeout = wait;
    globalThis.clearTimeout = giveUp;
  });
  return {
    begun: () => held.size,
    pass: () => {
      const over = [...held.values()];
      held.clear();
      act(() => {
        for (const come of over) come();
      });
    },
  };
}

/** The names of the buttons the open confirmation holds. */
const buttons = () =>
  within(screen.getByRole("alertdialog"))
    .getAllByRole("button")
    .map((button) => button.getAttribute("aria-label") ?? button.textContent);

test("a sign-out that finished and whose page does not load offers that page alone, and nothing leads back to the screen", async () => {
  const wait = heldPageWait();
  const { user, dialog, onCancel, signOut } = asking("finishes", "finishes");
  await user.click(within(dialog).getByRole("button", { name: "Sign out" }));
  await waitFor(() => {
    expect(wait.begun()).toBe(1);
  });

  // While the page is on its way the confirmation stays, and the session is over: Escape and a press outside it do
  // not close it.
  await user.keyboard("{Escape}");
  await user.click(document.body);
  expect(onCancel).toHaveBeenCalledTimes(0);
  expect(screen.queryAllByRole("button", { name: "Open the page" })).toHaveLength(0);

  wait.pass();

  expect(await screen.findByRole("button", { name: "Open the page" })).toBeDefined();
  expect(buttons()).toEqual(["Open the page"]);
  await user.keyboard("{Escape}");
  await user.click(document.body);
  expect(onCancel).toHaveBeenCalledTimes(0);
  expect(buttons()).toEqual(["Open the page"]);
  expect(signOut).toHaveBeenCalledTimes(1);

  await user.click(screen.getByRole("button", { name: "Open the page" }));

  await waitFor(() => {
    expect(signOut).toHaveBeenCalledTimes(2);
  });
  expect(onCancel).toHaveBeenCalledTimes(0);
});

/** The title of the open confirmation. */
const title = () => within(screen.getByRole("alertdialog")).getByRole("heading").textContent;

test("once it said that the reader is signed out, it goes on saying so while the page is opened again", async () => {
  const wait = heldPageWait();
  const { user } = asking("finishes", "finishes");
  await user.click(screen.getByRole("button", { name: "Sign out" }));
  await waitFor(() => {
    expect(wait.begun()).toBe(1);
  });
  wait.pass();
  const open = await screen.findByRole("button", { name: "Open the page" });
  const signedOut = title();
  expect(signedOut).not.toBe("Sign out of this browser?");

  await user.click(open);

  await waitFor(() => {
    expect(wait.begun()).toBe(1);
  });
  expect(title()).toBe(signedOut);
});

// The tab that did not sign out by itself (#4072) has the same dialog, without the question before it.
test("a tab whose session is over is told so once its page does not load in time, with that page alone to open, which a press opens once until it stalls again", async () => {
  const wait = heldPageWait();
  const open = mock(() => undefined);
  const user = renderFeature(fakeData().data, <SignedOutDialog open={open} />);
  expect(wait.begun()).toBe(1);
  expect(screen.queryAllByRole("alertdialog")).toHaveLength(0);

  wait.pass();

  expect(title()).toMatch(/signed out/i);
  expect(buttons()).toEqual(["Open the page"]);
  await user.keyboard("{Escape}");
  await user.click(document.body);
  expect(buttons()).toEqual(["Open the page"]);
  expect(open).toHaveBeenCalledTimes(0);

  await user.dblClick(screen.getByRole("button", { name: "Open the page" }));
  expect(open).toHaveBeenCalledTimes(1);
  expect(title()).toMatch(/signed out/i);

  wait.pass();
  await user.click(await screen.findByRole("button", { name: "Open the page" }));
  expect(open).toHaveBeenCalledTimes(2);
});

test("a sign-out that failed leaves Cancel, which leads back to the screen, and offers no page to open", async () => {
  const wait = heldPageWait();
  const { user, onCancel } = asking("fails");
  await user.click(screen.getByRole("button", { name: "Sign out" }));
  await screen.findByRole("alert");

  wait.pass();

  expect(buttons()).toEqual(["Close", "Cancel", "Sign out"]);
  await user.click(screen.getByRole("button", { name: "Cancel" }));
  expect(onCancel).toHaveBeenCalledTimes(1);
});
