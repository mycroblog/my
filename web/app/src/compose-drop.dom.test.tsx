// SPDX-License-Identifier: AGPL-3.0-only

// Files dropped on the composer New post opens over the app attach (#3828), and while it is open a drop of files on the
// screen under it does not reach the browser, which would open the file in the app's place. Which files attach, the
// limits and the drag's status are the composer's (web/app-features/src/compose/drop.dom.test.tsx).

import { expect, test } from "bun:test";
import { scenario } from "@my/e2e/fake";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { renderApp } from "./test/app";
import { newPost } from "./test/composer";
import { imageFile } from "./test/files";

const none = () => undefined;

/** Drags `files` from the computer onto `target` and drops them there; returns the drop once dispatched. */
function dropFiles(target: Element, files: File[]): Event {
  const transfer = {
    types: ["Files"],
    files: Object.assign([...files], { item: (i: number) => files[i] ?? null }),
    items: files.map((f) => ({ kind: "file", type: f.type, getAsFile: () => f })),
    dropEffect: "none",
    effectAllowed: "all",
    getData: () => "",
    setData: none,
    clearData: none,
    setDragImage: none,
  };
  let last = new Event("drop");
  for (const type of ["dragenter", "dragover", "drop"]) {
    last = new Event(type, { bubbles: true, cancelable: true, composed: true });
    Object.defineProperty(last, "dataTransfer", { value: transfer });
    Object.defineProperty(last, "relatedTarget", { value: null });
    fireEvent(target, last);
  }
  return last;
}

test("files dropped on the composer over the app attach, and a drop under it is kept from the browser", async () => {
  const app = await renderApp("/lists", { viewer: "yuki", seed: { people: scenario.people } });
  const uploads = app.fake.script("POST /media");
  const composer = await newPost(app);

  dropFiles(composer.text, [imageFile("ridge.png")]);

  await waitFor(() => {
    expect(within(composer.dialog).getAllByRole("button", { name: "Remove" })).toHaveLength(1);
  });
  expect(uploads.seen).toHaveLength(1);
  expect(dropFiles(document.body, [imageFile("other.png")]).defaultPrevented).toBe(true);
  expect(within(composer.dialog).getAllByRole("button", { name: "Remove" })).toHaveLength(1);
  expect(screen.getByRole("dialog", { name: "New post" })).toBeDefined();
});
