// SPDX-License-Identifier: AGPL-3.0-only

// The reporter of the lab: it adds up the runs each test attached (test.ts), takes the bundle of each entry from the
// build's manifest, and writes them, with the scenarios that failed, as one side of the lab's run to UX_SIDE_FILE
// (.tmp/ux/sides/head-1.json by default; src/ux/sides.ts). compare.ts makes the report of the sides. A failure fails nothing here: the
// Nightly opens an issue for it (.github/workflows/nightly.yml, web-ux).

import { execFileSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import type { Reporter, TestCase, TestResult } from "@playwright/test/reporter";
import { bundles } from "../src/ux/bundle";
import type { Run } from "../src/ux/measures";
import { root } from "../src/server/paths";
import type { SideFile } from "../src/ux/sides";
import { buildManifest, readBuild } from "./lab";

/** The commit measured: UX_COMMIT, set for another commit's build, else the working tree's. */
function commit(): string | null {
  const named = process.env["UX_COMMIT"] || process.env["GITHUB_SHA"];
  if (named !== undefined && named !== "") return named;
  try {
    return execFileSync("git", ["rev-parse", "HEAD"], { cwd: root, encoding: "utf8" }).trim();
  } catch {
    return null;
  }
}

export default class UXReporter implements Reporter {
  private readonly runs: Run[] = [];
  private readonly failed = new Set<string>();

  onTestEnd(test: TestCase, result: TestResult): void {
    if (result.status !== "passed") {
      this.failed.add(test.title);
      return;
    }
    const attachment = result.attachments.find((a) => a.name === "ux-runs");
    if (attachment?.body !== undefined) this.runs.push(...(JSON.parse(attachment.body.toString("utf8")) as Run[]));
  }

  onEnd(): void {
    const side: SideFile = {
      commit: commit(),
      runs: this.runs,
      bundles: bundles(buildManifest(), readBuild),
      failed: [...this.failed].sort(),
    };
    const file = process.env["UX_SIDE_FILE"] || join(root, ".tmp/ux/sides/head-1.json");
    mkdirSync(dirname(file), { recursive: true });
    writeFileSync(file, `${JSON.stringify(side, null, 2)}\n`);
    console.log(`\nThe lab's runs are in ${file}: ${this.runs.length} runs, ${this.failed.size} scenarios failed.`);
  }

  printsToStdio(): boolean {
    return false;
  }
}
