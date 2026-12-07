// SPDX-License-Identifier: AGPL-3.0-only

// A post handed to the composer from outside (the share page of #3902, the reply intent of #3917): the composer opens
// for its target with the handed text and visibility, even where a draft was kept for that target; a reply's mentions
// come before the handed text; and its opener hears how the composer was left: posted, kept (saved as a draft), or
// closed. `useCompose` hands such a post to the screen's composer as it is. The words come from the catalog.

import { expect, test } from "bun:test";
import type { Status, Visibility } from "@my/app-data";
import { fakeOrigin } from "@my/e2e/fake";
import { act, screen, waitFor, within } from "@testing-library/react";
import { useState } from "react";
import { stringsIn } from "../locale";
import { PostActions, useCompose, type ComposeRequest } from "../post-actions";
import { fakeData, pasteInto, renderFeature, type FakeData } from "../test/feature";
import { ComposeLayer } from "./layer";
import type { Handed, Left, Opening } from "./model";

const { t } = stringsIn("en");

const text = "Bread at dawn\nhttps://bakery.example/a";

/** The status of the scenario's post `key` as the reader reads it, asked past the app. */
async function statusOf(on: FakeData, key: string): Promise<Status> {
  const answer = await on.fake.serve(new Request(`${fakeOrigin}/api/v1/statuses/${on.fake.idOf(key)}`));
  if (!answer.ok) throw new Error(`test: the fake does not show ${key}`);
  return (await answer.json()) as Status;
}

/**
 * The layer as a screen holds it, opening `first`: what it opens is the screen's to keep, closed it opens nothing.
 * `open` lets the test open another target, as the screen does.
 */
function layerOn(on: FakeData, first: Opening) {
  const hands: { open?: (target: Opening) => void } = {};
  function Screen() {
    const [target, setTarget] = useState<Opening | undefined>(first);
    hands.open = setTarget;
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
  const user = renderFeature(on.data, <Screen />);
  const open = (target: Opening) =>
    act(async () => {
      hands.open?.(target);
      await Promise.resolve();
    });
  return { user, open };
}

/** The composer named `title`, once its text's editor came. */
async function composer(title: string) {
  const dialog = await screen.findByRole("dialog", { name: title });
  await within(dialog).findByRole("textbox", { name: t("compose.text.label") });
  return { dialog, part: within(dialog) };
}

/** A post handed to the composer for `target`, written with `fill`; each way it was left is pushed to `lefts`. */
const handed = (target: Handed["target"], fill: Handed["fill"], lefts: Left[]): Handed => ({
  kind: "handed",
  target,
  fill,
  onLeft: (left) => lefts.push(left),
});

/** Presses Post in `dialog` and returns what the server was sent, once the composer closed. */
async function post(on: FakeData, user: ReturnType<typeof layerOn>["user"], dialog: HTMLElement) {
  const posts = on.fake.script("POST /statuses", {});
  await user.click(within(dialog).getByRole("button", { name: t("compose.post") }));
  const sent = (await posts.served()).body;
  // Posted, the composer closes: the test ends on a settled screen.
  await waitFor(() => {
    expect(screen.queryAllByRole("dialog")).toHaveLength(0);
  });
  return sent;
}

/** The audience tool of the composer, once it says `visibility`. */
const audienceSays = (dialog: HTMLElement, visibility: Visibility) =>
  within(dialog).findByRole("button", {
    name: (name) => name.startsWith(t("compose.audience.tool", { visibility, limited: "no" })),
  });

test("a new post opens with the handed text and visibility, and posts them", async () => {
  const on = fakeData();
  const lefts: Left[] = [];
  const { user } = layerOn(on, handed({ kind: "new" }, { text, visibility: "unlisted" }, lefts));
  const { dialog, part } = await composer(t("compose.title.new"));

  const box = part.getByRole("textbox", { name: t("compose.text.label") });
  await waitFor(() => {
    expect(box.textContent).toContain("https://bakery.example/a");
  });
  expect(box.textContent).toContain("Bread at dawn");
  expect(await audienceSays(dialog, "unlisted")).not.toBeNull();

  const sent = await post(on, user, dialog);
  expect([sent.text, sent.visibility, sent.in_reply_to_id, sent.quoted_status_id]).toEqual([
    text,
    "unlisted",
    undefined,
    undefined,
  ]);
});

test("a reply opens with its mentions before the handed text, and replies to the post", async () => {
  const on = fakeData();
  const post_ = await statusOf(on, "sam-bread");
  const { user } = layerOn(on, handed({ kind: "reply", id: post_.id }, { text }, []));
  const { dialog } = await composer(t("compose.title.reply"));

  const sent = await post(on, user, dialog);
  expect(sent.in_reply_to_id).toBe(post_.id);
  expect(sent.text.startsWith(`@${post_.account.acct}`)).toBe(true);
  expect(sent.text.endsWith(text)).toBe(true);
});

test("a quote opens with the handed text, and quotes the post", async () => {
  const on = fakeData();
  const post_ = await statusOf(on, "sam-bread");
  const { user } = layerOn(on, handed({ kind: "quote", id: post_.id }, { text, visibility: "public" }, []));
  const { dialog } = await composer(t("compose.title.quote"));

  const sent = await post(on, user, dialog);
  expect([sent.text, sent.visibility, sent.quoted_status_id]).toEqual([text, "public", post_.id]);
});

for (const [handed_, of, given] of [
  ["public", "private", "private"],
  ["unlisted", "private", "private"],
  ["private", "direct", "direct"],
  ["direct", "public", "direct"],
] as const)
  test(`a reply handed ${handed_} to a ${of} post is sent ${given}: narrowed only to a private or direct post`, async () => {
    const on = fakeData();
    const post_ = await statusOf(on, "sam-bread");
    on.fake.script("GET /statuses/{id}", { change: (s) => ({ ...s, visibility: of }) });
    const { user } = layerOn(on, handed({ kind: "reply", id: post_.id }, { text, visibility: handed_ }, []));
    const { dialog } = await composer(t("compose.title.reply"));

    const sent = await post(on, user, dialog);
    expect(sent.visibility).toBe(given);
  });

for (const [kind, title] of [
  ["new", t("compose.title.new")],
  ["reply", t("compose.title.reply")],
] as const)
  test(`a ${kind} handed where a draft was kept for the same target opens with the handed text`, async () => {
    const on = fakeData();
    const post_ = await statusOf(on, "sam-bread");
    const target = kind === "new" ? ({ kind: "new" } as const) : ({ kind: "reply", id: post_.id } as const);
    const { user, open } = layerOn(on, target);
    const first = await composer(title);
    const box = first.part.getByRole("textbox", { name: t("compose.text.label") });
    await user.click(box);
    await pasteInto(user, box, "Kept for later");
    const saved = on.fake.script("POST /drafts", {});
    await user.click(first.part.getByRole("button", { name: t("compose.later") }));
    await user.click(
      await within(await screen.findByRole("menu", { name: t("compose.later") })).findByRole("menuitem", {
        name: t("compose.drafts.save"),
      }),
    );
    await saved.served();
    await waitFor(() => {
      expect(screen.queryAllByRole("dialog")).toHaveLength(0);
    });

    await open(handed(target, { text, visibility: "unlisted" }, []));
    const { dialog } = await composer(title);
    const sent = await post(on, user, dialog);
    expect(sent.text).not.toContain("Kept for later");
    expect(sent.text.endsWith(text)).toBe(true);
    expect(sent.visibility).toBe("unlisted");
  });

test("posted: the opener hears it once", async () => {
  const on = fakeData();
  const lefts: Left[] = [];
  const { user } = layerOn(on, handed({ kind: "new" }, { text }, lefts));
  const { dialog } = await composer(t("compose.title.new"));

  await post(on, user, dialog);
  await waitFor(() => {
    expect(lefts).toEqual(["posted"]);
  });
});

test("saved as a draft: the opener hears it was kept", async () => {
  const on = fakeData();
  const lefts: Left[] = [];
  const { user } = layerOn(on, handed({ kind: "new" }, { text }, lefts));
  const { part } = await composer(t("compose.title.new"));

  await user.click(part.getByRole("button", { name: t("compose.later") }));
  await user.click(
    await within(await screen.findByRole("menu", { name: t("compose.later") })).findByRole("menuitem", {
      name: t("compose.drafts.save"),
    }),
  );
  await waitFor(() => {
    expect(lefts).toEqual(["kept"]);
  });
});

test("closed: the opener hears it was closed, and nothing was posted", async () => {
  const on = fakeData();
  const lefts: Left[] = [];
  const posts = on.fake.script("POST /statuses", {});
  const { user } = layerOn(on, handed({ kind: "new" }, { text }, lefts));
  const { part } = await composer(t("compose.title.new"));

  await user.click(part.getByRole("button", { name: t("compose.close") }));
  await waitFor(() => {
    expect(lefts).toEqual(["closed"]);
  });
  expect(posts.seen).toHaveLength(0);
});

test("useCompose hands a handed post to the screen's composer as it is", () => {
  const on = fakeData();
  const asked: ComposeRequest[] = [];
  const hands: { compose?: ((to: ComposeRequest) => void) | undefined } = {};
  function Opener() {
    hands.compose = useCompose();
    return null;
  }
  renderFeature(
    on.data,
    <PostActions onCompose={(to) => asked.push(to)}>
      <Opener />
    </PostActions>,
  );
  const opening = handed({ kind: "quote", id: "42" }, { text, visibility: "direct" }, []);
  hands.compose?.(opening);
  expect(asked).toEqual([opening]);
});
