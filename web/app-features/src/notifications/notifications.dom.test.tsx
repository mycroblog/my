// SPDX-License-Identifier: AGPL-3.0-only

// The notifications as a feature: what its loader reads, what each notification says and whether it is unread, the
// rows over the list, what a press on a mention's post asks of the server or of the screen, and a dismissal.

import { expect, test } from "bun:test";
import { fakeHost, scenario, type FakeOptions, type FakeSeed } from "@my/e2e/fake";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { PostActions, type ComposeRequest } from "../post-actions";
import { fakeData, renderFeature } from "../test/feature";
import { Notifications } from "./notifications";
import { loadNotifications } from "./load";

type Post = FakeSeed["posts"][number];

/** marco's post that mentions the reader, with `more`. */
const mention = (more: Partial<Post> = {}): Post => ({
  key: "m",
  author: "marco",
  text: "@ren Are you coming on Saturday?",
  visibility: "public",
  language: "en",
  ...more,
});

/**
 * A server as ren reads it, whose follows need their approval: sam asked to follow them, marco mentioned them, and
 * hana favourited their post, the newest; they have not read the last two. The server's policy holds back three
 * notifications of two people, and the list ends with a notice of the moderators and a notification of a kind a
 * newer server sends, which this client does not know.
 */
const answers = (posts: Post[] = [mention()]): FakeOptions => ({
  viewer: "ren",
  seed: {
    people: scenario.people,
    follows: [{ follower: "sam", followee: "ren" }],
    posts: [{ key: "y", author: "ren", text: "Bread tomorrow.", visibility: "public", language: "en" }, ...posts],
    interactions: [{ kind: "favourite", by: "hana", post: "y" }],
  },
  held: true,
  unreadNotifications: 2,
});

function server(options = answers()) {
  const made = fakeData(options);
  made.fake.script("GET /notifications", {
    change: (page) => ({
      ...page,
      items: [
        ...page.items,
        {
          id: "00000000-0000-7000-8000-000000000002",
          type: "moderation_notice" as const,
          created_at: "2026-11-13T01:00:00Z",
          read: true,
        },
        {
          id: "00000000-0000-7000-8000-000000000001",
          // No kind of the specification: one a server newer than this client sends.
          type: "some_new_kind" as never,
          created_at: "2026-11-12T01:00:00Z",
          read: true,
        },
      ],
    }),
  });
  return made;
}

/** The notifications of `made`, loaded and alone in the document, for a reader of `locale`: the reader's hands. */
async function shown(made = server(), locale = "en", onCompose: (to: ComposeRequest) => void = () => undefined) {
  await loadNotifications(made.data);
  cleanup();
  return renderFeature(
    made.data,
    <PostActions onCompose={onCompose}>
      <Notifications instance="my.example" />
    </PostActions>,
    locale,
  );
}

const feed = () => screen.getByRole("feed", { name: "Notifications" });
/** The notifications of the list, each by its words. */
const entries = () => within(feed()).getAllByRole("article");
const entry = (words: RegExp) => {
  const found = entries().filter((article) => words.test(article.textContent));
  if (found.length !== 1) throw new Error(`test: ${String(found.length)} notifications say ${String(words)}`);
  return found[0] as HTMLElement;
};

/** The buttons of a notification, by their names. */
const buttons = (article: HTMLElement) =>
  within(article)
    .queryAllByRole("button")
    .map((button) => button.getAttribute("aria-label") ?? button.textContent);

test("the loader reads the notifications, the read marker, the count of the requests, what waits for approval and the follow requests, then what the prompt of Web Push reads", async () => {
  const { data, requests } = server();

  await loadNotifications(data);

  expect(requests.map((r) => r.split("?")[0])).toEqual([
    "GET /notifications",
    "GET /notifications/marker",
    "GET /notifications/requests/summary",
    "GET /interaction_requests",
    "GET /follow_requests",
    "GET /push/subscription",
    "GET /preferences/notifications",
  ]);
});

test("each notification newer than the marker carries its own unread mark, the others none, newest first", async () => {
  await shown();
  const favourite = entry(/favourited your post/);
  const mentioned = entry(/mentioned you/);
  const requested = entry(/requested to follow you/);

  expect(entries().slice(0, 3)).toEqual([favourite, mentioned, requested]);
  expect(within(favourite).getAllByRole("img", { name: "Unread" })).toHaveLength(1);
  expect(within(mentioned).getAllByRole("img", { name: "Unread" })).toHaveLength(1);
  expect(within(requested).queryAllByRole("img", { name: "Unread" })).toHaveLength(0);
  expect(within(feed()).getAllByRole("img", { name: "Unread" })).toHaveLength(2);
});

test("a sentence names the account, isolated, in the server's words, and a kind the client does not know says there is one", async () => {
  await shown();
  const sentence = within(entry(/mentioned you/)).getByText(/mentioned you$/);

  expect(sentence.textContent).toBe("Marco mentioned you");
  expect(within(sentence).getByText("Marco").tagName).toBe("BDI");
  expect(within(feed()).getByText(/The moderators of my\.example sent you a notice/)).not.toBeNull();
  expect(within(feed()).getByText(/You have a new notification on my\.example/)).not.toBeNull();

  await shown(server(), "ja");
  expect(screen.getByText(/さんがあなたをメンションしました$/)).not.toBeNull();
});

test("over the list, the tabs and the row of the requests", async () => {
  await shown();
  const tabs = screen.getByRole("tablist", { name: "Show" });
  const held = screen.getByRole("link", { name: /^3 held-back notifications · from 2 people/ });

  expect(
    within(tabs)
      .getAllByRole("tab")
      .map((tab) => tab.textContent),
  ).toEqual(["All", "Mentions"]);
  expect(held.getAttribute("href")).toBe("/notifications/requests");
  expect(held.compareDocumentPosition(feed()) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
});

test("a row over the list counts the follow requests and opens their screen; a request's notification has no buttons to answer it", async () => {
  await shown();
  const row = screen.getByRole("link", { name: "1 follow request" });

  expect(row.getAttribute("href")).toBe("/notifications/follow_requests");
  expect(row.compareDocumentPosition(feed()) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
  expect(buttons(entry(/requested to follow you/))).toEqual([
    "More actions for this notification",
    "Dismiss notification",
  ]);
});

test("over the list, a row counts what waits for the reader's approval; a request's notification has no buttons to answer it", async () => {
  // A post of yuki's waits for their answers to marco's reply and boost and mio's quote (the fake's `approvals`).
  const made = fakeData({ approvals: true });
  await shown(made);
  const row = screen.getByText("3 waiting for your approval");
  const asked = entry(/asked to reply to your post/);

  expect(row.compareDocumentPosition(asked) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
  expect(buttons(asked)).toEqual(["More actions for this notification", "Dismiss notification"]);

  await shown(made, "ja");
  expect(screen.getByText("承認待ち 3件")).not.toBeNull();
});

test("the row of what waits leads to its screen, and stays over the Mentions tab; no request to reply, boost or quote has buttons to answer it", async () => {
  const user = await shown(fakeData({ approvals: true }));
  const row = () => screen.getByRole("link", { name: "3 waiting for your approval" });
  const requests = () =>
    within(feed()).queryAllByRole("article", { name: /asked to (reply to|boost|quote) your post$/ });

  expect(row().getAttribute("href")).toBe("/notifications/waiting");
  expect(requests().map(buttons)).toEqual([
    ["More actions for this notification", "Dismiss notification"],
    ["More actions for this notification", "Dismiss notification"],
    ["More actions for this notification", "Dismiss notification"],
  ]);

  await user.click(screen.getByRole("tab", { name: "Mentions" }));
  await waitFor(() => {
    if (requests().length > 0) throw new Error("the list still shows every notification");
  });
  expect(row()).not.toBeNull();
});

test("without a request waiting, no row counts them", async () => {
  await shown();

  expect(screen.queryAllByText(/waiting for your approval/)).toHaveLength(0);
});

test("the post of a mention answers its actions: a favourite reaches the server, Reply opens the composer", async () => {
  const made = server();
  const id = made.fake.idOf("m");
  const favourite = made.fake.script("POST /statuses/{id}/favourite");
  const composed: ComposeRequest[] = [];
  const user = await shown(made, "en", (to) => composed.push(to));
  const post = within(entry(/mentioned you/));

  await user.click(post.getByRole("button", { name: /^Favourite/ }));
  expect((await favourite.arrived()).url.pathname).toEndWith(`/statuses/${id}/favourite`);
  await waitFor(() => {
    if (post.queryAllByRole("button", { name: /^Favourite/, pressed: true }).length === 0)
      throw new Error("the post does not say it is favourited");
  });

  await user.click(post.getByRole("button", { name: /^Reply/ }));
  expect(composed).toEqual([{ kind: "reply", id }]);
});

test("a vote in the poll of a mentioning post reaches the server", async () => {
  const made = server(answers([mention({ poll: { options: ["Yes", "No"], days: 1 } })]));
  const sent = made.fake.script("POST /statuses/{id}/poll/votes");
  const user = await shown(made);
  const poll = within(within(entry(/mentioned you/)).getByRole("group", { name: "Poll" }));

  await user.click(poll.getByRole("radio", { name: "No" }));
  await user.click(poll.getByRole("button", { name: "Vote" }));

  const { url, body } = await sent.arrived();
  expect(url.pathname).toEndWith(`/statuses/${made.fake.idOf("m")}/poll/votes`);
  expect(body.choices).toEqual([1]);
  await waitFor(() => {
    if (poll.queryAllByText(/your vote/).length !== 1) throw new Error("the poll shows no vote of the reader's");
  });
});

test("the Mentions tab asks the server for the mentions alone, and shows them in place of every notification", async () => {
  const { fake, data } = fakeData({ viewer: "sam" });
  await loadNotifications(data);
  const user = renderFeature(data, <Notifications instance={fakeHost} />);
  const feed = () => screen.getByRole("feed", { name: "Notifications" });
  expect(within(feed()).getByRole("article", { name: "Yuki 雪 followed you" })).toBeDefined();

  const read = fake.script("GET /notifications");
  await user.click(screen.getByRole("tab", { name: "Mentions" }));

  const { url } = await read.arrived();
  expect(url.searchParams.getAll("types")).toContain("mention");
  await waitFor(() => {
    expect(within(feed()).queryByRole("article", { name: "Yuki 雪 followed you" })).toBeNull();
  });
  expect(within(feed()).getAllByRole("article", { name: "Yuki 雪" }).length).toBeGreaterThan(0);
});

test("the Mentions tab keeps the mention, the quote and the new post of a subscribed account, each its sentence over its post", async () => {
  // One notification of every kind from people.
  const { data } = fakeData({ everyKind: "people" });
  await loadNotifications(data);
  const user = renderFeature(data, <Notifications instance={fakeHost} />);
  const feed = () => screen.getByRole("feed", { name: "Notifications" });
  expect(within(feed()).getAllByRole("article").length).toBeGreaterThan(3);

  await user.click(screen.getByRole("tab", { name: "Mentions" }));

  await waitFor(() => {
    expect(within(feed()).getAllByRole("article")).toHaveLength(3);
  });
  // Newest first, each named by its post's author, its sentence before the author's line.
  const posts = within(feed()).getAllByRole("article");
  const expected = [
    ["Sam Rivera", /^⁨?Sam Rivera⁩? mentioned you⁨?Sam Rivera/],
    ["Mio 澪", /^⁨?Mio 澪⁩? quoted your post⁨?Mio 澪/],
    ["Hana 花", /^⁨?Hana 花⁩? posted⁨?Hana 花/],
  ] as const;
  for (const [i, [author, start]] of expected.entries()) {
    const named = within(feed()).getAllByRole("article", { name: author });
    expect(named).toHaveLength(1);
    expect(named[0] === posts[i]).toBe(true);
    expect(posts[i]?.textContent).toMatch(start);
  }
});

// The scenario's notifications, newest first: Hana reacted to, boosted and favourited sam's post, Yuki favourited it,
// Yuki mentioned sam in three posts, then Marco, Layla, Yuki and Hana followed sam. Unless a test says otherwise, the
// reader has not read the three newest.

const everything = { unreadNotifications: 11 } as const;

/** The notifications of sam, drawn: the dismissal's requests scripted to be counted. */
async function inbox(options: FakeOptions = {}) {
  const made = fakeData({ viewer: "sam", ...options });
  const dismissed = made.fake.script("POST /notifications/{id}/dismiss");
  await loadNotifications(made.data);
  const user = renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <Notifications instance={fakeHost} />
    </PostActions>,
  );
  const { data: page } = await made.data.api.GET("/notifications");
  /** The ID of the `n`th notification, 0 the newest. */
  const id = (n: number) => page?.items[n]?.id ?? `no notification ${String(n)}`;
  return { ...made, user, dismissed, id };
}

/** Hana's boost of sam's post, the second newest notification of the scenario. */
const boostRow = () => within(feed()).getByRole("article", { name: "Hana 花 boosted your post" });

/** How many notifications of the list say Unread. */
const unreadCount = () => within(feed()).queryAllByRole("img", { name: "Unread" }).length;

/** The focus on `element`, as a reader's Tab or a script's gives it. */
const focus = (element: HTMLElement) => {
  element.focus();
  expect(document.activeElement).toBe(element);
};

test("each kind says who did what to which post, and the scenario's notifications are unread, each marked", async () => {
  await inbox(everything);

  expect(unreadCount()).toBe(11);
  expect(within(feed()).getByRole("article", { name: "Yuki 雪 followed you" })).not.toBeNull();
  // A mention is the post that mentions the reader, named by its author.
  const mentioned = entries().filter(
    (post) => post.textContent.includes("北側の尾根道です") && post.textContent.includes("Yuki 雪 mentioned you"),
  );
  expect(mentioned).toHaveLength(1);
  expect(within(feed()).getByRole("article", { name: "Yuki 雪 favourited your post" }).textContent).toContain(
    "Day 3 of the sourdough",
  );
  expect(within(feed()).getByRole("article", { name: "Hana 花 boosted your post" }).textContent).toContain(
    "Day 3 of the sourdough",
  );
});

test("a boost's sentence leads to the account that boosted, and the rest of its line, named by the post, to the post", async () => {
  await inbox(everything);

  const sentence = within(boostRow()).getByRole("link", { name: "Hana 花 boosted your post" });
  expect(sentence.getAttribute("href")).toMatch(/^\/@hana(@[^/]+)?$/);
  const line = within(boostRow()).getByRole("link", { name: /Day 3 of the sourdough/ });
  expect(line.getAttribute("href")).toMatch(/^\/@sam(@[^/]+)?\/status\/[^/]+$/);
  expect(line.textContent).toBe("");
});

test("a follow's line is one link, to the account that followed", async () => {
  await inbox(everything);

  const row = within(feed()).getByRole("article", { name: "Yuki 雪 followed you" });
  const links = within(row)
    .getAllByRole("link")
    .filter((link) => link.textContent === "Yuki 雪 followed you");
  expect(links).toHaveLength(1);
  expect(links[0]?.getAttribute("href")).toMatch(/^\/@yuki(@[^/]+)?$/);
});

// A button of the row, pressed by a pointer, by Enter and by Space.

type Press = (user: Awaited<ReturnType<typeof inbox>>["user"]) => Promise<void>;
const presses: [string, Press][] = [
  ["a pointer", (user) => user.click(document.activeElement as HTMLElement)],
  ["Enter", (user) => user.keyboard("{Enter}")],
  ["Space", (user) => user.keyboard(" ")],
];

for (const [how, press] of presses) {
  test(`the Dismiss button of an unread notification, pressed by ${how}, dismisses it and the count drops by one`, async () => {
    const { user, dismissed, id } = await inbox(everything);
    focus(within(boostRow()).getByRole("button", { name: "Dismiss notification" }));
    await press(user);
    await waitFor(() => {
      expect(unreadCount()).toBe(10);
    });
    expect(dismissed.seen.map((s) => s.url.pathname)).toEqual([`/api/v1/notifications/${id(1)}/dismiss`]);
    expect(within(feed()).queryByRole("article", { name: "Hana 花 boosted your post" })).toBeNull();
  });
}

// The relationships the rows show (ADR-0028 §7): the page brings them, so that no row asks for its own.

/** The reads of the reader's relationships among `requests`. */
const relationshipReads = (requests: readonly string[]) =>
  requests.filter((request) => request.startsWith("GET /accounts/relationships"));

test("a page of several follows reads their relationships in one request, and none of its rows reads its own", async () => {
  const made = fakeData({
    viewer: "sam",
    seed: {
      people: scenario.people,
      follows: ["marco", "layla", "hana"].map((follower) => ({ follower, followee: "sam" })),
    },
  });
  await shown(made);
  await waitFor(() => {
    expect(within(feed()).getAllByRole("article", { name: /followed you$/ })).toHaveLength(3);
    expect(within(feed()).getAllByRole("button", { name: /^Follow( back)?$|^Following$/ })).toHaveLength(3);
  });
  await waitFor(() => {
    if (made.data.queryClient.isFetching() > 0) throw new Error("test: the screen is still reading");
  });

  const [read, ...more] = relationshipReads(made.requests);
  expect(more).toEqual([]);
  const ids = new URLSearchParams(read?.split("?")[1]).getAll("id");
  expect(ids.toSorted()).toEqual(["marco", "layla", "hana"].map((name) => made.fake.accountId(name)).toSorted());
});

test("a page with no follow reads no relationship", async () => {
  const made = fakeData({
    viewer: "ren",
    seed: { people: scenario.people, follows: [], posts: [mention()] },
  });
  await shown(made);
  await within(feed()).findByText(/mentioned you$/);
  await waitFor(() => {
    if (made.data.queryClient.isFetching() > 0) throw new Error("test: the screen is still reading");
  });

  expect(relationshipReads(made.requests)).toEqual([]);
});
