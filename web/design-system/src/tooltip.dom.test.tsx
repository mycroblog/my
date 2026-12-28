// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { MenuButton, MenuGroup, MenuItem } from "./menu";
import { Frame, FrameAction, FrameSide, NavItem, NavList } from "./shell";
import { NamedGlyph } from "./tooltip";

const gone = () =>
  waitFor(() => {
    if (screen.queryAllByRole("tooltip").length !== 0) throw new Error("test: a tooltip stays open");
  });

/** Draws `shown` beside a text, and rests the pointer on what `find` gives: React Aria hears a pointer that moved. */
async function rest(shown: ReactNode, find: () => HTMLElement) {
  const user = userEvent.setup();
  render(
    <>
      <p>Elsewhere</p>
      {shown}
    </>,
  );
  await user.hover(screen.getByText("Elsewhere"));
  await user.hover(find());
  return user;
}

test("a glyph that is no control shows its name to the pointer, and leaves with it", async () => {
  const user = await rest(<NamedGlyph icon="public" label="Public" />, () =>
    screen.getByRole("img", { name: "Public" }),
  );

  expect((await screen.findByRole("tooltip", {}, { timeout: 3000 })).textContent).toBe("Public");
  // Its name says it already: the tooltip describes nothing more.
  expect(screen.getByRole("img", { name: "Public" }).hasAttribute("aria-describedby")).toBe(false);

  await user.hover(screen.getByText("Elsewhere"));
  await gone();
});

test("a glyph that is no control takes no stop of the keyboard", async () => {
  const user = userEvent.setup();
  render(
    <>
      <button type="button">Before</button>
      <NamedGlyph icon="public" label="Public" />
      <button type="button">After</button>
    </>,
  );
  await user.tab();
  await user.tab();

  expect(document.activeElement).toBe(screen.getByRole("button", { name: "After" }));
  expect(screen.queryAllByRole("tooltip")).toHaveLength(0);
});

test("a glyph's count follows it, and only its label names it", () => {
  render(<NamedGlyph icon="attach" label="3 images" count={3} />);

  expect(screen.getByRole("img", { name: "3 images" }).textContent).toBe("3");
});

test("a button's tooltip closes as its menu opens", async () => {
  const user = await rest(
    <MenuButton icon="more" label="More">
      <MenuGroup>
        <MenuItem id="copy" icon="link">
          Copy link
        </MenuItem>
      </MenuGroup>
    </MenuButton>,
    () => screen.getByRole("button", { name: "More" }),
  );
  await screen.findByRole("tooltip", {}, { timeout: 3000 });

  await user.click(screen.getByRole("button", { name: "More" }));
  await screen.findByRole("menuitem", { name: "Copy link" });
  await gone();
});

test("a place and the action of the frame name themselves once, and their tooltips describe nothing more", async () => {
  const user = userEvent.setup();
  render(
    <Frame>
      <FrameSide label="Main">
        <FrameAction icon="compose" label="New post" onPress={() => undefined} />
        <FrameAction icon="compose" label="Write here" leads onPress={() => undefined} />
        <NavList>
          <NavItem href="/home" icon="home" label="Home" />
        </NavList>
      </FrameSide>
    </Frame>,
  );

  for (const [role, name] of [
    ["button", "New post"],
    ["button", "Write here"],
    ["link", "Home"],
  ] as const) {
    await user.tab();
    const control = screen.getByRole(role, { name });
    expect(document.activeElement).toBe(control);
    await waitFor(() => {
      expect(screen.getAllByRole("tooltip").map((tip) => tip.textContent)).toEqual([name]);
    });
    const described = (control.getAttribute("aria-describedby") ?? "").split(" ").filter((id) => id !== "");
    expect(described.map((id) => document.getElementById(id)?.textContent)).not.toContain(name);
  }
});
