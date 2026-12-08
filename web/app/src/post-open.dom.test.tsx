// SPDX-License-Identifier: AGPL-3.0-only

// A reader opens a post's page from a timeline by its text (#3959) and by Show thread in its More menu (#3960), as by
// its time; a hashtag in the text keeps leading to its tag; on the post's own page neither leads to itself. What each
// press does inside a post is the components' (app-components post-open.dom.test.tsx).

import { expect, test } from "bun:test";
import { scenario } from "@my/e2e/fake";
import { act, screen, within } from "@testing-library/react";
import { main, renderApp, type TestApp } from "./test/app";
import { feedOf, openMore, postOf } from "./test/posts";

const bread = "Day 3 of the sourdough experiment. The crumb is finally open enough to call it bread. #baking";

/** Sam's home timeline with Sam's post about bread, and that post. */
async function home() {
  const app = await renderApp("/", {
    viewer: "sam",
    seed: {
      people: scenario.people,
      posts: [{ key: "bread", author: "sam", text: bread, visibility: "public", language: "en" }],
    },
  });
  const post = postOf(await feedOf("Home timeline"), "Sam Rivera", "Day 3 of the sourdough");
  return { app, post };
}

/** Where the time's link of `post` leads: the post's page. */
function timeOf(post: HTMLElement): string {
  const time = within(post)
    .getAllByRole("link")
    .find((link) => within(link).queryAllByRole("time").length > 0);
  const href = time?.getAttribute("href");
  if (href == null) throw new Error("test: the post has no time's link");
  return href;
}

/** The post's own text: the words it was written with, around the links in them. */
const textOf = (post: HTMLElement) => within(post).getByText(/^Day 3 of the sourdough/);

/** Waits for whatever a press set going, then gives where the app is and how many navigations it made. */
async function settledOf(app: TestApp) {
  await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
  return { path: app.path(), moves: app.moves().length };
}

test("a click on a post's text in a timeline opens the post's page, where its time leads", async () => {
  const { app, post } = await home();
  const page = timeOf(post);

  await app.user.click(textOf(post));
  await app.arrived(page);

  expect(app.path()).toBe(page);
  expect(await main().findByRole("heading", { level: 1, name: "Post" })).toBeDefined();
});

test("Show thread in a post's More menu opens the post's page", async () => {
  const { app, post } = await home();
  const page = timeOf(post);

  const menu = await openMore(app, post);
  await app.user.click(within(menu).getByRole("menuitem", { name: "Show thread" }));
  await app.arrived(page);

  expect(app.path()).toBe(page);
});

test("a hashtag in the text leads to its tag, not to the post's page", async () => {
  const { app, post } = await home();

  await app.user.click(within(post).getByRole("link", { name: /baking/ }));

  const { path } = await settledOf(app);
  expect(path).toStartWith("/tags/baking");
});

test("on the post's own page, its text and its More menu lead nowhere else", async () => {
  const { app, post } = await home();
  const page = timeOf(post);
  await app.navigate(page);
  const shown = postOf(await feedOf("Thread"), "Sam Rivera", "Day 3 of the sourdough");
  const before = await settledOf(app);

  await app.user.click(textOf(shown));
  expect(await settledOf(app)).toEqual(before);

  const menu = await openMore(app, shown);
  expect(within(menu).queryByRole("menuitem", { name: "Show thread" })).toBeNull();
  expect(within(menu).getByRole("menuitem", { name: "Copy link" })).toBeDefined();
  expect(screen.queryAllByRole("menuitem", { name: "Show thread" })).toEqual([]);
});
