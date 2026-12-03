// SPDX-License-Identifier: AGPL-3.0-only

// A write of the drafts' list that fails (#3670): a delete, or a scheduled post taken back to the drafts, that the
// server does not do says so in an alert over the list's sections, with Try again, which sends the same write of the
// same draft; the alert stays until the next write or Try again, and a write that succeeds says nothing. Both lists
// say it: the composer's and the article editor's. The words come from the catalog, which the copy may change.

import { expect, onTestFinished, test } from "bun:test";
import type { ServerDraft } from "@my/app-data";
import { fakeOrigin } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { stringsIn } from "../locale";
import { fakeData, renderFeature, type FakeData } from "../test/feature";
import { ArticleEditor } from "./article";
import { ComposeLayer } from "./layer";
import type { Opening } from "./model";

const { t } = stringsIn("en");

const none = () => undefined;

const follows = (before: Element, after: Element) =>
  (before.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;

/** What the fake holds of the draft of `id`, asked past the app as another device does. */
async function held(on: FakeData, id: string) {
  const answer = await on.fake.serve(new Request(`${fakeOrigin}/api/v1/drafts/${id}`));
  const draft = answer.ok ? ((await answer.json()) as ServerDraft) : undefined;
  return { status: answer.status, draft };
}

/** The ID of the draft a request of a script was about: `/drafts/{id}` or `/drafts/{id}/schedule`. */
const draftOf = (request: { url: URL } | undefined) => {
  const parts = request?.url.pathname.split("/") ?? [];
  return parts[parts.indexOf("drafts") + 1] ?? "test: the request names no draft";
};

/** The layer as a screen holds it: what it opens is the screen's to keep, and closed it opens nothing. */
function Screen() {
  const [target, setTarget] = useState<Opening | undefined>({ kind: "new" });
  return (
    <ComposeLayer
      target={target}
      onOpen={setTarget}
      onClose={() => {
        setTarget(undefined);
      }}
    />
  );
}

/** The drafts' list of a new post's composer, opened as the reader does, once it holds its rows. */
async function composerList() {
  const on = fakeData();
  const user = renderFeature(on.data, <Screen />);
  const fresh = await screen.findByRole("dialog", { name: t("compose.title.new") });
  await within(fresh).findByRole("textbox", { name: t("compose.text.label") });
  await user.click(within(fresh).getByRole("button", { name: t("compose.later") }));
  await user.click(
    await within(await screen.findByRole("menu", { name: t("compose.later") })).findByRole("menuitem", {
      name: t("compose.drafts.open"),
    }),
  );
  const list = await screen.findByRole("dialog", { name: t("compose.drafts") });
  await within(list).findByRole("list", { name: t("compose.drafts.list.drafts") });
  return { ...on, user, list };
}

/** The article editor's drafts' list, as the editor opens it, once it holds its rows. */
async function articleList() {
  const on = fakeData();
  // What the editor reads reaches it when it comes, as a server's answer does, not inside an act() of the test.
  const environment = globalThis as { IS_REACT_ACT_ENVIRONMENT?: boolean };
  const wrapped = environment.IS_REACT_ACT_ENVIRONMENT;
  environment.IS_REACT_ACT_ENVIRONMENT = false;
  onTestFinished(() => {
    if (wrapped === undefined) delete environment.IS_REACT_ACT_ENVIRONMENT;
    else environment.IS_REACT_ACT_ENVIRONMENT = wrapped;
  });
  const user = renderFeature(
    on.data,
    <ArticleEditor opening={{ kind: "new" }} onLeave={none} onOpenDraft={none} specimen={{ opened: "drafts" }} />,
  );
  const drafts = await screen.findByRole("list", { name: t("compose.drafts.list.drafts") });
  return { ...on, user, list: document.body, drafts };
}

type Listed = Awaited<ReturnType<typeof composerList>>;

/** The rows of the list named `name` in `list`. */
const rows = (list: HTMLElement, name: string) =>
  within(within(list).getByRole("list", { name })).getAllByRole("listitem");

/** Opens the menu of `row` and presses its item named `item`. */
async function pressInMenu({ user }: Listed, row: HTMLElement, item: string) {
  await user.click(within(row).getByRole("button", { name: t("compose.drafts.more") }));
  await user.click(await within(await screen.findByRole("menu")).findByRole("menuitem", { name: item }));
}

/** Deletes the first draft of the list as the reader does: its menu, Delete…, then Delete in the confirmation. */
async function deleteFirst(c: Listed) {
  const [row] = rows(c.list, t("compose.drafts.list.drafts"));
  if (row === undefined) throw new Error("test: the list holds no draft");
  await pressInMenu(c, row, t("compose.drafts.delete"));
  const asking = await screen.findByRole("alertdialog", { name: t("compose.drafts.delete.title") });
  await c.user.click(within(asking).getByRole("button", { name: t("compose.drafts.delete.confirm") }));
}

/** Takes the first scheduled post of the list back to the drafts, from its menu. */
async function unscheduleFirst(c: Listed) {
  const [row] = rows(c.list, t("compose.drafts.list.scheduled"));
  if (row === undefined) throw new Error("test: the list holds no scheduled post");
  await pressInMenu(c, row, t("compose.drafts.unschedule"));
}

/** The alerts of the page that say `words`. */
const alertsSaying = (words: string) =>
  screen.queryAllByRole("alert").filter((alert) => alert.textContent.includes(words));

/** The one alert that says `words`, once it stands. */
const alertSaying = (words: string) =>
  waitFor(() => {
    const found = alertsSaying(words);
    if (found.length !== 1) throw new Error(`test: ${String(found.length)} alerts say "${words}"`);
    return found[0] as HTMLElement;
  });

/** Waits until no alert says `words`. */
const noAlertSaying = (words: string) =>
  waitFor(() => {
    expect(alertsSaying(words)).toHaveLength(0);
  });

/** The alert stands over the list's sections: before the scheduled posts and before the drafts. */
function overTheSections(list: HTMLElement, alert: HTMLElement) {
  for (const name of [t("compose.drafts.list.scheduled"), t("compose.drafts.list.drafts")])
    expect(follows(alert, within(list).getByRole("list", { name }))).toBe(true);
}

for (const [where, open] of [
  ["the composer's", composerList],
  ["the article editor's", articleList],
] as const)
  test(`${where} list: a delete that fails says so over the sections with Try again, which deletes the same draft and takes the notice away`, async () => {
    const c = await open();
    const failing = c.fake.script("DELETE /drafts/{id}", { fail: 500, times: 1 });

    await deleteFirst(c);

    const alert = await alertSaying(t("compose.drafts.delete.failed"));
    expect(failing.seen).toHaveLength(1);
    const id = draftOf(failing.seen[0]);
    expect((await held(c, id)).status).toBe(200);
    overTheSections(c.list, alert);
    // It stays: nothing else was written.
    await Bun.sleep(50);
    expect(alertsSaying(t("compose.drafts.delete.failed"))).toEqual([alert]);
    const deletes = c.fake.script("DELETE /drafts/{id}");

    await c.user.click(within(alert).getByRole("button", { name: t("compose.retry") }));

    await deletes.served();
    expect(deletes.seen.map(draftOf)).toEqual([id]);
    expect((await held(c, id)).status).toBe(404);
    await noAlertSaying(t("compose.drafts.delete.failed"));
  });

test("the composer's list: taking a scheduled post back to the drafts that fails says so over the sections with Try again, which takes the same post back and the notice away", async () => {
  const c = await composerList();
  const failing = c.fake.script("DELETE /drafts/{id}/schedule", { fail: 500, times: 1 });

  await unscheduleFirst(c);

  const alert = await alertSaying(t("compose.drafts.unschedule.failed"));
  expect(failing.seen).toHaveLength(1);
  const id = draftOf(failing.seen[0]);
  expect((await held(c, id)).draft?.scheduled_at).toBeTruthy();
  overTheSections(c.list, alert);
  expect(alertsSaying(t("compose.drafts.delete.failed"))).toHaveLength(0);
  const unschedules = c.fake.script("DELETE /drafts/{id}/schedule");

  await c.user.click(within(alert).getByRole("button", { name: t("compose.retry") }));

  await unschedules.served();
  expect(unschedules.seen.map(draftOf)).toEqual([id]);
  const after = await held(c, id);
  expect(after.status).toBe(200);
  expect(after.draft?.scheduled_at ?? undefined).toBeUndefined();
  await noAlertSaying(t("compose.drafts.unschedule.failed"));
});

test("the composer's list: a delete and a return to the drafts that succeed say nothing failed", async () => {
  const c = await composerList();
  const deletes = c.fake.script("DELETE /drafts/{id}");
  const unschedules = c.fake.script("DELETE /drafts/{id}/schedule");

  await deleteFirst(c);
  await deletes.served();
  const deleted = draftOf(deletes.seen[0]);
  await waitFor(() => {
    expect(screen.queryAllByRole("alertdialog")).toHaveLength(0);
  });
  await unscheduleFirst(c);
  await unschedules.served();

  expect((await held(c, deleted)).status).toBe(404);
  await Bun.sleep(50);
  expect(alertsSaying(t("compose.drafts.delete.failed"))).toHaveLength(0);
  expect(alertsSaying(t("compose.drafts.unschedule.failed"))).toHaveLength(0);
});

test("the composer's list: the next write takes an earlier failure's notice away", async () => {
  const c = await composerList();
  c.fake.script("DELETE /drafts/{id}", { fail: 500, times: 1 });
  await deleteFirst(c);
  await alertSaying(t("compose.drafts.delete.failed"));
  const unschedules = c.fake.script("DELETE /drafts/{id}/schedule");

  await unscheduleFirst(c);

  await unschedules.served();
  await noAlertSaying(t("compose.drafts.delete.failed"));
  expect(alertsSaying(t("compose.drafts.unschedule.failed"))).toHaveLength(0);
});
