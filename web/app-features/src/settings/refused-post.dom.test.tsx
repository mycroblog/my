// SPDX-License-Identifier: AGPL-3.0-only

// A post the automated review refused, appealed from the settings by its decision (#4390, ADR-0147 §9), which an app
// of another maker opens: the form sends the text of the post and what the moderators should know, once; an appeal
// made says where it stands; and what the server refuses says why, with what was written left to copy. Where the focus
// goes is refused-post.jsdom.test.tsx; the route and its sign-in, the app's (web/app/src/settings-account-status.dom.test.tsx).

import { describe, expect, test } from "bun:test";
import { appealLimits } from "@my/app-data";
import { waitFor } from "@testing-library/react";
import { alerts, describedBy, linesOf, main, said, screenWords, section, sendButton } from "../test/account-status";
import { commentField, drawnRefused, postField, refusedDecision, writeIn } from "../test/refused-post";

const route = "POST /hook_decisions/{id}/appeal";
const sent = "Your appeal was sent.";

/** Waits until a status of the screen says `words`. */
const says = (words: string | RegExp) =>
  waitFor(() => {
    if (!said().some((line) => (typeof words === "string" ? line === words : words.test(line))))
      throw new Error(`test: no status says ${String(words)}: ${JSON.stringify(said())}`);
  });

const fields = () => main().queryAllByRole("textbox");

/** A problem of the server of `type`, as it refuses an appeal. */
const problem = (type: string, status = 422) => ({ type, title: "This could not be done.", status }) as const;

describe("a refusal that is not appealed", () => {
  test("says that the post was refused and can be appealed once, and sends its text and the comment", async () => {
    const on = await drawnRefused();
    await postField();
    expect(linesOf(section("Appeal"))[0]).toBe(
      "This server's automated review did not accept your post. You can appeal this refusal once, and you cannot change your appeal after you send it. A moderator reads it and decides.",
    );
    const sends = on.fake.script(route);
    await writeIn(on.user, await postField(), "Just a recipe.");
    await writeIn(on.user, commentField(), "  It names no one.  ");

    await on.user.click(sendButton());

    await says(sent);
    expect(sends.seen.map((s) => s.body)).toEqual([{ status_text: "Just a recipe.", comment: "It names no one." }]);
    expect(fields()).toHaveLength(0);
    expect(screenWords()).toContain("Your appeal is waiting for a moderator's review.");
    expect(screenWords()).not.toContain("not sent");
  });

  test("leaves an empty comment out of the appeal", async () => {
    const on = await drawnRefused();
    const sends = on.fake.script(route);
    await writeIn(on.user, await postField(), "Just a recipe.");

    await on.user.click(sendButton());

    await says(sent);
    expect(sends.seen.map((s) => s.body)).toEqual([{ status_text: "Just a recipe." }]);
  });

  test("sends nothing without the post's text or with too long a comment, and says so under each field", async () => {
    const on = await drawnRefused();
    const sends = on.fake.script(route);
    const text = await postField();
    await writeIn(on.user, commentField(), "a".repeat(appealLimits.comment + 1));

    await on.user.click(sendButton());

    await waitFor(() => {
      expect(describedBy(text)).toContain("Enter the text of the post before you send the appeal.");
    });
    expect(describedBy(commentField()).join()).toContain("Shorten what you wrote to 2,000 characters or fewer.");
    expect(alerts()).toContain("The appeal was not sent. Check the field marked above.");
    expect(sends.seen).toHaveLength(0);
  });

  test("tells its owner that an appeal is written, and no more once it is sent", async () => {
    const on = await drawnRefused();
    await writeIn(on.user, await postField(), "Just a recipe.");
    await waitFor(() => {
      expect(on.told.at(-1)).toBe("unsaved:true");
    });

    await on.user.click(sendButton());

    await says(sent);
    expect(on.told.at(-1)).toBe("unsaved:false");
  });
});

describe("an appeal made", () => {
  for (const [state, line] of [
    ["pending", /^Your appeal is waiting for a moderator's review\. You will be notified of the result\./],
    ["upheld", /^A moderator reviewed your appeal and kept the refusal\./],
    ["overturned", /^A moderator reviewed your appeal and lifted the refusal\. You can post it again\.$/],
  ] as const)
    test(`that is ${state} says so, with no form`, async () => {
      await drawnRefused({
        settings: {
          hookAppeals: {
            [refusedDecision]: {
              state,
              submitted_at: "2024-01-12T12:00:00.000Z",
              ...(state === "pending" ? {} : { decided_at: "2024-01-18T12:00:00.000Z" }),
            },
          },
        },
      });

      await main().findByText(line);
      const lines = linesOf(section("Appeal"));
      expect(lines.some((l) => l.startsWith("Sent on Jan 12, 2024"))).toBe(true);
      expect(lines.some((l) => l.startsWith("Reviewed on Jan 18, 2024"))).toBe(state !== "pending");
      expect(fields()).toHaveLength(0);
    });
});

describe("an appeal the server refuses", () => {
  for (const [what, answer, words] of [
    [
      "after its deadline",
      problem("/api/v1/problems/appeal-window-closed"),
      /^The time to appeal this refusal has passed/,
    ],
    [
      "of a decision that is no such refusal",
      problem("/api/v1/problems/not-appealable"),
      /^This refusal cannot be appealed/,
    ],
    ["of another account's decision", problem("about:blank", 404), /^This refusal was not found for your account/],
  ] as const)
    test(`${what} ends the form, says why, and leaves what was written to copy`, async () => {
      const on = await drawnRefused();
      await writeIn(on.user, await postField(), "Just a recipe.");
      on.fake.script(route, { fail: answer });

      await on.user.click(sendButton());

      await says(words);
      expect(fields()).toHaveLength(0);
      expect(screenWords()).toContain("Just a recipe.");
      expect(on.told.at(-1)).toBe("unsaved:false");
    });

  test("because it was appealed elsewhere says so and shows that appeal", async () => {
    const on = await drawnRefused();
    await writeIn(on.user, await postField(), "Just a recipe.");
    await on.data.api.POST("/hook_decisions/{id}/appeal", {
      params: { path: { id: refusedDecision } },
      body: { status_text: "Just a recipe." },
    });

    await on.user.click(sendButton());

    await says(/^You have already appealed this refusal/);
    await main().findByText(/^Your appeal is waiting for a moderator's review\./);
  });

  test("because it failed keeps the form and what was written", async () => {
    const on = await drawnRefused();
    await writeIn(on.user, await postField(), "Just a recipe.");
    on.fake.script(route, { fail: 500 });

    await on.user.click(sendButton());

    await main().findByText("The appeal could not be sent. Check your connection and try again.");
    expect((await postField()).value).toBe("Just a recipe.");
  });
});

test("a screen that could not be read says so, and Try again reads it", async () => {
  let recover = () => undefined as void;
  const on = await drawnRefused({}, (fake) => {
    const failing = fake.script("GET /hook_decisions/{id}/appeal", { fail: 500 });
    recover = () => {
      failing.end();
    };
  });

  await main().findByText("Your appeal could not be loaded.");
  recover();
  await on.user.click(main().getByRole("button", { name: "Try again" }));

  await postField();
});
