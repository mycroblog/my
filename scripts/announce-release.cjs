// SPDX-License-Identifier: AGPL-3.0-only
//
// Posts the notes of a release as an article, once. .github/workflows/announce-release.yml runs it with `my`, the client
// of mycroblog/script-action, and the release as `gh release view --json tagName,isDraft,body,url` prints it.
// scripts/announce-release-test.sh tests it.

const title = (version) => `mycroblog ${version}`;

// The notes as the body of an article: `#` is the heading under the title there, where the notes start at `##`, and a
// bare #123 is a link only on GitHub. Code stays as it is.
function articleText({ body, url }) {
  const repository = url.replace(/\/releases\/tag\/.*$/, "");
  let fenced = false;
  const lines = body.split(/\r?\n/).map((line) => {
    if (/^\s*```/.test(line)) {
      fenced = !fenced;
      return line;
    }
    if (fenced) return line;
    return line
      .replace(/^#(#+ )/, "$1")
      .split(/(`[^`]*`)/)
      .map((part, i) => (i % 2 ? part : part.replace(/(^|[\s(])#(\d+)\b/g, `$1[#$2](${repository}/issues/$2)`)))
      .join("");
  });
  return `${lines.join("\n").trim()}\n\n[${title(url.split("/").pop())} on GitHub](${url})\n`;
}

// The first items of "Main changes" as plain text, as many as fit, since the server would take the summary from the first
// words of the notes, which are the same for every release. Undefined, which leaves it to the server, without an item.
function articleSummary({ body }) {
  const [, section = ""] = body.replaceAll("\r\n", "\n").split(/^## Main changes$/m);
  const items = [...section.split(/^## /m)[0].matchAll(/^- (.+)$/gm)].map(([, item]) =>
    item
      .replace(/ ?\(#\d+(?:, #\d+)*\)/g, "")
      .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
      .replace(/`|\*\*/g, "")
      .trim(),
  );
  if (items.length === 0) return undefined;
  let summary = items[0];
  let taken = 1;
  while (taken < items.length && summary.length + 1 + items[taken].length <= 300) summary += ` ${items[taken++]}`;
  // The API takes 500 characters.
  if (summary.length > 498) return `${summary.slice(0, 498).replace(/\s+\S*$/, "")}…`;
  return taken < items.length ? `${summary} …` : summary;
}

// Whether the account has an article of this title, so that running the workflow again posts nothing twice.
async function announced({ my, mykit, id, title }) {
  const articles = mykit.all(
    async (cursor) =>
      (await my.GET("/accounts/{id}/statuses", { params: { path: { id }, query: { articles: true, limit: 40, cursor } } }))
        .data,
  );
  for await (const { article } of articles) if (article?.title === title) return true;
  return false;
}

async function announce({ my, mykit, release }) {
  if (release.isDraft) throw new Error(`${release.tagName} is a draft: publish it before announcing it.`);
  const { id } = (await my.GET("/accounts/verify_credentials")).data;
  const article = {
    title: title(release.tagName),
    summary: articleSummary(release),
    text: articleText(release),
    language: "en",
    visibility: "public",
  };
  if (await announced({ my, mykit, id, title: article.title })) {
    console.log(`${article.title} is already announced.`);
    return null;
  }
  const { uri } = (await my.POST("/articles", { body: article })).data;
  console.log(`Announced ${article.title}: ${uri}`);
  return uri;
}

module.exports = { announce, articleSummary, articleText };
