// SPDX-License-Identifier: AGPL-3.0-only

// A post that links to an event, a post or a profile of this server shows its card on the real server (ADR-0062 §21),
// which builds it for whoever reads: a click opens the page, and a private post's link shows a card to a follower of its
// author and none to anyone else. What each card says and when it is drawn are the components' and the route tests'
// (web/app-components post-page-cards.dom.test.tsx, web/app page-cards.dom.test.tsx).

import { EventPage, homeTimeline, Profile, Thread } from "./screens";
import { expect, test } from "./test";

test("links to an event, a post and a profile show their cards, which open the pages; a private post's shows none to a stranger", async ({
  page,
  browser,
  baseURL,
  signIn,
  signedIn,
  fresh,
}) => {
  if (baseURL === undefined) throw new Error("e2e: no demo server");
  const author = await fresh.person();
  const linker = await fresh.person({ follows: [author] });
  const reader = await fresh.person({ follows: [linker] });
  const event = await fresh.event(author, { title: "Harbour walk" });
  const open = await fresh.post(author, { text: "The harbour was empty this morning." });
  const kept = await fresh.post(author, { text: "For my followers alone.", visibility: "private" });
  const pathOf = (id: string) => `/@${author.username}/status/${id}`;
  const linking = async (what: string, path: string) =>
    (await fresh.post(linker, { text: `${what} ${baseURL}${path}` })).text;
  const toEvent = await linking("Come along:", `/events/${event.id}`);
  const toPost = await linking("This one:", pathOf(open.id));
  const toProfile = await linking("Follow them:", `/@${author.username}`);
  const toKept = await linking("Not for all:", pathOf(kept.id));
  // The word unique to each post finds it: a card takes the address out of the text.
  const wordOf = (text: string) => text.split(" ").at(-1) ?? text;

  await signIn(reader);
  const home = homeTimeline(page);
  const post = (text: string) => home.post(linker.displayName, wordOf(text));

  await post(toEvent)
    .card(new RegExp(`^Event ${event.title} `))
    .click();
  await expect(new EventPage(page, event.id).title(event.title)).toBeVisible();

  await page.goto("/");
  await post(toPost)
    .card(new RegExp(`^Post ${open.text.replaceAll(".", "\\.")} `))
    .click();
  await expect(new Thread(page).post(author.displayName, open.text).article).toBeVisible();

  await page.goto("/");
  await post(toProfile)
    .card(new RegExp(`^Profile ${author.displayName} `))
    .click();
  await expect(new Profile(page, author).heading).toBeVisible();

  await page.goto("/");
  await expect(post(toKept).article).toBeVisible();
  await expect(post(toKept).card(/^Post /)).toHaveCount(0);
  await expect(post(toKept).article).not.toContainText(kept.text);

  // The one who follows the author sees the card of the same post.
  const other = await browser.newContext({ baseURL, extraHTTPHeaders: { "X-Forwarded-For": "198.19.250.2" } });
  const theirs = await other.newPage();
  await signedIn(theirs, linker);
  await theirs.goto("/");
  await expect(
    homeTimeline(theirs)
      .post(linker.displayName, wordOf(toKept))
      .card(new RegExp(`^Post ${kept.text.replaceAll(".", "\\.")} `)),
  ).toBeVisible();
  await other.close();
});
