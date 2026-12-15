// SPDX-License-Identifier: AGPL-3.0-only
// Fails when a production build of the app breaks what its files alone show (ADR-0171 §2):
//   - each font it ships has its license notice in licenses/ (ADR-0091 §13, ADR-0009 §5), which the Go server serves
//     at /licenses/;
//   - each npm package it bundles has its license's identifier and text in the notices Vite writes to licenses/, which
//     the image carries too (ADR-0010 §10);
//   - no chunk that an entry loads with the page holds Lexical, the composer's editor (ADR-0092 §4): it is a chunk of
//     its own, which the composer fetches when it opens (@my/app-features, compose/chunk.tsx);
//   - no entry loads more scripts with the page than its budget (entryScripts): each is a request of a first visit;
//   - no chunk imports itself through others: a module of such a cycle can run before what it needs.
// Usage: bun web/app/scripts/build-check.ts <build directory>
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

/** The license notice of each font the build ships, by the start of its files' names: the first that matches. */
const fontLicenses: readonly (readonly [prefix: string, license: string])[] = [
  ["noto-emoji-", "OFL.txt"],
  ["noto-sans-cjk-", "OFL-NotoSansCJK.txt"],
  ["noto-sans-", "OFL-NotoSans.txt"],
];

/** The first line of the SIL Open Font License, which every notice of `fontLicenses` is. */
const oflTitle = "SIL OPEN FONT LICENSE Version 1.1";

const fontFile = /\.(?:woff2?|ttf|otf)$/;

/** The attribute Lexical sets on an editor's root: its code names it, and no other code of the app does. */
const lexicalMarker = "data-lexical-editor";

/** A chunk of Vite's manifest (https://vite.dev/guide/backend-integration). */
type Chunk = { file: string; isEntry?: boolean; imports?: string[] };
type Manifest = Record<string, Chunk>;

/**
 * The most scripts each entry may load with the page, itself among them, just above what the build has. The auth and
 * the payment entries' stay without the app's shell and router, which would pass theirs.
 */
const entryScripts: Readonly<Record<string, number>> = { "index.html": 27, "auth.html": 19, "pay.html": 12 };

const readManifest = (dir: string) => JSON.parse(readFileSync(join(dir, ".vite/manifest.json"), "utf8")) as Manifest;

/** The chunk at `key` and its static imports, which the server's shell preloads (internal/interface/web, entryOf). */
function loadedWith(manifest: Manifest, key: string): Chunk[] {
  const loaded = new Map<string, Chunk>();
  const visit = (k: string) => {
    const chunk = manifest[k];
    if (chunk === undefined || loaded.has(k)) return;
    loaded.set(k, chunk);
    for (const next of chunk.imports ?? []) visit(next);
  };
  visit(key);
  return [...loaded.values()];
}

/** The fonts of the build in `dir` with no license notice, and the notices that are missing or not the license. */
function fontLicenseProblems(dir: string): string[] {
  const problems: string[] = [];
  const needed = new Set<string>();
  // In an order of their own, not the file system's, which differs between machines.
  for (const name of readdirSync(join(dir, "assets")).sort()) {
    if (!fontFile.test(name)) continue;
    const license = fontLicenses.find(([prefix]) => name.startsWith(prefix))?.[1];
    if (license === undefined) {
      problems.push(`assets/${name} is a font with no license notice: name its notice in fontLicenses`);
    } else {
      needed.add(license);
    }
  }
  for (const license of new Set(fontLicenses.map(([, notice]) => notice).filter((notice) => needed.has(notice)))) {
    const path = join(dir, "licenses", license);
    if (!existsSync(path)) {
      problems.push(`licenses/${license} is missing: the build ships its font, so vite.config.ts must list it`);
    } else if (!readFileSync(path, "utf8").includes(oflTitle)) {
      problems.push(`licenses/${license} is not the "${oflTitle}"`);
    }
  }
  return problems;
}

/** The notices of the npm packages that Vite writes (build.license of vite.config.ts), of the page and the worker. */
const npmNotices = ["npm-packages.md", "npm-packages-sw.md"];

/** A package's heading in Vite's notices: `## <name> - <version>`, and ` (<identifier>)` when its license has one. */
const npmHeading = /^## (.+) - (\S+?)( \(.+\))?$/;

/** The npm packages in the notices of the build in `dir` whose license has no identifier or no text. */
function npmLicenseProblems(dir: string): string[] {
  const problems: string[] = [];
  for (const notice of npmNotices) {
    const path = join(dir, "licenses", notice);
    if (!existsSync(path)) {
      problems.push(`licenses/${notice} is missing: vite.config.ts must write the notices of the npm packages there`);
      continue;
    }
    const sections = readFileSync(path, "utf8")
      .split(/^(?=## )/m)
      .slice(1);
    for (const section of sections) {
      const [heading = "", ...body] = section.split("\n");
      const match = npmHeading.exec(heading);
      const name = match === null ? heading.slice(3) : `${match[1]}@${match[2]}`;
      if (match?.[3] === undefined) {
        problems.push(`${name} in licenses/${notice} has no license identifier: give it a known license or replace it`);
      } else if (body.join("").trim() === "") {
        problems.push(`${name} in licenses/${notice} has no license text: give it its license file or replace it`);
      }
    }
  }
  return problems;
}

/** The chunks that an entry of the build in `dir` loads with the page and that hold Lexical. */
function eagerLexicalProblems(dir: string): string[] {
  const manifest = readManifest(dir);
  const holdsLexical = (chunk: Chunk) => readFileSync(join(dir, chunk.file), "latin1").includes(lexicalMarker);
  const entries = Object.entries(manifest).filter(([, chunk]) => chunk.isEntry === true);
  if (entries.length === 0) return [".vite/manifest.json names no entry"];

  const problems: string[] = [];
  for (const [key] of entries) {
    for (const chunk of loadedWith(manifest, key)) {
      if (holdsLexical(chunk)) {
        problems.push(`${chunk.file}, which ${key} loads with the page, holds Lexical: import the editor lazily`);
      }
    }
  }
  if (!Object.values(manifest).some((chunk) => chunk.file.endsWith(".js") && holdsLexical(chunk))) {
    problems.push(
      `no chunk holds "${lexicalMarker}": the check of the editor's chunk reads a marker Lexical no longer has`,
    );
  }
  return problems;
}

/** The entries of the build in `dir` that load more scripts with the page than their budget. */
function entryScriptProblems(dir: string): string[] {
  const manifest = readManifest(dir);
  return Object.entries(entryScripts).flatMap(([key, most]) => {
    const scripts = new Set(loadedWith(manifest, key).map((chunk) => chunk.file)).size;
    if (scripts <= most) return [];
    return [
      `${key} loads ${scripts} scripts with the page, more than its budget of ${most}: a route's components read it ` +
        "through getRouteApi, not its exported Route, which makes the route a chunk of its own, and what the screens " +
        "share goes in a group of codeSplitting.groups (vite.config.ts)",
    ];
  });
}

/** The cycles of static imports among the chunks of the build in `dir`, each once. */
function importCycleProblems(dir: string): string[] {
  const manifest = readManifest(dir);
  const problems: string[] = [];
  const done = new Set<string>();
  const path: string[] = [];
  const visit = (key: string) => {
    const at = path.indexOf(key);
    if (at >= 0) {
      const files = [...path.slice(at), key].map((k) => manifest[k]?.file ?? k);
      problems.push(
        `${files.join(" imports ")}: a module of the cycle can run before what it needs; ` +
          "change the groups of codeSplitting.groups (vite.config.ts)",
      );
      return;
    }
    if (done.has(key)) return;
    path.push(key);
    for (const next of manifest[key]?.imports ?? []) visit(next);
    path.pop();
    done.add(key);
  };
  for (const key of Object.keys(manifest)) visit(key);
  return problems;
}

/** What the build in `dir` breaks, one line each; none when it is sound. */
export function buildProblems(dir: string): string[] {
  return [
    ...fontLicenseProblems(dir),
    ...npmLicenseProblems(dir),
    ...eagerLexicalProblems(dir),
    ...entryScriptProblems(dir),
    ...importCycleProblems(dir),
  ];
}

if (import.meta.main) {
  const dir = process.argv[2];
  if (dir === undefined) throw new Error("usage: build-check.ts <build directory>");
  const problems = buildProblems(dir);
  if (problems.length > 0) {
    console.error(`the build in ${dir} is not sound:`);
    for (const problem of problems) console.error(`  ${problem}`);
    process.exit(1);
  }
  console.log(
    `the build in ${dir} carries the license of each font and npm package, keeps Lexical out of the entries and each entry's scripts within its budget, and has no import cycle`,
  );
}
