// SPDX-License-Identifier: AGPL-3.0-only
// Packs the build of an ended version for R2 (ADR-0150 §12; the format is in worker/archive.ts), for
// scripts/docs-site.sh build:
//
//   bun scripts/archive.ts pack <build dir> <vX.Y> <out dir>   write <out dir>/index.json and the parts <out dir>/<n>
import { createHash } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join, relative, sep } from "node:path";
import { archivePartBytes, type ArchiveIndex } from "../worker/archive";

export interface Pack {
  index: ArchiveIndex;
  parts: Uint8Array[];
}

/** The files of `dir`, each as its path under `dir` with / between names, in the order of their paths. */
function files(dir: string): string[] {
  const found = readdirSync(dir, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(dir, join(entry.parentPath, entry.name)).split(sep).join("/"));
  return found.sort((a, b) => (a < b ? -1 : a > b ? 1 : 0));
}

/** Packs the build `dir` of the minor version `minor`: its files in parts of at most `partBytes`, and their index. */
export function pack(dir: string, minor: string, partBytes = archivePartBytes): Pack {
  if (!/^v\d+\.\d+$/.test(minor)) throw new Error(`archive: ${minor} is not a minor version (vX.Y)`);
  const digest = createHash("sha256");
  const index: ArchiveIndex = { format: 1, minor, pack: "", parts: 0, files: {} };
  const parts: Uint8Array[][] = [[]];
  let size = 0;
  for (const path of files(dir)) {
    const bytes = readFileSync(join(dir, path));
    if (bytes.length > partBytes) throw new Error(`archive: ${path} has more than ${partBytes} bytes`);
    if (size + bytes.length > partBytes) {
      parts.push([]);
      size = 0;
    }
    index.files[path] = [parts.length - 1, size, bytes.length];
    (parts.at(-1) as Uint8Array[]).push(bytes);
    size += bytes.length;
    digest.update(`${path}\0${bytes.length}\0`).update(bytes);
  }
  index.pack = digest.digest("hex").slice(0, 32);
  index.parts = parts.length;
  return { index, parts: parts.map((chunks) => Buffer.concat(chunks)) };
}

/** Writes `packed` to `out`: index.json and the parts 0, 1, … */
export function write(packed: Pack, out: string): void {
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  packed.parts.forEach((part, n) => {
    writeFileSync(join(out, String(n)), part);
  });
  writeFileSync(join(out, "index.json"), JSON.stringify(packed.index));
}

if (import.meta.main) {
  const [command, dir, minor, out] = process.argv.slice(2);
  if (command !== "pack" || dir === undefined || minor === undefined || out === undefined) {
    console.error("usage: bun scripts/archive.ts pack <build dir> <vX.Y> <out dir>");
    process.exit(2);
  }
  const packed = pack(dir, minor);
  write(packed, out);
  const files = Object.keys(packed.index.files).length;
  console.error(`archive: packed ${files} files of ${minor} in ${packed.index.parts} part(s) as ${packed.index.pack}`);
}
