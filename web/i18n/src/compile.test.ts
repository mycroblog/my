// SPDX-License-Identifier: AGPL-3.0-only
// compile.ts run as `scripts/task.sh i18n:compile` runs it, on a temporary repository (I18N_TOOL_ROOT), and its module
// read with Lingui.

import { setupI18n, type Messages } from "@lingui/core";
import { afterAll, beforeEach, expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";

const roots: string[] = [];
let root = "";

const writeCatalog = (path: string, messages: Record<string, string>) => {
  mkdirSync(dirname(join(root, path)), { recursive: true });
  const entries = Object.fromEntries(Object.entries(messages).map(([k, m]) => [k, { defaultMessage: m }]));
  writeFileSync(join(root, path), JSON.stringify(entries));
};

const compile = () => {
  const p = Bun.spawnSync(["bun", "src/compile.ts"], {
    cwd: join(import.meta.dir, ".."),
    env: { ...process.env, I18N_TOOL_ROOT: root },
    stdout: "pipe",
    stderr: "pipe",
  });
  return { code: p.exitCode, out: p.stdout.toString() + p.stderr.toString() };
};

beforeEach(() => {
  root = mkdtempSync(join(tmpdir(), "my-i18n-compile-"));
  roots.push(root);
  mkdirSync(join(root, "locales"));
  writeCatalog("web/parts/locales/en/post.json", {
    "post.greeting": "Hello, {name}",
    "post.replies": "{count, plural, one {# reply} other {# replies}}",
    "post.more": "More",
  });
  writeCatalog("web/parts/locales/ja/post.json", {
    "post.greeting": "{name}さん、こんにちは",
    "post.replies": "{count, plural, other {#件の返信}}",
  });
});

afterAll(() => {
  for (const dir of roots) rmSync(dir, { recursive: true, force: true });
});

test("each locale's messages compile to a module Lingui formats, with en for a key a locale lacks", async () => {
  const r = compile();
  expect(r.out).toContain("wrote web/parts/src/messages.gen.ts");
  expect(r.code).toBe(0);
  const { messages } = (await import(join(root, "web/parts/src/messages-every.gen.ts"))) as {
    messages: Record<string, Messages>;
  };
  expect(Object.keys(messages)).toEqual(["ar-XB", "en", "en-XA", "ja"]);
  const t = (locale: string, id: string, values?: Record<string, unknown>) =>
    setupI18n({ locale, messages: { [locale]: messages[locale] ?? {} } })._(id, values);
  expect(t("en", "post.greeting", { name: "Ada" })).toBe("Hello, Ada");
  expect(t("en", "post.replies", { count: 1 })).toBe("1 reply");
  expect(t("en", "post.replies", { count: 2 })).toBe("2 replies");
  expect(t("ja", "post.greeting", { name: "Ada" })).toBe("Adaさん、こんにちは");
  expect(t("ja", "post.replies", { count: 3 })).toBe("3件の返信");
  expect(t("ja", "post.more")).toBe("More");
  const pseudo = t("en-XA", "post.greeting", { name: "Ada" });
  expect(pseudo).toContain("Ada");
  expect(pseudo).not.toBe("Hello, Ada");
  expect(t("ar-XB", "post.more")).toStartWith("‮");
});

test("each locale's messages are a module of their own: en's imported with the catalog, the others' on demand", async () => {
  expect(compile().code).toBe(0);
  const src = join(root, "web/parts/src");
  expect(readdirSync(src).toSorted()).toEqual([
    "messages-every.gen.ts",
    "messages-load.gen.ts",
    "messages.ar-XB.gen.ts",
    "messages.en-XA.gen.ts",
    "messages.en.gen.ts",
    "messages.gen.ts",
    "messages.ja.gen.ts",
  ]);
  const record = readFileSync(join(src, "messages.gen.ts"), "utf8");
  expect(record).toContain('from "./messages.en.gen";');
  expect(record).not.toContain("messages.ja.gen");
  expect(record).not.toContain("import(");
  const { catalog } = (await import(join(src, "messages.gen.ts"))) as {
    catalog: { source: Messages; locales: string[] };
  };
  expect(catalog.locales).toEqual(["ar-XB", "en", "en-XA", "ja"]);
  expect(setupI18n({ locale: "en", messages: { en: catalog.source } })._("post.more")).toBe("More");
  const load = readFileSync(join(src, "messages-load.gen.ts"), "utf8");
  expect(load).toContain('import("./messages.ja.gen")');
  expect(load).not.toContain("messages.en.gen");
  const { loaders } = (await import(join(src, "messages-load.gen.ts"))) as {
    loaders: Record<string, () => Promise<Messages>>;
  };
  expect(Object.keys(loaders)).toEqual(["ar-XB", "en-XA", "ja"]);
  const ja = await loaders["ja"]?.();
  expect(
    setupI18n({ locale: "ja", messages: { ja: ja ?? {} } })._("post.greeting", {
      name: "Ada",
    }),
  ).toBe("Adaさん、こんにちは");
  const every = readFileSync(join(src, "messages-every.gen.ts"), "utf8");
  expect(every).toContain('from "./messages.ja.gen";');
  expect(every).not.toContain("import(");
});

test("a page's messages hold the areas it renders, in every locale but en and the pseudo-locales", async () => {
  writeCatalog("web/parts/locales/en/pay.json", { "pay.title": "Pay" });
  writeCatalog("web/parts/locales/ja/pay.json", { "pay.title": "お支払い" });
  writeFileSync(join(root, "web/parts/package.json"), JSON.stringify({ pageStrings: { pay: ["pay"], all: "*" } }));
  expect(compile().code).toBe(0);
  const src = join(root, "web/parts/src");
  const read = async (page: string) =>
    (
      (await import(join(src, `messages-${page}.gen.ts`))) as {
        messages: Record<string, Messages>;
      }
    ).messages;

  const pay = await read("pay");
  expect(Object.keys(pay)).toEqual(["ja"]);
  expect(Object.keys(pay["ja"] ?? {})).toEqual(["pay.title"]);
  expect(setupI18n({ locale: "ja", messages: { ja: pay["ja"] ?? {} } })._("pay.title")).toBe("お支払い");
  const all = await read("all");
  expect(Object.keys(all["ja"] ?? {}).toSorted()).toEqual(["pay.title", "post.greeting", "post.more", "post.replies"]);

  // A page no longer named leaves no module behind.
  writeFileSync(join(root, "web/parts/package.json"), JSON.stringify({ pageStrings: { pay: ["pay"] } }));
  const r = compile();
  expect(r.out).toContain("removed web/parts/src/messages-all.gen.ts");
});

test("a page named as a module the catalog already writes is refused", () => {
  writeFileSync(join(root, "web/parts/package.json"), JSON.stringify({ pageStrings: { every: "*" } }));
  const r = compile();
  expect(r.code).not.toBe(0);
  expect(r.out).toContain("pageStrings names the page every");
});

test("a locale the catalog no longer has leaves no module behind", () => {
  expect(compile().code).toBe(0);
  rmSync(join(root, "web/parts/locales/ja"), { recursive: true });
  const r = compile();
  expect(r.code).toBe(0);
  expect(r.out).toContain("removed web/parts/src/messages.ja.gen.ts");
  expect(readdirSync(join(root, "web/parts/src"))).not.toContain("messages.ja.gen.ts");
});

test("it names the message Lingui cannot compile", () => {
  writeCatalog("web/parts/locales/ja/post.json", {
    "post.more": "{count, plural, other {#件}",
  });
  const r = compile();
  expect(r.code).not.toBe(0);
  expect(r.out).toContain("web/parts/locales/ja post.more");
});
