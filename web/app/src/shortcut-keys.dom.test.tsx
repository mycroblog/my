// SPDX-License-Identifier: AGPL-3.0-only

// The keys the reader chooses in the settings (#4363): a chosen key acts at once and in place of the default, a key
// another action has is refused by that action's name, an action whose default was given away says so, and every
// choice can be taken back. The app's keymap itself leaves no action without its key. What each choice does to a
// keymap, whatever it holds, is key-choices.test.ts's of @my/design-system.

import { afterEach, expect, test } from "bun:test";
import { applyChoices } from "@my/design-system";
import { keepShortcutKeys, readShortcutKeys } from "@my/platform";
import { act, screen, waitFor, within } from "@testing-library/react";
import { keymap } from "./keymap";
import { main, renderApp } from "./test/app";
import { feedOf } from "./test/posts";

afterEach(() => {
  keepShortcutKeys(null);
});

const at = "/settings/shortcuts";

/** The row of the shortcut `name`. */
const row = async (name: string) => {
  const item = (await main().findByRole("group", { name })).closest("li");
  if (item === null) throw new Error(`${name} is in no row`);
  return within(item);
};

/** Opens the dialog of the shortcut `name` and types `keys` in its field in place of what it holds. */
async function type({ user }: Awaited<ReturnType<typeof renderApp>>, name: string, keys: string) {
  await user.click((await row(name)).getByRole("button", { name: "Change" }));
  const dialog = within(await screen.findByRole("alertdialog"));
  const field = dialog.getByRole("textbox", { name: "Key" });
  await user.clear(field);
  if (keys !== "") await user.type(field, keys);
  return dialog;
}

const closed = async () =>
  waitFor(() => {
    expect(screen.queryByRole("alertdialog")).toBeNull();
  });

test("the app's keymap gives every action its keys", () => {
  const { states } = applyChoices(keymap, {});
  expect([...states].filter(([, state]) => state.lost !== undefined)).toEqual([]);
});

test("a chosen key acts in place of the default, and the default again once reset", async () => {
  const app = await renderApp(at);
  await type(app, "Local", "zz{Enter}");
  await closed();
  expect(readShortcutKeys()).toBe('{"go.local":"z z"}');

  await app.navigate("/home");
  await feedOf("Home timeline");
  await app.user.keyboard("gl");
  expect(app.path()).toBe("/home");
  await app.user.keyboard("zz");
  await waitFor(() => {
    expect(app.path()).toBe("/local");
  });

  await app.navigate(at);
  await app.user.click((await row("Local")).getByRole("button", { name: "Change" }));
  await app.user.click(within(await screen.findByRole("alertdialog")).getByRole("button", { name: "Reset" }));
  await closed();
  expect(readShortcutKeys()).toBeNull();
  await app.user.keyboard("gl");
  await waitFor(() => {
    expect(app.path()).toBe("/local");
  });
});

test("a key in use is refused by the name of its action, and what no key types is too", async () => {
  const app = await renderApp(at);
  const dialog = await type(app, "Reply", "b");
  await app.user.click(dialog.getByRole("button", { name: "Save" }));
  const field = dialog.getByRole("textbox", { name: "Key" });
  expect(field.getAttribute("aria-invalid")).toBe("true");
  expect(
    dialog.getByText("“b” clashes with the key for “Boost”. Choose another key, or change that one."),
  ).not.toBeNull();

  await app.user.clear(field);
  await app.user.type(field, "zz{Enter}");
  expect(dialog.getByText("Use one character.")).not.toBeNull();
  expect(readShortcutKeys()).toBeNull();
});

test("an empty field leaves the action without a key, which another may then take", async () => {
  const app = await renderApp(at);
  await type(app, "Boost", "{Enter}");
  await closed();
  expect((await row("Boost")).getByText("No key")).not.toBeNull();
  await type(app, "Reply", "b{Enter}");
  await closed();
  expect(readShortcutKeys()).toBe('{"post.boost":null,"post.reply":"b"}');
});

test("an action whose default was given away says to which, as after an update that brings it", async () => {
  // As kept by a reader who chose b before Boost had it.
  keepShortcutKeys('{"post.reply":"b","gone.action":"r"}');
  await renderApp(at);
  expect((await row("Boost")).getByText("“b” clashes with the key for “Reply”.")).not.toBeNull();
});

test("every key is reset at once, after a question", async () => {
  keepShortcutKeys('{"post.reply":"b"}');
  const app = await renderApp(at);
  await app.user.click(await main().findByRole("button", { name: "Reset all keys to the defaults" }));
  await app.user.click(within(await screen.findByRole("alertdialog")).getByRole("button", { name: "Reset" }));
  await closed();
  expect(readShortcutKeys()).toBeNull();
});

test("what the device kept and cannot be read leaves the defaults", async () => {
  keepShortcutKeys('{"go.local":');
  const app = await renderApp("/home");
  await feedOf("Home timeline");
  await app.user.keyboard("gl");
  await waitFor(() => {
    expect(app.path()).toBe("/local");
  });
});

test("a choice made in another tab acts in this one", async () => {
  const app = await renderApp("/home");
  await feedOf("Home timeline");
  act(() => {
    localStorage.setItem("my:shortcut-keys", '{"go.local":"z"}');
    window.dispatchEvent(new StorageEvent("storage", { key: "my:shortcut-keys", storageArea: localStorage }));
  });
  await app.user.keyboard("z");
  await waitFor(() => {
    expect(app.path()).toBe("/local");
  });
});
