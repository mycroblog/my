// SPDX-License-Identifier: AGPL-3.0-only

// Makes the report of a run of the lab from the sides its Playwright runs wrote (reporter.ts) in a directory:
// head-<round>.json for the commit, base-<round>.json for the base when there is one (scripts/ux-lab.sh). It judges
// the run (src/ux/judge.ts) and writes report.json and report.md to UX_REPORT_DIR (.tmp/ux by default), printing the
// Markdown. A finding fails nothing: the Nightly opens an issue for it.
//
//   bun ux/compare.ts <the directory of the sides>

import { mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { judge, type Report, type Side } from "../src/ux/judge";
import { summarize } from "../src/ux/measures";
import { markdown } from "../src/ux/report";
import { root } from "../src/server/paths";
import { cpuThrottling, type SideFile } from "./lab";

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

/** The report of the sides in `dir`, as of `date`. */
export function reportOf(dir: string, date: Date): Report {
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

if (import.meta.main) {
  const dir = process.argv[2];
  if (dir === undefined) {
    console.error("usage: bun ux/compare.ts <the directory of the sides>");
    process.exit(2);
  }
  const report = reportOf(dir, new Date());
  const findings = judge(report);
  const out = process.env["UX_REPORT_DIR"] || join(root, ".tmp/ux");
  mkdirSync(out, { recursive: true });
  const text = markdown(report, findings);
  writeFileSync(join(out, "report.json"), `${JSON.stringify({ ...report, findings }, null, 2)}\n`);
  writeFileSync(join(out, "report.md"), text);
  console.log(`\n${text}\nThe report is in ${out} (report.md, report.json).`);
}
