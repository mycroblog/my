// SPDX-License-Identifier: AGPL-3.0-only

// The report of a run of the lab in Markdown: its findings; each measure of each scenario and entry, and the bundle of
// each entry, beside the base's with the size of the change and how sure it is; and how a finding is judged
// (judge.ts), so that the report says it itself.

import type { Change, Finding, Metric, Report } from "./judge";
import { changes, regression, sure, thresholds } from "./judge";

const names: Readonly<Record<Metric, string>> = {
  lcp: "LCP",
  inp: "INP",
  long_frames: "Long animation frames (total)",
  bundle: "Bundle (gzipped)",
};

const kib = (bytes: number) => `${(bytes / 1024).toFixed(1)} KiB`;

const amount = (metric: Metric, value: number) => (metric === "bundle" ? kib(value) : `${value} ms`);

/** A change from `base` to `value` as a share of `base`, signed. */
function share(value: number, base: number): string {
  if (base === 0) return value === 0 ? "+0%" : "new";
  const change = Math.round(((value - base) / base) * 100);
  return `${change >= 0 ? "+" : ""}${change}%`;
}

/** How sure a change is, as the chance of it with no change. */
const chance = (p: number) => (p < 0.001 ? "<0.001" : p.toFixed(3));

/** The line of a finding. */
function findingLine(f: Finding): string {
  const where = f.scenario === null ? `\`${f.entry}\`` : `${f.scenario}, \`${f.entry}\``;
  const why =
    f.reason === "threshold"
      ? `over the threshold of ${amount(f.metric, f.against)}`
      : `much worse than the base's ${amount(f.metric, f.against)} (${share(f.value, f.against)}${f.p === undefined ? "" : `, p ${chance(f.p)}`})`;
  return `- ${where}: ${names[f.metric]} ${amount(f.metric, f.value)}, ${why}`;
}

/** How a finding is judged, as the report states it. */
function rules(): string {
  const r = (m: Metric) =>
    regression[m].share === 0
      ? `${names[m]}: more than ${amount(m, regression[m].floor)} worse`
      : `${names[m]}: more than ${Math.round(regression[m].share * 100)}% and more than ${amount(m, regression[m].floor)} worse`;
  return [
    "The base is the last Nightly's commit, built and measured on the same runner as this one, the two taking turns",
    "round by round, so that the speed of the runner moves both alike. A measure is a finding, and the Nightly opens an",
    "issue for it, when it is",
    "",
    `- over its threshold, the "good" of Core Web Vitals: LCP over ${thresholds.lcp} ms, INP over ${thresholds.inp} ms; or`,
    "- much worse than the same measure of the base, by a share of the base's value and by a floor, both:",
    ...(["lcp", "inp", "long_frames", "bundle"] as const).map((m) => `  - ${r(m)}`),
    "",
    "  and, but for the bundle, which has no noise, surely worse: p, the chance of a difference of the medians this large",
    `  if nothing changed (a permutation test of the runs of the two sides), under ${sure}.`,
    "",
    "Each measure is the median of the runs of its scenario. INP is the worst interaction of a run; an interaction under",
    "40 ms is not heard, and a run that heard none counts as 40 ms.",
  ].join("\n");
}

/** The report of `report` in Markdown, with its `findings`. */
export function markdown(report: Report, findings: readonly Finding[]): string {
  const lines: string[] = ["# UX in the lab", ""];
  const runs = Math.max(0, ...report.measures.map((m) => m.runs));
  const each = `${runs} run${runs === 1 ? "" : "s"} of each scenario`;
  lines.push(
    `Commit ${report.commit ?? "unknown"}, ${report.date}. The CPU throttled ${report.cpuThrottling}×.`,
    report.base === null
      ? `No base to compare with: only the thresholds are judged. Each measure is the median of ${each}.`
      : `Compared with the base, commit ${report.base.commit ?? "unknown"}, on the same runner: ${report.rounds} rounds, the two taking turns, ${each} a side.`,
    "",
    "## Findings",
    "",
  );
  lines.push(...(findings.length === 0 ? ["None."] : findings.map(findingLine)), "");
  const failed = [
    ...report.failed.map((s) => `- ${s}`),
    ...(report.base?.failed ?? []).map((s) => `- ${s}, on the base`),
  ];
  if (failed.length > 0)
    lines.push("## Scenarios that failed", "", "Their runs are fewer or missing:", "", ...failed, "");

  lines.push("## Measures", "");
  if (report.base === null) {
    lines.push(
      "| Scenario | Entry | LCP | INP | Long animation frames (count, total, longest) |",
      "| --- | --- | --- | --- | --- |",
    );
    const ms = (v: number | null) => (v === null ? "-" : `${v} ms`);
    for (const m of report.measures)
      lines.push(
        `| ${m.scenario} | \`${m.entry}\` | ${ms(m.lcp)} | ${ms(m.inp)} | ${m.longFrames.count}, ${m.longFrames.total} ms, ${m.longFrames.longest} ms |`,
      );
  } else {
    lines.push(
      "| Scenario | Entry | Measure | Base | This commit | Change | p |",
      "| --- | --- | --- | --- | --- | --- | --- |",
    );
    const row = (c: Change) =>
      `| ${c.scenario} | \`${c.entry}\` | ${names[c.metric]} | ${c.base} ms | ${c.value} ms | ${c.value - c.base >= 0 ? "+" : ""}${c.value - c.base} ms (${share(c.value, c.base)}) | ${chance(c.p)} |`;
    lines.push(...changes(report).map(row));
  }

  lines.push("", "## Bundles", "");
  if (report.base === null) {
    lines.push("| Entry | Files | Size | Gzipped |", "| --- | --- | --- | --- |");
    for (const b of report.bundles) lines.push(`| \`${b.entry}\` | ${b.files} | ${kib(b.bytes)} | ${kib(b.gzip)} |`);
  } else {
    lines.push("| Entry | Files | Size | Gzipped | Base gzipped | Change |", "| --- | --- | --- | --- | --- | --- |");
    for (const b of report.bundles) {
      const before = report.base.bundles.find((x) => x.entry === b.entry);
      lines.push(
        `| \`${b.entry}\` | ${b.files} | ${kib(b.bytes)} | ${kib(b.gzip)} | ${before === undefined ? "-" : kib(before.gzip)} | ${before === undefined ? "new" : share(b.gzip, before.gzip)} |`,
      );
    }
  }
  lines.push("", "## How a finding is judged", "", rules(), "");
  return lines.join("\n");
}
