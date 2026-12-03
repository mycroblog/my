// SPDX-License-Identifier: AGPL-3.0-only

// A new direct message as a feature (#3661): the box sends what is written as a direct post that mentions the people
// picked before its text, and hands the post to its owner; the screen opens the conversation the post started. The
// screen in the app (the entry on the list, the search, the chips, the refusals) is web/app's
// conversations-new.dom.test.tsx.

import { expect, test } from "bun:test";
import type { Status } from "@my/app-data";
import { screen, waitFor, within } from "@testing-library/react";
import { NewMessageBox } from "../compose/new-message";
import { fakeData, pasteInto, renderFeature } from "../test/feature";
import { NewConversation } from "./new-conversation";

const FSI = String.fromCodePoint(0x2068);
const PDI = String.fromCodePoint(0x2069);
/** Sam Rivera and Bakery Kobo as a name holds them, each isolated from the words around or not. */
const both = `${FSI}?Sam Rivera${PDI}?\\s+and\\s+${FSI}?Bakery Kobo${PDI}?`;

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

  const form = screen.getByRole("form", { name: "New message" });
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

test("the screen opens the conversation its message started, and goes back when asked", async () => {
  const { data } = fakeData();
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

  for (const [query, name] of [
    ["sam", "Sam Rivera"],
    ["kobo", "Bakery Kobo"],
  ] as const) {
    const field = screen.getByRole("searchbox", { name: "To" });
    await user.clear(field);
    await user.type(field, query);
    const found = await screen.findByRole("group", { name: "People found" });
    await within(found).findAllByRole("link", { name });
    await user.click(within(found).getByRole("button", { name: "Add" }));
    await screen.findByRole("button", { name: `Remove ${name}` });
  }
  const form = screen.getByRole("form", { name: new RegExp(`^Your message to ${both}$`) });
  const box = await within(form).findByRole("textbox", { name: "Message" });
  await user.click(box);
  await pasteInto(user, box, "Picnic on Sunday?");
  await user.click(within(form).getByRole("button", { name: new RegExp(`^Send to ${both}$`) }));

  await waitFor(() => {
    expect(opened).toHaveLength(1);
  });
  const { data: page } = await data.api.GET("/conversations");
  const [started] = page?.items ?? [];
  expect(opened).toEqual([`/conversations/${started?.id ?? "none"}`]);
  expect(started?.last_status.mentions.map((m) => m.acct).toSorted()).toEqual(["kobo@bread.example", "sam"]);

  await user.click(screen.getByRole("button", { name: "Direct messages" }));
  expect(back).toBe(1);
});
