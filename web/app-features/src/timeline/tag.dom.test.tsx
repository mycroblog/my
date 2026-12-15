// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { followTag, tagQuery, type AppData } from "@my/app-data";
import { scenario, type FakeOptions } from "@my/e2e/fake";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { PostActions } from "../post-actions";
import { fakeData, renderFeature } from "../test/feature";
import { device } from "../test/share";
import { TagTimeline } from "./tag";
import { loadTagTimeline } from "./load";

/**
 * A server with the hashtag `baking`, which sam's post first wrote "Baking" (or which no post has), read as the
 * screen opens, by a reader who follows it or not, or by a visitor.
 */
async function opened({
  posts = true,
  following = false,
  ...options
}: FakeOptions & { posts?: boolean; following?: boolean } = {}) {
  const { data, requests } = fakeData({
    seed: {
      people: scenario.people,
      posts: posts
        ? [{ key: "t", author: "sam", text: "Day 3 of #Baking.", visibility: "public", language: "en" }]
        : [],
    },
    ...options,
  });
  if (following) await followTag(data, "baking", true);
  await loadTagTimeline(data, "baking");
  await data.queryClient.query(tagQuery(data, "baking"));
  return { data, requests };
}

/** The hashtag's screen on `data`, alone in the document, for a reader of `locale`. */
function shown(data: AppData, locale = "en", signIn?: (returnTo: string) => void) {
  cleanup();
  renderFeature(
    data,
    <PostActions onCompose={() => undefined}>
      <TagTimeline name="baking" onBack={() => undefined} signIn={signIn} />
    </PostActions>,
    locale,
  );
}

const follows = (before: Element, after: Element) =>
  (before.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

test("the loader reads the hashtag's timeline, and the column shows its posts under the hashtag's name", async () => {
  const { data, requests } = await opened();
  expect(requests).toContain("GET /timelines/tag/baking");

  shown(data);
  const feed = screen.getByRole("feed", { name: "Posts with #Baking" });
  expect(within(feed).getByText(/^Day 3 of/)).not.toBeNull();
});

test("the head reads Back, then the hashtag as the server first wrote it as the heading, then Follow, and no count", async () => {
  const { data } = await opened();
  shown(data);
  const heading = screen.getByRole("heading", { level: 2 });
  const follow = screen.getByRole("button", { name: "Follow" });

  expect(heading.textContent).toBe("#Baking");
  expect(follows(screen.getByRole("button", { name: "Back" }), heading)).toBe(true);
  expect(follows(heading, follow)).toBe(true);
  expect(follows(follow, screen.getByRole("feed"))).toBe(true);
});

test("a hashtag the reader follows shows Following, in the reader's language", async () => {
  const { data } = await opened({ following: true });

  shown(data);
  expect(screen.getByRole("button", { name: "Following" })).not.toBeNull();
  shown(data, "ja");
  expect(screen.getByRole("button", { name: "フォロー中" })).not.toBeNull();
});

test("a hashtag with no posts says so, in en and ja, and shows no feed", async () => {
  // No post wrote it, so the server names it as it was asked.
  const { data } = await opened({ posts: false });

  shown(data);
  expect(screen.getByText("No posts with #baking yet.")).not.toBeNull();
  expect(screen.queryAllByRole("feed")).toHaveLength(0);
  shown(data, "ja");
  expect(screen.getByText("まだ #baking の投稿はありません。")).not.toBeNull();
});

// Share (#4055): the head's More, after Follow, holds Share, which hands the hashtag's page here and its name to the
// device's share sheet, or copies the page's address where there is no sheet and says so.

/** The hashtag's screen on `data`, alone in the document, and the reader's hands. */
function drawn(data: AppData, signIn?: (returnTo: string) => void) {
  cleanup();
  return renderFeature(
    data,
    <PostActions onCompose={() => undefined}>
      <TagTimeline name="baking" onBack={() => undefined} signIn={signIn} />
    </PostActions>,
  );
}

/** The row of the hashtag's heading, which holds its actions: each post below has a More of its own. */
const head = () => {
  const row = screen.getByRole("heading", { level: 2 }).parentElement;
  if (row === null) throw new Error("test: the heading has no row");
  return within(row);
};

/** The hashtag's page on this server, whole. */
const tagPage = () => new URL("/tags/baking", document.URL).href;

test("the head reads Follow, then a More that holds Share, which opens the share sheet with the hashtag's page and name", async () => {
  const { data } = await opened();
  const user = drawn(data);
  const seen = device({ sheet: "shared" });
  const follow = head().getByRole("button", { name: "Follow" });
  const more = head().getByRole("button", { name: "More" });
  expect(follows(follow, more)).toBe(true);
  expect(follows(more, screen.getByRole("feed"))).toBe(true);

  await user.click(more);
  await user.click(within(await screen.findByRole("menu", { name: "More" })).getByRole("menuitem", { name: "Share" }));

  await waitFor(() => {
    if (seen.sheet.length === 0) throw new Error("test: the share sheet did not open");
  });
  expect(seen.sheet).toEqual([{ url: tagPage(), title: "#Baking" }]);
  expect(seen.copied).toEqual([]);
});

test("a visitor's Share, with no share sheet, copies the hashtag's page and says so, in en and ja", async () => {
  const { data } = await opened({ visitor: true });
  for (const [locale, more, share, copied] of [
    ["en", "More", "Share", "Link copied"],
    ["ja", "その他", "共有", "リンクをコピーしました"],
  ] as const) {
    cleanup();
    const user = renderFeature(
      data,
      <PostActions onCompose={() => undefined}>
        <TagTimeline name="baking" onBack={() => undefined} signIn={() => undefined} />
      </PostActions>,
      locale,
    );
    const seen = device({ clipboard: "copies" });

    await user.click(head().getByRole("button", { name: more }));
    await user.click(within(await screen.findByRole("menu")).getByRole("menuitem", { name: share }));

    await waitFor(() => {
      if (!screen.queryAllByRole("status").some((region) => region.textContent === copied))
        throw new Error(`test: the page does not say ${copied}`);
    });
    expect(seen.copied).toEqual([tagPage()]);
  }
});

test("a visitor reads the posts, and is offered Follow", async () => {
  const { data } = await opened({ visitor: true });

  shown(data, "en", () => undefined);
  expect(within(screen.getByRole("feed")).getByText(/^Day 3 of/)).not.toBeNull();
  expect(screen.getByRole("button", { name: "Follow" })).not.toBeNull();
});
