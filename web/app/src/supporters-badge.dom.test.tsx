// SPDX-License-Identifier: AGPL-3.0-only

// The plan's badge in the supporter settings (#3941, ADR-0070 §11, ADR-0072), on the fake API: for a subscriber whose
// plan's role has a badge and who holds the role, a section after the supporters list shows the badge and the switch
// that shows it on their profile, off until they turn it on, which saves it as Profile's own switch of the badge does;
// either switch changed shows in the other; and without a badge on the plan's role or a subscription that holds the
// role, the section is absent. What the section looks like is the stories' (SettingsBadge, SettingsActive).

import { expect, test } from "bun:test";
import type { FakeOptions, FakeSupporterOptions } from "@my/e2e/fake";
import { waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

/** The program with its two plans, the tips, and the list shown to everyone, unless a test says otherwise. */
const all: FakeSupporterOptions = { tips: {}, list: "everyone" };

const settings = "/settings/supporter";
const profile = "/settings/profile";
const switchName = "Show “Supporter” on my profile";
const about = "Your plan comes with this badge. While it is on, it shows beside your handle on your profile.";

/** Renders the settings' Supporter on a fake of `supporters`, and returns once the subscription's section is read. */
async function at(supporters: FakeSupporterOptions, more: FakeOptions = {}) {
  const on = fakeApp({ supporters: { ...all, ...supporters }, ...more });
  const app = await renderApp(settings, { on });
  await main().findAllByRole("region", { name: /^(Your subscription|Plans)$/ });
  await atRest(app);
  return app;
}

/** Waits until nothing the app's data asked for is on its way, and a turn more. */
async function atRest(app: TestApp) {
  await waitFor(() => {
    expect(app.data.queryClient.isFetching()).toBe(0);
  });
  await new Promise((resolve) => setTimeout(resolve, 0));
}

/** The names of the screen's sections, in their order. */
const sections = () =>
  main()
    .getAllByRole("region")
    .map((region) => words(region.querySelector("h2, h3") ?? region).trim());

const badgeSection = () => main().findByRole("region", { name: "Badge" });
const badgeSwitch = async () =>
  within(await badgeSection()).getByRole<HTMLInputElement>("switch", { name: switchName });

/** The words of what describes `field` (`aria-describedby`). */
const description = (field: HTMLElement) =>
  (field.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .map((id) => document.getElementById(id))
    .map((part) => (part === null ? "" : words(part)))
    .join(" ");

test("a subscriber whose plan has a badge is shown it after the supporters list, with its switch off and what it does", async () => {
  await at({ subscription: "active" });
  const section = await badgeSection();
  const names = sections();
  expect(names.indexOf("Badge")).toBe(names.indexOf("Supporters list") + 1);
  // The badge itself, then the switch named by its label.
  expect(words(section)).toStartWith("BadgeSupporter");
  const shown = await badgeSwitch();
  expect(shown.checked).toBe(false);
  expect(description(shown)).toContain(about);
});

test("the switch shows the badge on the profile, as the badge's choice of the plan's role", async () => {
  const app = await at({ subscription: "active" });
  const roleId = app.fake.supporters.subscription()?.role_id;
  if (roleId === undefined) throw new Error("test: the subscription names no role");
  const put = app.fake.script("PUT /preferences/badges/{role_id}");
  const shown = await badgeSwitch();

  await app.user.click(shown);

  const sent = await put.arrived();
  expect(sent.url.pathname).toEndWith(`/preferences/badges/${roleId}`);
  expect(sent.body).toEqual({ displayed: true });
  await waitFor(() => {
    expect(shown.checked).toBe(true);
  });
});

test("a badge shown already shows its switch on, and turned off it is hidden again", async () => {
  const app = await at(
    { subscription: "active" },
    { settings: { badges: [{ label: "Supporter", color: "neutral", displayed: true }] } },
  );
  const put = app.fake.script("PUT /preferences/badges/{role_id}");
  const shown = await badgeSwitch();
  expect(shown.checked).toBe(true);

  await app.user.click(shown);

  expect((await put.arrived()).body).toEqual({ displayed: false });
  await waitFor(() => {
    expect(shown.checked).toBe(false);
  });
});

test("turned on here, the badge's switch in Profile is on too", async () => {
  const app = await at({ subscription: "active" });
  await app.user.click(await badgeSwitch());
  await waitFor(async () => {
    expect((await badgeSwitch()).checked).toBe(true);
  });
  await atRest(app);

  await app.navigate(profile);

  const there = await main().findByRole<HTMLInputElement>("switch", { name: "Show “Supporter”" });
  await waitFor(() => {
    expect(there.checked).toBe(true);
  });
});

test("turned on in Profile, the switch here is on too", async () => {
  const on = fakeApp({ supporters: { ...all, subscription: "active" } });
  const app = await renderApp(profile, { on });
  const there = await main().findByRole<HTMLInputElement>("switch", { name: "Show “Supporter”" });
  expect(there.checked).toBe(false);
  await app.user.click(there);
  await waitFor(() => {
    expect(there.checked).toBe(true);
  });
  await atRest(app);

  await app.navigate(settings);

  const here = await badgeSwitch();
  await waitFor(() => {
    expect(here.checked).toBe(true);
  });
});

// Where the section is absent: no subscription; one whose first payment is not made, or whose payment failed past its
// grace, neither of which holds the role; and the hidden Founder plan, whose role has no badge.
for (const subscription of ["none", "pending", "lapsed", "hidden"] as const)
  test(`a reader whose subscription is ${subscription} is shown no badge`, async () => {
    await at({ subscription });
    expect(main().queryAllByRole("region", { name: "Badge" })).toHaveLength(0);
    expect(main().queryAllByRole("switch", { name: /^Show “/ })).toHaveLength(0);
    // The screen is whole: the reader's other choices are there.
    expect(sections()).not.toHaveLength(0);
  });
