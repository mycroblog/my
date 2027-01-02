#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Tests scripts/announce-release.cjs against a client that records what it is asked.
#
#   scripts/announce-release-test.sh
set -euo pipefail

cd "$(dirname "$0")/.."

node - <<'JS'
const assert = require("node:assert/strict");
const { announce, articleSummary, articleText } = require("./scripts/announce-release.cjs");

const url = "https://github.com/mycroblog/my/releases/tag/v1.2.3";
const release = {
  tagName: "v1.2.3",
  isDraft: false,
  url,
  body: "Since v1.2.2.\r\n\r\n## Main changes\r\n\r\n- One. (#12)\r\n- `#13` stays. (#14, #15)\r\n\r\n### Detail\r\n\r\n```\r\n## code #16\r\n```\r\n",
};
const issue = (n) => `[#${n}](https://github.com/mycroblog/my/issues/${n})`;

assert.equal(
  articleText(release),
  `Since v1.2.2.\n\n# Main changes\n\n- One. (${issue(12)})\n- \`#13\` stays. (${issue(14)}, ${issue(15)})\n\n## Detail\n\n` +
    `\`\`\`\n## code #16\n\`\`\`\n\n[mycroblog v1.2.3 on GitHub](${url})\n`,
);

const summaryOf = (...lines) => articleSummary({ body: ["Since v1.2.2.", "", ...lines].join("\r\n") });
assert.equal(articleSummary(release), "One. #13 stays.");
assert.equal(
  summaryOf("## Main changes", "", "**Group**", "", "- **Bold** and [a link](https://my.example) (#1).", "  - Nested.", "", "## For operators", "", "- Other."),
  "Bold and a link.",
);
assert.equal(summaryOf("## Main changes", "", `- ${"a".repeat(200)}`, `- ${"b".repeat(200)}`), `${"a".repeat(200)} …`);
const long = summaryOf("## Main changes", "", `- ${"word ".repeat(200)}`);
assert.ok(long.length <= 500 && long.endsWith("word…"), long);
assert.equal(summaryOf("## Main changes", "", "None.", "", "## For operators", "", "- Other."), undefined);
assert.equal(summaryOf("## For operators", "", "- Other."), undefined);

// A server whose account has the articles of these titles, two a page.
function server(titles) {
  const posted = [];
  const my = {
    async GET(path, { params } = {}) {
      if (path === "/accounts/verify_credentials") return { data: { id: "me" } };
      assert.equal(path, "/accounts/{id}/statuses");
      assert.equal(params.path.id, "me");
      assert.equal(params.query.articles, true);
      const from = Number(params.query.cursor ?? 0);
      const next = from + 2 < titles.length ? { next_cursor: String(from + 2) } : {};
      return { data: { items: titles.slice(from, from + 2).map((title) => ({ article: { title } })), ...next } };
    },
    async POST(path, { body }) {
      assert.equal(path, "/articles");
      posted.push(body);
      return { data: { uri: "https://my.example/1" } };
    },
  };
  const mykit = {
    async *all(page) {
      let cursor;
      do {
        const data = await page(cursor);
        yield* data.items;
        cursor = data.next_cursor;
      } while (cursor);
    },
  };
  return { my, mykit, posted };
}

(async () => {
  const fresh = server(["mycroblog v1.2.2", "mycroblog v1.2.3-rc.1", "Hello"]);
  assert.equal(await announce({ ...fresh, release }), "https://my.example/1");
  assert.deepEqual(fresh.posted, [
    {
      title: "mycroblog v1.2.3",
      summary: "One. #13 stays.",
      text: articleText(release),
      language: "en",
      visibility: "public",
    },
  ]);

  const again = server(["Hello", "mycroblog v1.3.0", "mycroblog v1.2.3"]);
  assert.equal(await announce({ ...again, release }), null);
  assert.deepEqual(again.posted, []);

  const draft = server([]);
  await assert.rejects(announce({ ...draft, release: { ...release, isDraft: true } }), /is a draft/);
  assert.deepEqual(draft.posted, []);
  console.log("announce-release-test: ok");
})().catch((error) => {
  console.error(error);
  process.exit(1);
});
JS
