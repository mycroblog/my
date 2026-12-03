// SPDX-License-Identifier: AGPL-3.0-only

// The field of whom a message goes to (#3661): a search field labelled by its visible label, with the people picked as
// chips before it, each a name, a handle kept left to right, and a × named for them. Removing one hands the focus to
// the × of the chip after it, else of the chip before it, else to the field, so that a keyboard never loses its place.
// How the chips wrap and look is a layout test on the stories.

import { expect, test } from "bun:test";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { RecipientChip, RecipientField } from "./recipient-field";

type Person = { name: string; handle: string };

const mika = { name: "Mika", handle: "@mika@my.example" };
const sora = { name: "Sora", handle: "@sora@social.example" };
const ren = { name: "Ren", handle: "@ren@my.example" };

/** The field with `picked` as chips, which × takes out; `readOnly` while a message is sent. */
function Field({ picked, readOnly = false }: { picked: readonly Person[]; readOnly?: boolean }) {
  const [value, setValue] = useState("");
  const [shown, setShown] = useState(picked);
  return (
    <RecipientField
      id="to"
      label="To"
      placeholder="Name or @name@example.com"
      value={value}
      onChange={setValue}
      readOnly={readOnly}
    >
      {shown.map((p) => (
        <RecipientChip
          key={p.handle}
          avatar={null}
          name={p.name}
          handle={p.handle}
          removeLabel={`Remove ${p.name}`}
          isDisabled={readOnly}
          onRemove={() => {
            setShown(shown.filter((x) => x !== p));
          }}
        />
      ))}
    </RecipientField>
  );
}

/** Draws the field with `picked`, and returns the reader's hands. */
function drawn(picked: readonly Person[], readOnly = false) {
  cleanup();
  render(
    <>
      <Field picked={picked} readOnly={readOnly} />
      <button type="button">After</button>
    </>,
  );
  return userEvent.setup();
}

/** What has the focus, as a reader would say it. */
const focused = () => {
  const el = document.activeElement;
  if (el === null || el === document.body) return "nothing";
  return `${el.getAttribute("role") ?? (el instanceof HTMLInputElement ? el.type : el.tagName.toLowerCase())}: ${
    el.getAttribute("aria-label") ?? ""
  }`;
};

const remove = (name: string) => screen.getByRole("button", { name: `Remove ${name}` });

test("the field is a search field named by its visible label, and each chip shows a name, a handle kept left to right, and its ×", () => {
  drawn([mika, sora]);
  const field = screen.getByRole("searchbox", { name: "To" });
  expect(field.getAttribute("placeholder")).toBe("Name or @name@example.com");
  expect(screen.getByText("To")).toBeDefined();

  const handle = screen.getByText("@sora@social.example");
  expect(handle.closest("bdi")?.getAttribute("dir")).toBe("ltr");
  expect(remove("Mika")).toBeDefined();
  expect(remove("Sora")).toBeDefined();
  expect(document.querySelectorAll("[data-recipient-chip]")).toHaveLength(2);
});

test("removing a chip in the middle hands the focus to the × of the chip after it", async () => {
  const user = drawn([mika, sora, ren]);
  await user.click(remove("Sora"));
  expect(screen.queryAllByRole("button", { name: "Remove Sora" })).toHaveLength(0);
  expect(focused()).toBe("button: Remove Ren");
});

test("removing the last chip hands the focus to the × of the chip before it", async () => {
  const user = drawn([mika, sora, ren]);
  await user.click(remove("Ren"));
  expect(focused()).toBe("button: Remove Sora");
});

test("removing the first of two hands the focus to the × of the other", async () => {
  const user = drawn([mika, sora]);
  await user.click(remove("Mika"));
  expect(focused()).toBe("button: Remove Sora");
});

test("removing the only chip hands the focus to the field", async () => {
  const user = drawn([mika]);
  await user.click(remove("Mika"));
  expect(focused()).toBe("search: ");
  expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "To" }));
});

test("removing a chip from the keyboard hands the focus on as a click does", async () => {
  const user = drawn([mika, sora, ren]);
  remove("Sora").focus();
  await user.keyboard("{Enter}");
  expect(focused()).toBe("button: Remove Ren");
});

test("while a message is sent, the field is read-only and no × removes a chip", async () => {
  const user = drawn([mika, sora], true);
  expect(screen.getByRole("searchbox", { name: "To" }).hasAttribute("readonly")).toBe(true);
  await user.click(remove("Mika"));
  expect(remove("Mika")).toBeDefined();
  expect(document.querySelectorAll("[data-recipient-chip]")).toHaveLength(2);
});
