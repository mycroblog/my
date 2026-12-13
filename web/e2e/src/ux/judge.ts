// SPDX-License-Identifier: AGPL-3.0-only

// How the lab judges a run (ADR-0167 §4). The run measures the commit and a base, the last Nightly's commit, on the
// same machine, their runs interleaved, so that the machine's speed moves both sides alike. A measure over its
// threshold, the "good" of ADR-0167 §1 (INP 200 ms, LCP 2.5 s), is a finding. So is a measure whose median is much
// worse than the base's: worse by more than a share of the base's value and by more than a floor, both (the share
// alone would flag a few milliseconds of a fast screen, the floor alone the noise of a slow one), and surely worse,
// the chance of so large a difference with no change (stats.ts) under `sure`. The bundle's size has no noise, the two
// builds made side by side: any growth past its floor is a finding, whatever its share.

import type { Bundle } from "./bundle";
import type { Measure, Run } from "./measures";
import { median } from "./measures";
import { pLarger } from "./stats";

/** What one side of a run measured: one commit's build, each scenario run several times. */
export type Side = {
  /** The commit measured, when known. */
  readonly commit: string | null;
  /** The median of each scenario and entry. */
  readonly measures: readonly Measure[];
  /** Every run, which the medians and the comparison with the other side are taken from. */
  readonly runs: readonly Run[];
  readonly bundles: readonly Bundle[];
  /** The scenarios that failed at least once, whose runs are fewer or missing. */
  readonly failed: readonly string[];
};

/** The report of one run of the lab: the commit's side, and the base's when there is one. */
export type Report = Side & {
  readonly version: 2;
  /** When the run ended (ISO 8601). */
  readonly date: string;
  /** The CPU throttling rate the pages ran at (Emulation.setCPUThrottlingRate). */
  readonly cpuThrottling: number;
  /** How many rounds the sides took turns in, each side running every scenario in each. */
  readonly rounds: number;
  /** The base, measured on the same machine in the same rounds; null when there was none to compare with. */
  readonly base: Side | null;
};

export type Metric = "lcp" | "inp" | "long_frames" | "bundle";

/** A measure of a scenario beside the base's: both medians and how sure the difference is. */
export type Change = {
  readonly scenario: string;
  readonly entry: string;
  readonly metric: Exclude<Metric, "bundle">;
  readonly value: number;
  readonly base: number;
  /** The chance of a median this much larger than the base's with no change (stats.ts). */
  readonly p: number;
};

/** A measure over its threshold, or much worse than the base's. */
export type Finding = {
  /** The scenario; null for a bundle, which is the entry's alone. */
  readonly scenario: string | null;
  readonly entry: string;
  readonly metric: Metric;
  readonly value: number;
  readonly reason: "threshold" | "regression";
  /** The threshold passed, or the base's value. */
  readonly against: number;
  /** For a regression of a timed measure, how sure it is (Change.p). */
  readonly p?: number;
};

/** The "good" of ADR-0167 §1: a value above it is a finding. */
export const thresholds = { lcp: 2500, inp: 200 } as const;

/**
 * What "much worse than the base" is, for each metric: more than `share` of the base's value worse, and more than
 * `floor` worse (ms, or gzipped bytes for the bundle). The long frames are judged by their durations added up.
 */
export const regression: Readonly<Record<Metric, { readonly share: number; readonly floor: number }>> = {
  lcp: { share: 0.2, floor: 250 },
  inp: { share: 0.2, floor: 50 },
  long_frames: { share: 0.2, floor: 100 },
  bundle: { share: 0, floor: 10 * 1024 },
};

/** A timed measure is surely worse when the chance of so large a difference with no change is below this. */
export const sure = 0.01;

/** The probe hears no interaction shorter than this (ms): a run that heard none is at most this. */
export const quietInteraction = 40;

/** Whether `value` is much worse than `base` by the share and the floor of `metric`. */
export function muchWorse(metric: Metric, value: number, base: number): boolean {
  const { share, floor } = regression[metric];
  return value - base > floor && value > base * (1 + share);
}

const timed = ["lcp", "inp", "long_frames"] as const;

/** The values of `metric` in `runs`: a run with no LCP has none; a run that heard no interaction, the quietest. */
function values(runs: readonly Run[], metric: (typeof timed)[number]): number[] {
  return runs.flatMap((r) => {
    if (metric === "lcp") return r.lcp === null ? [] : [r.lcp];
    if (metric === "inp") return [r.inp ?? quietInteraction];
    return [r.longFrames.total];
  });
}

/** Each timed measure of `report` beside the base's, for every scenario and entry both sides ran. */
export function changes(report: Report): Change[] {
  const base = report.base;
  if (base === null) return [];
  const result: Change[] = [];
  for (const m of report.measures) {
    const mine = report.runs.filter((r) => r.scenario === m.scenario && r.entry === m.entry);
    const theirs = base.runs.filter((r) => r.scenario === m.scenario && r.entry === m.entry);
    for (const metric of timed) {
      const after = values(mine, metric);
      const before = values(theirs, metric);
      const value = median(after);
      const was = median(before);
      if (value === null || was === null) continue;
      result.push({
        scenario: m.scenario,
        entry: m.entry,
        metric,
        value: Math.round(value),
        base: Math.round(was),
        p: pLarger(after, before),
      });
    }
  }
  return result;
}

/** The findings of `report`: its measures over their thresholds, and those much and surely worse than the base's. */
export function judge(report: Report): Finding[] {
  const findings: Finding[] = [];
  const changed = changes(report);
  for (const m of report.measures) {
    for (const metric of timed) {
      const threshold = metric === "lcp" || metric === "inp" ? thresholds[metric] : undefined;
      const value = metric === "lcp" ? m.lcp : metric === "inp" ? (m.inp ?? quietInteraction) : m.longFrames.total;
      if (value === null) continue;
      if (threshold !== undefined && value > threshold) {
        findings.push({ scenario: m.scenario, entry: m.entry, metric, value, reason: "threshold", against: threshold });
        continue;
      }
      const c = changed.find((x) => x.scenario === m.scenario && x.entry === m.entry && x.metric === metric);
      if (c !== undefined && c.p < sure && muchWorse(metric, c.value, c.base)) {
        findings.push({
          scenario: m.scenario,
          entry: m.entry,
          metric,
          value: c.value,
          reason: "regression",
          against: c.base,
          p: c.p,
        });
      }
    }
  }
  for (const b of report.bundles) {
    const before = report.base?.bundles.find((x) => x.entry === b.entry);
    if (before !== undefined && muchWorse("bundle", b.gzip, before.gzip)) {
      findings.push({
        scenario: null,
        entry: b.entry,
        metric: "bundle",
        value: b.gzip,
        reason: "regression",
        against: before.gzip,
      });
    }
  }
  return findings;
}
