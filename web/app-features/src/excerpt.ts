// SPDX-License-Identifier: AGPL-3.0-only

// The start of a post's text that names it in a line (a list of an action's posts, the oldest posts a policy would
// delete, a notification of a scheduled post): plain text on one line, cut short with an ellipsis.

/** How much of a post's text names it. */
const excerptLength = 100;

/** The start of `text` (plain text) on one line, cut at `excerptLength` letters; undefined for no text. */
export function excerptOf(text: string): string | undefined {
  const line = text.replace(/\s+/g, " ").trim();
  if (line === "") return undefined;
  const letters = Array.from(line);
  return letters.length > excerptLength ? `${letters.slice(0, excerptLength).join("")}…` : line;
}
