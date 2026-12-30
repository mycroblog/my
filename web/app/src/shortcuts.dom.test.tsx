// SPDX-License-Identifier: AGPL-3.0-only

// The app's own shortcuts on its screens (#4340, #4341, #4342, #4347, #4357): the list opens from the column beside the main one, where a
// reader who knows no key finds it, never from the menu, and it holds the keys of the app's keymap; `.` shows the
// newest, `j` enters the timeline, `j` and `k` move through the rows of a list, and
// `g` with a letter goes to a screen. What each key of a post does is post-keys.dom.test.tsx's.

import { expect, onTestFinished, test } from "bun:test";
import { fakeOrigin } from "@my/e2e/fake";
import { keepCharacterKeys } from "@my/platform";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp } from "./test/app";
import { feedOf } from "./test/posts";
import { fakeApp } from "./test/server";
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

test("j enters the timeline from the screen's heading, then moves on; the arrow keys outside it are the page's", async () => {
  const app = await renderApp("/home");
  const posts = within(await feedOf("Home timeline")).getAllByRole("article");

  await app.user.keyboard("{ArrowDown}");
  expect(posts.some((post) => post === app.focused())).toBe(false);

  await app.user.keyboard("j");
  expect(app.focused()).toBe(posts[0] ?? null);

  await new Promise((resolve) => requestAnimationFrame(resolve));
  await app.user.keyboard("j");
  expect(app.focused()).toBe(posts[1] ?? null);
});

for (const [key, path] of [
  ["n", "/notifications"],
  ["l", "/local"],
  ["t", "/public"],
  ["d", "/conversations"],
  ["f", "/favourites"],
  ["b", "/bookmarks"],
  ["i", "/lists"],
  ["v", "/voice"],
  ["e", "/events"],
  ["r", "/notifications/follow_requests"],
  ["k", "/settings/relationships/blocked"],
  ["m", "/settings/relationships/muted"],
  ["s", "/settings"],
] as const)
  test(`g then ${key} goes to ${path}, and g then h back to Home`, async () => {
    const app = await renderApp("/home");

    await app.user.keyboard(`g${key}`);
    await waitFor(() => {
      expect(app.path()).toBe(path);
    });
    expect(screen.queryByRole("dialog")).toBeNull();

    await app.user.keyboard("gh");
    await waitFor(() => {
      expect(app.path()).toBe("/home");
    });
  });

test("a visitor has the keys of the timelines alone", async () => {
  const app = await renderApp("/about", { visitor: true });

  await app.user.click(await screen.findByRole("button", { name: "Keyboard shortcuts" }));

  const list = await screen.findByRole("dialog", { name: "Keyboard shortcuts" });
  const group = within(list).getByRole("region", { name: "Go to a screen" });
  expect(
    within(group)
      .getAllByRole("term")
      .map((row) => row.textContent),
  ).toEqual(["Local", "Federated"]);
});

for (const [path, list] of [
  ["/lists", "Your lists"],
  ["/voice", "Rooms open now"],
  ["/events", "Upcoming events"],
] as const)
  test(`j and k move through the rows of ${path}, and Enter opens one`, async () => {
    const app = await renderApp(path);
    const links = within(await main().findByRole("list", { name: list })).getAllByRole("link");
    expect(links.length).toBeGreaterThan(1);

    await app.user.keyboard("jj");
    expect(app.focused()).toBe(links[1] ?? null);
    await app.user.keyboard("k");
    expect(app.focused()).toBe(links[0] ?? null);

    await app.user.keyboard("{Enter}");
    await waitFor(() => {
      expect(app.path()).toBe(links[0]?.getAttribute("href") ?? "");
    });
  });

/** The links of the accounts of the screen, each to a profile. */
const profiles = () =>
  main()
    .getAllByRole("link")
    .filter((link) => link.getAttribute("href")?.startsWith("/@"));

for (const path of [
  "/notifications/follow_requests",
  "/settings/relationships/blocked",
  "/settings/relationships/muted",
])
  test(`j and k move through the accounts of ${path}, past their buttons`, async () => {
    const on = fakeApp({ followRequests: { from: ["sam", "mio"] } });
    for (const username of ["sam", "mio"])
      for (const change of path.endsWith("blocked") ? ["block"] : path.endsWith("muted") ? ["mute"] : [])
        await on.fake.serve(
          new Request(`${fakeOrigin}/api/v1/accounts/${on.fake.accountId(username)}/${change}`, { method: "POST" }),
        );
    const app = await renderApp(path, { on });
    await waitFor(() => {
      expect(profiles().length).toBeGreaterThan(1);
    });
    const [first, second] = profiles();

    await app.user.keyboard("j");
    expect(app.focused()).toBe(first ?? null);
    await app.user.tab();
    expect(app.focused()?.tagName).toBe("BUTTON");
    await app.user.keyboard("j");
    expect(app.focused()).toBe(second ?? null);
    await app.user.keyboard("k");
    expect(app.focused()).toBe(first ?? null);
  });

test("j and k move through the settings' menu", async () => {
  const app = await renderApp("/settings");
  const links = await main().findAllByRole("link");

  await app.user.keyboard("jj");
  expect(app.focused()).toBe(links[1] ?? null);
  await app.user.keyboard("k");
  expect(app.focused()).toBe(links[0] ?? null);
});

/** Puts the character keys back on as the test ends: the choice is the device's. */
const forgetsTheChoice = () => {
  onTestFinished(() => {
    keepCharacterKeys(true);
  });
};

test("the settings turn the character keys off: none acts, a sequence neither, and the arrow keys still do", async () => {
  forgetsTheChoice();
  const app = await renderApp("/settings/shortcuts");
  await app.user.click(await main().findByRole("switch", { name: "Use character keys as shortcuts" }));

  await app.navigate("/home");
  const posts = within(await feedOf("Home timeline")).getAllByRole("article");
  await app.user.keyboard("jn?gl");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(posts.some((post) => post === app.focused())).toBe(false);
  expect(app.path()).toBe("/home");

  posts[0]?.focus();
  await app.user.keyboard("{ArrowDown}");
  expect(app.focused()).toBe(posts[1] ?? null);
});

test("a visitor turns them off in the list of shortcuts, which then lists the keys left, and on again", async () => {
  forgetsTheChoice();
  const app = await renderApp("/about", { visitor: true });
  const open = async () => {
    await app.user.click(await screen.findByRole("button", { name: "Keyboard shortcuts" }));
    return within(await screen.findByRole("dialog", { name: "Keyboard shortcuts" }));
  };
  const list = await open();
  expect(list.getByText("Local")).not.toBeNull();

  await app.user.click(list.getByRole("switch", { name: "Use character keys as shortcuts" }));
  expect(list.queryByText("Local")).toBeNull();
  await app.user.keyboard("{Escape}");
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  await app.user.keyboard("gl");
  expect(app.path()).toBe("/about");

  const again = await open();
  await app.user.click(again.getByRole("switch", { name: "Use character keys as shortcuts" }));
  await app.user.keyboard("{Escape}");
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  await app.user.keyboard("gl");
  await waitFor(() => {
    expect(app.path()).toBe("/local");
  });
});
