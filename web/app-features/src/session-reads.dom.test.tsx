// SPDX-License-Identifier: AGPL-3.0-only

// What the screens ask of the server again when they open later (ADR-0028 §7): the instance is read once a session,
// whatever opens and whatever posts arrive, and a list that shows the reader's follow of each account reads those
// relationships with its page, so that no row of it asks for its own when the list opens again.

import { expect, test } from "bun:test";
import {
  instanceQuery,
  postStatus,
  receiveHomeStatuses,
  useArticleAuthoring,
  useArticleLimits,
  useComposeSettings,
  useInstance,
  viewerQuery,
} from "@my/app-data";
import { scenario } from "@my/e2e/fake";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { FollowRequests } from "./notifications/follow-requests";
import { loadFollowRequests } from "./notifications/load";
import { Notifications } from "./notifications/notifications";
import { loadNotifications } from "./notifications/load";
import { FindPeople } from "./people/people";
import { loadPeople } from "./people/load";
import { PostActions } from "./post-actions";
import { Follows } from "./profile/follows";
import { loadFollows } from "./profile/load";
import { Search } from "./search/search";
import { fakeData, later, renderFeature, type FakeData } from "./test/feature";
import { atRest } from "./test/security";
import { HomeTimeline } from "./timeline/home";
import { loadHomeTimeline } from "./timeline/load";

/** The reads of the instance among `requests`. */
const instanceReads = (requests: readonly string[]) => requests.filter((r) => r === "GET /instance");

/** The app's data once the shell started: the instance and the reader's account read. */
async function started(made: FakeData = fakeData()): Promise<FakeData> {
  await made.data.queryClient.query(instanceQuery(made.data));
  await made.data.queryClient.query(viewerQuery(made.data));
  return made;
}

/** What the screens that read the instance read of it: the shell's, the composer's and the article editor's. */
function InstanceReaders() {
  useInstance();
  useComposeSettings();
  useArticleLimits();
  useArticleAuthoring();
  return null;
}

test("the instance is read once a session: screens opened later, past the 30 s every other read stays fresh, read it no more", async () => {
  const made = await started();

  for (let open = 0; open < 3; open++) {
    later(made.data);
    renderFeature(made.data, <InstanceReaders />);
    await atRest(made);
    cleanup();
  }

  expect(instanceReads(made.requests)).toHaveLength(1);
});

test("a post the reader wrote and posts the stream brought, each drawn with its actions, read the instance no more", async () => {
  const made = await started(
    fakeData({
      seed: {
        people: scenario.people,
        follows: [{ follower: "yuki", followee: "sam" }],
        posts: [{ key: "loaf", author: "sam", text: "The first loaf.", visibility: "public", language: "en" }],
      },
    }),
  );
  await loadHomeTimeline(made.data);
  renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <HomeTimeline />
    </PostActions>,
  );
  const feed = within(screen.getByRole("feed", { name: "Home timeline" }));
  await atRest(made);
  later(made.data);

  await act(async () => {
    await postStatus(made.data, { text: "Bread at nine.", visibility: "public" }, "post-1");
  });
  await feed.findByText("Bread at nine.");
  const arrived = made.fake.newPosts(2);
  act(() => {
    receiveHomeStatuses(made.data, arrived);
  });
  await waitFor(() => {
    if (feed.getAllByRole("article").length < 4) throw new Error("test: the streamed posts are not drawn yet");
  });
  await atRest(made);

  expect(instanceReads(made.requests)).toHaveLength(1);
});

/** The reads of the reader's relationships among `requests`. */
const relationshipReads = (requests: readonly string[]) =>
  requests.filter((r) => r.startsWith("GET /accounts/relationships"));

/** A list that shows the reader's follow of each of its accounts: how it is loaded, drawn, and what reads a page of it. */
type Listed = {
  readonly name: string;
  readonly made: () => FakeData;
  readonly load: (made: FakeData) => Promise<void>;
  readonly drawn: () => ReactNode;
  readonly page: RegExp;
};

const lists: readonly Listed[] = [
  {
    name: "an account's followers",
    made: () => fakeData(),
    load: ({ data }) => loadFollows(data, "sam", "followers"),
    drawn: () => <Follows acct="sam" list="followers" onList={() => undefined} onBack={() => undefined} />,
    page: /^GET \/accounts\/[^/]+\/followers/,
  },
  {
    name: "the follow requests",
    made: () => fakeData({ viewer: "ren", followRequests: { from: ["marco", "mio"] } }),
    load: ({ data }) => loadFollowRequests(data),
    drawn: () => <FollowRequests onBack={() => undefined} />,
    page: /^GET \/follow_requests/,
  },
  {
    name: "the suggested people",
    made: () => fakeData({ viewer: "sam" }),
    load: ({ data }) => loadPeople(data),
    drawn: () => <FindPeople />,
    page: /^GET \/(accounts\/)?suggestions/,
  },
  {
    name: "the accounts a search found",
    made: () => fakeData({ viewer: "sam" }),
    load: () => Promise.resolve(),
    drawn: () => <Search q="a" onQuery={() => undefined} />,
    page: /^GET \/accounts\/search/,
  },
  {
    name: "the notifications",
    made: () =>
      fakeData({
        viewer: "sam",
        seed: {
          people: scenario.people,
          follows: ["marco", "layla", "hana"].map((follower) => ({ follower, followee: "sam" })),
        },
      }),
    load: ({ data }) => loadNotifications(data),
    drawn: () => (
      <PostActions onCompose={() => undefined}>
        <Notifications instance="my.example" />
      </PostActions>
    ),
    page: /^GET \/notifications(\?|$)/,
  },
];

for (const list of lists)
  test(`${list.name}, opened again past the 30 s, read the relationships with its pages and no row reads its own`, async () => {
    const made = list.made();
    const open = async () => {
      await list.load(made);
      renderFeature(made.data, list.drawn());
      await screen.findAllByRole("button", { name: /^(Follow|Following|Follow back|Requested|Approve)$/ });
      await atRest(made);
    };
    await open();
    expect(relationshipReads(made.requests).length).toBeGreaterThan(0);
    cleanup();
    later(made.data);
    made.requests.length = 0;

    await open();

    // A page read again brings the relationships of its accounts in one request; whatever reads more is a row's own.
    const pages = made.requests.filter((r) => list.page.test(r)).length;
    expect(relationshipReads(made.requests).length).toBeLessThanOrEqual(pages);
  });
