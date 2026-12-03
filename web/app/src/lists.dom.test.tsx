// SPDX-License-Identifier: AGPL-3.0-only

// A list's screen, as the client treats the server's answer, and a list made from an account's Add to list, which
// carries the account from its profile to the index (the question itself is the feature's, timeline/lists.dom.test.tsx). That a member's new post arrives in a list by the stream
// is the E2E tests' (web/e2e/specs/lists.spec.ts).

import { expect, test } from "bun:test";
import { fakeOrigin, type FakeApi } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp } from "./test/app";

/** The accounts the reader's list named `name` holds on the fake, as a read of the server answers. */
async function membersOf(fake: FakeApi, name: string): Promise<string[]> {
  const read = async <T,>(path: string) =>
    (await (await fake.serve(new Request(`${fakeOrigin}/api/v1${path}`))).json()) as T;
  const { items } = await read<{ items: { id: string; name: string }[] }>("/lists");
  const list = items.find((made) => made.name === name);
  if (list === undefined) throw new Error(`test: the fake holds no list named ${name}`);
  return (await read<{ items: { acct: string }[] }>(`/lists/${list.id}/accounts`)).items.map((account) => account.acct);
}

test("from a followed account's profile, More, Add to list, New list opens the index with the new list's name; created, Add puts the account in it (#3667)", async () => {
  // Yuki follows sam.
  const app = await renderApp("/@sam");
  const sent = app.fake.script("POST /lists/{id}/accounts/{account_id}");
  const card = within(await main().findByRole("region", { name: "Sam Rivera" }));
  await card.findByRole("button", { name: "Following" });

  await app.user.click(card.getByRole("button", { name: "More" }));
  await app.user.click(
    within(await screen.findByRole("menu", { name: "More" })).getByRole("menuitem", { name: /^Add to list/ }),
  );
  await app.user.click(
    within(await screen.findByRole("menu", { name: "Add to list" })).getByRole("menuitem", { name: "New list" }),
  );

  const name = await main().findByRole("textbox", { name: "List name" });
  expect(new URL(app.path(), fakeOrigin).pathname).toBe("/lists");
  await app.user.type(name, "Bakers");
  await app.user.click(main().getByRole("button", { name: "Create" }));

  const dialog = await screen.findByRole("alertdialog");
  expect(dialog.textContent).toContain("Sam Rivera");
  expect(dialog.textContent).toContain("Bakers");
  await app.user.click(within(dialog).getByRole("button", { name: "Add" }));

  expect((await sent.served()).url.pathname).toEndWith(`/accounts/${app.fake.accountId("sam")}`);
  await waitFor(() => {
    if (screen.queryAllByRole("alertdialog").length > 0) throw new Error("the question is still open");
  });
  expect(await membersOf(app.fake, "Bakers")).toEqual(["sam"]);
});

test("the address of a list that no longer exists opens the screen of the list, which says so", async () => {
  // An ID of the server's form that no list has.
  await renderApp("/lists/01890a5d-ac96-774b-bcce-b302099a8057");

  expect(await main().findByText("This list no longer exists.")).toBeDefined();
});
