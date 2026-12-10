// SPDX-License-Identifier: AGPL-3.0-only
// The ended versions of the site, served from R2 (ADR-0150 §12). The static assets hold 20,000 files and one build is
// about 4,400, so a minor version whose support ended leaves them: `scripts/docs-site.sh build` packs its build with
// web/docs/scripts/archive.ts, `deploy` puts the pack in the bucket bound as ARCHIVE and sends /vX.Y and /vX.Y/* to the
// Worker (assets.run_worker_first), and the Worker answers each path from the pack as the static assets would: an
// index.html for a directory, a redirect to the trailing slash, and the nearest 404.html with status 404.
//
// A pack is a few objects, since an object put costs one request of the API each and a build has thousands of files:
//   vX.Y/index.json      the index (ArchiveIndex): where each file of the build lies in the parts
//   vX.Y/<pack>/<n>      the parts, the files' bytes one after the other, each part at most archivePartBytes
// The pack id is a digest of the build, so a deploy puts a pack only when the build changed, and the index, put last,
// switches to the new parts at once.

/** The bytes of a part at most: well under the 300 MiB that wrangler puts in one request. */
export const archivePartBytes = 64 * 1024 * 1024;

/** Where a pack lies in the bucket and which file is where. */
export interface ArchiveIndex {
  format: 1;
  /** The minor version, vX.Y: the pack serves /vX.Y/. */
  minor: string;
  /** The pack id: a digest of every path and its bytes. */
  pack: string;
  /** The number of parts. */
  parts: number;
  /** Each file of the build by its path under /vX.Y/ (guide/index.html): its part, its offset there, its length. */
  files: Record<string, [part: number, offset: number, length: number]>;
}

export function archiveIndexKey(minor: string): string {
  return `${minor}/index.json`;
}

export function archivePartKey(minor: string, pack: string, part: number): string {
  return `${minor}/${pack}/${part}`;
}

/** The minor version whose pages `pathname` names (/v0.1, /v0.1/guide/), or null. */
export function archivedMinor(pathname: string): string | null {
  return /^\/(v\d+\.\d+)(?:\/|$)/.exec(pathname)?.[1] ?? null;
}

/** Checks the index the bucket holds for `minor`, which `deploy` wrote. */
export function parseArchiveIndex(text: string, minor: string): ArchiveIndex {
  const index = JSON.parse(text) as Record<keyof ArchiveIndex, unknown>;
  if (
    index.format !== 1 ||
    index.minor !== minor ||
    typeof index.pack !== "string" ||
    !/^[0-9a-f]{32}$/.test(index.pack) ||
    typeof index.parts !== "number" ||
    typeof index.files !== "object" ||
    index.files === null
  ) {
    throw new Error(`archive: the index of ${minor} is not one of scripts/archive.ts`);
  }
  return index as unknown as ArchiveIndex;
}

/**
 * The index of each minor version this isolate has read, or null for one the bucket does not hold. A deploy puts the
 * packs before it deploys the Worker, whose new isolates read the new indexes.
 */
const indexes = new Map<string, Promise<ArchiveIndex | null>>();

/** The index of `minor` in `bucket`, or null when the bucket holds no pack of it. */
export function archiveIndex(bucket: WorkerBucket, minor: string): Promise<ArchiveIndex | null> {
  let index = indexes.get(minor);
  if (index === undefined) {
    index = bucket.get(archiveIndexKey(minor)).then(async (object) => {
      return object === null ? null : parseArchiveIndex(await object.text(), minor);
    });
    // A failure is not remembered: the next request asks the bucket again.
    index.catch(() => indexes.delete(minor));
    indexes.set(minor, index);
  }
  return index;
}

/** Forgets the indexes read so far (for the tests, which use a new bucket each). */
export function forgetArchiveIndexes(): void {
  indexes.clear();
}

const types: Record<string, string> = {
  html: "text/html; charset=utf-8",
  css: "text/css; charset=utf-8",
  js: "text/javascript; charset=utf-8",
  mjs: "text/javascript; charset=utf-8",
  json: "application/json; charset=utf-8",
  webmanifest: "application/manifest+json; charset=utf-8",
  txt: "text/plain; charset=utf-8",
  xml: "application/xml; charset=utf-8",
  svg: "image/svg+xml",
  png: "image/png",
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  gif: "image/gif",
  webp: "image/webp",
  avif: "image/avif",
  ico: "image/x-icon",
  woff: "font/woff",
  woff2: "font/woff2",
  wasm: "application/wasm",
  pdf: "application/pdf",
};

/** The content type of a file by its extension; Pagefind's index and fragments are bytes. */
export function contentType(path: string): string {
  const dot = path.lastIndexOf(".");
  const extension = dot < 0 || dot < path.lastIndexOf("/") ? "" : path.slice(dot + 1).toLowerCase();
  return types[extension] ?? "application/octet-stream";
}

/** The path under /vX.Y/ of the file that answers `rest` (the path after /vX.Y/, decoded), as the static assets do. */
function resolve(index: ArchiveIndex, rest: string): { file: string } | { redirect: true } | { missing: true } {
  if (rest === "" || rest.endsWith("/")) {
    const file = `${rest}index.html`;
    return file in index.files ? { file } : { missing: true };
  }
  if (rest in index.files) return { file: rest };
  if (`${rest}/index.html` in index.files) return { redirect: true };
  return { missing: true };
}

/** The 404.html nearest to `rest` up its path, as the static assets' not_found_handling "404-page" serves it. */
function notFoundPage(index: ArchiveIndex, rest: string): string | null {
  const parts = rest.split("/").slice(0, -1);
  for (let n = parts.length; n >= 0; n--) {
    const file = [...parts.slice(0, n), "404.html"].join("/");
    if (file in index.files) return file;
  }
  return null;
}

/** Answers a GET or HEAD of `request`, a path of the minor version of `index`, from its pack in `bucket`. */
export async function archiveResponse(request: Request, bucket: WorkerBucket, index: ArchiveIndex): Promise<Response> {
  const url = new URL(request.url);
  const prefix = `/${index.minor}`;
  if (url.pathname === prefix) {
    return redirect(url, `${prefix}/`);
  }
  let rest: string;
  try {
    rest = decodeURIComponent(url.pathname.slice(prefix.length + 1));
  } catch {
    rest = "\0";
  }
  const found = rest.split("/").some((part) => part === "." || part === ".." || part.includes("\0"))
    ? ({ missing: true } as const)
    : resolve(index, rest);
  if ("redirect" in found) {
    return redirect(url, `${url.pathname}/`);
  }
  const file = "file" in found ? found.file : notFoundPage(index, rest);
  if (file === null) {
    return new Response("Not Found", { status: 404, headers: { "content-type": "text/plain; charset=utf-8" } });
  }
  const status = "file" in found ? 200 : 404;
  const [part, offset, length] = index.files[file] as [number, number, number];
  const headers = new Headers({
    "content-type": contentType(file),
    // As the static assets do: the browser keeps the file and asks again whether it changed.
    "cache-control": "public, max-age=0, must-revalidate",
  });
  const etag = `"${index.pack}-${part}-${offset}"`;
  if (status === 200) {
    headers.set("etag", etag);
    if (request.headers.get("if-none-match") === etag) {
      return new Response(null, { status: 304, headers });
    }
  }
  headers.set("content-length", String(length));
  if (request.method === "HEAD") {
    return new Response(null, { status, headers });
  }
  const object = await bucket.get(archivePartKey(index.minor, index.pack, part), { range: { offset, length } });
  if (object === null) {
    throw new Error(`archive: part ${part} of the pack ${index.pack} of ${index.minor} is missing`);
  }
  return new Response(object.body, { status, headers });
}

function redirect(url: URL, pathname: string): Response {
  return new Response(null, { status: 307, headers: { location: `${pathname}${url.search}` } });
}
