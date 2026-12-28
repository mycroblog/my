// SPDX-License-Identifier: AGPL-3.0-only
// Checks small builds as `web:build-check` checks the app's, and proves that the check passes a sound build and names
// what an unsound one breaks: a font without its license notice, an npm package without its license's identifier or
// text, Lexical or an admin or settings screen in a chunk an entry loads with the page, an entry over its budget of
// scripts, the app's chunk on the auth or the payment page, and chunks that import each other.

import { afterEach, beforeEach, expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { buildProblems } from "./build-check";

const ofl = "Copyright 2022 The Noto Project Authors\n\nSIL OPEN FONT LICENSE Version 1.1 - 26 February 2007\n";

/** Vite's notices of the npm packages (build.license), with the sections given. */
const npmNotices = (sections: string) =>
  `# Licenses\n\nThe app bundles dependencies which contain the following licenses:\n\n${sections}`;

let dir = "";
const write = (path: string, content: string) => {
  writeFileSync(join(dir, path), content);
};

/** Writes the source map of the script at `path`, which holds the modules of @my/app-features at `sources`. */
const writeMap = (path: string, ...sources: string[]) => {
  write(`${path}.map`, JSON.stringify({ sources: sources.map((s) => `../../web/app-features/src/${s}`) }));
};

// A sound build: a font of each family with its notice, and an entry whose static imports hold neither Lexical nor a
// screen of the settings, each of which is in a chunk of its own.
beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "build-check-"));
  for (const sub of [".vite", "assets", "licenses"]) mkdirSync(join(dir, sub));
  for (const font of [
    "noto-emoji-colrv1-flags-AAAA.woff2",
    "noto-sans-cjk-jp-kana-BBBB.woff2",
    "noto-sans-latin-CCCC.woff2",
  ]) {
    write(`assets/${font}`, "");
  }
  for (const license of ["OFL.txt", "OFL-NotoSansCJK.txt", "OFL-NotoSans.txt"]) write(`licenses/${license}`, ofl);
  write("licenses/npm-packages.md", npmNotices("## react - 19.2.0 (MIT)\n\nMIT License\n"));
  write("licenses/npm-packages-sw.md", npmNotices("## workbox-core - 7.3.0 (MIT)\n\nCopyright 2018 Google LLC\n"));
  write("assets/index.js", 'import "./shared.js"; import("./editor.js");');
  write("assets/shared.js", "export const answer = 42;");
  write("assets/editor.js", 'root.setAttribute("data-lexical-editor", "true");');
  writeMap("assets/shared.js", "timeline/load.ts", "settings/entries.tsx", "staff/domains/load.ts");
  write("assets/profile.js", "export const profile = 1;");
  writeMap("assets/profile.js", "settings/profile.tsx");
  write(
    ".vite/manifest.json",
    JSON.stringify({
      "index.html": { file: "assets/index.js", isEntry: true, imports: ["_shared.js"], dynamicImports: ["_editor.js"] },
      "_shared.js": { file: "assets/shared.js" },
      "_editor.js": { file: "assets/editor.js", isDynamicEntry: true, imports: ["_shared.js"] },
    }),
  );
});
afterEach(() => {
  rmSync(dir, { recursive: true, force: true });
});

test("an npm package without its license's identifier or text, or a missing notices file, is a problem", () => {
  write(
    "licenses/npm-packages.md",
    npmNotices(
      "## react - 19.2.0 (MIT)\n\nMIT License\n\n## left-pad - 1.3.0\n\nWTFPL\n\n## @scope/no-text - 2.0.0 (ISC)\n",
    ),
  );
  rmSync(join(dir, "licenses/npm-packages-sw.md"));
  expect(buildProblems(dir)).toEqual([
    "left-pad@1.3.0 in licenses/npm-packages.md has no license identifier: give it a known license or replace it",
    "@scope/no-text@2.0.0 in licenses/npm-packages.md has no license text: give it its license file or replace it",
    "licenses/npm-packages-sw.md is missing: vite.config.ts must write the notices of the npm packages there",
  ]);
});

test("a build with the license of each font and Lexical in a chunk of its own is sound", () => {
  expect(buildProblems(dir)).toEqual([]);
});

test("a font whose license notice is missing, is another text, or is not named is a problem", () => {
  rmSync(join(dir, "licenses/OFL-NotoSansCJK.txt"));
  write("licenses/OFL.txt", "UNICODE LICENSE V3\n");
  write("assets/inter-latin-DDDD.woff2", "");
  expect(buildProblems(dir)).toEqual([
    "assets/inter-latin-DDDD.woff2 is a font with no license notice: name its notice in fontLicenses",
    'licenses/OFL.txt is not the "SIL OPEN FONT LICENSE Version 1.1"',
    "licenses/OFL-NotoSansCJK.txt is missing: the build ships its font, so vite.config.ts must list it",
  ]);
});

test("a build without a font needs no font license", () => {
  rmSync(join(dir, "assets/noto-sans-cjk-jp-kana-BBBB.woff2"));
  rmSync(join(dir, "licenses/OFL-NotoSansCJK.txt"));
  expect(buildProblems(dir)).toEqual([]);
});

test("Lexical in a chunk an entry imports statically is a problem", () => {
  write("assets/shared.js", 'root.setAttribute("data-lexical-editor", "true");');
  expect(buildProblems(dir)).toEqual([
    "assets/shared.js, which index.html loads with the page, holds Lexical: import the editor lazily",
  ]);
});

test("a build in which no chunk holds Lexical's marker is a problem: the check would pass whatever the chunks hold", () => {
  write("assets/editor.js", "export const editor = 1;");
  expect(buildProblems(dir)).toEqual([
    'no chunk holds "data-lexical-editor": the check of the editor\'s chunk reads a marker Lexical no longer has',
  ]);
});

test("an admin, moderation or settings screen in a chunk an entry imports statically is a problem", () => {
  writeMap("assets/shared.js", "settings/entries.tsx", "staff/rules.tsx", "staff/theme/screen.tsx");
  const problems = buildProblems(dir);
  expect(problems).toHaveLength(2);
  expect(problems[0]).toStartWith("assets/shared.js, which index.html loads with the page, holds staff/rules.tsx: ");
  expect(problems[1]).toStartWith(
    "assets/shared.js, which index.html loads with the page, holds staff/theme/screen.tsx: ",
  );
});

test("the landing page in a chunk an entry imports statically is a problem", () => {
  write("assets/shared.js.map", JSON.stringify({ sources: ["../../web/app/src/shell/landing.tsx"] }));
  const problems = buildProblems(dir);
  expect(problems).toHaveLength(1);
  expect(problems[0]).toStartWith("assets/shared.js, which index.html loads with the page, holds shell/landing.tsx: ");
});

test("a build in which no source map names a screen is a problem: the check would pass whatever the chunks hold", () => {
  rmSync(join(dir, "assets/profile.js.map"));
  const problems = buildProblems(dir);
  expect(problems).toHaveLength(1);
  expect(problems[0]).toStartWith("no chunk's source map names a screen");
});

/** A build whose index.html loads `count` scripts with the page, itself among them, and as many more on demand. */
const withScripts = (count: number) => {
  const shared = Array.from({ length: count - 1 }, (_, i) => `_shared${i}.js`);
  const lazy = Array.from({ length: count }, (_, i) => `_screen${i}.js`);
  for (const key of [...shared, ...lazy]) write(`assets/${key.slice(1)}`, "");
  write(
    ".vite/manifest.json",
    JSON.stringify({
      "index.html": {
        file: "assets/index.js",
        isEntry: true,
        // Each chunk imports the next: a script counts however deep the import is.
        imports: shared.slice(0, 1),
        dynamicImports: ["_editor.js", ...lazy],
      },
      "_editor.js": { file: "assets/editor.js", isDynamicEntry: true },
      ...Object.fromEntries(
        shared.map((key, i) => [key, { file: `assets/${key.slice(1)}`, imports: shared.slice(i + 1, i + 2) }]),
      ),
      ...Object.fromEntries(
        lazy.map((key) => [key, { file: `assets/${key.slice(1)}`, isDynamicEntry: true, imports: shared.slice(0, 1) }]),
      ),
    }),
  );
};

test("an entry that loads more scripts with the page than its budget is a problem, and scripts on demand do not count", () => {
  withScripts(27);
  expect(buildProblems(dir)).toEqual([]);
  withScripts(28);
  const problems = buildProblems(dir);
  expect(problems).toHaveLength(1);
  expect(problems[0]).toContain("index.html loads 28 scripts with the page, more than its budget of 27");
});

test("the app's chunk on the auth or the payment page is a problem, however deep the import, and on the app's is not", () => {
  const manifest = (authImports: string[]) => {
    write(
      ".vite/manifest.json",
      JSON.stringify({
        "index.html": { file: "assets/index.js", isEntry: true, imports: ["_app.js"], dynamicImports: ["_editor.js"] },
        "auth.html": { file: "assets/auth.js", isEntry: true, imports: authImports },
        "_shared.js": { file: "assets/shared.js", name: "shared", imports: ["_app.js"] },
        "_app.js": { file: "assets/app.js", name: "app" },
        "_editor.js": { file: "assets/editor.js", isDynamicEntry: true },
      }),
    );
  };
  for (const name of ["auth", "app"]) write(`assets/${name}.js`, "");
  manifest([]);
  expect(buildProblems(dir)).toEqual([]);
  manifest(["_shared.js"]);
  const problems = buildProblems(dir);
  expect(problems).toHaveLength(1);
  expect(problems[0]).toStartWith("auth.html loads the app's chunk with the page: ");
});

test("chunks that import each other are a problem, and the import on demand of a chunk's importer is not", () => {
  // The sound build's index.html imports the editor on demand, which imports what index.html does.
  expect(buildProblems(dir)).toEqual([]);
  write("assets/words.js", "");
  write(
    ".vite/manifest.json",
    JSON.stringify({
      "index.html": { file: "assets/index.js", isEntry: true, imports: ["_shared.js"], dynamicImports: ["_editor.js"] },
      "_shared.js": { file: "assets/shared.js", imports: ["_words.js"] },
      "_words.js": { file: "assets/words.js", imports: ["_shared.js"] },
      "_editor.js": { file: "assets/editor.js", isDynamicEntry: true, imports: ["_shared.js"] },
    }),
  );
  const problems = buildProblems(dir);
  expect(problems).toHaveLength(1);
  expect(problems[0]).toContain("assets/shared.js imports assets/words.js imports assets/shared.js");
});
