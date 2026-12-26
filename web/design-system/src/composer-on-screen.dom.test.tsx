// SPDX-License-Identifier: AGPL-3.0-only

// The composer kept on the screen (#4214), as a simulation can decide it: a region with its name and no title, what
// is written in the part that scrolls and the note, the alert and the row of tools, count and action after it; the
// mark of a page that has scrolled under it; Escape in what is written, but not while it is sent or an input method
// composes; the focus given to the first post that starts under it; the room held while it arrives; and the frame's
// action that leads to it, which keeps its name and its press. Where it is held, how tall, where it is cut and what
// the timeline does under it are a browser's to say (web/e2e/catalog/specs/layout/composer-on-screen.spec.ts).

import { afterEach, expect, test } from "bun:test";
import { act, cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { Button } from "./button";
import { CharCount, ComposerText } from "./composer";
import { ComposerOnScreen, ComposerOnScreenRoom, focusUnderComposer } from "./composer-on-screen";
import { PlainTextEditor } from "./editor";
import { Entry } from "./entry";
import { FormAlert } from "./form-page";
import { IconButton } from "./icon-button";
import { Frame, FrameAction, FrameHeading, FrameMain, FrameSide } from "./shell";

afterEach(() => {
  cleanup();
  window.scrollTo(0, 0);
});

/** Whether `later` comes after `earlier` in the reading order. */
const follows = (later: Element, earlier: Element) =>
  (earlier.compareDocumentPosition(later) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

type Given = {
  busy?: boolean;
  /** How many posts follow it. */
  posts?: number;
  /** A line about how it is sent, and the form's error. */
  said?: boolean;
  escaped: string[];
  pressed?: string[];
};

/** The composer at the head of the frame's main column, the posts after it, beside the action that leads to it. */
function Standing({ busy = false, posts = 2, said = false, escaped, pressed = [] }: Given) {
  const [value, setValue] = useState("");
  return (
    <Frame>
      <FrameSide label="Main">
        <FrameAction
          icon="compose"
          label="New post"
          leads
          onPress={() => {
            pressed.push("New post");
          }}
        />
      </FrameSide>
      <FrameMain>
        <FrameHeading>Home</FrameHeading>
        <ComposerOnScreen
          label="New post"
          busy={busy}
          onEscape={() => {
            escaped.push("escape");
          }}
          note={said ? <p>Scheduled for tomorrow at 9:00</p> : undefined}
          alert={said ? <FormAlert>Posting did not finish. Try again.</FormAlert> : undefined}
          tools={<IconButton icon="attach" label="Add images" />}
          count={<CharCount left={10} near={20} label="10 characters left" />}
          action={
            <Button kind="primary" size="timeline">
              Post
            </Button>
          }
        >
          <ComposerText field end={<IconButton icon="emojiSmileys" label="Add emoji" />}>
            <PlainTextEditor
              namespace="test"
              look="composer"
              value={value}
              onChange={setValue}
              label="Text"
              placeholder="What's on your mind?"
              field
              ended
            />
          </ComposerText>
        </ComposerOnScreen>
        {Array.from({ length: posts }, (_, n) => (
          <Entry key={n} labelledBy={`post-${String(n)}`}>
            <p id={`post-${String(n)}`}>{`Post ${String(n + 1)}`}</p>
          </Entry>
        ))}
      </FrameMain>
    </Frame>
  );
}

/** The composer drawn, once its text is there: its region, its hold, and its text. */
async function standing(given: Given) {
  const drawn = render(<Standing {...given} />);
  const text = await screen.findByRole("textbox", { name: "Text" });
  const region = screen.getByRole("region", { name: "New post" });
  const hold = region.closest<HTMLElement>("[data-composer-on-screen]");
  if (hold === null) throw new Error("test: the composer's region stands in no hold");
  return { ...drawn, text, region, hold };
}

/** A key pressed in `target`, as the browser says it, an input method composing or not. */
function key(target: Element, name: string, composing = false) {
  act(() => {
    target.dispatchEvent(
      new KeyboardEvent("keydown", { key: name, bubbles: true, cancelable: true, isComposing: composing }),
    );
  });
}

/** Gives `element` the box of a browser's layout from `top` to `bottom` of the viewport. */
function placed(element: Element, top: number, bottom: number) {
  element.getBoundingClientRect = () => ({
    top,
    bottom,
    left: 0,
    right: 600,
    width: 600,
    height: bottom - top,
    x: 0,
    y: top,
    toJSON: () => ({}),
  });
}

/** Gives the focus as `focusUnderComposer` does, the post's own update inside React's turn; whether it moved. */
function focusUnder(): boolean {
  let moved = false;
  act(() => {
    moved = focusUnderComposer(document);
  });
  return moved;
}

test("it is a region with its name and no title, whole and live: the text, its tools and its action, nothing to open", async () => {
  const { region } = await standing({ escaped: [] });
  const part = within(region);

  expect(part.queryAllByRole("heading")).toHaveLength(0);
  expect(part.getByRole("textbox", { name: "Text" }).getAttribute("aria-placeholder")).toBe("What's on your mind?");
  expect(part.getAllByRole("button").map((button) => button.getAttribute("aria-label") ?? button.textContent)).toEqual([
    "Add emoji",
    "Add images",
    "Post",
  ]);
  // No part of it is folded away or stands behind a button that opens it.
  expect(part.queryAllByRole("button", { expanded: false })).toHaveLength(0);
  expect(screen.queryAllByRole("dialog")).toHaveLength(0);
});

test("the note, then the form's error, then the row stand after what is written, outside the part that scrolls", async () => {
  const { region, hold } = await standing({ escaped: [], said: true });
  const part = within(region);
  const body = hold.querySelector("[data-composer-body]");
  const bar = hold.querySelector("[data-composer-bar]");
  if (body === null || bar === null) throw new Error("test: the hold has no bar or no body");
  const text = part.getByRole("textbox", { name: "Text" });
  const note = part.getByText("Scheduled for tomorrow at 9:00");
  const alert = part.getByRole("alert");
  const tool = part.getByRole("button", { name: "Add images" });
  const count = part.getByText("10 characters left");
  const post = part.getByRole("button", { name: "Post" });

  expect(alert.textContent).toBe("Posting did not finish. Try again.");
  expect([note, alert, tool, count, post].map((later, n, all) => follows(later, all[n - 1] ?? text))).toEqual([
    true,
    true,
    true,
    true,
    true,
  ]);
  // What is written scrolls inside the body; the note, the error and the row stay.
  expect(bar.contains(region)).toBe(true);
  expect(body.contains(text)).toBe(true);
  expect([note, alert, tool, count, post].filter((kept) => body.contains(kept))).toEqual([]);
});

test("it says the page has scrolled under it once it has, and not at the page's head", async () => {
  const { hold } = await standing({ escaped: [] });
  const scrollTo = (top: number) => {
    act(() => {
      window.scrollTo(0, top);
      window.dispatchEvent(new Event("scroll"));
    });
  };
  expect(hold.hasAttribute("data-under")).toBe(false);

  scrollTo(300);
  expect(hold.hasAttribute("data-under")).toBe(true);

  scrollTo(0);
  expect(hold.hasAttribute("data-under")).toBe(false);
});

test("Escape in what is written is the composer's to hear; Escape on its action is not", async () => {
  const escaped: string[] = [];
  const { text } = await standing({ escaped });

  key(text, "Escape");
  expect(escaped).toEqual(["escape"]);

  key(screen.getByRole("button", { name: "Post" }), "Escape");
  key(text, "a");
  expect(escaped).toEqual(["escape"]);
});

test("Escape does nothing while an input method composes: it cancels the composition", async () => {
  const escaped: string[] = [];
  const { text } = await standing({ escaped });

  key(text, "Escape", true);

  expect(escaped).toEqual([]);
});

test("Escape does nothing while what was written is sent", async () => {
  const escaped: string[] = [];
  const { text, rerender } = await standing({ escaped, busy: true });

  key(text, "Escape");
  expect(escaped).toEqual([]);

  rerender(<Standing escaped={escaped} busy={false} />);
  key(screen.getByRole("textbox", { name: "Text" }), "Escape");
  expect(escaped).toEqual(["escape"]);
});

test("the focus goes to the first post that starts under the composer, not to one it covers", async () => {
  const { hold, text } = await standing({ escaped: [], posts: 3 });
  const [covered, first, next] = screen.getAllByRole("article");
  if (covered === undefined || first === undefined || next === undefined) throw new Error("test: three posts");
  for (const part of [hold, ...hold.querySelectorAll("[data-composer-bar], section")]) placed(part, 0, 200);
  // The first post began above the composer's lower edge: the page scrolled it half under.
  placed(covered, 150, 250);
  placed(first, 260, 360);
  placed(next, 370, 470);
  text.focus();

  expect(focusUnder()).toBe(true);

  expect(document.activeElement).toBe(first);
});

test("with no post starting under the composer, the focus stays where it is", async () => {
  const { hold, text } = await standing({ escaped: [], posts: 2 });
  for (const part of [hold, ...hold.querySelectorAll("[data-composer-bar], section")]) placed(part, 0, 200);
  for (const post of screen.getAllByRole("article")) placed(post, -400, -300);
  text.focus();

  expect(focusUnder()).toBe(false);
  expect(document.activeElement).toBe(text);
});

test("a page without the composer, or with no post, has nothing to give the focus to", async () => {
  expect(focusUnder()).toBe(false);

  const { text } = await standing({ escaped: [], posts: 0 });
  text.focus();

  expect(focusUnder()).toBe(false);
  expect(document.activeElement).toBe(text);
});

test("the room held while it arrives says it is on its way, and holds no region and no control", () => {
  const { container } = render(
    <main>
      <ComposerOnScreenRoom />
    </main>,
  );

  expect(container.querySelectorAll("[aria-busy='true']")).toHaveLength(1);
  expect(screen.queryAllByRole("region")).toHaveLength(0);
  expect(screen.queryAllByRole("textbox")).toHaveLength(0);
  expect(screen.queryAllByRole("button")).toHaveLength(0);
  expect(container.querySelector("[data-composer-on-screen]")).toBeNull();
});

test("the frame's action that leads to the composer keeps its name and its press", async () => {
  const pressed: string[] = [];
  await standing({ escaped: [], pressed });
  const action = within(screen.getByRole("navigation", { name: "Main" })).getByRole("button", { name: "New post" });

  await userEvent.setup().click(action);

  expect(pressed).toEqual(["New post"]);
  // Its words show beside its glyph where the sidebar is wide enough: the name is not only for assistive technology.
  expect(action.textContent).toBe("New post");
});
