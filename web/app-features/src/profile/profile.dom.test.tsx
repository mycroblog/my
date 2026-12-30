// SPDX-License-Identifier: AGPL-3.0-only

// A profile as a feature: what its loader reads, what its head says of the account and of the reader's relationship
// with it, and what a press on one of its posts asks of the server or of the screen.

import { expect, test } from "bun:test";
import { accountStatusesQuery, homeTimelineQuery, type FollowsList } from "@my/app-data";
import { fakeOrigin, scenario, type FakeApi, type FakeOptions } from "@my/e2e/fake";
import type { BoundFunctions, queries } from "@testing-library/dom";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { PostActions, type ComposeRequest } from "../post-actions";
import { fakeData, renderFeature } from "../test/feature";
import { muteForTitle, muteLengths } from "../test/mute";
import { device } from "../test/share";
import { Follows } from "./follows";
import { loadFollows, loadOwnProfile, loadProfile } from "./load";
import { OwnProfile, Profile } from "./profile";

const sora = "sora@photos.example";

/** The scenario, where sora's profile on another server names a website, and the reader follows sora back. */
const followingSora: FakeOptions = {
  seed: {
    ...scenario,
    people: scenario.people.map((p) =>
      p.username === sora ? { ...p, fields: [["Website", "https://sora.photos.example"]] } : p,
    ),
    follows: [...scenario.follows, { follower: "yuki", followee: sora }],
  },
};

/** A server where nobody follows anybody, and the reader mutes sam, whom they follow, when `muted`. */
const strangers = (muted = false): FakeOptions => ({
  seed: {
    people: scenario.people,
    follows: muted ? [{ follower: "yuki", followee: "sam" }] : [],
    restrictions: muted ? [{ kind: "mute", by: "yuki", target: "sam" }] : [],
  },
});

/**
 * The profile of `acct` on a server of `options` (the scenario by default), loaded and drawn: its head, once it says
 * `settled`, which only the reader's relationship with the account brings.
 */
async function shown(acct: string, options: FakeOptions, settled: () => HTMLElement) {
  const made = fakeData(options);
  await loadProfile(made.data, acct);
  const composed: ComposeRequest[] = [];
  const user = renderFeature(
    made.data,
    <PostActions onCompose={(to) => composed.push(to)}>
      <Profile acct={acct} />
    </PostActions>,
  );
  await waitFor(settled);
  const head = within(screen.getByRole("region"));
  return { ...made, user, composed, head, buttons: () => head.queryAllByRole("button").map(nameOf) };
}

const nameOf = (element: HTMLElement) => element.getAttribute("aria-label") ?? element.textContent;
const button = (name: string) => () => screen.getByRole("button", { name });
/** A count of the head, by its label. */
const count = (label: string) =>
  screen
    .getByRole("link", { name: new RegExp(`^${label}`) })
    .textContent.replace(label, "")
    .trim();

test("the loader reads the account of the handle and the viewer's own", async () => {
  const { data, requests } = fakeData();

  await loadProfile(data, sora);

  expect(requests.slice(0, 2)).toEqual([
    "GET /accounts/lookup?acct=sora%40photos.example&resolve=true",
    "GET /accounts/verify_credentials",
  ]);
});

test("the profile of a post's author shows at once from the post's copy, and the counts the account's fetch brings", async () => {
  // The reader follows hana alone, whose one post is their home timeline.
  const { fake, data, requests } = fakeData({
    seed: {
      people: scenario.people,
      follows: [{ follower: "yuki", followee: "hana" }],
      posts: [{ key: "post", author: "hana", text: "Welcome.", visibility: "public", language: "en" }],
    },
  });
  const home = homeTimelineQuery(data).queryKey;
  await data.queryClient.infiniteQuery(homeTimelineQuery(data));
  // The home timeline was fetched a minute ago: its copy of hana is stale, and others followed hana since.
  data.queryClient.setQueryData(home, (pages) => pages, { updatedAt: Date.now() - 60_000 });
  fake.script("GET /accounts/{id}", { change: (account) => ({ ...account, followers_count: 30 }) });
  const relationship = fake.script("GET /accounts/relationships", { hold: "request" });
  requests.length = 0;

  await loadProfile(data, "hana");
  expect(requests).toEqual(["GET /accounts/verify_credentials"]);
  renderFeature(data, <Profile acct="hana" />);

  // No wait: the head is the post's copy of the account, with its note and its fields; what the reader's
  // relationship adds is still asked for.
  const head = within(screen.getByRole("region", { name: "Hana 花" }));
  expect(head.getByText(scenario.people.find((p) => p.username === "hana")?.note ?? "")).not.toBeNull();
  expect(head.getAllByRole("term").map((term) => term.textContent)).toContain("役割");
  expect(count("Followers")).toBe("1");
  await relationship.arrived();
  expect(head.queryAllByRole("button", { name: "Following" })).toHaveLength(0);
  relationship.release();
  expect(await head.findByRole("button", { name: "Following" })).not.toBeNull();
  await waitFor(() => {
    if (count("Followers") !== "30") throw new Error(`the head counts ${count("Followers")} followers`);
  });
  expect(requests).toContain(`GET /accounts/${fake.accountId("hana")}`);
});

test("a remote account the reader follows: Following, Follows you, its note, its fields, its counts and the line of its server", async () => {
  const { head } = await shown(sora, followingSora, button("Following"));

  expect(head.getByText("Follows you")).not.toBeNull();
  expect(head.getByText(/^Film photographer on another server\./)).not.toBeNull();
  expect(head.getAllByRole("term").map((term) => term.textContent)).toContain("Website");
  expect(count("Followers")).toBe("1,285");
  // After a full sentence, the action follows with no dot between them.
  const line = head.getByText("Information from photos.example may be incomplete.");
  expect(line.parentElement?.textContent).toMatch(
    /^Information from photos\.example may be incomplete\.\s?Open original page$/,
  );
  expect(head.getByRole("button", { name: "Open original page" })).not.toBeNull();
  expect(screen.getByRole("tablist", { name: "Posts of the account" })).not.toBeNull();
});

test("an account that follows the reader asks to follow back", async () => {
  // mio follows the reader, who does not follow mio.
  const { buttons } = await shown("mio", {}, button("Follow back"));

  expect(buttons()).not.toContain("Follow");
});

test("a locked account asks to request to follow, and says that its follow requests need approval", async () => {
  const { head } = await shown("ren", strangers(), button("Request to follow"));

  expect(head.getByRole("img", { name: "Follow requests need approval" })).not.toBeNull();
});

test("a blocked account shows its head and no posts, and offers to unblock", async () => {
  // The reader blocks quickdeals.
  const { head } = await shown("quickdeals", {}, button("Unblock"));

  expect(head.getByText("You blocked this account.")).not.toBeNull();
  expect(screen.getByRole("status").textContent).toBe("Its posts are hidden while you block it.");
  expect(screen.queryAllByRole("tablist")).toHaveLength(0);
  expect(screen.queryAllByRole("feed")).toHaveLength(0);
});

test("a muted account says so, with an unmute", async () => {
  const { head } = await shown("sam", strangers(true), button("Unmute"));

  // After a full sentence, the action follows with no dot between them.
  const line = head.getByText("You muted this account. Its posts stay out of your timelines.");
  expect(line.parentElement?.textContent).toMatch(
    /^You muted this account\. Its posts stay out of your timelines\.\s?Unmute$/,
  );
});

for (const [on, options] of [
  [false, {}],
  [true, { subscriptions: ["sam"] }],
] as const)
  test(`an account the reader follows offers the bell of its new posts, ${on ? "on once they asked to be notified of them" : "off"}`, async () => {
    const { head } = await shown("sam", options, button("Notify me of new posts"));

    expect(head.getByRole("button", { name: "Notify me of new posts" }).getAttribute("aria-pressed")).toBe(String(on));
  });

test("an account the reader does not follow offers no bell", async () => {
  // sora follows the reader, who does not follow sora.
  const { buttons } = await shown(sora, {}, button("Follow back"));

  expect(buttons()).not.toContain("Notify me of new posts");
});

test("an account whose server the reader mutes says so, with the unmute of the server", async () => {
  const { head } = await shown(sora, { domainMutes: ["photos.example"] }, button("Unmute server"));

  // After a full sentence, the action follows with no dot between them.
  const line = head.getByText(/^You muted the server ⁨?photos\.example⁩?\.$/);
  expect(line.parentElement?.textContent).toMatch(/^You muted the server ⁨?photos\.example⁩?\.\s?Unmute server$/);
});

test("a verified link says that its page links back to the profile, and another link says nothing", async () => {
  const links: FakeOptions = {
    seed: {
      ...scenario,
      people: scenario.people.map((p) =>
        p.username === "sam"
          ? {
              ...p,
              fields: [
                ["Website", "https://sam.example", "2026-10-01T00:00:00Z"],
                ["Blog", "https://blog.example"],
              ],
            }
          : p,
      ),
    },
  };
  const { head } = await shown("sam", links, button("Following"));

  const [website, blog] = head.getAllByRole("definition");
  expect(website?.textContent).toContain("Links back to this profile");
  expect(blog?.textContent).not.toContain("Links back");
});

test("the reader's note on an account is the button that edits it, and a press opens its editor, which holds the note", async () => {
  const note = "Met at the bakery on Saturday. 土曜のパン屋で会った。";
  const { user, head } = await shown("sam", { notes: { sam: note } }, button("Following"));

  const edit = await head.findByRole("button", { name: /^Edit note/ });
  expect(edit.textContent).toContain(note);
  await user.click(edit);

  expect((await head.findByRole<HTMLTextAreaElement>("textbox", { name: "Private note" })).value).toBe(note);
});

test("an account that is not there says so with its handle, offers Back, and shows no head", async () => {
  // nao deactivated their account, which the server answers as not there.
  const { data } = fakeData();
  await loadProfile(data, "nao");
  const left: string[] = [];
  const user = renderFeature(data, <Profile acct="nao" onBack={() => left.push("back")} />);

  // The screen says it loads until the server answered that no such account is there.
  const said = await waitFor(() => {
    const status = screen.getByRole("status");
    if (!status.textContent.includes("was not found")) throw new Error(`the screen says "${status.textContent}"`);
    return status;
  });
  expect(said.textContent).toMatch(
    /^⁨?@nao⁩? was not found\. The account may no longer exist, or the link may be wrong\. Check the link, or go back\.$/,
  );
  expect(screen.queryAllByRole("region")).toHaveLength(0);
  await user.click(screen.getByRole("button", { name: "Back" }));
  expect(left).toEqual(["back"]);
});

/** Opens the menu of what the reader may do with the account of the profile drawn. */
async function more(user: Awaited<ReturnType<typeof shown>>["user"], head: Awaited<ReturnType<typeof shown>>["head"]) {
  await user.click(head.getByRole("button", { name: "More" }));
  return within(await screen.findByRole("menu", { name: "More" }));
}

test("Add to list, on an account the reader follows, lists the reader's lists, those that hold the account checked; checking another adds the account at once, the menu still open", async () => {
  // The reader follows sam, whom two of their three lists hold: not 翻訳の仲間.
  const { fake, user, head } = await shown("sam", {}, button("Following"));
  const sent = fake.script("POST /lists/{id}/accounts/{account_id}");
  const menu = await more(user, head);

  await user.click(menu.getByRole("menuitem", { name: /^Add to list/ }));

  const lists = within(await screen.findByRole("menu", { name: "Add to list" }));
  const checked = () =>
    lists.getAllByRole("menuitemcheckbox").map((list) => [list.textContent, list.getAttribute("aria-checked")]);
  await waitFor(() => {
    if (lists.queryAllByRole("menuitemcheckbox", { checked: true }).length === 0)
      throw new Error("no list is checked yet");
  });
  expect(checked().slice(0, 2)).toEqual([
    ["Bread and coffee", "true"],
    ["翻訳の仲間", "false"],
  ]);
  // New list opens the index to create a list, with the account it started from (#3667).
  expect(lists.getByRole("menuitem", { name: "New list" }).getAttribute("href")).toBe("/lists?create=1&add=sam");

  await user.click(lists.getByRole("menuitemcheckbox", { name: "翻訳の仲間" }));

  expect((await sent.arrived()).url.pathname).toEndWith(`${fake.listPath(1)}/accounts/${fake.accountId("sam")}`);
  await waitFor(() => {
    if (lists.getByRole("menuitemcheckbox", { name: "翻訳の仲間" }).getAttribute("aria-checked") !== "true")
      throw new Error("the list is not checked yet");
  });
  expect(checked().slice(0, 2)).toEqual([
    ["Bread and coffee", "true"],
    ["翻訳の仲間", "true"],
  ]);
});

test("Add to list's New list, on a followed account of another server, carries the account's whole handle, encoded", async () => {
  const { user, head } = await shown(sora, followingSora, button("Following"));
  const menu = await more(user, head);

  await user.click(menu.getByRole("menuitem", { name: /^Add to list/ }));

  const lists = within(await screen.findByRole("menu", { name: "Add to list" }));
  expect(lists.getByRole("menuitem", { name: "New list" }).getAttribute("href")).toBe(
    `/lists?create=1&add=${encodeURIComponent(sora)}`,
  );
});

test("Add to list, on an account the reader does not follow, is disabled and says that only followed accounts can be added", async () => {
  // The reader does not follow marco.
  const { user, head } = await shown("marco", {}, button("Follow"));
  const menu = await more(user, head);

  const item = menu.getByRole("menuitem", { name: /^Add to list/ });
  expect(item.getAttribute("aria-disabled")).toBe("true");
  expect(item.textContent).toMatch(/^Add to list\s*You can add only accounts you follow$/);
});

// A mute for a time (#3657): Mute asks for how long, in the menu's place, and mutes for the length chosen.
for (const [length, duration] of [
  ["1 day", 86_400],
  ["Until you unmute", 0],
] as const)
  test(`Mute, in the More menu, asks for how long first; "${length}" mutes for ${String(duration)} seconds and closes the menu`, async () => {
    // The reader does not follow marco, nor mutes them.
    const { fake, user, head } = await shown("marco", {}, button("Follow"));
    const sent = fake.script("POST /accounts/{id}/mute");
    const menu = await more(user, head);

    await user.click(menu.getByRole("menuitem", { name: "Mute" }));

    const lengths = within(await screen.findByRole("menu", { name: muteForTitle() }));
    expect(lengths.getAllByRole("menuitem").map((item) => item.textContent)).toEqual([...muteLengths]);
    expect(sent.seen).toHaveLength(0);

    await user.click(lengths.getByRole("menuitem", { name: length }));

    const { url, body } = await sent.arrived();
    expect(url.pathname).toEndWith(`/accounts/${fake.accountId("marco")}/mute`);
    expect(body).toEqual({ hide_notifications: true, duration });
    await waitFor(() => {
      if (screen.queryAllByRole("menu").length > 0) throw new Error("the menu is still open");
    });
    expect(await head.findByRole("button", { name: "Unmute" })).not.toBeNull();
  });

test("Unmute, in the More menu of a muted account, unmutes at once, asking no length", async () => {
  const { fake, user, head } = await shown("sam", strangers(true), button("Unmute"));
  const sent = fake.script("DELETE /accounts/{id}/mute");
  const menu = await more(user, head);

  await user.click(menu.getByRole("menuitem", { name: "Unmute" }));

  expect((await sent.arrived()).url.pathname).toEndWith(`/accounts/${fake.accountId("sam")}/mute`);
  expect(screen.queryAllByRole("menu", { name: muteForTitle() })).toHaveLength(0);
});

test("the reader's own profile offers no follow, and only the More that holds Share", async () => {
  const { buttons } = await shown("yuki", {}, () => screen.getByRole("feed", { name: "Posts of the account" }));

  expect(buttons().filter((name) => /Follow|More|Unblock|Unmute/.test(name))).toEqual(["More"]);
});

test("a post and a pinned one answer their actions: a favourite reaches the server, Reply opens the composer", async () => {
  // hana pinned her welcome, and posted her slides later.
  const { fake, user, composed } = await shown("hana", {}, () => screen.getByText("Pinned"));
  const [pinned, later] = ["hana-welcome", "hana-slides"].map(fake.idOf) as [string, string];
  const favourite = fake.script("POST /statuses/{id}/favourite");
  const posts = within(screen.getByRole("feed", { name: "Posts of the account" })).getAllByRole("article");
  const first = posts.find((post) => within(post).queryAllByText("Pinned").length > 0);
  const slides = posts.find((post) => within(post).queryAllByRole("link", { name: /^slides\.key/ }).length > 0);
  if (first === undefined || slides === undefined)
    throw new Error("test: the profile shows no pinned post or no slides");

  expect(posts[0] === first).toBe(true);
  await user.click(within(slides).getByRole("button", { name: /^Favourite/ }));
  expect((await favourite.arrived()).url.pathname).toEndWith(`/statuses/${later}/favourite`);
  await user.click(within(first).getByRole("button", { name: /^Reply/ }));

  expect(composed).toEqual([{ kind: "reply", id: pinned }]);
});

test.each([
  // The reader's own pinned post, and one on another account's profile.
  ["yuki", "今朝の尾根。三時に起きた甲斐がありました"],
  ["hana", "mycroblog のデモサーバーへようこそ"],
])("a pinned post on %s's profile shows once, at the top, marked Pinned", async (acct, text) => {
  await shown(acct, {}, () => screen.getByText("Pinned"));
  const posts = within(screen.getByRole("feed", { name: "Posts of the account" })).getAllByRole("article");
  const showing = posts.filter((post) => post.textContent.includes(text));

  expect(showing).toHaveLength(1);
  expect(posts[0]).toBe(showing[0]);
  expect(within(showing[0] as HTMLElement).queryAllByText("Pinned")).toHaveLength(1);
});

test("a vote in the poll of a post on the profile reaches the server", async () => {
  // sam asks which loaf to bake, in a poll the reader has not voted in.
  const { fake, user } = await shown("sam", {}, () => screen.getByRole("group", { name: "Poll" }));
  const sent = fake.script("POST /statuses/{id}/poll/votes");
  const poll = within(screen.getByRole("group", { name: "Poll" }));
  const [, second] = poll.getAllByRole("radio");
  if (second === undefined) throw new Error("test: the poll has no second option");

  await user.click(second);
  await user.click(poll.getByRole("button", { name: "Vote" }));

  const { url, body } = await sent.arrived();
  expect(url.pathname).toEndWith(`/statuses/${fake.idOf("sam-poll")}/poll/votes`);
  expect(body.choices).toEqual([1]);
  await waitFor(() => {
    if (poll.queryAllByText(/your vote/).length !== 1) throw new Error("the poll shows no vote of the reader's");
  });
});

test("a moved account says where it moved to, links to the new one, and offers no follow", async () => {
  const { head, buttons } = await shown("sora@social.example", {}, () =>
    screen.getByRole("link", { name: "Go to new account" }),
  );

  expect(head.getByRole("link", { name: "Go to new account" }).getAttribute("href")).toBe("/@sora@photos.example");
  const line = head
    .getAllByRole("paragraph")
    .find((paragraph) => /^Moved to\s*⁨?@sora@photos\.example⁩?$/.test(paragraph.textContent.trim()));
  if (line === undefined) throw new Error("test: no line says where the account moved to");
  expect(within(line).getByRole("link", { name: "@sora@photos.example" }).getAttribute("href")).toBe(
    "/@sora@photos.example",
  );
  expect(buttons().filter((name) => /^(Follow|Follow back|Request to follow|Following)$/.test(name))).toEqual([]);
});

test("the account it moved to can be followed from its profile", async () => {
  const { fake, user, head } = await shown("sora@photos.example", {}, button("Follow back"));
  const followed = fake.script("POST /accounts/{id}/follow");

  await user.click(head.getByRole("button", { name: "Follow back" }));

  expect((await followed.arrived()).url.pathname).toEndWith(
    `/accounts/${fake.accountId("sora@photos.example")}/follow`,
  );
  expect(await head.findByRole("button", { name: "Following" })).not.toBeNull();
});

for (const [username, name, shown] of [
  ["mio", "Mio 澪", "their followers"],
  ["kai", "Kai", "nobody"],
] as const)
  test(`a list its owner shows to ${shown} says so to another, in each of its two tabs`, async () => {
    const { data } = fakeData({ viewer: "sam" });
    const refusal = new RegExp(`^⁨?${name}⁩? does not show this list to you\\.$`);
    const asked: FollowsList[] = [];
    for (const list of ["followers", "following"] as const) {
      cleanup();
      await loadFollows(data, username, list);
      const user = renderFeature(
        data,
        <Follows acct={username} list={list} onList={(to) => asked.push(to)} onBack={() => undefined} />,
      );
      const panel = within(screen.getByRole("tabpanel"));

      expect((await panel.findByRole("status", { busy: false })).textContent.replace(/\s+/g, " ").trim()).toMatch(
        refusal,
      );
      expect(panel.queryAllByRole("link")).toEqual([]);
      await user.click(screen.getByRole("tab", { name: list === "followers" ? /^Following/ : /^Followers/ }));
    }

    expect(asked).toEqual(["following", "followers"]);
  });

// The Media and Links tabs (#4060): the server narrows each; the Links tab lists the posts that link to a web page.

/** The profile of `acct` drawn in `locale`, once its tabs show. */
async function tabbed(acct: string, locale?: "ja") {
  const made = fakeData();
  await loadProfile(made.data, acct);
  const user = renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <Profile acct={acct} />
    </PostActions>,
    locale,
  );
  const tabs = within(await screen.findByRole("tablist"));
  return { ...made, user, tabs };
}

/** The names of the profile's tabs, in their order. */
const tabNames = (tabs: BoundFunctions<typeof queries>) => tabs.getAllByRole("tab").map((tab) => tab.textContent);

/** Opens the tab `name` and waits until its panel is drawn and no longer loading. */
async function openTab(on: Awaited<ReturnType<typeof tabbed>>, name: string) {
  await on.user.click(on.tabs.getByRole("tab", { name }));
  return waitFor(() => {
    const panel = screen.getByRole("tabpanel");
    if (panel.getAttribute("aria-labelledby") !== on.tabs.getByRole("tab", { name }).id)
      throw new Error(`test: the panel is not ${name}'s yet`);
    if (panel.textContent.trim() === "" || within(panel).queryAllByRole("status", { busy: true }).length > 0)
      throw new Error(`test: ${name} is still loading`);
    return within(panel);
  });
}

test("the tabs of a profile are Posts, Posts and replies, Media, Links and Articles, in this order", async () => {
  const { tabs } = await tabbed("sam");

  expect(tabNames(tabs)).toEqual(["Posts", "Posts and replies", "Media", "Links", "Articles"]);
});

test("in Japanese, Links is リンク, between Media and Articles", async () => {
  const { tabs } = await tabbed("sam", "ja");
  const names = tabNames(tabs);

  expect(names).toHaveLength(5);
  expect(names[3]).toBe("リンク");
});

test("Links asks the server for the posts without replies that link, and lists Layla's post that links to her notes", async () => {
  const jokes = scenario.posts.find((post) => post.key === "layla-jokes");
  if (jokes === undefined) throw new Error("test: the scenario has no post of Layla's on jokes");
  const on = await tabbed("layla");
  const sent = on.fake.script("GET /accounts/{id}/statuses");

  const panel = await openTab(on, "Links");

  const query = Object.fromEntries((await sent.arrived()).url.searchParams);
  expect(query).toEqual({ exclude_replies: "true", only_links: "true" });
  const posts = within(panel.getByRole("feed", { name: "Posts of the account" })).getAllByRole("article");
  expect(posts.some((post) => post.textContent.includes(jokes.text.split(" http")[0] ?? jokes.text))).toBe(true);
  expect(panel.queryAllByText("Pinned")).toHaveLength(0);
});

test("Media asks the server for the posts without replies that attach media", async () => {
  const on = await tabbed("sam");
  const sent = on.fake.script("GET /accounts/{id}/statuses");

  await openTab(on, "Media");

  expect(Object.fromEntries((await sent.arrived()).url.searchParams)).toEqual({
    exclude_replies: "true",
    only_media: "true",
  });
});

test("Media shows the page the server answered as it is, posts without media too, and no pinned post first", async () => {
  const on = await tabbed("hana");
  // A server that narrowed otherwise: its page for Media holds hana's posts, of which some attach nothing.
  const posts = await on.data.queryClient.infiniteQuery(
    accountStatusesQuery(on.data, on.fake.accountId("hana"), "posts"),
  );
  const page = posts.pages[0];
  if (page === undefined) throw new Error("test: hana's posts have no page");
  expect(page.items.some((status) => status.media_attachments.length === 0)).toBe(true);
  on.fake.script("GET /accounts/{id}/statuses", { change: (answer) => ({ ...answer, items: [...page.items] }) });

  const panel = await openTab(on, "Media");

  expect(within(panel.getByRole("feed", { name: "Posts of the account" })).getAllByRole("article")).toHaveLength(
    page.items.length,
  );
  expect(panel.queryAllByText("Pinned")).toHaveLength(0);
});

for (const [acct, why] of [
  ["marco", "whose only link is a page of this server"],
  ["sam", "who posted no link"],
] as const)
  test(`Links of ${acct}, ${why}, says that there are no posts with links yet`, async () => {
    const on = await tabbed(acct);

    const panel = await openTab(on, "Links");

    expect(panel.getAllByRole("status").map((status) => status.textContent)).toContain("No posts with links yet.");
    expect(panel.queryAllByRole("article")).toHaveLength(0);
  });

test("in Japanese, an empty Links says so in Japanese", async () => {
  const on = await tabbed("marco", "ja");

  const panel = await openTab(on, "リンク");

  expect(panel.getAllByRole("status").map((status) => status.textContent)).toContain(
    "まだリンク付きの投稿はありません。",
  );
});

// Share (#4055): the profile's More holds Share, which hands the account's page where it lives (`account.url`) and its
// name to the device's share sheet, or copies the page's address where there is no sheet and says so.

/** The account of `acct` as the fake's server answers a lookup of it: where its page is, and its name. */
async function accountOf(fake: FakeApi, acct: string) {
  const answer = await fake.serve(new Request(`${fakeOrigin}/api/v1/accounts/lookup?acct=${encodeURIComponent(acct)}`));
  return (await answer.json()) as { url: string; display_name: string };
}

/** What the page's live regions say now, those that say something. */
const notices = () =>
  screen
    .queryAllByRole("status")
    .map((region) => region.textContent)
    .filter((words) => words !== "");

/** Waits until the page's live regions say `words`. */
const noticeSays = (words: string) =>
  waitFor(() => {
    if (!notices().includes(words)) throw new Error(`test: the page says ${JSON.stringify(notices())}`);
  });

/** Waits until the share sheet was opened once. */
const sheetOpened = (seen: { sheet: ShareData[] }) =>
  waitFor(() => {
    if (seen.sheet.length === 0) throw new Error("test: the share sheet did not open");
  });

/** Lets what a share sheet's answer brings come: a few turns of the page's tasks. */
const settled = () => new Promise((resolve) => setTimeout(resolve, 100));

/** The names of the items of the menu `menu`, in their order. */
const itemsOf = (menu: HTMLElement) =>
  within(menu)
    .getAllByRole("menuitem")
    .map((item) => item.textContent);

/** Presses Share in the More menu of the head `head`. */
async function share(user: Awaited<ReturnType<typeof shown>>["user"], head: Awaited<ReturnType<typeof shown>>["head"]) {
  await user.click((await more(user, head)).getByRole("menuitem", { name: "Share" }));
}

test("Share, in the More of another account of this server, opens the share sheet with the account's page and name, and says nothing", async () => {
  const { fake, user, head } = await shown("sam", {}, button("Following"));
  const sam = await accountOf(fake, "sam");
  const seen = device({ sheet: "shared" });

  await share(user, head);

  await sheetOpened(seen);
  expect(seen.sheet).toEqual([{ url: sam.url, title: sam.display_name }]);
  await settled();
  expect(seen.copied).toEqual([]);
  expect(notices()).toEqual([]);
});

test("Share, on an account of another server, follows Open original page in its More, and shares the page where the account lives", async () => {
  const { fake, user, head } = await shown(sora, followingSora, button("Following"));
  const account = await accountOf(fake, sora);
  const seen = device({ sheet: "shared" });

  await user.click(head.getByRole("button", { name: "More" }));
  const items = itemsOf(await screen.findByRole("menu", { name: "More" }));
  expect(items.indexOf("Open original page")).toBeGreaterThanOrEqual(0);
  expect(items.indexOf("Share")).toBe(items.indexOf("Open original page") + 1);
  await user.click(screen.getByRole("menuitem", { name: "Share" }));

  await sheetOpened(seen);
  expect(new URL(account.url).host).toBe("photos.example");
  expect(seen.sheet).toEqual([{ url: account.url, title: account.display_name }]);
});

test("the reader's own profile reads Edit profile, then a More that holds Share alone, which copies the page's address where there is no share sheet and says so", async () => {
  const { fake, data } = fakeData();
  await loadOwnProfile(data);
  const user = renderFeature(
    data,
    <PostActions onCompose={() => undefined}>
      <OwnProfile />
    </PostActions>,
  );
  const head = within(await screen.findByRole("region"));
  const yuki = await accountOf(fake, "yuki");
  const seen = device({ clipboard: "copies" });

  const edit = await head.findByRole("link", { name: "Edit profile" });
  const moreButton = head.getByRole("button", { name: "More" });
  expect((edit.compareDocumentPosition(moreButton) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0).toBe(true);
  await user.click(moreButton);
  const menu = await screen.findByRole("menu", { name: "More" });
  expect(itemsOf(menu)).toEqual(["Share"]);
  await user.click(within(menu).getByRole("menuitem", { name: "Share" }));

  await noticeSays("Link copied");
  expect(seen.copied).toEqual([yuki.url]);
});

/** The profile of `acct` read by a visitor, who is asked to sign in for what needs an account, once it shows `settled`. */
async function visited(acct: string, shows: () => HTMLElement) {
  const { fake, data } = fakeData({ visitor: true });
  await loadProfile(data, acct);
  const user = renderFeature(
    data,
    <PostActions onCompose={() => undefined}>
      <Profile acct={acct} signIn={() => undefined} />
    </PostActions>,
  );
  await waitFor(shows);
  return { fake, user, head: within(screen.getByRole("region")) };
}

test("a visitor's profile offers Share in its More, which opens the share sheet with the account's page", async () => {
  const { fake, user, head } = await visited("sam", () => screen.getByRole("button", { name: "More" }));
  const sam = await accountOf(fake, "sam");
  const seen = device({ sheet: "shared" });

  await share(user, head);

  await sheetOpened(seen);
  expect(seen.sheet).toEqual([{ url: sam.url, title: sam.display_name }]);
});

test("a visitor of a moved account reads Go to new account, then a More that holds Share alone", async () => {
  const { user, head } = await visited("sora@social.example", () =>
    screen.getByRole("link", { name: "Go to new account" }),
  );

  const goTo = head.getByRole("link", { name: "Go to new account" });
  const moreButton = head.getByRole("button", { name: "More" });
  expect((goTo.compareDocumentPosition(moreButton) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0).toBe(true);
  await user.click(moreButton);
  expect(itemsOf(await screen.findByRole("menu", { name: "More" }))).toEqual(["Share"]);
});

test("a share sheet the reader dismissed says nothing, and copies nothing", async () => {
  const { user, head } = await shown("sam", {}, button("Following"));
  const seen = device({ sheet: "dismissed" });

  await share(user, head);

  await sheetOpened(seen);
  await settled();
  expect(seen.copied).toEqual([]);
  expect(notices()).toEqual([]);
});

test("a share sheet that failed otherwise falls back to copying the address, and says it was copied", async () => {
  const { fake, user, head } = await shown("sam", {}, button("Following"));
  const sam = await accountOf(fake, "sam");
  const seen = device({ sheet: "failed" });

  await share(user, head);

  await noticeSays("Link copied");
  expect(seen.copied).toEqual([sam.url]);
});

for (const clipboard of ["refuses", "none"] as const)
  test(`with no share sheet and a clipboard that ${clipboard === "none" ? "is not there" : "refuses"}, Share says the link could not be copied`, async () => {
    const { user, head } = await shown("sam", {}, button("Following"));
    device({ clipboard });

    await share(user, head);

    await noticeSays("The link could not be copied.");
  });

test("Share and what it says are in Japanese for a reader of Japanese", async () => {
  const { data } = fakeData();
  await loadProfile(data, "sam");
  const user = renderFeature(
    data,
    <PostActions onCompose={() => undefined}>
      <Profile acct="sam" />
    </PostActions>,
    "ja",
  );
  await waitFor(() => screen.getByRole("button", { name: "フォロー中" }));
  device({ clipboard: "copies" });

  await user.click(within(screen.getByRole("region")).getByRole("button", { name: "その他" }));
  await user.click(within(await screen.findByRole("menu")).getByRole("menuitem", { name: "共有" }));

  await noticeSays("リンクをコピーしました");
});
