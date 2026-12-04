// SPDX-License-Identifier: AGPL-3.0-only

// The instance theme as a file (ADR-0059 §15): the document `my instance theme set` reads and setAdminThemeDraft
// takes, `{"tokens": [{"token", "light", "dark"} | {"token", "value"}]}`, written from a set and read back into the
// draft's form. A token this server does not know (renamed or retired in another version) is left out and named; what
// is no such document is refused whole. The values are checked as any draft's, by the server when the draft is saved.

import type { ThemeTokenValue } from "@my/app-data";
import { themeTokensByName } from "./tokens";

/** The file of the set `tokens`, as the CLI reads it: each entry its token and values alone, as the CLI refuses any
 * other member. */
export const themeFileOf = (tokens: readonly ThemeTokenValue[]): Blob => {
  const entries = tokens.map(({ token, light, dark, value }) => ({
    token,
    ...(light === undefined ? {} : { light }),
    ...(dark === undefined ? {} : { dark }),
    ...(value === undefined ? {} : { value }),
  }));
  return new Blob([`${JSON.stringify({ tokens: entries }, null, 2)}\n`], { type: "application/json" });
};

/** What a theme file holds: the overrides this server knows, and the names of those it left out. */
export type ThemeFile = { readonly tokens: readonly ThemeTokenValue[]; readonly dropped: readonly string[] };

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const stringOr = (v: unknown): string | undefined => (typeof v === "string" ? v : undefined);

/** The theme of the file's `text`; none when it is no theme document (not JSON, or not of its shape). */
export function readThemeFile(text: string): ThemeFile | undefined {
  let doc: unknown;
  try {
    doc = JSON.parse(text);
  } catch {
    return undefined;
  }
  if (!isRecord(doc) || !Array.isArray(doc["tokens"])) return undefined;
  const tokens: ThemeTokenValue[] = [];
  const dropped: string[] = [];
  for (const entry of doc["tokens"] as unknown[]) {
    const token = isRecord(entry) ? stringOr(entry["token"]) : undefined;
    if (token === undefined || !isRecord(entry)) return undefined;
    if (!themeTokensByName.has(token)) {
      dropped.push(token);
      continue;
    }
    const light = stringOr(entry["light"]);
    const dark = stringOr(entry["dark"]);
    const value = stringOr(entry["value"]);
    tokens.push({
      token,
      ...(light === undefined ? {} : { light }),
      ...(dark === undefined ? {} : { dark }),
      ...(value === undefined ? {} : { value }),
    });
  }
  return { tokens, dropped };
}
