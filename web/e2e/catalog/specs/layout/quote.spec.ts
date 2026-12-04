// SPDX-License-Identifier: AGPL-3.0-only

// A quoted post opens the post it quotes (#3705): its time is its one link, and a press anywhere on the quote outside
// its own links lands on that link, which only the browser's hit testing decides — a DOM simulation paints nothing,
// so it cannot tell what lies over the quote's text and media.

import type { Locator } from "@playwright/test";
import { expect, test } from "../test";

/**
 * The address of the link a press lands on at `part`: at the middle of its first letter for a text, at its centre
 * for anything else; "none" when the press meets no link.
 */
const landsOn = (part: Locator): Promise<string> =>
  part.evaluate((element) => {
    let x: number;
    let y: number;
    const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT, {
      acceptNode: (node) =>
        (node.textContent ?? "").trim() === "" ? NodeFilter.FILTER_SKIP : NodeFilter.FILTER_ACCEPT,
    });
    const text = walker.nextNode();
    if (text === null) {
      const box = element.getBoundingClientRect();
      x = box.left + box.width / 2;
      y = box.top + box.height / 2;
    } else {
      const range = document.createRange();
      const start = (text.textContent ?? "").search(/\S/);
      range.setStart(text, start);
      range.setEnd(text, start + 1);
      const box = range.getBoundingClientRect();
      x = box.left + box.width / 2;
      y = box.top + box.height / 2;
    }
    const hit = document.elementFromPoint(x, y);
    const link = hit?.closest<HTMLAnchorElement>("a[href]");
    return link == null ? "none" : (link.attributes.getNamedItem("href")?.value ?? "none");
  });

/** Presses `part` where `landsOn` reads it, with the mouse. */
async function press(part: Locator): Promise<void> {
  const box = await part.boundingBox();
  if (box === null) throw new Error("test: the part has no box");
  await part.page().mouse.click(box.x + 8, box.y + box.height / 2);
}

test("a press on a quote's text, its author or its media lands on the quote's time, which opens the quoted post; its own link keeps its target", async ({
  page,
  open,
}) => {
  const quoted = "/@news@social.example.org/status/ravi-quote-quote";
  const post = page.getByRole("article", { name: "Ravi", exact: true });
  const time = post.getByRole("link", { name: "3h ago", exact: true });
  const text = post.getByText(/^New guide: how to move your account to another server.+$/);
  const own = post.getByRole("link", { name: /^https:\/\/\s*social\.example\.org\/guides\/move$/ });
  await open("app-components-post--quoting");

  await test.step("the quote's time is its link to the quoted post", async () => {
    await expect(time).toHaveAttribute("href", quoted);
  });

  await test.step("its text, its author's name and its image are under that link", async () => {
    await expect.poll(() => landsOn(text)).toBe(quoted);
    await expect.poll(() => landsOn(post.getByText("Open Source Weekly", { exact: true }))).toBe(quoted);
    await expect
      .poll(() => landsOn(post.getByRole("img", { name: "Low hills under a green sky", exact: true })))
      .toBe(quoted);
  });

  await test.step("the link in its text is its own, and the quoting post's own text is not under the quote", async () => {
    await expect.poll(() => landsOn(own)).toBe("https://social.example.org/guides/move");
    await expect
      .poll(() => landsOn(post.getByText(/^This is the guide I wish I'd had last year\..+$/)))
      .not.toBe(quoted);
  });

  await test.step("a press on the quote's text opens the quoted post", async () => {
    await press(text);
    await expect(page).toHaveURL(new RegExp(`${quoted.replaceAll(".", "\\.")}$`));
  });
});

test("a press on a quoted article's title opens the article", async ({ page, open }) => {
  const article = "/@alice@example.social/status/quoted-en";
  const post = page.getByRole("article", { name: "Ravi", exact: true });
  const title = post.getByText("Running a small server for a year", { exact: true });
  await open("app-components-post-article--quoted-article");

  await expect(post.getByRole("link", { name: "3h ago", exact: true })).toHaveAttribute("href", article);
  await expect.poll(() => landsOn(title)).toBe(article);
  await press(title);
  await expect(page).toHaveURL(new RegExp(`${article.replaceAll(".", "\\.")}$`));
});
