// SPDX-License-Identifier: AGPL-3.0-only

// What the lab's tests (test.ts) and its reporter (reporter.ts) share.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { gunzipSync } from "node:zlib";
import type { Bundle, Manifest } from "../src/ux/bundle";
import type { Run } from "../src/ux/measures";
import { root } from "../src/server/paths";

/**
 * The CPU throttling of each page (Chromium's Emulation.setCPUThrottlingRate): four times slower, the slowdown
 * Lighthouse emulates a mid-range phone with on a desktop, so that a page that is slow on a phone is slow here.
 */
export const cpuThrottling = 4;

/**
 * The build that the measured test build of bin/my embeds, whose Vite manifest names the entries: UX_BUILD_DIR when
 * the lab measures another commit's build (scripts/ux-lab.sh), else the working tree's.
 */
export const buildDir = process.env["UX_BUILD_DIR"] || join(root, "internal/interface/web/dist");

/**
 * The text file at `path` of the build, as Vite wrote it: the build keeps each text file only compressed, and each as
 * `<file>.gz` (web/app/scripts/compress.ts).
 */
export function readBuild(path: string): Buffer {
  return gunzipSync(readFileSync(join(buildDir, `${path}.gz`)));
}

/** The build's Vite manifest. */
export function buildManifest(): Manifest {
  return JSON.parse(readBuild(".vite/manifest.json").toString("utf8")) as Manifest;
}

/** What one Playwright run of the lab measured of one side (reporter.ts), which compare.ts adds up. */
export type SideFile = {
  readonly commit: string | null;
  readonly runs: readonly Run[];
  readonly bundles: readonly Bundle[];
  readonly failed: readonly string[];
};
