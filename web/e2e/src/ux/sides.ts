// SPDX-License-Identifier: AGPL-3.0-only

// The sides of a run of the lab: what each Playwright run measured of one build (ux/reporter.ts writes it), in a
// directory of head-<round>.json for the commit and base-<round>.json for the base (scripts/ux-lab.sh), and the
// report they make together (judge.ts).

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import type { Bundle } from "./bundle";
import type { Report, Side } from "./judge";
import { summarize, type Run } from "./measures";

/** What one Playwright run of the lab measured of one side. */
export type SideFile = {
  readonly commit: string | null;
  readonly runs: readonly Run[];
  readonly bundles: readonly Bundle[];
  readonly failed: readonly string[];
};

const sideName = /^(head|base)-(\d+)\.json$/;

/** The side `name` of the files of `dir`, every round's runs together; null when no round of it was written. */
export function readSide(dir: string, name: "head" | "base"): { side: Side; rounds: number } | null {
  const files = readdirSync(dir)
    .filter((file) => sideName.exec(file)?.[1] === name)
    .sort();
  if (files.length === 0) return null;
  const parts = files.map((file) => JSON.parse(readFileSync(join(dir, file), "utf8")) as SideFile);
  const runs = parts.flatMap((p) => p.runs);
  return {
    side: {
      commit: parts[0]?.commit ?? null,
      measures: summarize(runs),
      runs,
      bundles: parts[0]?.bundles ?? [],
      failed: [...new Set(parts.flatMap((p) => p.failed))].sort(),
    },
    rounds: files.length,
  };
}

/** The report of the sides in `dir`, as of `date`, the pages run with their CPU throttled by `cpuThrottling`. */
export function reportOf(dir: string, date: Date, cpuThrottling: number): Report {
  const head = readSide(dir, "head");
  if (head === null) throw new Error(`ux: ${dir} holds no run of the commit (head-<round>.json)`);
  const base = readSide(dir, "base");
  return {
    version: 2,
    ...head.side,
    date: date.toISOString(),
    cpuThrottling,
    rounds: head.rounds,
    base: base?.side ?? null,
  };
}
