// SPDX-License-Identifier: AGPL-3.0-only

// The card of the event, the post or the profile of this server a post links to (ADR-0062 §21), on the app's timeline:
// it opens the page in place, and not the post around it; it follows the post's text when its author edits it; and a
// link to what the reader may not see stays a plain link, with nothing said of it. What each card says, and which one a
// post draws, are the components' (app-components, post-page-cards.dom.test.tsx).

import { expect, test } from "bun:test";
import { fakeOrigin, scenario } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { composerHolding, replace } from "./test/composer";
import { feedOf, openMore, postOf } from "./test/posts";
import { fakeApp, type FakeApp } from "./test/server";

const text = "Look at this one.";

/**
 * A server of the scenario's people and events, and of the one post a card is of: each test draws home, the edit's
 * again at each edit, and the scenario's posts would be most of what it draws.
 */
const server = () =>
  fakeApp({
    seed: {
      people: scenario.people,
      events: scenario.events,
      posts: scenario.posts.filter((post) => post.key === "sam-bread"),
    },
  });

/** Posts `text` and a link to `path` as the reader, past the app, before it reads its timeline. */
async function posted(on: FakeApp, path: string) {
  const answer = await on.fake.serve(
    new Request(`${fakeOrigin}/api/v1/statuses`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "Idempotency-Key": path },
      body: JSON.stringify({ text: `${text} ${fakeOrigin}${path}`, visibility: "public", language: "en" }),
    }),
  );
  if (!answer.ok) throw new Error(`test: the post was refused: ${String(answer.status)}`);
}

/** Yuki's post that holds `text` in the home timeline. */
const shown = async () => postOf(await feedOf("Home timeline"), "Yuki 雪", text);

/** The links of `post` that lead to `path` within the app or by its whole address, each by its words. */
const linksTo = (post: HTMLElement, path: string) =>
  within(post)
    .queryAllByRole("link")
    .filter((link) => [path, `${fakeOrigin}${path}`].includes(link.getAttribute("href") ?? ""));

const pages: { kind: string; path: (on: FakeApp) => string; there: () => Promise<unknown> }[] = [
  {
    kind: "Event",
    path: (on) => `/events/${on.fake.events.id("book-swap")}`,
    there: () => main().findByRole("heading", { level: 2, name: "Book swap" }),
  },
  {
    kind: "Post",
    path: (on) => on.fake.postPath("sam-bread"),
    there: () => main().findByRole("heading", { level: 1, name: "Post" }),
  },
  {
    kind: "Profile",
    path: () => "/@sam",
    there: () => main().findByRole("heading", { level: 1, name: /^Sam Rivera/ }),
  },
];

for (const { kind, path, there } of pages)
  test(`the ${kind.toLowerCase()}'s card stands for the link of the post, and a click opens its page in one step`, async () => {
    const on = server();
    const to = path(on);
    await posted(on, to);
    const app: TestApp = await renderApp("/", { on });
    const [card, ...more] = linksTo(await shown(), to);
    if (card === undefined) throw new Error("test: the post has no card");
    expect(more).toEqual([]);
    expect(words(card)).toStartWith(kind);

    const moves = app.moves().length;
    await app.user.click(card);
    await app.arrived(to);

    expect(await there()).toBeDefined();
    expect(app.moves()).toHaveLength(moves + 1);
    expect(app.left()).toEqual([]);
  });

test("a post its author edits shows the card of the page it links to now, and none once it links to none", async () => {
  const on = server();
  const event = `/events/${on.fake.events.id("book-swap")}`;
  await posted(on, event);
  const app = await renderApp("/", { on });
  expect(linksTo(await shown(), event)).toHaveLength(1);

  /** The post as the timeline shows it at this moment. */
  const now = () => postOf(main().getByRole("feed", { name: "Home timeline" }), "Yuki 雪", text);

  /** Edits the post to say `to` in place of `from`, by its More menu. */
  const edit = async (from: string, to: string) => {
    const menu = await openMore(app, await shown());
    await app.user.click(within(menu).getByRole("menuitem", { name: "Edit" }));
    const composer = await composerHolding("Edit post", from);
    await replace(app, composer.text, to);
    await app.user.click(within(composer.dialog).getByRole("button", { name: "Save" }));
    await waitFor(() => {
      if (screen.queryByRole("dialog", { name: "Edit post" }) !== null) throw new Error("test: the edit is not saved");
    });
  };

  const second = `${text} ${fakeOrigin}/@sam`;
  await edit(`${text} ${fakeOrigin}${event}`, second);
  await waitFor(() => {
    const links = linksTo(now(), "/@sam").map(words);
    if (links.length !== 1 || links[0]?.startsWith("Profile") !== true)
      throw new Error(`test: the post links to the profile by ${links.join(" / ")}`);
  });
  expect(linksTo(now(), event)).toEqual([]);

  await edit(second, `${text} No link.`);
  await waitFor(() => {
    if (!words(now()).includes("No link.")) throw new Error("test: the post is not edited");
  });
  expect(linksTo(now(), "/@sam")).toEqual([]);
  expect(words(now())).not.toContain("Profile");
});

test("a link to an event the reader may not see stays a plain link, with nothing of the event", async () => {
  const on = server();
  const path = `/events/${on.fake.events.id("followers-brunch")}`;
  await posted(on, path);
  await renderApp("/", { on });

  const post = await shown();
  expect(linksTo(post, path).map((link) => link.getAttribute("href"))).toEqual([`${fakeOrigin}${path}`]);
  expect(words(post)).not.toContain("Brunch");
});
