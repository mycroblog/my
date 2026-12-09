// SPDX-License-Identifier: AGPL-3.0-only

// The funding meter of the month (ADR-0067 §22, §25; FR-905), as `FundingMeterView` draws what the server published:
// the share as a meter and its caption. Where the share alone is published, the caption names the month's funding
// target and no amount; where the amounts are, the about page reads the income against the administrators' monthly goal
// (and says the goal is theirs) or against the month's costs, and the rail says the same in fewer words; a target
// reached is said; and an estimate is said beside it. Whether the server publishes the share, the amounts or nothing is
// the server's and the fake's (web/e2e/src/fake/finance.test.ts); the meter on the pages is the route tests'
// (web/app/src/finance.dom.test.tsx), its look the stories'.

import { describe, expect, test } from "bun:test";
import type { components } from "@mycroblog/mykit";
import { cleanup, screen } from "@testing-library/react";
import { fakeData, renderFeature } from "../test/feature";
import { FundingMeterView } from "./meter";

type FundingMeter = components["schemas"]["FundingMeter"];

const share: FundingMeter = {
  visibility: "percent",
  label: "2026-11",
  starts_on: "2026-11-01",
  ends_on: "2026-11-30",
  percent: 72,
  covered: false,
  estimated: false,
  rail: false,
};

/** The amounts published, against a monthly goal of ¥20,000 the administrators set. */
const goal: FundingMeter = {
  ...share,
  visibility: "amounts",
  income: { amount: "14400", currency: "JPY" },
  target: { amount: "20000", currency: "JPY" },
  target_is_costs: false,
};

/** The amounts published, against the month's costs. */
const costs: FundingMeter = { ...goal, target_is_costs: true };

/** Draws `meter`, the about page's form (`detail`) or the rail's, and returns its text, a run of spaces as one. */
function drawn(meter: FundingMeter, detail: boolean): string {
  cleanup();
  renderFeature(fakeData().data, <FundingMeterView meter={meter} detail={detail} />);
  return document.body.textContent.replace(/\s+/g, " ").trim();
}

const meter = () => screen.getByRole("meter", { name: "Share of this month's target reached" });
const value = () => [meter().getAttribute("aria-valuenow"), meter().getAttribute("aria-valuetext")];

const goalIsTheirs = "The goal is an amount the administrators set, not this month's costs.";
const estimate = "This month's costs include an estimate, so this may change.";

describe.each([
  ["the about page", true],
  ["the rail", false],
] as const)("in %s", (_, detail) => {
  test("the share alone is a meter and its caption of the month's funding target, naming no currency and no amount", () => {
    const text = drawn(share, detail);
    expect(value()).toEqual(["72", "72%"]);
    expect(text).toContain("of November's funding target");
    expect(text).not.toContain("counted in");
    expect(text).not.toMatch(/[¥$]/);
  });

  test.each([
    [100, "100"],
    [130, "100"],
  ])("at %p%% the share's target is said to be reached, the meter full", (percent, now) => {
    const text = drawn({ ...share, percent, covered: true }, detail);
    expect(text).toContain("November's funding target is reached");
    expect(text).not.toContain("of November's funding target");
    expect(value()).toEqual([now, `${String(percent)}%`]);
  });

  test("an estimate in the month's costs is said beside the share", () => {
    expect(drawn({ ...costs, estimated: true }, detail)).toContain(estimate);
    expect(drawn({ ...share, estimated: true }, detail)).toContain(estimate);
    expect(drawn(costs, detail)).not.toContain("estimate");
  });
});

describe("the about page", () => {
  test("reads the income against the administrators' monthly goal, and says the goal is theirs", () => {
    const text = drawn(goal, true);
    expect(text).toContain("¥14,400 of the ¥20,000 monthly goal");
    expect(text).toContain(goalIsTheirs);
    expect(value()).toEqual(["72", "72%"]);
  });

  test("reads the income against the month's costs, with no word of a goal", () => {
    const text = drawn(costs, true);
    expect(text).toContain("¥14,400 of November's ¥20,000 costs");
    expect(text).not.toContain("goal");
  });
});

describe("the rail", () => {
  test("names the monthly goal and no income, and says when it is reached", () => {
    const text = drawn(goal, false);
    expect(text).toContain("of the ¥20,000 monthly goal");
    expect(text).not.toContain("¥14,400");
    expect(
      drawn({ ...goal, percent: 100, covered: true, income: { amount: "20000", currency: "JPY" } }, false),
    ).toContain("The ¥20,000 monthly goal is reached");
  });

  test("against the month's costs names the currency the share counts in, and says when the month is covered", () => {
    expect(drawn(costs, false)).toContain("of November's costs covered, counted in JPY");
    expect(drawn({ ...costs, percent: 110, covered: true }, false)).toContain("November is covered, counted in JPY");
  });
});
