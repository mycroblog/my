// SPDX-License-Identifier: AGPL-3.0-only

// Files dropped on the post's composer (#3828) attach as pasted ones do: images, video and audio, as many as the
// attachments' limit leaves, and the files left out are said in an alert. While files are dragged over it, it says
// that a drop attaches them, or why it cannot (a poll, the limit, while the post is sent), and then a drop attaches
// nothing. A drag of text changes nothing, and while a composer is shown a drop of files beside it does not reach the
// browser. How the frame follows a drag is the design system's (web/design-system/src/composer-drop.dom.test.tsx).

import { expect, test } from "bun:test";
import { defaultComposeSettings, type MediaAttachment } from "@my/app-data";
import { cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { fakeData, renderFeature } from "../test/feature";
import { ComposerView, type ComposerViewProps } from "./composer";
import { emptyDraft, type Attachment, type Draft } from "./model";
import { useComposer } from "./use-composer";

const none = () => undefined;

const file = (name: string, type: string) => new File([new Uint8Array([1, 2, 3, 4])], name, { type });
const png = (name = "a.png") => file(name, "image/png");
const mp4 = () => file("clip.mp4", "video/mp4");
const mp3 = () => file("song.mp3", "audio/mpeg");
const pdf = () => file("notes.pdf", "application/pdf");

/** What a drag carries: the kinds of data it holds ("Files" for files from the computer), and its files. */
type Carried = { types: string[]; files: File[] };
const filesOf = (...files: File[]): Carried => ({ types: ["Files"], files });

/** Fires a drag event of `type` at `target`, carrying `carried`, to or from `related`; returns it once dispatched. */
function drag(target: Element | Window, type: string, carried: Carried, related: EventTarget | null = null): Event {
  const files = Object.assign([...carried.files], { item: (i: number) => carried.files[i] ?? null });
  const event = new Event(type, { bubbles: true, cancelable: true, composed: true });
  Object.defineProperty(event, "dataTransfer", {
    value: {
      types: carried.types,
      files,
      items: carried.files.map((f) => ({ kind: "file", type: f.type, getAsFile: () => f })),
      dropEffect: "none",
      effectAllowed: "all",
      getData: (format: string) => (format === "text/plain" && carried.types.includes(format) ? "words" : ""),
      setData: none,
      clearData: none,
      setDragImage: none,
    },
  });
  Object.defineProperty(event, "relatedTarget", { value: related });
  fireEvent(target, event);
  return event;
}

/** Drags `carried` from outside the page onto `target`, and drops it there. */
function dropOn(target: Element, carried: Carried): Event {
  drag(target, "dragenter", carried);
  drag(target, "dragover", carried);
  return drag(target, "drop", carried);
}

/** An image the server holds already, as a draft keeps it. */
const held = (n: number): Attachment => ({
  key: `held-${String(n)}`,
  state: "ready",
  media: {
    id: `m-${String(n)}`,
    type: "image",
    state: "ready",
    url: `/${String(n)}.png`,
  } as unknown as MediaAttachment,
  description: "",
});

const draftOf = (more: Partial<Draft> = {}): Draft => ({
  ...emptyDraft({ kind: "new" }, defaultComposeSettings, "k"),
  text: "A walk.",
  ...more,
});

/** The composer of `initial` in the flow of the page, beside an element of the page's own. */
async function composing(initial: Draft = draftOf(), opened?: ComposerViewProps["opened"]) {
  const { fake, data } = fakeData();
  const uploads = fake.script("POST /media");
  function Composing() {
    const c = useComposer(initial, { onPosted: none, onKept: none });
    return (
      <>
        <p>Beside</p>
        <ComposerView c={c} layer={false} onClose={none} onDismiss={none} opened={opened} />
      </>
    );
  }
  const user = renderFeature(data, <Composing />);
  const dialog = within(screen.getByRole("dialog", { name: "New post" }));
  // The text's editor is a chunk of its own: the composer is whole once it came.
  const box = await dialog.findByRole("textbox", { name: "Text" });
  await dialog.findByRole("button", { name: "Add images" });
  return {
    fake,
    user,
    dialog,
    box,
    uploads,
    /** The files attached, as rows each with its Remove. */
    attached: () => dialog.queryAllByRole("button", { name: "Remove" }).length,
    /** What the composer's statuses say, the drag's among them. */
    statuses: () => dialog.queryAllByRole("status").map((status) => status.textContent),
    /** What the composer's alerts say. */
    alerts: () => dialog.queryAllByRole("alert").map((alert) => alert.textContent.replace(/\s+/g, " ").trim()),
  };
}

const dropLabel = "Drop to attach";
const skipped = (count: number) =>
  `${String(count)} ${count === 1 ? "file was" : "files were"} not attached. A post can attach only images, video and audio, at most 4 files.`;

test("a drop of images, video and audio attaches each, and the other files are left out with an alert that says so", async () => {
  const c = await composing();
  expect(c.alerts()).not.toContain(skipped(1));

  dropOn(c.box, filesOf(png(), mp4(), pdf(), mp3()));

  await waitFor(() => {
    expect(c.attached()).toBe(3);
  });
  await waitFor(() => {
    expect(c.uploads.seen).toHaveLength(3);
  });
  expect(c.alerts()).toContain(skipped(1));
});

test("a drop attaches as many files as the limit leaves, and says how many it left out", async () => {
  const c = await composing(draftOf({ attachments: [held(1), held(2), held(3)] }));
  expect(c.attached()).toBe(3);

  dropOn(c.box, filesOf(png("a.png"), png("b.png"), png("c.png")));

  await waitFor(() => {
    expect(c.uploads.seen).toHaveLength(1);
  });
  expect(c.attached()).toBe(4);
  expect(c.alerts()).toContain(skipped(2));
});

test("while files are dragged over it the composer says a drop attaches them, and stops when the drag leaves, drops or ends", async () => {
  const c = await composing();
  const files = filesOf(png());
  expect(c.statuses()).not.toContain(dropLabel);

  drag(c.box, "dragenter", files);
  drag(c.box, "dragover", files);
  expect(c.statuses()).toContain(dropLabel);
  drag(c.box, "dragleave", files, screen.getByText("Beside"));
  expect(c.statuses()).not.toContain(dropLabel);

  drag(c.box, "dragenter", files);
  drag(c.box, "dragleave", files, null);
  expect(c.statuses()).not.toContain(dropLabel);

  drag(c.box, "dragenter", files);
  drag(window, "dragend", files);
  expect(c.statuses()).not.toContain(dropLabel);

  dropOn(c.box, files);
  expect(c.statuses()).not.toContain(dropLabel);
  await waitFor(() => {
    expect(c.attached()).toBe(1);
  });
});

test("a composer opened with files dragged over it says a drop attaches them", async () => {
  const c = await composing(draftOf(), "drop");

  expect(c.statuses()).toContain(dropLabel);
});

const refusals = [
  [
    "a poll",
    () => draftOf({ poll: { options: ["Yes", "No"], duration: 86400, multiple: false, hideTotals: false } }),
    "A post with a poll cannot attach files. Remove the poll to attach them.",
  ],
  [
    "the limit reached",
    () => draftOf({ attachments: [held(1), held(2), held(3), held(4)] }),
    "A post can attach at most 4 files. Remove one to attach another.",
  ],
] as const;

for (const [what, initial, why] of refusals)
  test(`with ${what}, files dragged over the composer say why it cannot attach them, and a drop attaches nothing`, async () => {
    const c = await composing(initial());
    const before = c.attached();

    drag(c.box, "dragenter", filesOf(png()));
    drag(c.box, "dragover", filesOf(png()));
    expect(c.statuses()).toContain(why);
    expect(c.statuses()).not.toContain(dropLabel);
    const dropped = drag(c.box, "drop", filesOf(png()));

    expect(dropped.defaultPrevented).toBe(true);
    expect(c.statuses()).not.toContain(why);
    expect(c.attached()).toBe(before);
    expect(c.uploads.seen).toHaveLength(0);
  });

test("while the post is sent, files dragged over the composer say it cannot attach them, and a drop attaches nothing", async () => {
  const c = await composing();
  const sent = c.fake.script("POST /statuses", { hold: "response" });
  await c.user.click(c.dialog.getByRole("button", { name: "Post" }));
  await sent.arrived();
  const why = "Files cannot be attached while the post is being sent.";

  drag(c.box, "dragenter", filesOf(png()));
  drag(c.box, "dragover", filesOf(png()));
  expect(c.statuses()).toContain(why);
  drag(c.box, "drop", filesOf(png()));

  expect(c.attached()).toBe(0);
  expect(c.uploads.seen).toHaveLength(0);
  sent.release();
  await sent.served();
});

test("a drag of text over the composer says nothing and attaches nothing", async () => {
  const c = await composing();
  const words: Carried = { types: ["text/plain"], files: [] };

  drag(c.box, "dragenter", words);
  const over = drag(c.box, "dragover", words);
  expect(c.statuses()).not.toContain(dropLabel);
  drag(c.box, "drop", words);

  expect(over.defaultPrevented).toBe(false);
  expect(c.statuses()).not.toContain(dropLabel);
  expect(c.attached()).toBe(0);
  expect(c.uploads.seen).toHaveLength(0);
  expect(c.alerts()).toEqual([]);
});

/** Pastes `files` into the editor `box`, as Ctrl+V does with files on the clipboard. */
async function pasteFiles(c: Awaited<ReturnType<typeof composing>>, files: File[]) {
  await c.user.click(c.box);
  const data = new DataTransfer();
  for (const f of files) data.items.add(f);
  await c.user.paste(data);
}

test("a paste that leaves files out says so as a drop does, and a removed attachment takes the alert away", async () => {
  const c = await composing();

  await pasteFiles(c, [png(), pdf()]);

  await waitFor(() => {
    expect(c.attached()).toBe(1);
  });
  expect(c.alerts()).toContain(skipped(1));

  await c.user.click(c.dialog.getByRole("button", { name: "Remove" }));

  await waitFor(() => {
    expect(c.alerts()).not.toContain(skipped(1));
  });
});

test("the alert of files left out goes with the next files attached", async () => {
  const c = await composing();
  dropOn(c.box, filesOf(pdf()));
  await waitFor(() => {
    expect(c.alerts()).toContain(skipped(1));
  });

  dropOn(c.box, filesOf(png()));

  await waitFor(() => {
    expect(c.attached()).toBe(1);
  });
  expect(c.alerts()).not.toContain(skipped(1));
});

test("the alert of files left out goes when the post is sent", async () => {
  const c = await composing();
  const sent = c.fake.script("POST /statuses", { hold: "response" });
  dropOn(c.box, filesOf(pdf()));
  await waitFor(() => {
    expect(c.alerts()).toContain(skipped(1));
  });

  await c.user.click(c.dialog.getByRole("button", { name: "Post" }));
  await sent.arrived();

  expect(c.alerts()).not.toContain(skipped(1));
  sent.release();
  await sent.served();
});

test("while a composer is shown, files dropped beside it are kept from the browser; once it is gone, they are not", async () => {
  const c = await composing();
  const beside = screen.getByText("Beside");

  expect(dropOn(beside, filesOf(png())).defaultPrevented).toBe(true);
  expect(dropOn(document.body, filesOf(png())).defaultPrevented).toBe(true);
  expect(c.attached()).toBe(0);

  cleanup();

  expect(dropOn(document.body, filesOf(png())).defaultPrevented).toBe(false);
});
