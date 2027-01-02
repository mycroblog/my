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
  const article = { title: title(release.tagName), text: articleText(release), language: "en", visibility: "public" };
  if (await announced({ my, mykit, id, title: article.title })) {
    console.log(`${article.title} is already announced.`);
    return null;
  }
  const { uri } = (await my.POST("/articles", { body: article })).data;
  console.log(`Announced ${article.title}: ${uri}`);
  return uri;
}

module.exports = { announce, articleText };
