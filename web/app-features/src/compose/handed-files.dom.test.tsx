// SPDX-License-Identifier: AGPL-3.0-only

// Files handed to the composer from outside (the share target of #3903: an image or a video another app shared) attach
// once, as dropped or pasted files do: images, video and audio, as many as the attachments' limit leaves, and the files
// left out are said in the alert a drop says them in. A file the server refuses stands as a failed row with its retry,
// and the text and the other files stay. Which files a drop attaches is drop.dom.test.tsx's; how the share page hands
// the files the app's (web/app/src/share-files.dom.test.tsx).

import { expect, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { stringsIn } from "../locale";
import { fakeData, renderFeature, type FakeData } from "../test/feature";
import { ComposeLayer } from "./layer";
import type { Handed, Opening } from "./model";

const { t } = stringsIn("en");

const file = (name: string, type: string) => new File([new Uint8Array([1, 2, 3, 4])], name, { type });
const png = (name = "a.png") => file(name, "image/png");
const mp4 = () => file("clip.mp4", "video/mp4");
const pdf = () => file("notes.pdf", "application/pdf");

const text = "Seen on the walk";

const skipped = (count: number) =>
  `${String(count)} ${count === 1 ? "file was" : "files were"} not attached. A post can attach only images, video and audio, at most 4 files.`;

/** The layer as a screen holds it, opening `first`: closed, it opens nothing. */
function layerOn(on: FakeData, first: Opening) {
  function Screen() {
    const [target, setTarget] = useState<Opening | undefined>(first);
    return (
      <ComposeLayer
        target={target}
        onOpen={setTarget}
        onClose={() => {
          setTarget(undefined);
        }}
      />
    );
  }
  return renderFeature(on.data, <Screen />);
}

/** A new post handed to the composer with `text` and `files`. */
const handed = (files: readonly File[]): Handed => ({
  kind: "handed",
  target: { kind: "new" },
  fill: { text, files },
  onLeft: () => undefined,
});

/** The composer of a new post opened with `files`, once its editor and tools came, and what the test reads of it. */
async function opened(files: readonly File[], on: FakeData = fakeData()) {
  const uploads = on.fake.script("POST /media");
  const user = layerOn(on, handed(files));
  const dialog = await screen.findByRole("dialog", { name: t("compose.title.new") });
  const part = within(dialog);
  const box = await part.findByRole("textbox", { name: t("compose.text.label") });
  await part.findByRole("button", { name: "Add images" });
  return {
    on,
    user,
    dialog,
    part,
    box,
    uploads,
    /** The files attached, as rows each with its Remove. */
    attached: () => part.queryAllByRole("button", { name: "Remove" }).length,
    /** What the composer's alerts say. */
    alerts: () => part.queryAllByRole("alert").map((alert) => alert.textContent.replace(/\s+/g, " ").trim()),
  };
}

test("an image and a video handed to the composer attach, each uploaded once, beside the handed text", async () => {
  const c = await opened([png(), mp4()]);

  await waitFor(() => {
    expect(c.attached()).toBe(2);
  });
  await waitFor(() => {
    expect(c.uploads.seen).toHaveLength(2);
  });
  await waitFor(() => {
    expect(c.box.textContent).toContain(text);
  });
  expect(c.alerts()).not.toContain(skipped(1));
});

test("handed files past the limit and of other types are left out, and the alert says how many", async () => {
  const c = await opened([png("1.png"), pdf(), png("2.png"), png("3.png"), png("4.png"), png("5.png")]);

  await waitFor(() => {
    expect(c.attached()).toBe(4);
  });
  await waitFor(() => {
    expect(c.uploads.seen).toHaveLength(4);
  });
  expect(c.alerts()).toContain(skipped(2));
});

test("handed files the composer cannot attach at all are said, and the composer opens with the text alone", async () => {
  const c = await opened([pdf()]);

  await waitFor(() => {
    expect(c.alerts()).toContain(skipped(1));
  });
  expect(c.attached()).toBe(0);
  expect(c.uploads.seen).toHaveLength(0);
  await waitFor(() => {
    expect(c.box.textContent).toContain(text);
  });
});

test("a handed file the server refuses stands failed with its retry; the text and the other file stay", async () => {
  const on = fakeData();
  on.fake.script("POST /media", {
    fail: { type: "about:blank", title: "This file type is not accepted.", status: 422 },
    times: 1,
  });
  const c = await opened([png("refused.png"), png("kept.png")], on);

  const retry = await c.part.findByRole("button", { name: "Try again" });
  await waitFor(() => {
    expect(c.uploads.seen).toHaveLength(2);
  });
  expect(c.part.getAllByRole("button", { name: "Try again" })).toHaveLength(1);
  expect(c.attached()).toBe(2);
  expect(c.box.textContent).toContain(text);

  // Its retry sends it again, and it attaches as the other did.
  await c.user.click(retry);
  await waitFor(() => {
    expect(c.uploads.seen).toHaveLength(3);
  });
  await waitFor(() => {
    expect(c.part.queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
  });
  expect(c.attached()).toBe(2);
});
