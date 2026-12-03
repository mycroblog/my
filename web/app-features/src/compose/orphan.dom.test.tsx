// SPDX-License-Identifier: AGPL-3.0-only

// A reply whose scheduled post failed because the post it replies to is gone (#3664), opened from the drafts' list:
// the composer says the post it replied to is gone, holds Post back, and offers to make it a new post or to delete
// it. Made a new post, it is saved without its reply and published; deleted, after a confirmation, the composer
// closes and the draft is deleted on the server, with a notice and Try again when the delete fails. Closed, it stays
// a draft. The words come from the catalog, which the copy may change.

import { expect, test } from "bun:test";
import type { ServerDraft } from "@my/app-data";
import { scheduleTime } from "@my/app-components";
import { fakeOrigin, scenario, type FakeOptions } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { stringsIn } from "../locale";
import { fakeData, renderFeature, type FakeData } from "../test/feature";
import { ComposeLayer } from "./layer";
import type { Opening } from "./model";

const { t } = stringsIn("en");

/** The scenario's reply of yuki's whose scheduled post failed for its post, deleted since. */
const ferry = { key: "yuki-draft-ferry", text: "Booked two seats. See you at the pier!" };

const follows = (before: Element, after: Element) =>
  (before.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

/** Whether the reader can press `button`. */
const pressable = (button: HTMLElement) =>
  !(button.hasAttribute("disabled") || button.getAttribute("aria-disabled") === "true");

/**
 * What the fake holds of the draft of `id`, asked past the app as another device does: the answer's status, and the
 * draft when it holds one.
 */
async function held(on: FakeData, id: string) {
  const answer = await on.fake.serve(new Request(`${fakeOrigin}/api/v1/drafts/${id}`));
  const draft = answer.ok ? ((await answer.json()) as ServerDraft) : undefined;
  return { status: answer.status, draft };
}

/**
 * The layer as a screen holds it: what it opens is the screen's to keep, and closed it opens nothing, while the layer
 * stays to say what became of what it left. Each close is pushed to `closed`.
 */
function Screen({ closed }: { closed: string[] }) {
  const [target, setTarget] = useState<Opening | undefined>({ kind: "new" });
  return (
    <ComposeLayer
      target={target}
      onOpen={setTarget}
      onClose={() => {
        closed.push("closed");
        setTarget(undefined);
      }}
    />
  );
}

/**
 * The composer of the draft `key` of the fake of `options`, opened from the drafts' list of a new post's composer as
 * the reader does, once its editor came: its dialog, the reader's hands, the fake, and how often the layer closed.
 */
async function opened(key = ferry.key, text = ferry.text, options: FakeOptions = {}) {
  const on = fakeData(options);
  const closed: string[] = [];
  const user = renderFeature(on.data, <Screen closed={closed} />);
  const fresh = await screen.findByRole("dialog", { name: t("compose.title.new") });
  await within(fresh).findByRole("textbox", { name: t("compose.text.label") });
  await user.click(within(fresh).getByRole("button", { name: t("compose.later") }));
  await user.click(
    await within(await screen.findByRole("menu", { name: t("compose.later") })).findByRole("menuitem", {
      name: t("compose.drafts.open"),
    }),
  );
  const list = await screen.findByRole("dialog", { name: t("compose.drafts") });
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
  const dialog = await waitFor(() => {
    const found = screen.getByRole("dialog", { name: t("compose.title.reply") });
    if (!found.textContent.includes(text)) throw new Error("test: the composer does not hold the draft yet");
    within(found).getByRole("button", { name: t("compose.attach") });
    return found;
  });
  const id = on.fake.idOf(key);
  return { ...on, user, dialog, part: within(dialog), closed, id };
}

/** The sentence that says the post the draft replied to is gone, as the server dated its failed schedule. */
async function orphanSentence(on: FakeData, id: string) {
  const { draft } = await held(on, id);
  const at = draft?.last_schedule?.publish_at;
  if (at === undefined) throw new Error("test: the draft has no failed schedule");
  return t("compose.orphan", {
    failure: t("compose.schedule.failed", {
      time: scheduleTime(at, "en"),
      reason: t("compose.schedule.failed.reply_unavailable"),
    }),
  });
}

/** Presses Delete… of the composer, and returns the confirmation once it is open. */
async function askDelete({ user, part }: Awaited<ReturnType<typeof opened>>) {
  await user.click(part.getByRole("button", { name: t("compose.drafts.delete") }));
  return screen.findByRole("alertdialog", { name: t("compose.drafts.delete.title") });
}

/** Waits until the layer told its screen it closed, and no composer stands. */
const composerGone = (c: { closed: readonly string[] }) =>
  waitFor(() => {
    if (c.closed.length === 0) throw new Error("test: the layer did not tell its screen it closed");
    if (screen.queryAllByRole("dialog").length > 0) throw new Error("test: a composer is still open");
  });

test("opened: it stays a reply that says its post is gone, before the tools, with Make it a new post and Delete…; Post is held back", async () => {
  const c = await opened();
  const sentence = await orphanSentence(c, c.id);
  const make = c.part.getByRole("button", { name: t("compose.orphan.new") });
  const remove = c.part.getByRole("button", { name: t("compose.drafts.delete") });
  const attach = c.part.getByRole("button", { name: t("compose.attach") });

  // The failure is its own sentence, and not the one that says to post it or schedule it again.
  expect(c.dialog.textContent).toContain(sentence);
  const next = t("compose.schedule.failed.next", { failure: "F" });
  expect(c.dialog.textContent).not.toContain(next.slice(next.indexOf("F") + 2).trim());
  // It is no alert announced on opening, and stands before the tool row with its two actions.
  expect(c.part.queryAllByRole("alert")).toHaveLength(0);
  expect(follows(make, attach)).toBe(true);
  expect(follows(remove, attach)).toBe(true);
  // No line names a post replied to: it is gone.
  const replying = t("compose.replying_to", { handle: "H" });
  expect(c.dialog.textContent).not.toContain(
    replying
      .slice(0, replying.indexOf("H"))
      .replace(/[^\p{L}\s]/gu, "")
      .trim(),
  );
  // Post is held back; the text and its count stay.
  expect(pressable(c.part.getByRole("button", { name: t("compose.post") }))).toBe(false);
  expect(c.part.getByRole("textbox", { name: t("compose.text.label") }).textContent).toContain(ferry.text);
  expect(pressable(attach)).toBe(true);
});

test("opened: Ctrl+Enter in the text posts nothing", async () => {
  const c = await opened();
  const before = c.requests.length;

  await c.user.click(c.part.getByRole("textbox", { name: t("compose.text.label") }));
  await c.user.keyboard("{Control>}{Enter}{/Control}");
  await Bun.sleep(50);

  expect(c.requests.slice(before).filter((r) => r.startsWith("POST ") || r.startsWith("PUT "))).toEqual([]);
  expect(screen.getByRole("dialog", { name: t("compose.title.reply") })).toBe(c.dialog);
});

test("Make it a new post: a new post of the same text and content warning, the focus in its text, Post free; posted, it is saved without its reply and published", async () => {
  const text = "Ferry seats booked. Who else is coming?";
  const c = await opened("orphan-cw", text, {
    seed: {
      ...scenario,
      drafts: [
        {
          key: "orphan-cw",
          author: "yuki",
          text,
          language: "en",
          spoiler: "Weekend plans",
          fails: { post: "Who wants to take the early ferry to the island on Saturday?" },
        },
      ],
    },
  });
  expect(c.part.getByRole("textbox", { name: t("compose.cw.label") }).textContent).toContain("Weekend plans");

  await c.user.click(c.part.getByRole("button", { name: t("compose.orphan.new") }));

  const fresh = await screen.findByRole("dialog", { name: t("compose.title.new") });
  const box = within(fresh).getByRole("textbox", { name: t("compose.text.label") });
  const focused = () => {
    const at = document.activeElement;
    return at === box
      ? "the text"
      : `${at?.tagName ?? "nothing"} ${at?.getAttribute("aria-label") ?? at?.textContent ?? ""}`;
  };
  await waitFor(() => {
    expect(focused()).toBe("the text");
  });
  expect(box.textContent).toContain(text);
  expect(within(fresh).getByRole("textbox", { name: t("compose.cw.label") }).textContent).toContain("Weekend plans");
  expect(within(fresh).queryAllByRole("button", { name: t("compose.orphan.new") })).toHaveLength(0);
  expect(within(fresh).queryAllByRole("button", { name: t("compose.drafts.delete") })).toHaveLength(0);
  expect(fresh.textContent).not.toContain(t("compose.schedule.failed.reply_unavailable"));
  const post = within(fresh).getByRole("button", { name: t("compose.post") });
  expect(pressable(post)).toBe(true);

  const saved = c.fake.script("PUT /drafts/{id}");
  const published = c.fake.script("POST /drafts/{id}/publish");
  await c.user.click(post);

  await published.served();
  expect(saved.seen).toHaveLength(1);
  const body = saved.seen[0]?.body as Record<string, unknown> | undefined;
  expect(body).toMatchObject({ text, spoiler_text: "Weekend plans" });
  expect(body?.["in_reply_to_id"]).toBeUndefined();
  expect(published.seen.map((r) => r.url.pathname.split("/").at(-2))).toEqual([c.id]);
  await composerGone(c);
  expect((await held(c, c.id)).status).toBe(404);
});

test("Delete… asks first; Cancel goes back to the composer, and nothing is deleted", async () => {
  const c = await opened();
  const deletes = c.fake.script("DELETE /drafts/{id}");

  const asking = await askDelete(c);
  const ask = within(asking);
  expect(asking.textContent).toContain(t("compose.drafts.delete.text"));
  expect(ask.getByRole("button", { name: t("compose.drafts.delete.confirm") })).not.toBeNull();
  await c.user.click(ask.getByRole("button", { name: t("compose.drafts.delete.cancel") }));

  await waitFor(() => {
    if (screen.queryAllByRole("alertdialog").length > 0) throw new Error("test: the confirmation is still open");
  });
  expect(screen.getByRole("dialog", { name: t("compose.title.reply") })).toBe(c.dialog);
  expect(c.part.getByRole("button", { name: t("compose.orphan.new") })).not.toBeNull();
  expect(deletes.seen).toHaveLength(0);
  expect((await held(c, c.id)).status).toBe(200);
});

test("Delete… confirmed closes the composer and deletes the draft on the server", async () => {
  const c = await opened();
  const deletes = c.fake.script("DELETE /drafts/{id}");

  const asking = await askDelete(c);
  await c.user.click(within(asking).getByRole("button", { name: t("compose.drafts.delete.confirm") }));

  await composerGone(c);
  await deletes.served();
  expect(deletes.seen.map((r) => r.url.pathname.split("/").at(-1))).toEqual([c.id]);
  expect((await held(c, c.id)).status).toBe(404);
  // Nothing says it failed.
  expect(screen.queryAllByText(t("compose.drafts.delete.failed"))).toHaveLength(0);
});

test("a delete that fails says so with Try again, which deletes the draft", async () => {
  const c = await opened();
  const failing = c.fake.script("DELETE /drafts/{id}", { fail: 500, times: 1 });

  const asking = await askDelete(c);
  await c.user.click(within(asking).getByRole("button", { name: t("compose.drafts.delete.confirm") }));

  await composerGone(c);
  const notice = await screen.findByText(t("compose.drafts.delete.failed"), { exact: false });
  expect(failing.seen).toHaveLength(1);
  expect((await held(c, c.id)).status).toBe(200);
  const deletes = c.fake.script("DELETE /drafts/{id}");

  await c.user.click(screen.getByRole("button", { name: t("compose.retry") }));

  await deletes.served();
  expect(deletes.seen.map((r) => r.url.pathname.split("/").at(-1))).toEqual([c.id]);
  expect((await held(c, c.id)).status).toBe(404);
  await waitFor(() => {
    expect(notice.isConnected && notice.textContent.includes(t("compose.drafts.delete.failed"))).toBe(false);
  });
});

for (const [how, leave] of [
  [
    "Close",
    (c: Awaited<ReturnType<typeof opened>>) => c.user.click(c.part.getByRole("button", { name: t("compose.close") })),
  ],
  ["Escape", (c: Awaited<ReturnType<typeof opened>>) => c.user.keyboard("{Escape}")],
] as const)
  test(`${how} deletes nothing: the draft stays on the server`, async () => {
    const c = await opened();
    const deletes = c.fake.script("DELETE /drafts/{id}");

    await leave(c);

    await composerGone(c);
    await Bun.sleep(50);
    expect(deletes.seen).toHaveLength(0);
    const { status, draft } = await held(c, c.id);
    expect(status).toBe(200);
    expect(draft?.text).toBe(ferry.text);
  });
