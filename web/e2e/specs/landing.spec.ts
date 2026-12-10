// SPDX-License-Identifier: AGPL-3.0-only

// A visitor at the server's address meets its landing page, and goes on from it to an account: a person without one
// signs up from the account's part, and a member signs in from the page's head. The demo server is open to everyone,
// so the landing offers Create an account and keeps Sign in at its head. Under its introduction the page has one
// section for each thing the server says it has (GET /instance), and none for the rest; what each section says and
// draws on a server of each kind is the route tests' on the fake (web/app/src/landing-tour.dom.test.tsx).

import { Frame, Landing, SignIn, SignUp } from "./screens";
import { expect, person, test } from "./test";

test("a person without an account signs up from the landing page", async ({ page, fresh }) => {
  const who = fresh.newcomer();
  const landing = new Landing(page);
  await landing.open();
  await landing.signUp.click();

  const screen = new SignUp(page);
  await expect(screen.heading).toBeVisible();
  await screen.as(who);
  await expect(screen.notReady).toBeVisible();
  await expect(screen.asksToConfirm(who.email)).toBeVisible();
});

/** What the server says of itself (GET /instance) that decides which sections its landing page has. */
type InstanceFacts = {
  name: string;
  voice_enabled: boolean;
  event_creators: "everyone" | "permitted";
  federation: { mode: "off" | "inbound" | "outbound" | "both" };
  landing_fediverse_explanation: boolean;
  landing_features: boolean;
  supporters_enabled: boolean;
  rules: readonly unknown[];
  contact?: unknown;
};

test("the landing page tells a visitor of what this server has, and leaves out the rest", async ({ page }) => {
  const instance = (await (await page.request.get("/api/v1/instance")).json()) as InstanceFacts;
  const landing = new Landing(page);
  await landing.open();

  // One section for each thing the server says it has, in the page's order, between the two every server gets and
  // the invitation of a server open to everyone.
  const has: readonly (readonly [string, boolean])[] = [
    ["Talk with everyone here", true],
    ["Talk out loud", instance.voice_enabled],
    ["Meet up", instance.event_creators === "everyone"],
    ["Follow friends on other servers", instance.federation.mode === "both" && instance.landing_fediverse_explanation],
    ["Like an app on your phone", true],
    ["Someone looks after this place", instance.rules.length > 0 || instance.contact !== undefined],
    ["Help keep this server running", instance.supporters_enabled],
    ["More you can do here", instance.landing_features],
    [`Join ${instance.name}`, true],
  ];
  const told = has.filter(([, on]) => on).map(([name]) => name);
  await expect(landing.sections).toHaveText(told);
  // The demo server federates with none (ADR-0015 §6), so its page explains no fediverse, whatever else it has.
  expect(told).not.toContain("Follow friends on other servers");
});

test("a member signs in from the landing page and lands on the home timeline", async ({ page }) => {
  const yuki = person("yuki");
  const landing = new Landing(page);
  await landing.open();
  await landing.signIn.click();

  const screen = new SignIn(page);
  await expect(screen.heading).toBeVisible();
  await screen.withPassword(yuki.email, yuki.password);
  await expect(new Frame(page).heading("Home")).toBeVisible();
});
