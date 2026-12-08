// SPDX-License-Identifier: AGPL-3.0-only

// The editor of the navigation's order (#3913, ADR-0110 §11): its rows move by their buttons, the new order goes to
// its owner, the row's new place is read, and the focus stays on the button pressed, or on the other at an end.

import { expect, test } from "bun:test";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState, type ReactNode } from "react";
import { NavOrder, navOrderDivider, type NavOrderPlace } from "./nav-order";
import { SaveState } from "./save-state";

const places: NavOrderPlace[] = [
  { id: "home", icon: "home", label: "Home" },
  { id: "notifications", icon: "notifications", label: "Notifications" },
  { id: "local", icon: "local", label: "Local" },
  { id: "federated", icon: "federated", label: "Federated" },
  { id: "search", icon: "search", label: "Search" },
  { id: "profile", icon: "profile", label: "Profile" },
  { id: "bookmark", icon: "bookmark", label: "Bookmarks" },
];

function Editor({ start, seen }: { start: string[]; seen: string[][] }) {
  const [order, setOrder] = useState(start);
  return (
    <NavOrder
      label="Order of the navigation"
      about="Drag a place, or move it with its arrows."
      places={places}
      order={order}
      onChange={(next) => {
        seen.push(next);
        setOrder(next);
      }}
      save={null}
    />
  );
}

const rowOf = (name: string) => {
  const row = screen
    .getAllByRole("row")
    .find((r) => r.getAttribute("data-nav-order") !== null && r.textContent.includes(name));
  if (row === undefined) throw new Error(`no row of ${name}`);
  return row;
};

test("Move down puts the place after the next row, says where it is now, and keeps the focus on Move down", async () => {
  const seen: string[][] = [];
  const user = userEvent.setup();
  render(<Editor start={["home", "notifications", navOrderDivider, "local"]} seen={seen} />);

  await user.click(within(rowOf("Notifications")).getByRole("button", { name: "Move down" }));

  expect(seen.at(-1)).toEqual(["home", navOrderDivider, "notifications", "local"]);
  expect(
    screen
      .getAllByRole("status")
      .map((s) => s.textContent)
      .join(" "),
  ).toContain("Notifications: 3 of 4, in the menu");
  const moved = within(rowOf("Notifications")).getByRole("button", { name: "Move down" });
  expect(document.activeElement).toBe(moved);
});

test("a row moved to the top gives the focus to Move down, Move up being disabled", async () => {
  const seen: string[][] = [];
  const user = userEvent.setup();
  render(<Editor start={["home", "notifications", navOrderDivider]} seen={seen} />);

  await user.click(within(rowOf("Notifications")).getByRole("button", { name: "Move up" }));

  expect(seen.at(-1)).toEqual(["notifications", "home", navOrderDivider]);
  const row = within(rowOf("Notifications"));
  expect(row.getByRole("button", { name: "Move up" }).hasAttribute("disabled")).toBe(true);
  expect(document.activeElement).toBe(row.getByRole("button", { name: "Move down" }));
});

test("a place before the divider past a phone's five tabs says it is in the menu on a phone", () => {
  render(
    <Editor
      start={["home", "notifications", "local", "federated", "search", "profile", navOrderDivider, "bookmark"]}
      seen={[]}
    />,
  );

  expect(rowOf("Profile").textContent).toContain("In the menu on a phone");
  expect(rowOf("Search").textContent).not.toContain("In the menu on a phone");
  expect(rowOf("Bookmarks").textContent).not.toContain("In the menu on a phone");
});

test("an id of no place is left out of the list", () => {
  render(<Editor start={["home", "gone", navOrderDivider]} seen={[]} />);

  expect(screen.getAllByRole("row")).toHaveLength(2);
});

test("the save state stands in the place of the line about the editor, which comes back once it has nothing to say", () => {
  const about = "Drag a place, or move it with its arrows.";
  const editor = (save: ReactNode) => (
    <NavOrder label="Order" about={about} places={places} order={["home"]} onChange={() => undefined} save={save} />
  );
  const { rerender } = render(editor(<SaveState state="failed" onRetry={() => undefined} />));
  expect(screen.getByText(about).className).toContain("invisible");

  rerender(editor(null));
  expect(screen.getByText(about).className).not.toContain("invisible");
});
