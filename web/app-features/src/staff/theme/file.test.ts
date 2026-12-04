// SPDX-License-Identifier: AGPL-3.0-only

// The theme file (#3685, ADR-0059 §15): the document of `setAdminThemeDraft` and `my instance theme set`,
// `{"tokens": [...]}` and nothing else, written from a draft's overrides and read back into one. A file this module
// writes reads back to the same tokens; the names this server does not know are dropped and named, in the file's
// order; a file that is not a theme document is refused. How the draft's form uses it is the route tests'
// (web/app/src/admin-theme.dom.test.tsx).

import { expect, test } from "bun:test";
import { themeTokens } from "@my/design-tokens/theme";
import { readThemeFile, themeFileOf } from "./file";

type Tokens = Parameters<typeof themeFileOf>[0];

/** A draft's overrides: a color in light and dark, a length, and a family of fonts. */
const tokens: Tokens = [
  { token: "color-accent-text", light: "#8f3434", dark: "#ff8a80" },
  { token: "radius-control", value: "0.75rem" },
  { token: "font-sans-override", value: "Georgia, serif" },
];

test("the tokens of the sample are the server's own", () => {
  const known = new Set(themeTokens().map((t) => t.name));
  expect(tokens.map((t) => known.has(t.token))).toEqual([true, true, true]);
  expect([known.has("color-link"), known.has("radius-card")]).toEqual([false, false]);
});

test("a file is the document of its tokens alone, pretty-printed and ending in a newline", async () => {
  const text = await themeFileOf(tokens).text();

  expect(text).toEndWith("\n");
  expect(text.split("\n").length).toBeGreaterThan(3);
  const document: unknown = JSON.parse(text);
  expect(document).toEqual({ tokens });
  // `my instance theme set` refuses a member it does not know: the document holds `tokens` alone, and each entry its
  // name and its values alone.
  expect(Object.keys(document as object)).toEqual(["tokens"]);
  expect((document as { tokens: object[] }).tokens.map((entry) => Object.keys(entry).sort())).toEqual([
    ["dark", "light", "token"],
    ["token", "value"],
    ["token", "value"],
  ]);
});

test("a file holds each entry's token and values alone, whatever else the entry it was given carries", async () => {
  // An override as a newer server's answer could carry it, with a member no specification of this client holds.
  const carrying = [
    { token: "color-accent-text", light: "#8f3434", dark: "#ff8a80", note: "darker" },
    { token: "radius-control", value: "0.75rem", stale: false },
  ] as unknown as Tokens;

  const document: unknown = JSON.parse(await themeFileOf(carrying).text());

  expect(document).toEqual({
    tokens: [
      { token: "color-accent-text", light: "#8f3434", dark: "#ff8a80" },
      { token: "radius-control", value: "0.75rem" },
    ],
  });
});

test("a file written here reads back to the same tokens, none dropped", async () => {
  expect(readThemeFile(await themeFileOf(tokens).text())).toEqual({ tokens, dropped: [] });
});

test("a file of no override reads back to none", async () => {
  expect(readThemeFile(await themeFileOf([]).text())).toEqual({ tokens: [], dropped: [] });
});

test("a file written by hand on one line reads as one written here", () => {
  expect(readThemeFile(JSON.stringify({ tokens }))).toEqual({ tokens, dropped: [] });
});

test("the tokens this server does not know are left out and named, in the file's order", () => {
  const read = readThemeFile(
    JSON.stringify({
      tokens: [
        { token: "color-link", light: "#1f4e8c", dark: "#8ab4f8" },
        { token: "color-accent-text", light: "#8f3434", dark: "#ff8a80" },
        { token: "radius-card", value: "1rem" },
        { token: "radius-control", value: "0.25rem" },
      ],
    }),
  );

  expect(read).toEqual({
    tokens: [
      { token: "color-accent-text", light: "#8f3434", dark: "#ff8a80" },
      { token: "radius-control", value: "0.25rem" },
    ],
    dropped: ["color-link", "radius-card"],
  });
});

test.each([
  ["not JSON", "{ tokens: ["],
  ["empty", ""],
  ["JSON that is no object", "null"],
  ["a list", JSON.stringify([{ token: "radius-control", value: "1rem" }])],
  ["an object without tokens", JSON.stringify({ title: "Not a theme" })],
  ["tokens that are not a list", JSON.stringify({ tokens: { "radius-control": "1rem" } })],
  ["an entry without a token", JSON.stringify({ tokens: [{ light: "#000000", dark: "#ffffff" }] })],
  ["an entry whose token is no string", JSON.stringify({ tokens: [{ token: 3, value: "1rem" }] })],
  ["an entry that is no object", JSON.stringify({ tokens: ["radius-control"] })],
  [
    "a good entry beside one without a token",
    JSON.stringify({ tokens: [{ token: "radius-control", value: "1rem" }, { value: "1rem" }] }),
  ],
])("a file that is %s is refused", (_, text) => {
  expect(readThemeFile(text)).toBeUndefined();
});
