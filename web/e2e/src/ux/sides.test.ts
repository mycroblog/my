// SPDX-License-Identifier: AGPL-3.0-only

// The sides of a run (sides.ts): every round's runs of a side together, the base's apart, and the rounds counted.

import { afterEach, beforeEach, expect, test } from "bun:test";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import type { Run } from "./measures";
import { reportOf, type SideFile } from "./sides";

const run = (lcp: number): Run => ({
  scenario: "home",
  entry: "index.html",
  lcp,
  inp: 100,
  longFrames: { count: 1, total: 100, longest: 100 },
});

const write = (file: string, commit: string, lcps: number[], failed: string[] = []) => {
  const side: SideFile = {
    commit,
    runs: lcps.map(run),
    bundles: [{ entry: "index.html", files: 1, bytes: 3, gzip: 2 }],
    failed,
  };
  writeFileSync(join(dir, file), JSON.stringify(side));
};

let dir = "";
beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "ux-sides-"));
});
afterEach(() => {
  rmSync(dir, { recursive: true, force: true });
});

test("each side holds the runs of every round, and the scenarios that failed in any", () => {
  write("head-1.json", "def", [1000, 1010]);
  write("head-2.json", "def", [1020, 1030], ["notifications"]);
  write("base-1.json", "abc", [900, 910]);
  write("base-2.json", "abc", [920, 930]);
  const report = reportOf(dir, new Date("2026-12-13T18:00:00Z"), 4);

  expect(report.commit).toBe("def");
  expect(report.rounds).toBe(2);
  expect(report.runs.map((r) => r.lcp)).toEqual([1000, 1010, 1020, 1030]);
  expect(report.measures[0]?.lcp).toBe(1015);
  expect(report.failed).toEqual(["notifications"]);
  expect(report.base?.commit).toBe("abc");
  expect(report.base?.runs.map((r) => r.lcp)).toEqual([900, 910, 920, 930]);
  expect(report.date).toBe("2026-12-13T18:00:00.000Z");
});

test("with no base, the report has none, and with no run of the commit, there is no report", () => {
  write("head-1.json", "def", [1000]);
  expect(reportOf(dir, new Date(), 4).base).toBeNull();
  rmSync(join(dir, "head-1.json"));
  expect(() => reportOf(dir, new Date(), 4)).toThrow("holds no run of the commit");
});
