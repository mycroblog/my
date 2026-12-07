// SPDX-License-Identifier: AGPL-3.0-only

// Files dragged from the computer over the composer's frame (#3828): while they are over it, a status inside it says
// what a drop does, or why it takes nothing; the status empties when the drag leaves it, is dropped, or ends; a drop
// gives the caller the files while the frame takes them. A drag of text, or one begun inside the page, is the editor's
// as before. Which files attach and the limits are the app's composer's (app-features, compose/drop.dom.test.tsx).

import { expect, test } from "bun:test";
import { Button } from "@my/design-system";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { ComposerFrame, type ComposerDrop } from "./composer";

const none = () => undefined;

/** What a drag carries: the kinds of data it holds ("Files" for files from the computer), and its files. */
type Carried = { types: string[]; files: File[] };

const filesOf = (...files: File[]): Carried => ({ types: ["Files"], files });
const text: Carried = { types: ["text/plain"], files: [] };

const png = (name: string) => new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], name, { type: "image/png" });

/** The browser's data of a drag carrying `carried`, as its events give it. */
function transfer(carried: Carried) {
  const files = Object.assign([...carried.files], { item: (i: number) => carried.files[i] ?? null });
  return {
    types: carried.types,
    files,
    items: carried.files.map((file) => ({ kind: "file", type: file.type, getAsFile: () => file })),
    dropEffect: "none",
    effectAllowed: "all",
    getData: (format: string) => (format === "text/plain" && carried.types.includes(format) ? "words" : ""),
    setData: none,
    clearData: none,
    setDragImage: none,
  };
}

/** Fires a drag event of `type` at `target`, carrying `carried`, from or to `related`; returns it once dispatched. */
function drag(target: Element | Window, type: string, carried: Carried, related: EventTarget | null = null): Event {
  const event = new Event(type, { bubbles: true, cancelable: true, composed: true });
  Object.defineProperty(event, "dataTransfer", { value: transfer(carried) });
  Object.defineProperty(event, "relatedTarget", { value: related });
  fireEvent(target, event);
  return event;
}

/** Files dragged in from outside the page onto `target`, as a browser fires it: an enter, then an over. */
function enter(target: Element, carried: Carried) {
  return { enter: drag(target, "dragenter", carried), over: drag(target, "dragover", carried) };
}

/** The composer's frame over a page with an element of its own, taking drops as `drop` says, and what it was given. */
function framed(drop: Partial<ComposerDrop> = {}) {
  const given: string[][] = [];
  render(
    <>
      <p>Behind</p>
      <ComposerFrame
        title="New post"
        closeLabel="Close"
        onClose={none}
        onDismiss={none}
        layer={false}
        action={<Button>Post</Button>}
        drop={{
          label: "Drop to attach",
          takes: true,
          onFiles: (files) => given.push(files.map((file) => file.name)),
          ...drop,
        }}
      >
        <textarea aria-label="Text" />
      </ComposerFrame>
    </>,
  );
  const dialog = screen.getByRole("dialog", { name: "New post" });
  const part = within(dialog);
  return {
    given,
    dialog,
    box: part.getByRole("textbox", { name: "Text" }),
    post: part.getByRole("button", { name: "Post" }),
    status: () => part.getByRole("status").textContent,
  };
}

test("with no drag the frame's status says nothing, and files dragged over its editor make it say what a drop does", () => {
  const f = framed();
  expect(f.status()).toBe("");

  const { enter: entered, over } = enter(f.box, filesOf(png("a.png")));

  expect(f.status()).toBe("Drop to attach");
  // The browser drops only where a drag over was prevented.
  expect(over.defaultPrevented).toBe(true);
  expect(entered.defaultPrevented).toBe(true);
});

test("a drop gives the caller the files, is kept from the browser, and the status empties", () => {
  const f = framed();
  enter(f.box, filesOf(png("a.png"), png("b.png")));

  const dropped = drag(f.box, "drop", filesOf(png("a.png"), png("b.png")));

  expect(f.given).toEqual([["a.png", "b.png"]]);
  expect(dropped.defaultPrevented).toBe(true);
  expect(f.status()).toBe("");
});

test("the status stays while the drag moves between the frame's parts, and empties when it leaves the frame", () => {
  const f = framed();
  const files = filesOf(png("a.png"));
  enter(f.box, files);

  // From the editor to Post, both inside: the leave names where it went.
  drag(f.post, "dragenter", files, f.box);
  drag(f.box, "dragleave", files, f.post);
  expect(f.status()).toBe("Drop to attach");

  // Out to the page.
  drag(f.post, "dragleave", files, screen.getByText("Behind"));
  expect(f.status()).toBe("");

  // Out of the window: a leave to nothing.
  enter(f.box, files);
  drag(f.box, "dragleave", files, null);
  expect(f.status()).toBe("");
  expect(f.given).toEqual([]);
});

test("a drag that ends without a drop empties the status", () => {
  const f = framed();
  enter(f.box, filesOf(png("a.png")));
  expect(f.status()).toBe("Drop to attach");

  drag(window, "dragend", filesOf(png("a.png")));

  expect(f.status()).toBe("");
  expect(f.given).toEqual([]);
});

test("where the frame takes nothing the status says why, a drop gives the caller nothing, and the browser is kept from it", () => {
  const why = "A post with a poll cannot attach files. Remove the poll to attach them.";
  const f = framed({ takes: false, label: why });

  enter(f.box, filesOf(png("a.png")));
  expect(f.status()).toBe(why);

  const dropped = drag(f.box, "drop", filesOf(png("a.png")));

  expect(f.given).toEqual([]);
  expect(dropped.defaultPrevented).toBe(true);
  expect(f.status()).toBe("");
});

test("a drag of text reaches the editor as before: the status says nothing and nothing is kept from it", () => {
  const f = framed();
  const reached: string[] = [];
  for (const type of ["dragenter", "dragover", "drop"]) f.box.addEventListener(type, () => reached.push(type));

  const { enter: entered, over } = enter(f.box, text);
  expect(f.status()).toBe("");
  const dropped = drag(f.box, "drop", text);

  expect(reached).toEqual(["dragenter", "dragover", "drop"]);
  expect(entered.defaultPrevented).toBe(false);
  expect(over.defaultPrevented).toBe(false);
  expect(dropped.defaultPrevented).toBe(false);
  expect(f.status()).toBe("");
  expect(f.given).toEqual([]);
});

test("files dragged from inside the page are not taken until that drag ends", () => {
  const f = framed();
  const behind = screen.getByText("Behind");

  drag(behind, "dragstart", filesOf(png("a.png")));
  enter(f.box, filesOf(png("a.png")));
  expect(f.status()).toBe("");
  drag(f.box, "drop", filesOf(png("a.png")));
  expect(f.given).toEqual([]);
  drag(behind, "dragend", filesOf(png("a.png")));

  enter(f.box, filesOf(png("b.png")));
  expect(f.status()).toBe("Drop to attach");
  drag(f.box, "drop", filesOf(png("b.png")));
  expect(f.given).toEqual([["b.png"]]);
});

test("a specimen opened with files over it says what a drop does at once", () => {
  const f = framed({ over: true });

  expect(f.status()).toBe("Drop to attach");
});
