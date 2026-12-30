// SPDX-License-Identifier: AGPL-3.0-only

// The app's own shortcuts on its screens (#4340, #4341): the list opens from the column beside the main one, where a
// reader who knows no key finds it, never from the menu, and it holds the keys of the app's keymap; `.` shows the
// newest. What each key of a post does is post-keys.dom.test.tsx's.

import { expect, test } from "bun:test";
import { screen, within } from "@testing-library/react";
import { main, renderApp } from "./test/app";
import { feedOf } from "./test/posts";
import { rail } from "./test/viewport";

test("the list opens beside About and holds the keys of the posts and the screen", async () => {
  const app = await renderApp("/home");
  await feedOf("Home timeline");

  await app.user.click(screen.getByRole("button", { name: "Keyboard shortcuts" }));

  const list = await screen.findByRole("dialog", { name: "Keyboard shortcuts" });
  for (const label of [
    "Go to newest",
    "Open post",
    "Quote",
    "React",
    "Bookmark",
    "Open author's profile",
    "Open media",
  ])
    expect(within(list).getByText(label)).not.toBeNull();
});

test("a visitor finds the list too", async () => {
  await renderApp("/about", { visitor: true });

  expect(await screen.findByRole("button", { name: "Keyboard shortcuts" })).not.toBeNull();
});

test("the menu holds the server's pages without the list of shortcuts", async () => {
  const app = await renderApp("/home");

  await app.user.click(within(rail()).getByRole("button", { name: "Menu" }));

  const menu = await screen.findByRole("menu");
  expect(within(menu).getByRole("menuitem", { name: "About" })).not.toBeNull();
  expect(within(menu).queryByRole("menuitem", { name: /shortcuts/i })).toBeNull();
});

test(". moves the focus from a post to the screen's heading, at its newest", async () => {
  const app = await renderApp("/home");
  const [post] = within(await feedOf("Home timeline")).getAllByRole("article");
  post?.focus();
  expect(app.focused()).toBe(post ?? null);

  await app.user.keyboard(".");

  expect(app.focused()).toBe(main().getByRole("heading", { level: 1, name: "Home" }));
});
