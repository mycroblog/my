// SPDX-License-Identifier: AGPL-3.0-only

// A direct message started from the Direct messages screen (FR-212, #3661): New message heads the list, also over an
// empty one, and opens a screen of its own under a back button to the list. The reader picks people by search in its To
// field, one of this server and one of another, sees them as chips and can remove one; the message goes to them as a
// direct post that mentions them before its text, and the new conversation opens. Nothing there chooses an audience,
// Send cannot be pressed with nobody picked, and a refusal keeps what was written. The reader is Yuki; Sam is of this
// server, Bakery Kobo (kobo@bread.example) of another, and Kiri (kiri@far.example) of one this server has not met.

import { expect, test } from "bun:test";
import { scenario } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { heldBy, paste } from "./test/composer";

const FSI = String.fromCodePoint(0x2068);
const PDI = String.fromCodePoint(0x2069);
const escaped = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
/** A name as a sentence holds it, isolated from the words around it or not. */
const isolated = (name: string) => `${FSI}?${escaped(name)}${PDI}?`;
/** A text without the marks that isolate the names in it. */
const plain = (text: string) => text.replaceAll(FSI, "").replaceAll(PDI, "");

const sam = "Sam Rivera";
const kobo = "Bakery Kobo";
const both = `${isolated(sam)}\\s+and\\s+${isolated(kobo)}`;

/** The entry of the list that opens the new message: its name, then the line under it. */
const entry = () => main().findByRole("link", { name: /^New message\s*Only the people you pick can see it\.$/ });
/** The field of whom the message goes to. */
const toField = () => main().getByRole("searchbox", { name: "To" });
/** The people a search found. */
const found = () => main().findByRole("group", { name: "People found" });
/** The form of the message: named New message while nobody is picked, then for the people picked. */
const form = (name: string | RegExp = "New message") => main().getByRole("form", { name });
/** The button that sends the message. */
const send = (name: string | RegExp = "Send") => main().getByRole("button", { name });
/** Whether a control cannot be pressed now, as a native or a React Aria control says it. */
const disabled = (control: HTMLElement) =>
  control.hasAttribute("disabled") || control.getAttribute("aria-disabled") === "true";
/** What the polite live regions of the screen say now, each as its words, without the empty ones. */
const said = () =>
  main()
    .queryAllByRole("status")
    .map((region) => plain(words(region)))
    .filter((text) => text !== "");

/** Opens the new message's screen from the list, as a reader does. */
async function fromTheList(): Promise<TestApp> {
  const app = await renderApp("/conversations");
  await app.user.click(await entry());
  await app.arrived("/conversations/new");
  return app;
}

/** Types `query` in the To field in place of what it held. */
async function search(app: TestApp, query: string): Promise<void> {
  const box = toField();
  await app.user.clear(box);
  await app.user.type(box, query);
}

/** Finds `name` by typing `query` and adds them with the one Add the search offers. */
async function pick(app: TestApp, query: string, name: string): Promise<void> {
  await search(app, query);
  const people = await found();
  await within(people).findAllByRole("link", { name });
  const [add, ...more] = within(people).getAllByRole("button", { name: "Add" });
  if (add === undefined || more.length > 0) throw new Error(`test: "${query}" did not find ${name} alone`);
  await app.user.click(add);
  await main().findByRole("button", { name: `Remove ${name}` });
}

/** The text box of the message, once the editor has come. */
const box = (name: string | RegExp) => within(form(name)).findByRole("textbox", { name: "Message" });

/** Says that nothing on the screen chooses who sees the message, and that it says Direct. */
function offersNoAudience(formName: string | RegExp) {
  const message = form(formName);
  expect(within(message).getByText("Direct")).toBeDefined();
  const [images, emoji, send, ...more] = within(message)
    .getAllByRole("button")
    .map((b) => b.getAttribute("aria-label") ?? words(b));
  expect([images, emoji, more]).toEqual(["Add images", "Add emoji", []]);
  expect(send).toMatch(/^Send/);
  for (const role of ["radio", "radiogroup", "combobox", "listbox", "menu", "menuitemradio", "switch", "checkbox"])
    expect(main().queryAllByRole(role)).toHaveLength(0);
  expect(main().queryAllByRole("button", { name: /public|followers|visib|audience|who can see/i })).toHaveLength(0);
  expect(
    main()
      .queryAllByRole("button")
      .filter((b) => b.hasAttribute("aria-haspopup")),
  ).toHaveLength(0);
}

// ---- The entry on the list ------------------------------------------------------------------------------------------

test("New message heads the list of direct messages and opens the screen of a new message", async () => {
  const app = await renderApp("/conversations");
  const link = await entry();
  expect(link.getAttribute("href")).toBe("/conversations/new");
  const list = await main().findByRole("feed", { name: "Direct messages" });
  expect(link.compareDocumentPosition(list) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);

  await app.user.click(link);
  await app.arrived("/conversations/new");
  expect(main().getByRole("heading", { level: 1, name: "New message" })).toBeDefined();
  expect(main().getByRole("button", { name: "Direct messages" })).toBeDefined();
  expect(toField()).toBeDefined();
});

test("New message stands over the line of a list with no direct message", async () => {
  await renderApp("/conversations", { seed: { people: scenario.people, posts: [] } });
  const none = await main().findByText(/^No direct messages yet\./);
  const link = await entry();
  expect(link.compareDocumentPosition(none) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(0);
});

// ---- Back -----------------------------------------------------------------------------------------------------------

test("the back button goes back to the list it came from", async () => {
  const app = await fromTheList();
  await app.user.click(main().getByRole("button", { name: "Direct messages" }));
  await app.arrived("/conversations");
  expect(main().getByRole("heading", { level: 1, name: "Direct messages" })).toBeDefined();
});

test("opened by its address, the back button goes to the list", async () => {
  const app = await renderApp("/conversations/new");
  await app.user.click(main().getByRole("button", { name: "Direct messages" }));
  await app.arrived("/conversations");
  expect(main().getByRole("heading", { level: 1, name: "Direct messages" })).toBeDefined();
});

test("a visitor is asked to sign in", async () => {
  await renderApp("/conversations/new", { visitor: true });
  expect(await main().findByText("Sign in to see this screen.")).toBeDefined();
  expect(main().queryAllByRole("searchbox")).toHaveLength(0);
});

// ---- Nobody picked --------------------------------------------------------------------------------------------------

test("with nobody picked, Send cannot be pressed, even with a message written, and nothing chooses an audience", async () => {
  const app = await fromTheList();
  const posted = app.fake.script("POST /statuses");

  expect(main().getByRole("heading", { level: 1, name: "New message" })).toBeDefined();
  const text = await box("New message");
  await paste(app, text, "Are you both coming on Saturday?");
  const button = send("Send");
  expect(disabled(button)).toBe(true);
  await app.user.click(button);
  offersNoAudience("New message");
  expect(posted.seen).toHaveLength(0);
});

// ---- Picking --------------------------------------------------------------------------------------------------------

test("a person found is added as a chip, said politely, and the search says Added for them", async () => {
  const app = await fromTheList();
  await search(app, "kobo");
  const people = await found();
  expect(await within(people).findAllByRole("link", { name: kobo })).not.toHaveLength(0);
  await app.user.click(within(people).getByRole("button", { name: "Add" }));

  expect(await main().findByRole("button", { name: `Remove ${kobo}` })).toBeDefined();
  await waitFor(() => {
    expect(said()).toContain(`Added ${kobo}.`);
  });
  const still = main().queryAllByRole("group", { name: "People found" })[0];
  if (still !== undefined) {
    expect(within(still).queryAllByRole("button", { name: "Add" })).toHaveLength(0);
    expect(within(still).getByText("Added")).toBeDefined();
  }
});

test("with a person of this server and one of another picked, the form and Send name them and nothing chooses an audience", async () => {
  const app = await fromTheList();
  await pick(app, "sam", sam);
  await pick(app, "kobo", kobo);

  const name = new RegExp(`^Your message to ${both}$`);
  expect(form(name)).toBeDefined();
  const button = send(new RegExp(`^Send to ${both}$`));
  expect(disabled(button)).toBe(false);
  offersNoAudience(name);
});

test("removing the one person picked says so, puts the focus back in the field, and Send cannot be pressed again", async () => {
  const app = await fromTheList();
  await pick(app, "sam", sam);
  await app.user.click(main().getByRole("button", { name: `Remove ${sam}` }));

  await waitFor(() => {
    expect(said()).toContain(`Removed ${sam}.`);
  });
  expect(main().queryAllByRole("button", { name: `Remove ${sam}` })).toHaveLength(0);
  expect(app.focused()).toBe(toField());
  expect(form("New message")).toBeDefined();
  expect(disabled(send("Send"))).toBe(true);
});

// ---- Searching ------------------------------------------------------------------------------------------------------

test("a whole handle finds a person of another server this server has not met yet", async () => {
  const app = await fromTheList();
  await search(app, "@kiri@far.example");
  const people = await found();
  expect(await within(people).findAllByRole("link", { name: "Kiri 霧" })).not.toHaveLength(0);
  expect(within(people).getAllByRole("button", { name: "Add" })).toHaveLength(1);
});

test("a search that finds nobody says so, with what was typed", async () => {
  const app = await fromTheList();
  await search(app, "zzqx");
  expect(
    await main().findByText(
      new RegExp(
        `^No one matches “${isolated("zzqx")}”\\. Check the name, or write the whole handle, such as @name@example\\.com\\.$`,
      ),
    ),
  ).toBeDefined();
});

test("a search on its way says so, and one that failed says to try again", async () => {
  const app = await fromTheList();
  const held = app.fake.script("GET /accounts/search", { hold: "request" });
  await search(app, "s");
  await held.arrived();
  expect(await main().findByText("Searching…")).toBeDefined();
  held.end();

  app.fake.script("GET /accounts/search", { fail: 500 });
  await search(app, "kobo");
  expect(await main().findByText("The search did not finish. Try again.")).toBeDefined();
});

test("an account found without a confirmed handle cannot be added", async () => {
  const app = await fromTheList();
  const answered = app.fake.script("GET /accounts/search", {
    change: (list) => ({
      items: list.items.map((account) =>
        account.acct === "kobo@bread.example" ? { ...account, username: "" } : account,
      ),
    }),
  });
  await search(app, "kobo");
  // Listed without Add, or left out: either way the answer for the whole word has come, and offers nothing to add.
  await waitFor(() => {
    if (!answered.seen.some((r) => r.url.searchParams.get("q") === "kobo"))
      throw new Error("test: the search for the whole word was not sent yet");
    const listed = main()
      .queryAllByRole("group", { name: "People found" })
      .some((group) => within(group).queryAllByRole("link", { name: kobo }).length > 0);
    const none = main().queryAllByText(/^No one matches “.?kobo.?”/).length > 0;
    if (!listed && !none) throw new Error("test: the search has not answered yet");
  });
  expect(main().queryAllByRole("button", { name: "Add" })).toHaveLength(0);
});

// ---- Sending --------------------------------------------------------------------------------------------------------

test("the message goes to the people picked as a direct post that mentions them first, and their new conversation opens", async () => {
  const app = await fromTheList();
  const posted = app.fake.script("POST /statuses");
  await pick(app, "sam", sam);
  await pick(app, "kobo", kobo);
  const name = new RegExp(`^Your message to ${both}$`);
  await paste(app, await box(name), "Bring the tripod.");
  await app.user.click(send(new RegExp(`^Send to ${both}$`)));

  const { body } = await posted.arrived();
  expect(body.visibility).toBe("direct");
  expect(body.text).toBe("@sam @kobo@bread.example Bring the tripod.");
  expect(body.in_reply_to_id).toBeUndefined();
  await posted.served();

  const { data: page } = await app.data.api.GET("/conversations");
  const [started] = page?.items ?? [];
  if (started === undefined) throw new Error("test: the server lists no conversation");
  expect(started.last_status.visibility).toBe("direct");
  expect(started.last_status.mentions.map((m) => m.acct).toSorted()).toEqual(["kobo@bread.example", "sam"]);
  await app.arrived(`/conversations/${started.id}`);
  expect(main().getByRole("heading", { level: 1, name: "Messages" })).toBeDefined();
});

test("a message whose conversation the server does not list leads to the list", async () => {
  const app = await fromTheList();
  await pick(app, "sam", sam);
  await paste(app, await box(new RegExp(`^Your message to ${isolated(sam)}$`)), "See you.");
  app.fake.script("GET /conversations", { change: (list) => ({ ...list, items: [] }) });
  await app.user.click(send(new RegExp(`^Send to ${isolated(sam)}$`)));
  await app.arrived("/conversations");
});

test("while it is sent, Send is busy, the To field is read-only, and neither × nor Add can be pressed", async () => {
  const app = await fromTheList();
  await pick(app, "sam", sam);
  await paste(app, await box(new RegExp(`^Your message to ${isolated(sam)}$`)), "On my way.");
  await search(app, "kobo");
  await within(await found()).findAllByRole("link", { name: kobo });
  const posted = app.fake.script("POST /statuses", { hold: "request" });
  const button = send(new RegExp(`^Send to ${isolated(sam)}$`));
  await app.user.click(button);
  await posted.arrived();

  await waitFor(() => {
    expect(button.getAttribute("aria-busy")).toBe("true");
  });
  expect(toField().hasAttribute("readonly")).toBe(true);
  expect(disabled(main().getByRole("button", { name: `Remove ${sam}` }))).toBe(true);
  const adds = within(await found()).getAllByRole("button", { name: "Add" });
  expect(adds.map(disabled)).toEqual([true]);
  posted.release();
});

test("a send the server refused says its reason and keeps the message and the people", async () => {
  const app = await fromTheList();
  await pick(app, "sam", sam);
  await pick(app, "kobo", kobo);
  const name = new RegExp(`^Your message to ${both}$`);
  const text = await box(name);
  await paste(app, text, "Bring the tripod.");
  const reason = "A moderation action keeps your account from posting for now.";
  app.fake.script("POST /statuses", { fail: { type: "about:blank", title: reason, status: 403 } });
  await app.user.click(send(new RegExp(`^Send to ${both}$`)));

  const alert = await within(form(name)).findByRole("alert");
  expect(words(alert)).toContain(reason);
  expect(app.path()).toBe("/conversations/new");
  expect(heldBy(await box(name))).toBe("Bring the tripod.");
  expect(main().getByRole("button", { name: `Remove ${sam}` })).toBeDefined();
  expect(main().getByRole("button", { name: `Remove ${kobo}` })).toBeDefined();
});

test("a send that got no answer says to try again, and keeps the message", async () => {
  const app = await fromTheList();
  await pick(app, "sam", sam);
  const name = new RegExp(`^Your message to ${isolated(sam)}$`);
  await paste(app, await box(name), "Still on?");
  app.fake.script("POST /statuses", { fail: "network" });
  await app.user.click(send(new RegExp(`^Send to ${isolated(sam)}$`)));

  const alert = await within(form(name)).findByRole("alert");
  expect(words(alert)).toContain("Posting did not finish. Try again.");
  expect(heldBy(await box(name))).toBe("Still on?");
  expect(screen.queryAllByRole("button", { name: `Remove ${sam}` })).toHaveLength(1);
});
