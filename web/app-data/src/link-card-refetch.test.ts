// SPDX-License-Identifier: AGPL-3.0-only

// The refetch of a link card as data (#4145, ADR-0062 §6): once the server says how it ended, every copy the client
// holds of a post whose card was made from the URL (`card.link_url`) shows the new card, or none where the server
// removed it, without reading the post again; the card of another link stays. What the screen does with it, and when it
// reads again, is the app's link-card-refetch.dom.test.tsx's.

import { expect, test } from "bun:test";
import { createFakeApi, scenario } from "@my/e2e/fake";
import { loadAdminLinkCard } from "./link-card-refetch";
import { cachedStatus, shadowed } from "./shadow";
import type { Status } from "./statuses";
import { dataOn } from "./test/data";
import { statusQuery } from "./thread";
import { homeTimelineQuery } from "./timeline";

type Card = NonNullable<Status["card"]>;

/**
 * A client of hana's that holds the home timeline and one post of it alone: sam's post `linking`, whose card was made
 * from the link `url` and leads where it redirects; marco's boost of it and quote of it; and `other`, whose card
 * leads to `url` itself but was made from another link. `titles()` is the title of the card each copy shows.
 */
async function holding(key: string) {
  const fake = createFakeApi({
    viewer: "hana",
    about: { linkCards: "obeys" },
    seed: {
      people: scenario.people,
      follows: ["sam", "marco"].map((followee) => ({ follower: "hana", followee })),
      posts: [
        { key: "linking", author: "sam", text: "Read this.", visibility: "public", language: "en" },
        { key: "quoting", author: "marco", text: "So true.", visibility: "public", language: "en", quote: "linking" },
        { key: "other", author: "sam", text: "And this.", visibility: "public", language: "en" },
      ],
      interactions: [{ kind: "boost", by: "marco", post: "linking" }],
    },
  });
  const url = decodeURIComponent(fake.operations.id(`link:${key}`));
  const card = (title: string, more: Partial<Card>): Card => ({
    url,
    link_url: url,
    title,
    description: "",
    site_name: "Old",
    ...more,
  });
  const [linking, quoting, other] = ["linking", "quoting", "other"].map(fake.idOf) as [string, string, string];
  const carded = (status: Status): Status => ({
    ...status,
    ...(status.id === linking ? { card: card("Old card", { url: `${url}/moved` }) } : {}),
    ...(status.id === other ? { card: card("Another link's", { link_url: "https://short.test/a" }) } : {}),
    ...(status.boost ? { boost: carded(status.boost) } : {}),
    ...(status.quote?.quoted_status
      ? { quote: { ...status.quote, quoted_status: carded(status.quote.quoted_status) } }
      : {}),
  });
  fake.script("GET /timelines/home", { change: (page) => ({ ...page, items: page.items.map(carded) }) });
  fake.script("GET /statuses/{id}", { change: carded });
  const { data, requests } = dataOn(fake);
  const home = homeTimelineQuery(data);
  await data.queryClient.infiniteQuery({ ...home, staleTime: Infinity });
  await data.queryClient.query(statusQuery(data, linking));

  const title = (status: Status | null | undefined) =>
    status ? (shadowed(data, status)?.card?.title ?? "none") : "no post";
  const titles = () => {
    const items =
      data.queryClient
        .getQueryData<{ pages: { items: Status[] }[] }>(home.queryKey)
        ?.pages.flatMap((page) => page.items)
        .flatMap((status) => shadowed(data, status) ?? []) ?? [];
    return {
      home: title(items.find((s) => s.id === linking)),
      boost: title(items.find((s) => s.boost?.id === linking)?.boost),
      quote: title(items.find((s) => s.id === quoting)?.quote?.quoted_status),
      alone: title(data.queryClient.getQueryData<Status>(statusQuery(data, linking).queryKey)),
      cached: title(cachedStatus(data, linking)),
      other: title(items.find((s) => s.id === other)),
    };
  };
  return { data, requests, url, titles };
}

const everywhere = (card: string) => ({
  home: card,
  boost: card,
  quote: card,
  alone: card,
  cached: card,
  other: "Another link's",
});

for (const [what, key, shows] of [
  ["succeeded shows the new card", "plain", "The first tomatoes are in, and the basil survived the frost after all."],
  ["took the card away shows none", "none", "none"],
] as const)
  test(`a refetch that ${what} in every copy of a post of the link, and leaves the cards of other links`, async () => {
    const { data, requests, url, titles } = await holding(key);
    expect(titles()).toEqual(everywhere("Old card"));
    const asked = requests.length;

    await loadAdminLinkCard(data, url);

    expect(titles()).toEqual(everywhere(shows));
    expect(requests.slice(asked).map((request) => request.replace(/\?.*$/, ""))).toEqual(["GET /admin/link_cards"]);
  });

test("a refetch that still waits leaves the cards as they are", async () => {
  const { data, url, titles } = await holding("waiting");

  await loadAdminLinkCard(data, url);

  expect(titles()).toEqual(everywhere("Old card"));
});
