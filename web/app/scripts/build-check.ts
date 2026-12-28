// SPDX-License-Identifier: AGPL-3.0-only
// Fails when a production build of the app breaks what its files alone show (ADR-0171 §2):
//   - each font it ships has its license notice in licenses/ (ADR-0091 §13, ADR-0009 §5), which the Go server serves
//     at /licenses/;
//   - each npm package it bundles has its license's identifier and text in the notices Vite writes to licenses/, which
//     the image carries too (ADR-0010 §10);
//   - no chunk that an entry loads with the page holds Lexical, the composer's editor (ADR-0092 §4): it is a chunk of
//     its own, which the composer fetches when it opens (@my/app-features, compose/chunk.tsx);
//   - no chunk that an entry loads with the page holds the code of an admin, moderation or settings screen, which loads
//     as the screen opens (@my/app-features, settings/screen.tsx and staff/screen.tsx): told by the sources that the
//     chunks' source maps name, which the build checked is made with;
//   - nor the landing page (web/app, shell/landing.tsx), which loads with the routes that show it, told the same way;
//   - no entry loads more scripts with the page than its budget (entryScripts): each is a request of a first visit;
//   - neither the auth nor the payment entry loads the app's chunk with the page;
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

/** A source of the features' settings or staff's screens, as a source map names it; the group is its path. */
const screenSource = /(?:^|\/)app-features\/src\/((?:settings|staff)\/.+)$/;

/** The landing page's source, as a source map names it. */
const landingSource = /(?:^|\/)app\/src\/(shell\/landing\.tsx)$/;

/**
 * The sources among them that are no screen, which the app loads with the page: the lists of the entries, the loaders
 * of the routes, and what the shell shows of them on any screen.
 */
const shellSources = new Set([
  "settings/confirmation-kept.ts",
  "settings/entries.tsx",
  "settings/menu.tsx",
  "settings/missing.tsx",
  "settings/screen.tsx",
  "settings/security/paths.ts",
  "settings/sign-out.tsx",
  "settings/unsaved.tsx",
  "staff/accounts/entries.tsx",
  "staff/address.ts",
  "staff/closure/passed.ts",
  "staff/domains/entries.tsx",
  "staff/entries.tsx",
  "staff/missing.tsx",
  "staff/operations/entries.tsx",
  "staff/parts.tsx",
  "staff/reports/beside.tsx",
  "staff/screen.tsx",
  "staff/server/entries.tsx",
]);
const loaderSource = /\/load\.ts$/;

/** A chunk of Vite's manifest (https://vite.dev/guide/backend-integration). */
type Chunk = { file: string; name?: string; isEntry?: boolean; imports?: string[] };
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

/**
 * The sources of the landing page and of the admin, moderation and settings screens in the script at `file` of the
 * build in `dir`, by its map.
 */
function screensIn(dir: string, file: string): string[] {
  const map = join(dir, `${file}.map`);
  // A script of the bundler's own (its runtime) has no source, and no map.
  if (!existsSync(map)) return [];
  const { sources } = JSON.parse(readFileSync(map, "utf8")) as { sources: string[] };
  return sources.flatMap((source) => {
    const path = (screenSource.exec(source) ?? landingSource.exec(source))?.[1];
    return path === undefined || shellSources.has(path) || loaderSource.test(path) ? [] : [path];
  });
}

/** The landing page and the admin, moderation and settings screens whose code an entry loads with the page. */
function eagerScreenProblems(dir: string): string[] {
  const manifest = readManifest(dir);
  const problems = Object.entries(manifest)
    .filter(([, chunk]) => chunk.isEntry === true)
    .flatMap(([key]) =>
      loadedWith(manifest, key).flatMap((chunk) =>
        screensIn(dir, chunk.file).map(
          (path) =>
            `${chunk.file}, which ${key} loads with the page, holds ${path}: a screen loads as it opens, so import ` +
            "what the page needs of it from a module of its own, which shellSources names, or a loader's load.ts",
        ),
      ),
    );
  const scripts = readdirSync(join(dir, "assets")).filter((name) => name.endsWith(".js"));
  if (!scripts.some((name) => screensIn(dir, `assets/${name}`).length > 0)) {
    problems.push(
      "no chunk's source map names a screen of app-features/src/settings or staff: build with --sourcemap hidden, " +
        "or name where the screens are in screenSource",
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

/** The entries that load without the app, whose chunk is several times what they need. */
const entriesWithoutApp = ["auth.html", "pay.html"];

/** Those of them in the build in `dir` that load the app's chunk (the group `app` of vite.config.ts) with the page. */
function appChunkProblems(dir: string): string[] {
  const manifest = readManifest(dir);
  return entriesWithoutApp
    .filter((key) => loadedWith(manifest, key).some((chunk) => chunk.name === "app"))
    .map(
      (key) =>
        `${key} loads the app's chunk with the page: move what its screens place into a module that imports only what ` +
        "every page loads, and name it in baseModule, or in outsideApp where only some pages load it (vite.config.ts)",
    );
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
    ...eagerScreenProblems(dir),
    ...entryScriptProblems(dir),
    ...appChunkProblems(dir),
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
    `the build in ${dir} carries the license of each font and npm package, keeps Lexical, the landing page and the admin and settings screens out of the entries, and each entry's scripts within its budget, the app out of the auth and payment pages, and has no import cycle`,
  );
}
