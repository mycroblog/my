// SPDX-License-Identifier: AGPL-3.0-only

// The notification of a scheduled post that could not be published names its draft (#3933): the start of its text in
// quotes, an article's title, or what it carries when it has no text (its files, a poll), as the draft reads from the
// server (GET /drafts/{id}); on the Notifications screen and in the latest notifications beside the main column alike.
//
// Yuki's notifications hold one such: the scenario's reply "Booked two seats. See you at the pier!", not published for
// the post it replies to is gone. Each case gives that draft another shape by scripting its read.

import { afterEach, expect, test } from "bun:test";
import type { ServerDraft } from "@my/app-data";
import { fakeHost } from "@my/e2e/fake";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { stringsIn } from "../locale";
import { PostActions } from "../post-actions";
import { fakeData, renderFeature, type FakeData } from "../test/feature";
import { LatestNotifications } from "./latest";
import { Notifications } from "./notifications";
import { loadNotifications } from "./load";

afterEach(cleanup);

const { t } = stringsIn("en");

const ferry = { key: "yuki-draft-ferry", text: "Booked two seats. See you at the pier!" };

/** The sentence of the failed schedule of a draft `values` names, for the scenario's reason. */
const sentence = (values: Record<string, string | number>) =>
  t("notifications.kind.scheduled_status_failed", {
    text: "",
    count: 0,
    ...values,
    instance: fakeHost,
    reason: "reply_unavailable",
  });

/** Yuki's server, the failed draft read as `shape` makes it. */
function server(shape?: (draft: ServerDraft) => ServerDraft): FakeData {
  const made = fakeData();
  if (shape !== undefined) made.fake.script("GET /drafts/{id}", { change: shape });
  return made;
}

/** The words of the Notifications screen's notification that says the scheduled post failed, once it names its draft. */
async function onScreen(made: FakeData, expected: string) {
  const reads = made.fake.script("GET /drafts/{id}");
  await loadNotifications(made.data);
  renderFeature(
    made.data,
    <PostActions onCompose={() => undefined}>
      <Notifications instance={fakeHost} defaultFilter="all" />
    </PostActions>,
  );
  const feed = await screen.findByRole("feed", { name: "Notifications" });
  const row = await waitFor(() => {
    const [found] = within(feed)
      .getAllByRole("article")
      .filter((article) => article.textContent.includes(expected));
    if (found === undefined) throw new Error(`test: no notification says "${expected}"`);
    return found;
  });
  return { row, reads };
}

const shapes: readonly [string, ((draft: ServerDraft) => ServerDraft) | undefined, Record<string, string | number>][] =
  [
    ["its text, in quotes", undefined, { draft: "text", text: ferry.text }],
    [
      "an article's title, in quotes",
      (draft) => ({
        ...draft,
        text: "## The ferry\n\nTwo seats, booked.",
        article: { title: "Saturday on the island", summary: "", tags: [], images: [] },
      }),
      { draft: "text", text: "Saturday on the island" },
    ],
    [
      "its files when it has no text",
      (draft) => ({ ...draft, text: "", media: [{ id: "m1" }, { id: "m2" }] }),
      { draft: "media", count: 2 },
    ],
    [
      "its poll when it has no text",
      (draft) => ({ ...draft, text: "", poll: { options: ["Early", "Late"], expires_in: 86400 } }),
      { draft: "poll" },
    ],
    ["nothing of it when it has no text, file or poll", (draft) => ({ ...draft, text: "" }), { draft: "other" }],
  ];

for (const [what, shape, values] of shapes)
  test(`on the Notifications screen, the notification of a failed scheduled post names ${what}`, async () => {
    const expected = sentence(values);
    const { row, reads } = await onScreen(server(shape), expected);

    expect(row.textContent).toContain(expected);
    // The draft is the one the notification tells of, read from the server.
    expect(reads.seen.length).toBeGreaterThan(0);
  });

test("a long text is quoted by its start alone", async () => {
  const long = `${ferry.text} ${"We meet by the ticket office at half past seven, coffee in hand. ".repeat(4)}`.trim();
  const made = server((draft) => ({ ...draft, text: long }));
  const start = ferry.text;
  const { row } = await onScreen(made, start);

  expect(row.textContent).toContain(`“${start}`);
  expect(row.textContent).not.toContain(long);
});

test("in the latest notifications beside the main column, the notification names the draft as on the screen", async () => {
  const made = server();
  const expected = sentence({ draft: "text", text: ferry.text });

  renderFeature(made.data, <LatestNotifications instance={fakeHost} />);

  const link = await screen.findByRole("link", { name: (name) => name.includes(expected) });
  expect(link.textContent).toContain(expected);
});

test("in the latest notifications, a draft with a poll and no text is named by its poll", async () => {
  const made = server((draft) => ({ ...draft, text: "", poll: { options: ["Early", "Late"], expires_in: 86400 } }));
  const expected = sentence({ draft: "poll" });

  renderFeature(made.data, <LatestNotifications instance={fakeHost} />);

  expect(await screen.findByRole("link", { name: (name) => name.includes(expected) })).not.toBeNull();
});
