// SPDX-License-Identifier: AGPL-3.0-only
// The tests of the ended versions served from R2 (worker/archive.ts, scripts/archive.ts): a build packed in parts,
// read back through a fake bucket as the Worker reads it.
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { afterEach, test } from "node:test";
import { pack } from "../scripts/archive";
import {
  archivedMinor,
  archiveIndex,
  archiveIndexKey,
  archivePartKey,
  archiveResponse,
  contentType,
  forgetArchiveIndexes,
} from "./archive";
import { type Env, handle, type Runtime } from "./index";

const build: Record<string, string> = {
  "index.html": "<p>home</p>",
  "404.html": "<p>missing</p>",
  "ja/404.html": "<p>ja missing</p>",
  "guide/index.html": "<p>guide</p>",
  "guide/posting/index.html": "<p>posting</p>",
  "releases/index.html": `<main><div id="release-notes"><p>On GitHub Releases.</p></div></main>`,
  "_astro/site.css": "body{}",
  "pagefind/fragment/en_1.pf_fragment": "\u0001\u0002",
  "a b/index.html": "<p>space</p>",
};

const dirs: string[] = [];
afterEach(() => {
  forgetArchiveIndexes();
  for (const dir of dirs.splice(0)) rmSync(dir, { recursive: true, force: true });
});

/** The build above, written to a new directory. */
function written(): string {
  const dir = mkdtempSync(join(tmpdir(), "archive-"));
  dirs.push(dir);
  for (const [path, body] of Object.entries(build)) {
    mkdirSync(dirname(join(dir, path)), { recursive: true });
    writeFileSync(join(dir, path), body);
  }
  return dir;
}

/** A bucket holding the pack of the build as `deploy` puts it, which counts its reads. */
function bucket(partBytes?: number): WorkerBucket & { reads: string[] } {
  const packed = pack(written(), "v0.1", partBytes);
  const objects = new Map<string, Uint8Array>([
    [archiveIndexKey("v0.1"), new TextEncoder().encode(JSON.stringify(packed.index))],
  ]);
  packed.parts.forEach((part, n) => objects.set(archivePartKey("v0.1", packed.index.pack, n), part));
  const reads: string[] = [];
  return {
    reads,
    get(key, options) {
      reads.push(key);
      const whole = objects.get(key);
      if (whole === undefined) return Promise.resolve(null);
      const bytes = options?.range
        ? whole.slice(options.range.offset, options.range.offset + options.range.length)
        : whole;
      return Promise.resolve({
        body: new Response(new Uint8Array(bytes)).body as ReadableStream,
        text: () => Promise.resolve(new TextDecoder().decode(bytes)),
      });
    },
  };
}

async function serve(path: string, init?: RequestInit, store = bucket()): Promise<Response> {
  const index = await archiveIndex(store, "v0.1");
  assert.ok(index);
  return archiveResponse(new Request(`https://mycroblog.dev${path}`, init), store, index);
}

void test("a pack holds every file of the build, and a part never grows past its bytes", () => {
  const packed = pack(written(), "v0.1", 80);
  assert.deepEqual(Object.keys(packed.index.files).sort(), Object.keys(build).sort());
  assert.ok(packed.parts.length > 1);
  for (const part of packed.parts) assert.ok(part.length <= 80);
  assert.match(packed.index.pack, /^[0-9a-f]{32}$/);
});

void test("the pack id follows the bytes: the same build packs the same, a changed one differently", () => {
  const first = pack(written(), "v0.1").index.pack;
  assert.equal(pack(written(), "v0.1").index.pack, first);
  const changed = written();
  writeFileSync(join(changed, "index.html"), "<p>home, changed</p>");
  assert.notEqual(pack(changed, "v0.1").index.pack, first);
});

void test("only a minor version's paths are archived ones", () => {
  assert.equal(archivedMinor("/v0.1/guide/"), "v0.1");
  assert.equal(archivedMinor("/v0.1"), "v0.1");
  assert.equal(archivedMinor("/v0.10/"), "v0.10");
  assert.equal(archivedMinor("/latest/guide/"), null);
  assert.equal(archivedMinor("/v0.1.0/"), null);
});

void test("a directory serves its index.html, from any part, with its type and validator", async () => {
  for (const partBytes of [undefined, 80]) {
    const store = bucket(partBytes);
    const home = await serve("/v0.1/", undefined, store);
    assert.equal(home.status, 200);
    assert.equal(await home.text(), "<p>home</p>");
    assert.equal(home.headers.get("content-type"), "text/html; charset=utf-8");
    assert.equal(home.headers.get("cache-control"), "public, max-age=0, must-revalidate");
    const guide = await serve("/v0.1/guide/posting/", undefined, store);
    assert.equal(await guide.text(), "<p>posting</p>");
    assert.match(guide.headers.get("etag") ?? "", /^"[0-9a-f]{32}-\d+-\d+"$/);
    forgetArchiveIndexes();
  }
});

void test("a file serves its bytes, and a percent-encoded name finds its file", async () => {
  const css = await serve("/v0.1/_astro/site.css");
  assert.equal(await css.text(), "body{}");
  assert.equal(css.headers.get("content-type"), "text/css; charset=utf-8");
  const fragment = await serve("/v0.1/pagefind/fragment/en_1.pf_fragment");
  assert.deepEqual(new Uint8Array(await fragment.arrayBuffer()), new Uint8Array([1, 2]));
  assert.equal(fragment.headers.get("content-type"), "application/octet-stream");
  assert.equal(await (await serve("/v0.1/a%20b/")).text(), "<p>space</p>");
});

void test("a directory without its trailing slash redirects to it, keeping the query", async () => {
  const guide = await serve("/v0.1/guide?q=1");
  assert.equal(guide.status, 307);
  assert.equal(guide.headers.get("location"), "/v0.1/guide/?q=1");
  const root = await serve("/v0.1");
  assert.equal(root.status, 307);
  assert.equal(root.headers.get("location"), "/v0.1/");
});

void test("a missing page serves the nearest 404.html up its path, with status 404", async () => {
  const ja = await serve("/v0.1/ja/guide/nothing/");
  assert.equal(ja.status, 404);
  assert.equal(await ja.text(), "<p>ja missing</p>");
  const en = await serve("/v0.1/guide/nothing");
  assert.equal(en.status, 404);
  assert.equal(await en.text(), "<p>missing</p>");
  assert.equal(en.headers.get("etag"), null);
  assert.equal((await serve("/v0.1/%E0%A4%A/")).status, 404);
  assert.equal((await serve("/v0.1/guide/..%2F..%2Findex.html")).status, 404);
});

void test("a validator that still matches answers 304, and HEAD reads no part", async () => {
  const store = bucket();
  const first = await serve("/v0.1/guide/", undefined, store);
  const etag = first.headers.get("etag") ?? "";
  const again = await serve("/v0.1/guide/", { headers: { "if-none-match": etag } }, store);
  assert.equal(again.status, 304);
  assert.equal(again.body, null);
  const reads = store.reads.length;
  const head = await serve("/v0.1/guide/", { method: "HEAD" }, store);
  assert.equal(head.status, 200);
  assert.equal(head.headers.get("content-length"), String("<p>guide</p>".length));
  assert.equal(store.reads.length, reads);
});

void test("an isolate reads the index of a version once", async () => {
  const store = bucket();
  await serve("/v0.1/", undefined, store);
  await serve("/v0.1/guide/", undefined, store);
  assert.equal(store.reads.filter((key) => key === archiveIndexKey("v0.1")).length, 1);
});

void test("content types follow the extension, and a name without one is bytes", () => {
  assert.equal(contentType("guide/index.html"), "text/html; charset=utf-8");
  assert.equal(contentType("og-image.png"), "image/png");
  assert.equal(contentType("pagefind/pagefind.en_1.pf_index"), "application/octet-stream");
  assert.equal(contentType("a.b/LICENSE"), "application/octet-stream");
});

const runtime: Runtime = {
  cache: { match: () => Promise.resolve(undefined), put: () => Promise.resolve() },
  fetch: () => Promise.resolve(new Response("rate limited", { status: 403 })),
  now: () => 0,
};
const ctx: WorkerContext = { waitUntil: () => undefined };

function env(archive?: WorkerBucket): Env & { assets: string[] } {
  const assets: string[] = [];
  return {
    assets,
    ASSETS: {
      fetch(request) {
        assets.push(new URL(request.url).pathname);
        return Promise.resolve(new Response("asset", { headers: { "content-type": "text/html; charset=utf-8" } }));
      },
    },
    ...(archive ? { ARCHIVE: archive } : {}),
  };
}

void test("the Worker serves an ended version from its pack, and the release notes page of it too", async () => {
  const site = env(bucket());
  const page = await handle(new Request("https://mycroblog.dev/v0.1/guide/"), site, ctx, runtime);
  assert.equal(await page.text(), "<p>guide</p>");
  const notes = await handle(new Request("https://mycroblog.dev/v0.1/releases/"), site, ctx, runtime);
  assert.match(await notes.text(), /On GitHub Releases/);
  assert.deepEqual(site.assets, []);
});

void test("a version the bucket holds no pack of, and a Worker without the bucket, serve the assets", async () => {
  const site = env(bucket());
  assert.equal(await (await handle(new Request("https://mycroblog.dev/v0.2/"), site, ctx, runtime)).text(), "asset");
  const bare = env();
  assert.equal(await (await handle(new Request("https://mycroblog.dev/v0.1/"), bare, ctx, runtime)).text(), "asset");
  assert.deepEqual([...site.assets, ...bare.assets], ["/v0.2/", "/v0.1/"]);
});
