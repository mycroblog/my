// SPDX-License-Identifier: AGPL-3.0-only

// The home timeline as a feature: what its loader waits for, the column it shows under the timeline's name, and what
// a reader's press on a post asks of the server or of the screen. Sam reads a server that holds two posts of Yuki's.

import { expect, test } from "bun:test";
import { homeTimelineQuery, preferencesQuery, receiveHomeStatuses } from "@my/app-data";
import { scenario, type FakeOptions } from "@my/e2e/fake";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import { PostActions, type ComposeRequest } from "../post-actions";
import { fakeData, renderFeature } from "../test/feature";
import { HomeTimeline } from "./home";
import { loadHomeTimeline } from "./load";

const yuki = "Yuki 雪";

const server: FakeOptions = {
  viewer: "sam",
  seed: {
    people: scenario.people,
    follows: [{ follower: "sam", followee: "yuki" }],
    posts: [
      { key: "bread", author: "yuki", text: "Bread at ten on Saturday", language: "en", visibility: "public" },
      {
        key: "poll",
        author: "yuki",
        text: "Which bread for Saturday?",
        language: "en",
        visibility: "public",
        poll: { options: ["Sourdough", "Rye"], days: 1 },
      },
    ],
  },
};

/** The post of Yuki's whose text is `text`, in the feed named `name`. */
const post = (text: string, name = "Home timeline") =>
  within(screen.getByRole("feed", { name }))
    .getAllByRole("article", { name: yuki })
    .find((article) => within(article).queryAllByText(text).length > 0);

test("the loader waits for the first page, and the column shows it at once under the timeline's name", async () => {
  const { fake, data } = fakeData(server);
  const read = fake.script("GET /timelines/home");

  await loadHomeTimeline(data);
  expect(read.seen).toHaveLength(1);
  renderFeature(data, <HomeTimeline />, "ja");

  // No wait: the first page is there when the column is drawn.
  expect(post("Bread at ten on Saturday", "ホームタイムライン")).toBeDefined();
  expect(post("Which bread for Saturday?", "ホームタイムライン")).toBeDefined();
});

test("a failed first page does not fail the loader: the column fetches it again and shows how that goes", async () => {
  const { fake, data } = fakeData(server);
  const read = fake.script("GET /timelines/home", { times: 1, fail: 500 });

  await loadHomeTimeline(data);
  expect(data.queryClient.getQueryState(homeTimelineQuery(data).queryKey)?.status).toBe("error");
  renderFeature(data, <HomeTimeline />);

  expect(screen.queryAllByRole("feed")).toHaveLength(0);
  expect(screen.getByText("Loading posts…").closest("[role=status]")).not.toBeNull();
  await waitFor(() => {
    if (post("Bread at ten on Saturday") === undefined) throw new Error("the column shows no post yet");
  });
  expect(read.seen).toHaveLength(2);
});

test("a post answers its actions: a boost reaches the server, and Quote opens the composer", async () => {
  const { fake, data } = fakeData(server);
  await loadHomeTimeline(data);
  const composed: ComposeRequest[] = [];
  const user = renderFeature(
    data,
    <PostActions onCompose={(to) => composed.push(to)}>
      <HomeTimeline />
    </PostActions>,
  );
  const bread = post("Bread at ten on Saturday");
  if (bread === undefined) throw new Error("test: the timeline shows no post of Yuki's");
  const boosts = fake.script("POST /statuses/{id}/boost");

  await user.click(within(bread).getByRole("button", { name: /^Boost/ }));
  await user.click(await screen.findByRole("menuitem", { name: "Boost" }));
  const { url } = await boosts.arrived();
  expect(url.pathname).toEndWith(`/statuses/${fake.idOf("bread")}/boost`);
  await waitFor(() => {
    if (within(bread).queryAllByRole("button", { name: /^Boost/, pressed: true }).length === 0)
      throw new Error("the post does not say it is boosted");
  });

  await user.click(within(bread).getByRole("button", { name: /^Boost/ }));
  await user.click(await screen.findByRole("menuitem", { name: "Quote" }));
  expect(composed).toEqual([{ kind: "quote", id: fake.idOf("bread") }]);
});

// One post appears once in a timeline (#3665): of a boost and its original, the later stands.

test("a post and a boost of it show once on the home timeline, as the boost", async () => {
  const { fake, data } = fakeData({
    seed: {
      people: scenario.people,
      follows: [
        { follower: "yuki", followee: "layla" },
        { follower: "yuki", followee: "sam" },
      ],
      posts: [
        { key: "novel", author: "layla", text: "Translating a short novel", language: "en", visibility: "public" },
      ],
      interactions: [{ kind: "boost", by: "sam", post: "novel" }],
    },
  });
  const read = await data.queryClient.infiniteQuery(homeTimelineQuery(data));
  // The server answers both: the boost, then the post.
  expect(read.pages.flatMap((p) => p.items.map((s) => s.boost?.id ?? s.id))).toEqual([
    fake.idOf("novel"),
    fake.idOf("novel"),
  ]);

  await loadHomeTimeline(data);
  renderFeature(data, <HomeTimeline />);

  const [shown, ...more] = within(screen.getByRole("feed", { name: "Home timeline" })).getAllByRole("article");
  expect(more).toHaveLength(0);
  if (shown === undefined) throw new Error("test: the home timeline shows no post");
  expect(within(shown).getAllByText("Translating a short novel")).toHaveLength(1);
  expect(within(shown).getAllByText(/boosted/)).not.toHaveLength(0);
});

test("the reader's boost of a post shown leaves it where it is, once", async () => {
  const { fake, data } = fakeData(server);
  await loadHomeTimeline(data);
  const user = renderFeature(
    data,
    <PostActions onCompose={() => undefined}>
      <HomeTimeline />
    </PostActions>,
  );
  const feed = within(screen.getByRole("feed", { name: "Home timeline" }));
  const before = feed.getAllByRole("article");
  const bread = post("Bread at ten on Saturday");
  if (bread === undefined) throw new Error("test: the timeline shows no post of Yuki's");
  expect(before.indexOf(bread)).toBe(1);
  const boosts = fake.script("POST /statuses/{id}/boost");

  await user.click(within(bread).getByRole("button", { name: /^Boost/ }));
  await user.click(await screen.findByRole("menuitem", { name: "Boost" }));
  /** Where each article the feed shows now was before the boost: the same two, in the same order. */
  const places = () => feed.getAllByRole("article").map((article) => before.indexOf(article));
  // At once, before the server answers, and once it did.
  expect(places()).toEqual([0, 1]);
  await boosts.served();
  await waitFor(() => {
    if (data.queryClient.isFetching() > 0) throw new Error("the server's answers are still on their way");
    if (within(bread).queryAllByRole("button", { name: /^Boost/, pressed: true }).length === 0)
      throw new Error("the post does not say it is boosted");
  });
  expect(places()).toEqual([0, 1]);
});

test("a vote in a post's poll reaches the server", async () => {
  const { fake, data } = fakeData(server);
  await loadHomeTimeline(data);
  const user = renderFeature(
    data,
    <PostActions onCompose={() => undefined}>
      <HomeTimeline />
    </PostActions>,
  );
  const polled = post("Which bread for Saturday?");
  if (polled === undefined) throw new Error("test: the timeline shows no poll of Yuki's");
  const poll = within(within(polled).getByRole("group", { name: "Poll" }));
  const votes = fake.script("POST /statuses/{id}/poll/votes");

  await user.click(poll.getByRole("radio", { name: "Rye" }));
  await user.click(poll.getByRole("button", { name: "Vote" }));

  const { url, body } = await votes.arrived();
  expect(url.pathname).toEndWith(`/statuses/${fake.idOf("poll")}/poll/votes`);
  expect(body.choices).toEqual([1]);
  await waitFor(() => {
    if (poll.queryAllByText(/your vote/).length !== 1) throw new Error("the poll shows no vote of the reader's");
  });
});

// Whether new posts go in by themselves is the reader's choice (#3199), which the shell read before any screen.

/** The home timeline of a reader whose preferences are `preferences`, read as the shell reads them, and drawn. */
async function homeWith(preferences: NonNullable<FakeOptions["preferences"]>) {
  cleanup();
  const made = fakeData({ ...server, preferences });
  await made.data.queryClient.query(preferencesQuery(made.data));
  await loadHomeTimeline(made.data);
  const user = renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <HomeTimeline />
    </PostActions>,
  );
  return { ...made, user, feed: within(screen.getByRole("feed", { name: "Home timeline" })) };
}

/** Two posts arrive on the reader's stream, as the app's stream hands them to the home timeline. */
function twoArrive({ fake, data }: ReturnType<typeof fakeData>) {
  const arrived = fake.newPosts(2);
  act(() => {
    receiveHomeStatuses(data, arrived);
  });
  return arrived;
}

test("for a reader who chose to hold new posts back, they wait behind the button, and go in when it is pressed", async () => {
  const shown = await homeWith({ timeline_auto_insert: false });
  expect(shown.feed.getAllByRole("article")).toHaveLength(2);

  twoArrive(shown);

  const button = await screen.findByRole("button", { name: "2 new posts" });
  expect(shown.feed.getAllByRole("article")).toHaveLength(2);
  await shown.user.click(button);
  await waitFor(() => {
    if (shown.feed.getAllByRole("article").length !== 4) throw new Error("the new posts did not go in");
  });
  expect(screen.queryAllByRole("button", { name: /new posts?$/ })).toHaveLength(0);
});

test("until the reader's preferences are read, new posts are held back; once read, they go in or stay as the reader chose", async () => {
  /** The home timeline of a reader who set `timeline_auto_insert` so, drawn while their preferences are on their way. */
  async function unread(autoInsert: boolean) {
    cleanup();
    const made = fakeData({ ...server, preferences: { timeline_auto_insert: autoInsert } });
    const read = made.fake.script("GET /preferences", { hold: "request" });
    await loadHomeTimeline(made.data);
    renderFeature(
      made.data,
      <PostActions onCompose={() => undefined}>
        <HomeTimeline />
      </PostActions>,
    );
    await read.arrived();
    const feed = within(screen.getByRole("feed", { name: "Home timeline" }));
    twoArrive(made);
    // Nothing says yet whether the reader wants them in: they wait.
    await screen.findByRole("button", { name: "2 new posts" });
    expect(feed.getAllByRole("article")).toHaveLength(2);
    read.release();
    await waitFor(() => {
      if (made.data.queryClient.getQueryData(preferencesQuery(made.data).queryKey) === undefined)
        throw new Error("the preferences are not read yet");
    });
    return feed;
  }

  const inserts = await unread(true);
  await waitFor(() => {
    if (inserts.getAllByRole("article").length !== 4) throw new Error("the new posts did not go in");
  });
  expect(screen.queryAllByRole("button", { name: /new posts?$/ })).toHaveLength(0);

  const holds = await unread(false);
  // Read, and the reader chose to be asked: a turn later the posts still wait.
  await act(async () => {
    await Promise.resolve();
  });
  expect(screen.getByRole("button", { name: "2 new posts" })).not.toBeNull();
  expect(holds.getAllByRole("article")).toHaveLength(2);
});

test("for a reader who did not, new posts go in by themselves, with no button", async () => {
  const shown = await homeWith({ timeline_auto_insert: true });

  twoArrive(shown);

  await waitFor(() => {
    if (shown.feed.getAllByRole("article").length !== 4) throw new Error("the new posts did not go in");
  });
  expect(screen.queryAllByRole("button", { name: /new posts?$/ })).toHaveLength(0);
});
/** The ways to start under the home timeline's sentence, as the screen shows them; null while there are none. */
const doors = () => screen.queryByRole("list", { name: "Ways to start" });
/** The texts of the ways to start, the one to take first first. */
const doorTexts = () =>
  within(screen.getByRole("list", { name: "Ways to start" }))
    .getAllByRole("listitem")
    .map((item) => item.textContent);

/** Quickdeals follows no one: the server suggests people to them, and their home holds one post, their own. */
const newcomer: FakeOptions = { viewer: "quickdeals" };

/** Waits until the server's answers are all in. */
const atRest = (data: ReturnType<typeof fakeData>["data"]) =>
  waitFor(() => {
    if (data.queryClient.isFetching() > 0) throw new Error("the server's answers are still on their way");
  });

test("for a reader who follows no one, the end of their home waits for the suggestions, then leads on with Find people under the posts", async () => {
  const { fake, data } = fakeData(newcomer);
  const suggestions = fake.script("GET /accounts/suggestions", { hold: "response" });
  const loading = loadHomeTimeline(data);
  renderFeature(data, <HomeTimeline />);

  await suggestions.served();
  expect(doors()).toBeNull();

  suggestions.release();
  await loading;
  const list = await screen.findByRole("list", { name: "Ways to start" });
  expect(screen.getByText("You have read everything.")).not.toBeNull();
  expect(doorTexts()[0]?.startsWith("Find people")).toBe(true);
  const [first] = within(screen.getByRole("feed", { name: "Home timeline" })).getAllByRole("article");
  if (first === undefined) throw new Error("test: the home timeline shows no post");
  expect(first.compareDocumentPosition(list) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
});

// The first paint does not wait for a retry of the suggestions after a failed answer.
test("for a reader who follows no one, suggestions that fail leave Find people out, and the local timeline leads", async () => {
  const { fake, data } = fakeData(newcomer);
  const suggestions = fake.script("GET /accounts/suggestions", { fail: 500 });
  await loadHomeTimeline(data);
  renderFeature(data, <HomeTimeline />);

  expect(screen.getAllByRole("article").length).toBeGreaterThan(0);
  await atRest(data);
  expect(suggestions.seen).toHaveLength(1);
  expect(doorTexts()[0]?.startsWith("Local timeline")).toBe(true);
  expect(doorTexts().some((text) => text.startsWith("Find people"))).toBe(false);
  expect(screen.queryAllByRole("alert")).toHaveLength(0);
});

test("for a reader who follows no one, suggestions that name no one leave Find people out", async () => {
  const { fake, data } = fakeData(newcomer);
  fake.script("GET /accounts/suggestions", { change: (page) => ({ ...page, items: [] }) });
  await loadHomeTimeline(data);
  renderFeature(data, <HomeTimeline />);

  await atRest(data);
  expect(doorTexts().some((text) => text.startsWith("Find people"))).toBe(false);
});

test("for a reader who follows someone, the suggestions are asked once the timeline is read to its end, and Find people leads on", async () => {
  const { fake, data } = fakeData(server);
  const suggestions = fake.script("GET /accounts/suggestions");
  await loadHomeTimeline(data);
  expect(suggestions.seen).toHaveLength(0);
  renderFeature(data, <HomeTimeline />);

  expect(post("Bread at ten on Saturday")).toBeDefined();
  await screen.findByRole("list", { name: "Ways to start" });
  expect(suggestions.seen).toHaveLength(1);
  expect(doorTexts()[0]?.startsWith("Find people")).toBe(true);
});

test("Write a post, a way on from the end of the home timeline, opens the composer for a new post", async () => {
  const { data } = fakeData(newcomer);
  await loadHomeTimeline(data);
  const composed: ComposeRequest[] = [];
  const user = renderFeature(
    data,
    <PostActions onCompose={(to) => composed.push(to)}>
      <HomeTimeline />
    </PostActions>,
  );

  await user.click(await screen.findByRole("button", { name: /^Write a post/ }));

  expect(composed).toEqual([{ kind: "new" }]);
});
