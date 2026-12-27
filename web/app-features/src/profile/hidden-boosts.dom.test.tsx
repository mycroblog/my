// SPDX-License-Identifier: AGPL-3.0-only

// The boosts of an account the reader follows, hidden and shown again from its profile (#4257): the item of the More
// menu, the line of the head that says they are hidden, what each sends, and what a request that fails says. What the
// change does to the timelines is app-data's (hidden-boosts.test.ts) and the E2E's (hidden-boosts.spec.ts).

import { expect, test } from "bun:test";
import { scenario, type FakeOptions } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { PostActions } from "../post-actions";
import { fakeData, renderFeature } from "../test/feature";
import { loadProfile } from "./load";
import { Profile } from "./profile";

const hiddenLine = "You hid this account's boosts from your home timeline and lists. Its own posts still show.";

/** The words of the two actions, in each locale. */
const words = {
  en: { hide: "Hide boosts", show: "Show boosts", more: "More", following: "Following" },
  ja: { hide: "ブーストを隠す", show: "ブーストを表示", more: "その他", following: "フォロー中" },
} as const;

/** The profile of `acct` on a server of `options`, once its head offers the button `settled`. */
async function profileOf(acct: string, options: FakeOptions, settled: string, locale: "en" | "ja" = "en") {
  const made = fakeData(options);
  await loadProfile(made.data, acct);
  const user = renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <Profile acct={acct} />
    </PostActions>,
    locale,
  );
  const head = within(await screen.findByRole("region"));
  await head.findByRole("button", { name: settled });
  /** Opens More, and gives its items. */
  const more = async () => {
    const { more: name } = words[locale];
    await user.click(head.getByRole("button", { name }));
    const menu = within(await screen.findByRole("menu", { name }));
    return { menu, names: menu.getAllByRole("menuitem").map((item) => item.textContent) };
  };
  return { ...made, user, head, more };
}

/** The scenario, where the reader follows sam, whose boosts they hid. */
const hidden: FakeOptions = { hiddenBoosts: ["sam"] };

test("Hide boosts, in the More menu between Add to list and Mute, hides them: the line says so, and the menu offers Show boosts", async () => {
  const { fake, user, head, more } = await profileOf("sam", { subscriptions: ["sam"] }, "Following");
  const sent = fake.script("POST /accounts/{id}/follow");
  expect(head.queryAllByText(hiddenLine)).toHaveLength(0);
  expect(head.queryAllByRole("button", { name: "Show boosts" })).toHaveLength(0);
  const before = await more();
  const at = before.names.indexOf("Hide boosts");
  expect(before.names.slice(at - 1, at + 2)).toEqual(["Add to list", "Hide boosts", "Mute"]);
  expect(before.names).not.toContain("Show boosts");

  await user.click(before.menu.getByRole("menuitem", { name: "Hide boosts" }));

  expect(await head.findByText(hiddenLine)).not.toBeNull();
  expect(head.getAllByRole("button", { name: "Show boosts" })).toHaveLength(1);
  expect(sent.seen.map((s) => [s.url.pathname, s.body])).toEqual([
    [`/api/v1/accounts/${fake.accountId("sam")}/follow`, { show_boosts: false }],
  ]);
  // The follow and the bell of new posts stay.
  expect(head.getByRole("button", { name: "Following" })).not.toBeNull();
  expect(head.getByRole("button", { name: "Notify me of new posts" }).getAttribute("aria-pressed")).toBe("true");
  const after = await more();
  expect(after.names.filter((name) => name.endsWith("boosts"))).toEqual(["Show boosts"]);
});

for (const from of ["the More menu", "the line of the head"] as const)
  test(`Show boosts, from ${from}, shows them again: the line goes, and the menu offers Hide boosts`, async () => {
    const { fake, user, head, more } = await profileOf("sam", hidden, "Show boosts");
    const sent = fake.script("POST /accounts/{id}/follow");
    expect(head.getByText(hiddenLine)).not.toBeNull();

    const pressed =
      from === "the More menu"
        ? (await more()).menu.getByRole("menuitem", { name: "Show boosts" })
        : head.getByRole("button", { name: "Show boosts" });
    await user.click(pressed);

    await waitFor(() => {
      if (head.queryAllByText(hiddenLine).length > 0) throw new Error("test: the line still says they are hidden");
    });
    expect(sent.seen.map((s) => s.body)).toEqual([{ show_boosts: true }]);
    expect(head.queryAllByRole("button", { name: "Show boosts" })).toHaveLength(0);
    expect(head.getByRole("button", { name: "Following" })).not.toBeNull();
    const { names } = await more();
    expect(names.filter((name) => name.endsWith("boosts"))).toEqual(["Hide boosts"]);
  });

test("an account the reader does not follow offers neither", async () => {
  // The reader does not follow marco.
  const { more } = await profileOf("marco", {}, "Follow");

  const { names } = await more();

  expect(names).toContain("Mute");
  expect(names.filter((name) => /boosts/i.test(name))).toEqual([]);
});

test("a follow request that waits for its answer offers neither", async () => {
  // ren is locked, and nobody follows anybody.
  const { user, head, more } = await profileOf(
    "ren",
    { seed: { people: scenario.people, follows: [] } },
    "Request to follow",
  );
  await user.click(head.getByRole("button", { name: "Request to follow" }));
  await waitFor(() => {
    if (head.queryAllByRole("button", { name: "Request to follow" }).length > 0)
      throw new Error("test: the request was not sent yet");
  });
  expect(head.queryAllByRole("button", { name: "Following" })).toHaveLength(0);

  const { names } = await more();

  expect(names).toContain("Mute");
  expect(names.filter((name) => /boosts/i.test(name))).toEqual([]);
});

test("an account muted too says the mute alone, its More still offering Show boosts", async () => {
  const muted: FakeOptions = {
    ...hidden,
    seed: {
      people: scenario.people,
      follows: [{ follower: "yuki", followee: "sam" }],
      restrictions: [{ kind: "mute", by: "yuki", target: "sam" }],
    },
  };
  const { head, more } = await profileOf("sam", muted, "Unmute");

  expect(head.getByText("You muted this account. Its posts stay out of your timelines.")).not.toBeNull();
  expect(head.queryAllByText(hiddenLine)).toHaveLength(0);
  expect(head.queryAllByRole("button", { name: "Show boosts" })).toHaveLength(0);
  const { names } = await more();
  expect(names).toContain("Show boosts");
});

for (const [item, options, says, show] of [
  ["Hide boosts", {}, "Hiding the boosts did not finish.", false],
  ["Show boosts", hidden, "Showing the boosts did not finish.", true],
] as const)
  test(`${item} that gets no answer says so and changes nothing, with Try again, which sends it again`, async () => {
    const { fake, user, head, more } = await profileOf("sam", options, "Following");
    const every = fake.script("POST /accounts/{id}/follow");
    fake.script("POST /accounts/{id}/follow", { times: 1, fail: "network" });
    const { menu } = await more();

    await user.click(menu.getByRole("menuitem", { name: item }));

    const said = await waitFor(() => {
      const found = [...screen.queryAllByRole("status"), ...screen.queryAllByRole("alert")].find((region) =>
        region.textContent.includes(says),
      );
      if (found === undefined) throw new Error(`test: nothing on the page says "${says}"`);
      return found;
    });
    expect(head.queryAllByText(hiddenLine)).toHaveLength(show ? 1 : 0);

    await user.click(within(said).getByRole("button", { name: "Try again" }));

    await waitFor(() => {
      if (head.queryAllByText(hiddenLine).length !== (show ? 0 : 1))
        throw new Error("test: the head does not say what Try again changed");
    });
    expect(every.seen.map((s) => s.body)).toEqual([{ show_boosts: show }, { show_boosts: show }]);
  });

test("in Japanese, the menu and the line of the head say it in Japanese", async () => {
  const { hide, show, following } = words.ja;
  const { user, head, more } = await profileOf("sam", {}, following, "ja");

  await user.click((await more()).menu.getByRole("menuitem", { name: hide }));

  expect(await head.findByRole("button", { name: show })).not.toBeNull();
  expect(
    head.getByText("このアカウントのブーストを、ホームとリストから隠しています。アカウント自身の投稿は表示されます。"),
  ).not.toBeNull();
  expect((await more()).names).toContain(show);
});
