// SPDX-License-Identifier: AGPL-3.0-only

// Makes the report of a run of the lab from the sides its Playwright runs wrote in a directory (src/ux/sides.ts),
// judges it (src/ux/judge.ts), and writes report.json and report.md to UX_REPORT_DIR (.tmp/ux by default), printing
// the Markdown. A finding fails nothing: the Nightly opens an issue for it.
//
//   bun ux/compare.ts <the directory of the sides>

import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { judge } from "../src/ux/judge";
import { markdown } from "../src/ux/report";
import { reportOf } from "../src/ux/sides";
import { root } from "../src/server/paths";
import { cpuThrottling } from "./lab";

const dir = process.argv[2];
if (dir === undefined) {
  console.error("usage: bun ux/compare.ts <the directory of the sides>");
  process.exit(2);
}
const report = reportOf(dir, new Date(), cpuThrottling);
const findings = judge(report);
const out = process.env["UX_REPORT_DIR"] || join(root, ".tmp/ux");
mkdirSync(out, { recursive: true });
const text = markdown(report, findings);
writeFileSync(join(out, "report.json"), `${JSON.stringify({ ...report, findings }, null, 2)}\n`);
writeFileSync(join(out, "report.md"), text);
console.log(`\n${text}\nThe report is in ${out} (report.md, report.json).`);
