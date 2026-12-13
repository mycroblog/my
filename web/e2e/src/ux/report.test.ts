// SPDX-License-Identifier: AGPL-3.0-only

// The Markdown of a run (report.ts): its findings, its measures beside the base's with how sure each change is, and
// how a finding is judged.

import { describe, expect, test } from "bun:test";
import { judge, type Report, type Side } from "./judge";
import { summarize, type Run } from "./measures";
import { markdown } from "./report";

const run = (lcp: number, i: number): Run => ({
  scenario: "home",
  entry: "index.html",
  lcp: lcp + i,
  inp: 100,
  longFrames: { count: 2, total: 200, longest: 120 },
});

const side = (lcp: number, commit: string, failed: string[] = []): Side => {
  const runs = Array.from({ length: 8 }, (_, i) => run(lcp, i));
  return {
    commit,
    measures: summarize(runs),
    runs,
    bundles: [{ entry: "index.html", files: 12, bytes: 600 * 1024, gzip: 200 * 1024 }],
    failed,
  };
};

const report = (head: Side, base: Side | null): Report => ({
  version: 2,
  ...head,
  date: "2026-12-13T18:00:00.000Z",
  cpuThrottling: 4,
  rounds: 4,
  base,
});

describe("markdown", () => {
  test("states the findings, the measures beside the base's with how sure each change is, and the rules", () => {
    const now = report(side(1600, "def456", ["notifications"]), side(1000, "abc123"));
    const text = markdown(now, judge(now));
    expect(text).toContain("Commit def456");
    expect(text).toContain(
      "Compared with the base, commit abc123, on the same runner: 4 rounds, the two taking turns, 8 runs of each scenario a side.",
    );
    expect(text).toContain("- home, `index.html`: LCP 1604 ms, much worse than the base's 1004 ms (+60%, p <0.001)");
    expect(text).toContain("- notifications");
    expect(text).toContain("| home | `index.html` | LCP | 1004 ms | 1604 ms | +600 ms (+60%) | <0.001 |");
    expect(text).toContain("| home | `index.html` | INP | 100 ms | 100 ms | +0 ms (+0%) | 1.000 |");
    expect(text).toContain("| `index.html` | 12 | 600.0 KiB | 200.0 KiB | 200.0 KiB | +0% |");
    expect(text).toContain("LCP over 2500 ms, INP over 200 ms");
    expect(text).toContain("LCP: more than 20% and more than 250 ms worse");
    expect(text).toContain("under 0.01");
  });

  test("says when there is no base, and that a run with no finding has none", () => {
    const now = report(side(1000, "abc123"), null);
    const text = markdown(now, judge(now));
    expect(text).toContain("No base to compare with: only the thresholds are judged.");
    expect(text).toContain("## Findings\n\nNone.");
    expect(text).toContain("| home | `index.html` | 1004 ms | 100 ms | 2, 200 ms, 120 ms |");
  });
});
