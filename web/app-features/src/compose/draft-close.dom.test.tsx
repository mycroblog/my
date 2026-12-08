// SPDX-License-Identifier: AGPL-3.0-only

// Leaving a composer that holds a draft of the server's (#3933): Close or Escape of a changed draft saves the change
// over the draft (PUT with its ETag) and lets the composer go at once, then says what became of the change in a notice
// at the foot of the page: saved, with Open the draft; not saved for want of an answer, with Try again and the change
// kept on this page; not saved for a newer draft saved elsewhere, with Open the newer one. A draft gone from the server
// is saved as a new one. An unchanged draft, a reply whose mentions were filled in as it opened among them, sends
// nothing and says nothing; the backdrop saves without a word. "Drafts and scheduled posts" opened from the composer's
// head closes back to the composer, and with no post to go back to closes the layer.
//
// The language a draft starts from (#3931): one without a language of its own starts from the reader's post language,
// as a new post does; the language menu marks the default and links to where it is changed.
//
// The words come from the catalog, which the copy may change.

import { expect, test } from "bun:test";
import type { ServerDraft } from "@my/app-data";
import { fakeOrigin, scenario, type FakeOptions } from "@my/e2e/fake";
import type { BoundFunctions, queries } from "@testing-library/dom";
import { screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { stringsIn } from "../locale";
import { fakeData, pasteInto, renderFeature, type FakeData } from "../test/feature";
import { ComposeLayer } from "./layer";
import type { Opening } from "./model";

const { t } = stringsIn("en");

/** yuki's draft without a schedule, of the scenario. */
const river = {
  key: "yuki-draft-river",
  text: "Walked along the river this morning. The first frost turned every leaf on the path silver.",
};
/** yuki's reply whose scheduled post failed, the post it replies to gone: the draft of the issue. */
const ferry = { key: "yuki-draft-ferry", text: "Booked two seats. See you at the pier!" };

const added = " Then coffee by the bridge.";

/** What the fake holds of the draft of `id`, asked past the app as another device does. */
async function held(on: FakeData, id: string) {
  const answer = await on.fake.serve(new Request(`${fakeOrigin}/api/v1/drafts/${id}`));
  const draft = answer.ok ? ((await answer.json()) as ServerDraft) : undefined;
  return { status: answer.status, draft, etag: answer.headers.get("ETag") ?? "" };
}

/**
 * The layer as a screen holds it: what it opens is the screen's to keep, and closed it opens nothing, while the layer
 * stays to say what became of what it left. Each close is pushed to `closed`; the screen's own New post opens the
 * composer of a new post, as the rail's does.
 */
function Screen({ first, closed }: { first: Opening; closed: string[] }) {
  const [target, setTarget] = useState<Opening | undefined>(first);
  return (
    <>
      <button
        type="button"
        onClick={() => {
          setTarget({ kind: "new" });
        }}
      >
        New post
      </button>
      <ComposeLayer
        target={target}
        onOpen={setTarget}
        onClose={() => {
          closed.push("closed");
          setTarget(undefined);
        }}
      />
    </>
  );
}

/** The composer named `name` once its text holds `text` and its tools have come. */
const composerHolding = (name: string, text: string) =>
  waitFor(() => {
    const dialog = screen.getByRole("dialog", { name });
    const box = within(dialog).getByRole("textbox", { name: t("compose.text.label") });
    if (!box.textContent.includes(text)) throw new Error(`test: the composer ${name} holds "${box.textContent}"`);
    within(dialog).getByRole("button", { name: t("compose.attach") });
    return dialog;
  });

type Opened = FakeData & {
  user: ReturnType<typeof renderFeature>;
  dialog: HTMLElement;
  part: BoundFunctions<typeof queries>;
  closed: string[];
  id: string;
};

/**
 * The composer of the draft `key`, opened by the layer's `onOpen({ kind: "draft", id })` on a fake of `options`, once
 * it holds `text` under the title `name`.
 */
async function openDraft(
  key: string,
  text: string,
  { options = {}, name = t("compose.title.new") }: { options?: FakeOptions; name?: string } = {},
): Promise<Opened> {
  const on = await withPreferences(options);
  const closed: string[] = [];
  const id = on.fake.idOf(key);
  const user = renderFeature(on.data, <Screen first={{ kind: "draft", id }} closed={closed} />);
  const dialog = await composerHolding(name, text);
  return { ...on, user, dialog, part: within(dialog), closed, id };
}

/** The composer of the draft `key` opened from the drafts' list of a new post's composer, as the reader does. */
async function openFromList(key: string, text: string, name: string): Promise<Opened> {
  const on = fakeData();
  const closed: string[] = [];
  const user = renderFeature(on.data, <Screen first={{ kind: "new" }} closed={closed} />);
  const fresh = await composerHolding(t("compose.title.new"), "");
  const list = await openList(user, fresh);
  const row = await waitFor(() => {
    const [found] = within(within(list).getByRole("list", { name: t("compose.drafts.list.drafts") }))
      .getAllByRole("listitem")
      .filter((item) => item.textContent.includes(text));
    if (found === undefined) throw new Error(`test: no draft holds "${text}"`);
    return found;
  });
  const [open] = within(row)
    .getAllByRole("button")
    .filter((button) => button.textContent.includes(text));
  if (open === undefined) throw new Error("test: the row opens nothing");
  await user.click(open);
  const dialog = await composerHolding(name, text);
  return { ...on, user, dialog, part: within(dialog), closed, id: on.fake.idOf(key) };
}

/** Opens "Drafts and scheduled posts" from the head of the composer `dialog`, and returns the list's dialog. */
async function openList(user: Opened["user"], dialog: HTMLElement) {
  await user.click(within(dialog).getByRole("button", { name: t("compose.later") }));
  await user.click(
    await within(await screen.findByRole("menu", { name: t("compose.later") })).findByRole("menuitem", {
      name: t("compose.drafts.open"),
    }),
  );
  const list = await screen.findByRole("dialog", { name: t("compose.drafts") });
  await within(list).findByRole("list", { name: t("compose.drafts.list.drafts") });
  return list;
}

/** Writes `more` at the end of the composer's text. */
async function append(c: Opened, more: string) {
  const box = c.part.getByRole("textbox", { name: t("compose.text.label") });
  // A click leaves the caret at the end of the text.
  await c.user.click(box);
  await pasteInto(c.user, box, more);
}

const leaves = {
  Close: (c: Opened) => c.user.click(c.part.getByRole("button", { name: t("compose.close") })),
  Escape: (c: Opened) => c.user.keyboard("{Escape}"),
} as const;

/**
 * Lets go of what the page keeps for a new post, for the tests after this one in the process: New post, its text
 * emptied, Close.
 */
async function letGo(c: Opened) {
  await c.user.click(screen.getByRole("button", { name: "New post" }));
  const fresh = await composerHolding(t("compose.title.new"), "");
  const box = within(fresh).getByRole("textbox", { name: t("compose.text.label") });
  await c.user.click(box);
  await c.user.keyboard("{Control>}a{/Control}{Delete}");
  await waitFor(() => {
    expect(box.textContent).toBe("");
  });
  await c.user.click(within(fresh).getByRole("button", { name: t("compose.close") }));
  await waitFor(() => {
    expect(screen.queryAllByRole("dialog")).toHaveLength(0);
  });
}

/** Waits until the layer told its screen it closed, and no composer stands. */
const composerGone = (c: Opened) =>
  waitFor(() => {
    if (c.closed.length === 0) throw new Error("test: the layer did not tell its screen it closed");
    if (screen.queryAllByRole("dialog").length > 0) throw new Error("test: a composer is still open");
  });

/** The statuses and alerts of the page that say `words`. */
const noticesSaying = (words: string) =>
  [...screen.queryAllByRole("status"), ...screen.queryAllByRole("alert")].filter((n) => n.textContent.includes(words));

/** The one notice that says `words`, once it stands. */
const notice = (words: string) =>
  waitFor(() => {
    const found = noticesSaying(words);
    if (found.length === 0) throw new Error(`test: no notice says "${words}"`);
    return found.at(-1) as HTMLElement;
  });

/** Every sentence a notice of a draft left may say. */
const draftNotices = () => [t("compose.draft_saved"), t("compose.draft_unsaved"), t("compose.conflict")];

/** The draft writes the fake was asked for since `before`. */
const draftWrites = (c: Opened, before: number) =>
  c.requests.slice(before).filter((r) => /^(PUT|POST|DELETE) \/drafts/.test(r));

for (const [how, leave] of Object.entries(leaves))
  test(`${how} on a changed draft saves the change over it with its ETag at once, says so, and Open the draft opens it with the change`, async () => {
    const c = await openDraft(river.key, river.text);
    const { etag } = await held(c, c.id);
    await append(c, added);
    const saves = c.fake.script("PUT /drafts/{id}", { hold: "response" });

    await leave(c);

    // The composer goes at once, before the server answered.
    await composerGone(c);
    const save = await saves.arrived();
    expect(save.url.pathname.split("/").at(-1)).toBe(c.id);
    expect(save.headers.get("If-Match")).toBe(etag);
    expect(save.body).toMatchObject({ text: river.text + added });
    saves.release();
    await saves.served();

    const saved = await notice(t("compose.draft_saved"));
    expect((await held(c, c.id)).draft?.text).toBe(river.text + added);
    const reads = c.fake.script("GET /drafts/{id}");

    await c.user.click(within(saved).getByRole("button", { name: t("compose.draft_saved.open") }));

    await composerHolding(t("compose.title.new"), river.text + added);
    // It is read from the server.
    expect(reads.seen.map((r) => r.url.pathname.split("/").at(-1))).toContain(c.id);
  });

test("the issue's draft: opened from the drafts' list and made a new post, Close saves the change and says so", async () => {
  const c = await openFromList(ferry.key, ferry.text, t("compose.title.reply"));
  await c.user.click(c.part.getByRole("button", { name: t("compose.orphan.new") }));
  const fresh = await composerHolding(t("compose.title.new"), ferry.text);
  const saves = c.fake.script("PUT /drafts/{id}");

  await c.user.click(within(fresh).getByRole("button", { name: t("compose.close") }));

  await composerGone(c);
  await saves.served();
  expect(saves.seen.map((r) => r.url.pathname.split("/").at(-1))).toEqual([c.id]);
  expect((saves.seen[0]?.body as Record<string, unknown> | undefined)?.["in_reply_to_id"]).toBeUndefined();
  await notice(t("compose.draft_saved"));
  const { draft } = await held(c, c.id);
  expect(draft?.text).toBe(ferry.text);
  expect(draft?.in_reply_to_id ?? undefined).toBeUndefined();
});

test("a draft gone from the server meanwhile is saved as a new draft, and the notice says it was saved", async () => {
  const c = await openDraft(river.key, river.text);
  // Another device deleted it.
  const removed = await c.fake.serve(new Request(`${fakeOrigin}/api/v1/drafts/${c.id}`, { method: "DELETE" }));
  expect(removed.ok).toBe(true);
  await append(c, added);
  const creates = c.fake.script("POST /drafts");

  await leaves.Close(c);

  await composerGone(c);
  await creates.served();
  expect(creates.seen[0]?.body).toMatchObject({ text: river.text + added });
  const saved = await notice(t("compose.draft_saved"));
  expect(noticesSaying(t("compose.draft_unsaved"))).toHaveLength(0);

  await c.user.click(within(saved).getByRole("button", { name: t("compose.draft_saved.open") }));

  await composerHolding(t("compose.title.new"), river.text + added);
});

for (const [how, leave] of Object.entries(leaves))
  test(`${how} on an unchanged draft sends nothing and says nothing`, async () => {
    const c = await openDraft(river.key, river.text);
    const before = c.requests.length;

    await leave(c);

    await composerGone(c);
    await Bun.sleep(100);
    expect(draftWrites(c, before)).toEqual([]);
    for (const words of draftNotices()) expect(noticesSaying(words)).toHaveLength(0);
  });

test("an unchanged reply draft with a poll and no text, whose mentions were filled in as it opened, sends nothing on Close and says nothing", async () => {
  const c = await openDraft("reply-poll", "@sam", {
    name: t("compose.title.reply"),
    options: {
      seed: {
        ...scenario,
        drafts: [
          {
            key: "reply-poll",
            author: "yuki",
            text: "",
            language: "en",
            replyTo: "sam-bread",
            poll: { options: ["Rye", "Spelt"], days: 1 },
          },
        ],
      },
    },
  });
  const before = c.requests.length;

  await leaves.Close(c);

  await composerGone(c);
  await Bun.sleep(100);
  expect(draftWrites(c, before)).toEqual([]);
  for (const words of draftNotices()) expect(noticesSaying(words)).toHaveLength(0);
});

test("the drafts' list opened from a new post's head is closed by its own ×, and the post comes back as it was", async () => {
  const on = fakeData();
  const closed: string[] = [];
  const user = renderFeature(on.data, <Screen first={{ kind: "new" }} closed={closed} />);
  const fresh = await composerHolding(t("compose.title.new"), "");
  const box = within(fresh).getByRole("textbox", { name: t("compose.text.label") });
  await user.click(box);
  await pasteInto(user, box, "A post still being written.");
  const list = await openList(user, fresh);

  await user.click(within(list).getByRole("button", { name: t("compose.drafts.close") }));

  const back = await composerHolding(t("compose.title.new"), "A post still being written.");
  expect(screen.queryAllByRole("dialog", { name: t("compose.drafts") })).toHaveLength(0);
  expect(screen.getAllByRole("dialog")).toEqual([back]);
  expect(closed).toEqual([]);
});

test("the drafts' list opened from a draft's head is closed by its ×, and the draft comes back", async () => {
  const c = await openDraft(river.key, river.text);
  const list = await openList(c.user, c.dialog);

  await c.user.click(within(list).getByRole("button", { name: t("compose.drafts.close") }));

  await composerHolding(t("compose.title.new"), river.text);
  expect(c.closed).toEqual([]);
});

// The language (#3931).

/** The composer's language tool in `dialog`: the button whose words start with "Language:". */
const languageTool = (dialog: HTMLElement) => {
  const label = t("compose.language.tool", { language: "" }).trim();
  const [tool] = within(dialog)
    .getAllByRole("button")
    .filter((button) => button.textContent.startsWith(label));
  if (tool === undefined) throw new Error("test: the composer has no language tool");
  return tool;
};

const german = { preferences: { default_post_language: "de" } } as const;

/** The data of a fake of `options` with the reader's preferences read, as the app's shell reads them before a screen. */
async function withPreferences(options: FakeOptions) {
  const on = fakeData(options);
  await on.data.queryClient.query(on.data.queries.queryOptions("get", "/preferences"));
  return on;
}

test("a new post starts from the reader's post language", async () => {
  const on = await withPreferences(german);
  renderFeature(on.data, <Screen first={{ kind: "new" }} closed={[]} />);
  const fresh = await composerHolding(t("compose.title.new"), "");

  await waitFor(() => {
    expect(languageTool(fresh).textContent).toStartWith(t("compose.language.tool", { language: "Deutsch" }));
  });
});

for (const [what, language] of [
  ["without a language", undefined],
  ["of the language und", "und"],
] as const)
  test(`a draft ${what} starts from the reader's post language, as a new post does`, async () => {
    const on = await withPreferences(german);
    const id = on.fake.idOf(river.key);
    on.fake.script("GET /drafts/{id}", {
      change: (draft) => {
        const { language: _language, ...rest } = draft;
        return language === undefined ? rest : { ...rest, language };
      },
    });
    renderFeature(on.data, <Screen first={{ kind: "draft", id }} closed={[]} />);
    const dialog = await composerHolding(t("compose.title.new"), river.text);

    await waitFor(() => {
      expect(languageTool(dialog).textContent).toStartWith(t("compose.language.tool", { language: "Deutsch" }));
    });
  });

test("a draft of a language of its own keeps it", async () => {
  const c = await openDraft(river.key, river.text, { options: german });

  expect(languageTool(c.dialog).textContent).toStartWith(t("compose.language.tool", { language: "English" }));
});

test("the language menu marks the default language's item Default, and at its foot links to the settings of the default", async () => {
  const c = await openDraft(river.key, river.text, { options: german });

  await c.user.click(languageTool(c.dialog));

  const menu = await screen.findByRole("menu", { name: t("compose.language") });
  const defaults = within(menu)
    .getAllByRole("menuitemradio")
    .filter((item) => item.textContent.includes(t("compose.language.default")));
  expect(defaults).toHaveLength(1);
  // Its name says it, as "Deutsch, Default" does; the draft's own language is checked, not marked.
  expect(within(menu).getByRole("menuitemradio", { name: /^Deutsch\W+Default$/ })).toBe(defaults[0] as HTMLElement);
  expect(within(menu).getByRole("menuitemradio", { name: "English", checked: true })).not.toBeNull();
  const items = within(menu).getAllByRole("menuitem");
  const link = within(menu).getByRole("menuitem", { name: t("compose.language.settings") });
  expect(items.at(-1)).toBe(link);
  expect(link.getAttribute("href")).toBe("/settings/display");
});

// Last in the file: what may leave a change on the page (a save that got no answer, a save refused, the backdrop),
// which the layer keeps for the whole process and the composer of a new post opens with; a test of a new post after
// these would meet it. Each writes words of its own, so that what one left is not read as another's.

test("a save that gets no answer says the change was not saved and keeps it on the page: New post, the draft's target, opens with it", async () => {
  const mine = " No answer, then saved.";
  const c = await openDraft(river.key, river.text);
  await append(c, mine);
  const failing = c.fake.script("PUT /drafts/{id}", { fail: "network", times: 1 });

  await leaves.Close(c);

  await composerGone(c);
  const unsaved = await notice(t("compose.draft_unsaved"));
  expect(failing.seen).toHaveLength(1);
  expect(noticesSaying(t("compose.draft_saved"))).toHaveLength(0);
  expect((await held(c, c.id)).draft?.text).toBe(river.text);
  expect(within(unsaved).getByRole("button", { name: t("compose.retry") })).not.toBeNull();

  // The draft is of a new post: New post opens it again with the change, which the server does not hold.
  await c.user.click(screen.getByRole("button", { name: "New post" }));
  const again = await composerHolding(t("compose.title.new"), river.text + mine);
  const saves = c.fake.script("PUT /drafts/{id}");
  await c.user.click(within(again).getByRole("button", { name: t("compose.close") }));
  await saves.served();
  expect(saves.seen.map((r) => r.url.pathname.split("/").at(-1))).toEqual([c.id]);
  await notice(t("compose.draft_saved"));
  expect((await held(c, c.id)).draft?.text).toBe(river.text + mine);

  // Saved, it is the server's, as a change saved at the first Close is: New post opens without it.
  await c.user.click(screen.getByRole("button", { name: "New post" }));
  const fresh = await composerHolding(t("compose.title.new"), "");
  expect(within(fresh).getByRole("textbox", { name: t("compose.text.label") }).textContent).not.toContain(mine);
});

test("Try again of a save that got no answer saves the change over the draft, and New post then opens without it", async () => {
  const mine = " Saved by Try again.";
  const c = await openDraft(river.key, river.text);
  await append(c, mine);
  c.fake.script("PUT /drafts/{id}", { fail: "network", times: 1 });
  await leaves.Close(c);
  const unsaved = await notice(t("compose.draft_unsaved"));
  const saves = c.fake.script("PUT /drafts/{id}");

  await c.user.click(within(unsaved).getByRole("button", { name: t("compose.retry") }));

  await saves.served();
  expect(saves.seen.map((r) => r.url.pathname.split("/").at(-1))).toEqual([c.id]);
  expect((await held(c, c.id)).draft?.text).toBe(river.text + mine);
  await notice(t("compose.draft_saved"));
  await c.user.click(screen.getByRole("button", { name: "New post" }));
  const fresh = await composerHolding(t("compose.title.new"), "");
  expect(within(fresh).getByRole("textbox", { name: t("compose.text.label") }).textContent).not.toContain(mine);
});

test("a save refused for a newer draft saved on another device says so, and Open the newer one opens it", async () => {
  const mine = " Written on the older copy.";
  const c = await openDraft(river.key, river.text);
  // Another device of the same writer saves a newer version meanwhile.
  const newer = `${river.text} Saved on the phone.`;
  const before = await held(c, c.id);
  const elsewhere = await c.fake.serve(
    new Request(`${fakeOrigin}/api/v1/drafts/${c.id}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json", "If-Match": before.etag },
      body: JSON.stringify({ text: newer, language: "en", visibility: "public" }),
    }),
  );
  expect(elsewhere.status).toBe(200);
  await append(c, mine);
  const saves = c.fake.script("PUT /drafts/{id}");

  await leaves.Close(c);

  await composerGone(c);
  const refused = await notice(t("compose.conflict"));
  expect(saves.seen.map((r) => r.headers.get("If-Match"))).toEqual([before.etag]);
  expect(noticesSaying(t("compose.draft_saved"))).toHaveLength(0);
  expect((await held(c, c.id)).draft?.text).toBe(newer);

  await c.user.click(within(refused).getByRole("button", { name: t("compose.conflict.open") }));

  const opened = await composerHolding(t("compose.title.new"), newer);
  await c.user.click(within(opened).getByRole("button", { name: t("compose.close") }));
  await letGo(c);
});

test("the backdrop on a changed draft saves the change without a word", async () => {
  const mine = " Left by the backdrop.";
  const c = await openDraft(river.key, river.text);
  await append(c, mine);
  const saves = c.fake.script("PUT /drafts/{id}");
  // The backdrop: the layer's outermost element, which covers the page around the dialog.
  let backdrop: HTMLElement = c.dialog;
  while (backdrop.parentElement !== null && backdrop.parentElement !== document.body) backdrop = backdrop.parentElement;

  await c.user.click(backdrop);

  await composerGone(c);
  await saves.served();
  expect(saves.seen.map((r) => r.url.pathname.split("/").at(-1))).toEqual([c.id]);
  expect((await held(c, c.id)).draft?.text).toBe(river.text + mine);
  await Bun.sleep(100);
  for (const words of draftNotices()) expect(noticesSaying(words)).toHaveLength(0);
  await letGo(c);
});
