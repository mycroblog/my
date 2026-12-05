// SPDX-License-Identifier: AGPL-3.0-only

// A new direct message as a feature (#3661, #3688): the box sends what is written as a direct post that mentions the
// people picked before its text, and hands the post to its owner; the screen adds a person found by a press anywhere on
// their row, or Enter or Space on it, then empties the To field and keeps the focus there, and opens the conversation
// the post started. The screen in the app (the entry on the list, the search, the chips, the refusals) is web/app's
// conversations-new.dom.test.tsx.

import { expect, test } from "bun:test";
import type { Status } from "@my/app-data";
import { act, screen, waitFor, within } from "@testing-library/react";
import { NewMessageBox } from "../compose/new-message";
import { fakeData, pasteInto, renderFeature } from "../test/feature";
import { NewConversation } from "./new-conversation";

const FSI = String.fromCodePoint(0x2068);
const PDI = String.fromCodePoint(0x2069);
/** Sam Rivera and Bakery Kobo as a name holds them, each isolated from the words around or not. */
const both = `${FSI}?Sam Rivera${PDI}?\\s+and\\s+${FSI}?Bakery Kobo${PDI}?`;
const escaped = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
/** A name or a handle as a sentence holds it, isolated from the words around it or not. */
const isolated = (text: string) => `${FSI}?${escaped(text)}${PDI}?`;
/** The name of the row that adds `name`, whose handle is `handle`. */
const addRow = (name: string, handle: string) => new RegExp(`^Add ${isolated(name)}, ${isolated(handle)}$`);

const sam = { query: "sam", name: "Sam Rivera", handle: "@sam@demo.test" };
const kobo = { query: "kobo", name: "Bakery Kobo", handle: "@kobo@bread.example" };

/** The field of whom the message goes to. */
const toField = () => screen.getByRole("searchbox", { name: "To" });
/** The people a search found, while they are shown. */
const foundNow = () => screen.queryAllByRole("group", { name: "People found" });
/** Whether a control cannot be pressed now, as a native or a React Aria control says it. */
const disabled = (control: HTMLElement) =>
  control.hasAttribute("disabled") || control.getAttribute("aria-disabled") === "true";

/** The screen of a new message on a fake server, and what it opened. */
function renderScreen() {
  const { fake, data } = fakeData();
  const opened: string[] = [];
  let back = 0;
  const user = renderFeature(
    data,
    <main>
      <NewConversation
        onBack={() => {
          back += 1;
        }}
        onOpen={(path) => {
          opened.push(path);
        }}
        compose={(to) => <NewMessageBox {...to} />}
      />
    </main>,
  );
  return { fake, data, user, opened, backs: () => back };
}

type Screen = ReturnType<typeof renderScreen>;

/** Types `query` in the To field in place of what it held, and waits for the row that adds `person`. */
async function find(on: Screen, person: typeof sam): Promise<HTMLElement> {
  const field = toField();
  await on.user.clear(field);
  await on.user.type(field, person.query);
  const found = await screen.findByRole("group", { name: "People found" });
  return within(found).findByRole("button", { name: addRow(person.name, person.handle) });
}

/** Says that `person` was added as a chip, that the To field is empty and focused, and that the found are gone. */
async function added(person: typeof sam) {
  expect(await screen.findByRole("button", { name: `Remove ${person.name}` })).toBeDefined();
  await waitFor(() => {
    expect(foundNow()).toHaveLength(0);
  });
  const field = toField();
  expect((field as HTMLInputElement).value).toBe("");
  expect(document.activeElement).toBe(field);
}

test("the box sends a direct post that mentions the people picked before its text, and hands the post on", async () => {
  const { fake, data } = fakeData();
  const posted = fake.script("POST /statuses");
  const sent: Status[] = [];
  const user = renderFeature(
    data,
    <NewMessageBox
      people={["sam", "kobo@bread.example"]}
      names={`${FSI}Sam Rivera${PDI} and ${FSI}Bakery Kobo${PDI}`}
      onPosted={(status) => {
        sent.push(status);
      }}
    />,
  );

  const form = screen.getByRole("form", { name: new RegExp(`^Your message to ${both}$`) });
  const box = await within(form).findByRole("textbox", { name: "Message" });
  await user.click(box);
  await pasteInto(user, box, "Bring the tripod.");
  await user.click(within(form).getByRole("button", { name: new RegExp(`^Send to ${both}$`) }));

  const { body } = await posted.arrived();
  expect(body.visibility).toBe("direct");
  expect(body.text).toBe("@sam @kobo@bread.example Bring the tripod.");
  await waitFor(() => {
    expect(sent).toHaveLength(1);
  });
  expect(sent[0]?.visibility).toBe("direct");
  expect(sent[0]?.mentions.map((m) => m.acct).toSorted()).toEqual(["kobo@bread.example", "sam"]);
});

test("the box with nobody picked offers Send to no one, and no audience", async () => {
  const { fake, data } = fakeData();
  const posted = fake.script("POST /statuses");
  const user = renderFeature(data, <NewMessageBox people={[]} names="" onPosted={() => undefined} />);

  const form = screen.getByRole("form", { name: "Send a direct message" });
  const box = await within(form).findByRole("textbox", { name: "Message" });
  await user.click(box);
  await pasteInto(user, box, "Hello?");
  const send = within(form).getByRole("button", { name: "Send" });
  expect(send.hasAttribute("disabled") || send.getAttribute("aria-disabled") === "true").toBe(true);
  await user.click(send);
  expect(posted.seen).toHaveLength(0);
  expect(within(form).getByText("Direct")).toBeDefined();
  expect(
    within(form)
      .getAllByRole("button")
      .map((b) => b.getAttribute("aria-label") ?? b.textContent),
  ).toEqual(["Add images", "Add emoji", "Send"]);
  for (const role of ["radio", "combobox", "menu", "listbox"])
    expect(within(form).queryAllByRole(role)).toHaveLength(0);
});

test("a row found is one button that says whom it adds, with no link to the profile and no Add button", async () => {
  const on = renderScreen();
  for (const person of [sam, kobo]) {
    const row = await find(on, person);
    const [found] = foundNow();
    if (found === undefined) throw new Error("test: the people found are not shown");
    expect(within(found).queryAllByRole("link")).toHaveLength(0);
    expect(within(found).queryAllByRole("button", { name: "Add" })).toHaveLength(0);
    expect(within(row).getByText(new RegExp(`^${isolated(person.name)}$`))).toBeDefined();
    expect(within(row).queryAllByRole("button")).toHaveLength(0);
  }
});

test("a press on the name of a row found adds the person, empties the To field, keeps its focus and closes the found", async () => {
  const on = renderScreen();
  const row = await find(on, kobo);
  await on.user.click(within(row).getByText(new RegExp(`^${isolated(kobo.name)}$`)));
  await added(kobo);

  const again = await find(on, sam);
  // The row shows the handle whole, its server too where the label leaves this server's out.
  await on.user.click(within(again).getByText(new RegExp(`^${FSI}?${escaped(sam.handle)}(@[^\\s${PDI}]+)?${PDI}?$`)));
  await added(sam);
  const inOrder = `${isolated(kobo.name)}\\s+and\\s+${isolated(sam.name)}`;
  expect(screen.getByRole("form", { name: new RegExp(`^Your message to ${inOrder}$`) })).toBeDefined();
});

test("Enter or Space on a row found adds the person, and the focus goes back to the empty To field", async () => {
  const on = renderScreen();
  for (const [person, key] of [
    [sam, "{Enter}"],
    [kobo, " "],
  ] as const) {
    const row = await find(on, person);
    act(() => {
      row.focus();
    });
    expect(document.activeElement).toBe(row);
    await on.user.keyboard(key);
    await added(person);
  }
});

test("a person picked reads Added when found again, and cannot be added twice", async () => {
  const on = renderScreen();
  await on.user.click(await find(on, sam));
  await added(sam);

  await on.user.type(toField(), sam.query);
  const found = await screen.findByRole("group", { name: "People found" });
  expect(within(found).queryAllByRole("button", { name: addRow(sam.name, sam.handle) })).toHaveLength(0);
  const row = await within(found).findByRole("button", {
    name: (name) => name.includes(sam.name) && /Added$/.test(name),
  });
  expect(disabled(row)).toBe(true);
  await on.user.click(row);
  expect(screen.getAllByRole("button", { name: `Remove ${sam.name}` })).toHaveLength(1);
  expect(screen.getByRole("form", { name: new RegExp(`^Your message to ${isolated(sam.name)}$`) })).toBeDefined();
});

test("the screen opens the conversation its message started, and goes back when asked", async () => {
  const on = renderScreen();
  for (const person of [sam, kobo]) {
    await on.user.click(await find(on, person));
    await added(person);
  }
  const form = screen.getByRole("form", { name: new RegExp(`^Your message to ${both}$`) });
  const box = await within(form).findByRole("textbox", { name: "Message" });
  await on.user.click(box);
  await pasteInto(on.user, box, "Picnic on Sunday?");
  await on.user.click(within(form).getByRole("button", { name: new RegExp(`^Send to ${both}$`) }));

  await waitFor(() => {
    expect(on.opened).toHaveLength(1);
  });
  const { data: page } = await on.data.api.GET("/conversations");
  const [started] = page?.items ?? [];
  expect(on.opened).toEqual([`/conversations/${started?.id ?? "none"}`]);
  expect(started?.last_status.mentions.map((m) => m.acct).toSorted()).toEqual(["kobo@bread.example", "sam"]);

  await on.user.click(screen.getByRole("button", { name: "Direct messages" }));
  expect(on.backs()).toBe(1);
});
