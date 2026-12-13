// SPDX-License-Identifier: AGPL-3.0-only

// How the lab judges a run (judge.ts): a measure over its threshold is a finding; so is one much and surely worse than
// the base's measured beside it; a bundle much worse than the base's needs no test of noise.

import { describe, expect, test } from "bun:test";
import { changes, judge, muchWorse, type Report, type Side } from "./judge";
import { summarize, type Run } from "./measures";

/** `n` runs of home, whose LCP and long frames' total vary by a few ms around `lcp` and `frames`. */
const runs = (n: number, lcp: number | null, frames = 200, inp: number | null = 100): Run[] =>
  Array.from({ length: n }, (_, i) => ({
    scenario: "home",
    entry: "index.html",
    lcp: lcp === null ? null : lcp + ((i * 7) % 11) - 5,
    inp,
    longFrames: { count: 2, total: frames + ((i * 3) % 7) - 3, longest: 120 },
  }));

const side = (r: Run[], gzip = 200 * 1024, commit = "abc"): Side => ({
  commit,
  measures: summarize(r),
  runs: r,
  bundles: [{ entry: "index.html", files: 10, bytes: 3 * gzip, gzip }],
  failed: [],
});

const report = (head: Side, base: Side | null = null): Report => ({
  version: 2,
  ...head,
  date: "2026-12-13T18:00:00.000Z",
  cpuThrottling: 4,
  rounds: 4,
  base,
});

describe("muchWorse", () => {
  test("needs both the share and the floor", () => {
    // LCP: 20 % and 250 ms.
    expect(muchWorse("lcp", 1300, 1000)).toBe(true);
    expect(muchWorse("lcp", 1250, 1000)).toBe(false); // 25 % but only 250 ms
    expect(muchWorse("lcp", 6000, 5500)).toBe(false); // 500 ms but only 9 %
    // INP: 20 % and 50 ms.
    expect(muchWorse("inp", 60, 40)).toBe(false); // 50 % but 20 ms
    expect(muchWorse("inp", 160, 100)).toBe(true);
    // The bundle: 10 KiB, whatever its share.
    expect(muchWorse("bundle", 1360 * 1024, 1340 * 1024)).toBe(true);
    expect(muchWorse("bundle", 209 * 1024, 200 * 1024)).toBe(false);
  });

  test("a better value is never worse", () => {
    expect(muchWorse("long_frames", 100, 900)).toBe(false);
  });
});

describe("judge", () => {
  test("a commit measured like its base has no finding", () => {
    expect(judge(report(side(runs(8, 1000)), side(runs(8, 1000))))).toEqual([]);
  });

  test("a measure over its threshold is a finding, with no base", () => {
    const findings = judge(report(side(runs(3, 2600, 200, 201))));
    expect(findings.map((f) => [f.metric, f.reason, f.against])).toEqual([
      ["lcp", "threshold", 2500],
      ["inp", "threshold", 200],
    ]);
  });

  test("a measure much and surely worse than the base's is a regression, with how sure it is", () => {
    const now = report(side(runs(8, 1600, 600), 240 * 1024), side(runs(8, 1000)));
    const findings = judge(now);
    expect(findings.map((f) => [f.scenario, f.metric, f.reason, f.value, f.against])).toEqual([
      ["home", "lcp", "regression", 1601, 1001],
      ["home", "long_frames", "regression", 600, 200],
      [null, "bundle", "regression", 240 * 1024, 200 * 1024],
    ]);
    expect(findings[0]?.p).toBeLessThan(0.001);
    expect(findings[2]?.p).toBeUndefined();
  });

  test("a difference as large as a regression but within the noise of the runs is no finding", () => {
    // The commit's runs spread from 700 to 2300 ms around a median of 1600, the base's the same around 1000: the
    // medians differ by 60 %, but the sides overlap so much that it could be chance.
    const spread = (center: number): Run[] =>
      [-900, 700, -700, 600, -600, 650, -800, 900].map((d, i) => ({
        ...(runs(1, center)[0] as Run),
        lcp: center + d + i,
      }));
    const now = report(side(spread(1600)), side(spread(1000)));
    expect(changes(now).find((c) => c.metric === "lcp")?.p).toBeGreaterThan(0.01);
    expect(judge(now)).toEqual([]);
  });

  test("too few runs are never sure", () => {
    expect(judge(report(side(runs(2, 1600, 600)), side(runs(2, 1000))))).toEqual([]);
  });

  test("a measure over its threshold is reported once, as over the threshold", () => {
    const findings = judge(report(side(runs(8, 4000)), side(runs(8, 1000))));
    expect(findings.filter((f) => f.metric === "lcp").map((f) => f.reason)).toEqual(["threshold"]);
  });

  test("a scenario the base did not run is judged by its thresholds alone", () => {
    const fresh = runs(8, 2000).map((r) => ({ ...r, scenario: "new" }));
    expect(judge(report(side(fresh), side(runs(8, 500))))).toEqual([]);
  });

  test("a run that heard no interaction counts as the shortest the probe hears", () => {
    // None on the base, 95 ms now: 55 ms worse than 40 ms, and more than 20 % worse.
    const findings = judge(report(side(runs(8, 1000, 200, 95)), side(runs(8, 1000, 200, null))));
    expect(findings.map((f) => [f.metric, f.value, f.against])).toEqual([["inp", 95, 40]]);
    expect(judge(report(side(runs(8, 1000, 200, null)), side(runs(8, 1000))))).toEqual([]);
  });

  test("runs with no LCP judge none", () => {
    expect(changes(report(side(runs(8, null)), side(runs(8, 1000)))).map((c) => c.metric)).toEqual([
      "inp",
      "long_frames",
    ]);
  });
});
