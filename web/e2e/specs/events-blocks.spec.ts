// SPDX-License-Identifier: AGPL-3.0-only

// Blocks among the people of an event on the real server (ADR-0161 §18, #4266). Two people go to one event, one of
// whom blocks the other: the one who blocks is told that someone they block attends, on the page and by a notification
// that leads to it, and the one blocked reads nothing of it. And an organizer blocks an attendee from their profile:
// the attendee loses the event, and is told only that they can no longer attend it. What the page says in each case,
// in each language, is the route tests' on the fake (web/app, events-blocks.dom.test.tsx, block-confirm.dom.test.tsx).

import { EventPage, Notifications, Profile } from "./screens";
import { expect, test } from "./test";

const blocks = "Someone you block is among the attendees.";
const mutes = "Someone you mute is among the attendees.";
const both = "Someone you block or mute is among the attendees.";
const unlisted = "Some attendees cannot be shown.";

test("of two people who go to an event, the one who blocks the other is told that someone they block attends, and the other nothing of it", async ({
  page,
  browser,
  baseURL,
  signedIn,
  fresh,
}) => {
  const alice = await fresh.person();
  const bob = await fresh.person();
  const carol = await fresh.person();
  const { id, title } = await fresh.event(alice, { title: "Tea tasting" });
  await fresh.block(bob, carol);

  await signedIn(page, bob);
  const asBob = new EventPage(page, id);
  await asBob.open();
  await asBob.answer("Going");
  await expect(asBob.going(1)).toBeVisible();
  await expect(asBob.saying(blocks)).toHaveCount(0);

  await fresh.answer(carol, id, "going");

  // The notification of it comes from a job of the server, and leads to the event, whose page says it too.
  const notifications = new Notifications(page);
  const told = notifications.ofEvent("Someone you block is now among the attendees of", title);
  await expect(async () => {
    await page.goto("/notifications");
    await expect(told).toBeVisible();
  }).toPass();
  await expect(told).not.toContainText(carol.displayName);
  await told.getByRole("link").click();
  await expect(page).toHaveURL(new RegExp(`/events/${id}$`));
  await expect(asBob.saying(blocks)).toBeVisible();
  await expect(asBob.going(2)).toBeVisible();

  // Carol, in a browser of her own: her page has no note of a block, and does not show who blocks her.
  const other = await browser.newContext({
    ...(baseURL === undefined ? {} : { baseURL }),
    extraHTTPHeaders: { "X-Forwarded-For": "198.19.250.5" },
  });
  const carolPage = await other.newPage();
  await signedIn(carolPage, carol);
  const asCarol = new EventPage(carolPage, id);
  await asCarol.open();
  await expect(asCarol.going(2).getByRole("listitem")).toHaveCount(1);
  await expect(asCarol.saying(unlisted)).toBeVisible();
  for (const sentence of [blocks, mutes, both]) await expect(asCarol.saying(sentence)).toHaveCount(0);
  await expect(carolPage.getByRole("main").getByText(bob.displayName, { exact: true })).toHaveCount(0);
  await other.close();
});

test("an attendee whom the organizer blocks loses the event, and is told only that they can no longer attend it", async ({
  page,
  browser,
  baseURL,
  signedIn,
  fresh,
}) => {
  const alice = await fresh.person();
  const carol = await fresh.person();
  const { id, title } = await fresh.event(alice, { title: "Night walk" });
  await fresh.answer(carol, id, "going");

  await signedIn(page, alice);
  const profile = new Profile(page, carol);
  await profile.open();
  await profile.block();
  await expect(profile.unblockButton).toBeVisible();
  const asAlice = new EventPage(page, id);
  // A job of the server takes the answer out after the block was answered: the page is read again until it did.
  await expect(async () => {
    await asAlice.open();
    await expect(asAlice.title(title)).toBeVisible();
    await expect(asAlice.saying("No one answered going or maybe yet.")).toBeVisible();
  }).toPass();
  await expect(page.getByRole("main").getByText(carol.displayName, { exact: true })).toHaveCount(0);

  const other = await browser.newContext({
    ...(baseURL === undefined ? {} : { baseURL }),
    extraHTTPHeaders: { "X-Forwarded-For": "198.19.250.6" },
  });
  const carolPage = await other.newPage();
  await signedIn(carolPage, carol);
  const ended = new Notifications(carolPage).ofEvent("You can no longer attend", title);
  await expect(async () => {
    await carolPage.goto("/notifications");
    await expect(ended).toBeVisible();
  }).toPass();
  await expect(ended.getByRole("link")).toHaveCount(0);
  await expect(ended).not.toContainText(alice.displayName);

  const asCarol = new EventPage(carolPage, id);
  await asCarol.open();
  await expect(
    carolPage.getByRole("main").getByText("This event does not exist, or you cannot see it.", { exact: true }),
  ).toBeVisible();
  await expect(asCarol.title(title)).toHaveCount(0);
  await other.close();
});
