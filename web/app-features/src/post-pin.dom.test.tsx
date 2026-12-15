// SPDX-License-Identifier: AGPL-3.0-only

// Pinning a post to the reader's profile from its More menu (#3631), pressed on the home timeline under PostActions:
// which posts offer Pin to profile or Unpin from profile, what the live region says once the server answered, the
// server's refusal at the limit, and a write that got no answer.

import { expect, onTestFinished, test } from "bun:test";
import { scenario, type FakeSeed } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { PostActions } from "./post-actions";
import { fakeData, renderFeature } from "./test/feature";
import { HomeTimeline } from "./timeline/home";
import { loadHomeTimeline } from "./timeline/load";

/** The words of the menu's items in English and Japanese. */
const words = {
  en: { more: "More", pin: "Pin to profile", unpin: "Unpin from profile" },
  ja: { more: "その他", pin: "プロフィールにピン留め", unpin: "プロフィールのピン留めを外す" },
} as const;

/**
 * A server where the reader follows sam: the reader's posts "Post 1"…"Post <own>", the first `pinned` of them pinned,
 * and their direct message to sam; sam's "The first loaf.", which the reader boosted, and sam's boost of "Post 1".
 */
const seedOf = (own: number, pinned: number): FakeSeed => ({
  ...scenario,
  follows: [{ follower: "yuki", followee: "sam" }],
  posts: [
    ...Array.from({ length: own }, (_, i) => ({
      key: `own${String(i + 1)}`,
      author: "yuki",
      text: `Post ${String(i + 1)}`,
      visibility: "public" as const,
      language: "en",
      pinned: i < pinned,
    })),
    { key: "direct", author: "yuki", text: "@sam See you at the bakery.", visibility: "direct", language: "en" },
    { key: "loaf", author: "sam", text: "The first loaf.", visibility: "public", language: "en" },
  ],
  interactions: [
    { kind: "boost", by: "yuki", post: "loaf" },
    { kind: "boost", by: "sam", post: "own1" },
  ],
  restrictions: [],
  lists: [],
  drafts: [],
  announcements: [],
  events: [],
  conversationReads: [],
});

/** The home timeline of a server of `seedOf(own, pinned)`, drawn under PostActions in `locale`. */
async function timeline({
  own = 2,
  pinned = 0,
  locale = "en",
}: {
  own?: number;
  pinned?: number;
  locale?: "en" | "ja";
}) {
  const made = fakeData({ seed: seedOf(own, pinned) });
  await loadHomeTimeline(made.data);
  made.requests.length = 0;
  const user = renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <HomeTimeline />
    </PostActions>,
    locale,
  );
  const { more } = words[locale];
  /** Every post on the screen that says `text`: the post itself and each boost of it. */
  const posts = (text: string | RegExp) =>
    screen.getAllByRole("article").filter((article) => within(article).queryAllByText(text).length > 0);
  /** The post that says `text`, the first one shown. */
  const post = (text: string | RegExp) => {
    const found = posts(text)[0];
    if (found === undefined) throw new Error(`test: the timeline shows no post that says ${text}`);
    return found;
  };
  /** Opens the More menu of `article`, and gives the words of its items, closing it again. */
  const itemsOf = async (article: HTMLElement) => {
    await user.click(within(article).getByRole("button", { name: more }));
    const items = within(await screen.findByRole("menu", { name: more }))
      .getAllByRole("menuitem")
      .map((item) => item.textContent);
    await user.keyboard("{Escape}");
    await waitFor(() => {
      if (screen.queryAllByRole("menu").length > 0) throw new Error("the menu is still open");
    });
    return items;
  };
  /** Opens the More menu of `article`, and chooses its item `name`. */
  const choose = async (article: HTMLElement, name: string) => {
    await user.click(within(article).getByRole("button", { name: more }));
    await user.click(within(await screen.findByRole("menu", { name: more })).getByRole("menuitem", { name }));
    await waitFor(() => {
      if (screen.queryAllByRole("menu").length > 0) throw new Error("the menu is still open");
    });
  };
  return { ...made, user, posts, post, itemsOf, choose };
}

/** The end of the home timeline, under the posts these tests read. */
const homeEnd = new Set(["You have read everything.", "すべて読みました。"]);

/**
 * What the page's live regions say now: the words of each status that says something, but the end of the home
 * timeline, which stands under these few posts and says it was read to its end, in either language.
 */
const notices = () =>
  screen
    .queryAllByRole("status")
    .map((region) => region.textContent)
    .filter((said) => said !== "" && !homeEnd.has(said));

/** The status that says `said`, or nothing. */
const noticeOf = (said: string) => screen.queryAllByRole("status").find((region) => region.textContent.includes(said));

/** Waits until a live region says `said`. */
const says = (said: string) =>
  waitFor(() => {
    if (noticeOf(said) === undefined)
      throw new Error(`the live region does not say "${said}"; it says ${JSON.stringify(notices())}`);
  });

/** Keeps every notice the live regions say from now until the test ends, each once as it comes. */
function heard() {
  const said: string[] = [];
  const listen = () => {
    for (const notice of notices()) if (!said.includes(notice)) said.push(notice);
  };
  const observer = new MutationObserver(listen);
  observer.observe(document.body, { childList: true, subtree: true, characterData: true });
  onTestFinished(() => {
    observer.disconnect();
  });
  return () => {
    listen();
    return said;
  };
}

const pinItems = (items: readonly (string | null)[]) =>
  items.filter((item) => item === words.en.pin || item === words.en.unpin);

test("the reader's own post offers Pin to profile, or Unpin from profile once pinned", async () => {
  const { post, itemsOf } = await timeline({ own: 2, pinned: 1 });

  expect(pinItems(await itemsOf(post("Post 2")))).toEqual([words.en.pin]);
  expect(pinItems(await itemsOf(post("Post 1")))).toEqual([words.en.unpin]);
});

test("another's post, the reader's boost of it, and the reader's direct post offer neither", async () => {
  const { posts, post, itemsOf } = await timeline({});
  const loaves = posts("The first loaf.");
  expect(loaves.length).toBeGreaterThan(0);

  for (const loaf of loaves) expect(pinItems(await itemsOf(loaf))).toEqual([]);
  // Its mention of sam is a link of its own, so its words are matched by a pattern.
  expect(pinItems(await itemsOf(post(/See you at the bakery\.$/)))).toEqual([]);
});

test("another's boost of the reader's post follows the boosted post, and pinning it from there pins the post", async () => {
  const { fake, posts, itemsOf, choose } = await timeline({});
  const sent = fake.script("POST /statuses/{id}/pin");
  // sam's boost of it alone, the later of the two: a timeline shows each post once.
  expect(posts("Post 1")).toHaveLength(1);
  for (const shown of posts("Post 1")) expect(pinItems(await itemsOf(shown))).toEqual([words.en.pin]);

  const boost = posts("Post 1")[0];
  if (boost === undefined) throw new Error("test: no boost of Post 1");
  await choose(boost, words.en.pin);
  const { url } = await sent.arrived();
  expect(url.pathname).toEndWith(`/statuses/${fake.idOf("own1")}/pin`);
  await says("Post pinned to your profile");

  for (const shown of posts("Post 1")) expect(pinItems(await itemsOf(shown))).toEqual([words.en.unpin]);
});

test("Pin to profile is offered at the limit too", async () => {
  const { post, itemsOf } = await timeline({ own: 6, pinned: 5 });

  expect(pinItems(await itemsOf(post("Post 6")))).toEqual([words.en.pin]);
});

test("pin then unpin flips the item, and the live region says each once the server answered", async () => {
  const { fake, post, itemsOf, choose } = await timeline({});
  const said = heard();
  const pinned = fake.script("POST /statuses/{id}/pin", { hold: "request" });

  await choose(post("Post 2"), words.en.pin);
  await pinned.arrived();
  // Not before the server has answered.
  expect(said()).toEqual([]);
  pinned.release();
  await says("Post pinned to your profile");
  expect(within(noticeOf("Post pinned to your profile") ?? document.body).queryAllByRole("button")).toHaveLength(0);
  expect(pinItems(await itemsOf(post("Post 2")))).toEqual([words.en.unpin]);

  const unpinned = fake.script("DELETE /statuses/{id}/pin");
  await choose(post("Post 2"), words.en.unpin);
  const { url } = await unpinned.arrived();
  expect(url.pathname).toEndWith(`/statuses/${fake.idOf("own2")}/pin`);
  await says("Post unpinned from your profile");
  expect(pinItems(await itemsOf(post("Post 2")))).toEqual([words.en.pin]);
  expect(said()).toEqual(["Post pinned to your profile", "Post unpinned from your profile"]);
});

test("a sixth pin the server refuses says the server's words, with no Try again, and the post stays unpinned", async () => {
  const { post, itemsOf, choose } = await timeline({ own: 6, pinned: 5 });
  const said = heard();
  const refusal = "You can pin at most 5 posts. Unpin one first.";

  await choose(post("Post 6"), words.en.pin);
  await says(refusal);
  expect(said().filter((notice) => notice.includes("Post pinned to your profile"))).toEqual([]);
  expect(within(noticeOf(refusal) ?? document.body).queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
  expect(screen.queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
  expect(pinItems(await itemsOf(post("Post 6")))).toEqual([words.en.pin]);
});

for (const { item, route, pinned, failed, done } of [
  {
    item: words.en.pin,
    route: "POST /statuses/{id}/pin",
    pinned: 0,
    failed: "Pinning the post did not finish.",
    done: "Post pinned to your profile",
  },
  {
    item: words.en.unpin,
    route: "DELETE /statuses/{id}/pin",
    pinned: 1,
    failed: "Unpinning the post did not finish.",
    done: "Post unpinned from your profile",
  },
] as const)
  test(`${item} that gets no answer says "${failed}", puts the item back, and Try again sends it again`, async () => {
    const { fake, user, post, itemsOf, choose } = await timeline({ own: 1, pinned });
    const said = heard();
    const every = fake.script(route);
    const lost = fake.script(route, { times: 1, hold: "request", fail: "network" });

    await choose(post("Post 1"), item);
    await lost.arrived();
    lost.release();
    await says(failed);
    expect(said().filter((notice) => notice.includes(done))).toEqual([]);
    expect(within(noticeOf(failed) ?? document.body).getAllByRole("button", { name: "Try again" })).toHaveLength(1);
    expect(pinItems(await itemsOf(post("Post 1")))).toEqual([item]);

    await user.click(screen.getByRole("button", { name: "Try again" }));
    await says(done);
    const path = `/api/v1/statuses/${fake.idOf("own1")}/pin`;
    expect(every.seen.map((request) => request.url.pathname)).toEqual([path, path]);
    expect(pinItems(await itemsOf(post("Post 1")))).toEqual([item === words.en.pin ? words.en.unpin : words.en.pin]);
  });

test("the items are in the reader's language: ja", async () => {
  const { post, itemsOf } = await timeline({ own: 2, pinned: 1, locale: "ja" });

  expect(await itemsOf(post("Post 2"))).toContain(words.ja.pin);
  expect(await itemsOf(post("Post 1"))).toContain(words.ja.unpin);
});
