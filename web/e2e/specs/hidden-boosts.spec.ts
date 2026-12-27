// SPDX-License-Identifier: AGPL-3.0-only

// A person hides the boosts of someone they follow from that person's profile (#4257): on the real server the boosts
// stay off their home timeline and their list, those that arrive by the stream and those a reload reads, while the
// person's own posts still arrive, and the follow and the bell of new posts stay; shown again, the boosts come back.
// What the menu and the line of the profile say, and a request that fails, are component tests on the fake
// (app-features, profile/hidden-boosts.dom.test.tsx).

import { homeTimeline, ListIndex, Profile, streamOpened } from "./screens";
import { expect, test } from "./test";

test("the boosts of a person whose boosts the reader hid stay off home and the list, by the stream and after a reload, until shown again", async ({
  page,
  signIn,
  fresh,
}) => {
  test.slow();
  const author = await fresh.person();
  const booster = await fresh.person();
  const other = await fresh.person();
  const reader = await fresh.person({ follows: [booster, other] });
  const listName = `Bakers ${booster.displayName.slice(-8)}`;
  await signIn(reader);
  const lists = new ListIndex(page);
  await lists.goTo();
  await lists.create(listName);
  const profile = new Profile(page, booster);
  await profile.open();
  await profile.addToList(listName);
  await expect(profile.listChoice(listName)).toBeChecked();
  await page.reload();

  await profile.subscribe();
  await expect(profile.bell).toHaveAttribute("aria-pressed", "true");
  await profile.hideBoosts();
  await expect(profile.showBoostsButton).toBeVisible();
  await page.reload();
  await expect(profile.showBoostsButton).toBeVisible();
  await expect(profile.followingButton).toBeVisible();
  await expect(profile.bell).toHaveAttribute("aria-pressed", "true");

  // Home, by the stream: the hidden boost is made first, so what comes after it says that it did not come.
  const home = homeTimeline(page);
  const onHome = streamOpened(page);
  await page.goto("/");
  await onHome;
  const hidden = await fresh.post(author, { text: "The night market opens at six." });
  await fresh.boost(booster, hidden);
  const own = await fresh.post(booster, { text: "Fresh rolls on the counter." });
  await expect(home.post(booster.displayName, own.text).article).toBeVisible();
  const shown = await fresh.post(author, { text: "The night market closes at ten." });
  await fresh.boost(other, shown);
  // The boost of a person whose boosts show does arrive by the stream.
  await expect(home.boostOf(author.displayName, shown.text).article).toBeVisible();
  await expect(home.boostOf(author.displayName, hidden.text).article).toHaveCount(0);

  await page.reload();
  await expect(home.post(booster.displayName, own.text).article).toBeVisible();
  await expect(home.boostOf(author.displayName, shown.text).article).toBeVisible();
  await expect(home.boostOf(author.displayName, hidden.text).article).toHaveCount(0);

  // The list, read and then by the stream.
  const onList = streamOpened(page);
  await lists.goTo();
  const list = await lists.open(listName);
  await onList;
  await expect(list.post(booster.displayName, own.text).article).toBeVisible();
  await expect(list.boostOf(author.displayName, hidden.text).article).toHaveCount(0);
  const hiddenToo = await fresh.post(author, { text: "Lanterns are for sale by the gate." });
  await fresh.boost(booster, hiddenToo);
  const ownToo = await fresh.post(booster, { text: "The last tray is out." });
  await expect(list.post(booster.displayName, ownToo.text).article).toBeVisible();
  await expect(list.boostOf(author.displayName, hiddenToo.text).article).toHaveCount(0);

  // Shown again: the boosts made meanwhile are there, and the next one arrives by the stream.
  await profile.open();
  await profile.showBoosts();
  await expect(profile.showBoostsButton).toHaveCount(0);
  await expect(profile.followingButton).toBeVisible();
  await expect(profile.bell).toHaveAttribute("aria-pressed", "true");
  const again = streamOpened(page);
  await page.goto("/");
  await again;
  await expect(home.boostOf(author.displayName, hidden.text).article).toBeVisible();
  const last = await fresh.post(author, { text: "The market is back next week." });
  await fresh.boost(booster, last);
  await expect(home.boostOf(author.displayName, last.text).article).toBeVisible();
});
