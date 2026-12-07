// SPDX-License-Identifier: AGPL-3.0-only

// The writer marks the media of a post sensitive from the composer, with or without a content warning (#3915): the
// box shows only while the draft has media, a warning marks them too and holds the box on, and an edit of a sensitive
// post starts with it on and may turn it off. What the server makes of `sensitive` is the API's; how a sensitive
// picture is covered is the post's (media.dom.test.tsx).

import { expect, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import { renderApp, type TestApp } from "./test/app";
import { composerOf, newPost, paste, type Composer } from "./test/composer";
import { chooseFiles, imageFile } from "./test/files";
import { findPost, openMore } from "./test/posts";

const markName = "Mark media as sensitive";
const hint = "A content warning marks media as sensitive too.";

/** The composer's box that marks its media sensitive, or null while it shows none. */
const box = (composer: Composer) => within(composer.dialog).queryByRole("checkbox", { name: markName });

/** The box, once it shows. */
function shownBox(composer: Composer): HTMLInputElement {
  const found = box(composer);
  if (!(found instanceof HTMLInputElement)) throw new Error(`test: the composer shows no checkbox "${markName}"`);
  return found;
}

/** Whether what describes `field`, part by part, says `text`. */
const describedBy = (field: Element, text: string) =>
  (field.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .filter((id) => id !== "")
    .some((id) => document.getElementById(id)?.textContent.includes(text) === true);

/** New post opened over a light screen, with some words and one image the server took. */
async function withImage(): Promise<{ app: TestApp; composer: Composer }> {
  const app = await renderApp("/lists", { viewer: "yuki" });
  const composer = await newPost(app);
  await paste(app, composer.text, "A walk.");
  await chooseFiles(app, within(composer.dialog).getByRole("button", { name: "Add images" }), imageFile("ridge.png"));
  await waitFor(() => {
    expect(within(composer.dialog).getAllByRole("button", { name: "Remove" })).toHaveLength(1);
  });
  return { app, composer };
}

/** Opens the composer's content warning and writes `text` in it. */
async function warn(app: TestApp, composer: Composer, text: string): Promise<void> {
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Add a content warning" }));
  const field = await within(composer.dialog).findByRole("textbox", { name: "Content warning" });
  if (text !== "") await paste(app, field, text);
}

test("the box shows only once the draft has media, and checked it creates the post with sensitive: true", async () => {
  const app = await renderApp("/lists", { viewer: "yuki" });
  const composer = await newPost(app);
  expect(box(composer)).toBeNull();

  await paste(app, composer.text, "A walk.");
  await chooseFiles(app, within(composer.dialog).getByRole("button", { name: "Add images" }), imageFile("ridge.png"));
  const mark = await waitFor(() => shownBox(composer));
  expect(mark.checked).toBe(false);
  expect(mark.disabled).toBe(false);

  await app.user.click(mark);
  expect(mark.checked).toBe(true);
  const created = app.fake.script("POST /statuses");
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Post" }));
  const sent = await created.served();
  expect(sent.body.sensitive).toBe(true);
  expect(sent.body.media).toHaveLength(1);
});

test("with the box left unchecked and no warning, the post is created without sensitive", async () => {
  const { app, composer } = await withImage();
  expect(shownBox(composer).checked).toBe(false);

  const created = app.fake.script("POST /statuses");
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Post" }));
  const sent = await created.served();
  expect(sent.body.sensitive).toBeUndefined();
});

test("the box goes away with the last image", async () => {
  const { app, composer } = await withImage();
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Remove" }));
  await waitFor(() => {
    expect(box(composer)).toBeNull();
  });
});

test("under a content warning the box is checked and cannot be turned off, and says why", async () => {
  const { app, composer } = await withImage();
  await warn(app, composer, "A scraped knee");

  const mark = await waitFor(() => {
    const found = shownBox(composer);
    if (!found.checked) throw new Error("test: the warning did not check the box");
    return found;
  });
  expect(mark.disabled).toBe(true);
  expect(describedBy(mark, hint)).toBe(true);
  await app.user.click(mark);
  expect(mark.checked).toBe(true);

  const created = app.fake.script("POST /statuses");
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Post" }));
  const sent = await created.served();
  expect(sent.body.spoiler_text).toBe("A scraped knee");
  expect(sent.body.sensitive).toBe(true);
});

test("an open content warning with nothing written in it leaves the box to the writer", async () => {
  const { app, composer } = await withImage();
  await warn(app, composer, "");

  const mark = shownBox(composer);
  expect(mark.checked).toBe(false);
  expect(mark.disabled).toBe(false);
  expect(describedBy(mark, hint)).toBe(false);
});

for (const [choice, checked] of [
  ["unchecked", false],
  ["checked", true],
] as const)
  test(`removing the content warning gives the box back as the writer left it, ${choice}`, async () => {
    const { app, composer } = await withImage();
    if (checked) await app.user.click(shownBox(composer));
    await warn(app, composer, "A scraped knee");
    await waitFor(() => {
      expect(shownBox(composer).disabled).toBe(true);
    });

    await app.user.click(within(composer.dialog).getByRole("button", { name: "Remove the content warning" }));

    const mark = await waitFor(() => {
      const found = shownBox(composer);
      if (found.disabled) throw new Error("test: the box is still held by the warning");
      return found;
    });
    expect(mark.checked).toBe(checked);
    expect(describedBy(mark, hint)).toBe(false);
  });

test("editing a sensitive post starts with the box checked, and unchecked it sends sensitive: false", async () => {
  const app = await renderApp("/lists", { viewer: "yuki" });
  await app.navigate(app.fake.postPath("yuki-sensitive"));
  const post = await findPost("Yuki 雪", "転んで擦りむいた膝");
  const menu = await openMore(app, post);
  await app.user.click(within(menu).getByRole("menuitem", { name: "Edit" }));
  const composer = await composerOf("Edit post");

  const mark = await waitFor(() => shownBox(composer));
  expect(mark.checked).toBe(true);
  expect(mark.disabled).toBe(false);

  await app.user.click(mark);
  expect(mark.checked).toBe(false);
  const edited = app.fake.script("PUT /statuses/{id}");
  await app.user.click(within(composer.dialog).getByRole("button", { name: "Save" }));
  const sent = await edited.served();
  expect(sent.body.sensitive).toBe(false);
  await waitFor(() => {
    expect(screen.queryByRole("dialog", { name: "Edit post" })).toBeNull();
  });
});
