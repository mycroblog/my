// SPDX-License-Identifier: AGPL-3.0-only

// On jsdom, which gives the focus only to what can take it (ADR-0171 §4): where the appeal of a refused post (#4390)
// puts the focus after Send appeal. What the form sends and says is refused-post.dom.test.tsx.

import { expect, test } from "bun:test";
import { waitFor } from "@testing-library/react";
import { main, sendButton, wordsOf } from "../test/account-status";
import { commentField, drawnRefused, postField, writeIn } from "../test/refused-post";

test("Send appeal without the post's text moves the focus to its field", async () => {
  const on = await drawnRefused();
  const text = await postField();

  await on.user.click(sendButton());

  await waitFor(() => {
    expect(document.activeElement === text).toBe(true);
  });
});

test("Send appeal with too long a comment alone moves the focus to the comment", async () => {
  const on = await drawnRefused();
  await writeIn(on.user, await postField(), "Just a recipe.");
  await writeIn(on.user, commentField(), "a".repeat(2001));

  await on.user.click(sendButton());

  await waitFor(() => {
    expect(document.activeElement === commentField()).toBe(true);
  });
});

test("once the appeal is sent, the status that says so has the focus", async () => {
  const on = await drawnRefused();
  await writeIn(on.user, await postField(), "Just a recipe.");

  await on.user.click(sendButton());

  await waitFor(() => {
    const status = main()
      .queryAllByRole("status")
      .find((region) => wordsOf(region) === "Your appeal was sent.");
    expect(status !== undefined && document.activeElement === status).toBe(true);
  });
});
