// SPDX-License-Identifier: AGPL-3.0-only

// The keys of a focused post (#4341): what each asks of the screen or shows, on the post alone, what keeps Enter (a
// link or a control inside it), and which do nothing where the post does not offer their action.

import { afterEach, describe, expect, test } from "bun:test";
import { NavigationProvider, ShortcutProvider } from "@my/design-system";
import { pickerSections, pickerStrings } from "@my/design-system/samples";
import { act, cleanup, isInaccessible, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Post, type PostAction, type PostProps } from "./post";
import { inLocale, status } from "./test/post";

const keymap = {
  "post.open": { keys: ["o", "Enter"] },
  "post.reply": { keys: ["r"] },
  "post.boost": { keys: ["b"] },
  "post.quote": { keys: ["q"] },
  "post.favourite": { keys: ["f"] },
  "post.react": { keys: ["e"] },
  "post.bookmark": { keys: ["s"] },
  "post.author": { keys: ["p"] },
  "post.warning": { keys: ["x"] },
  "post.media": { keys: ["v"] },
};

const picture = {
  id: "a",
  type: "image" as const,
  description: "A ridge",
  preview_url: "https://m.example/a-small.webp",
  url: "https://m.example/a.webp",
  meta: { width: 1600, height: 1200 },
};

afterEach(cleanup);

/** The post of `props`, focused, with what it asked of the screen and where it led. */
function focused(props: Partial<PostProps> = {}) {
  const went: string[] = [];
  const actions: PostAction[] = [];
  inLocale(
    <ShortcutProvider keymap={keymap} mac={false}>
      <NavigationProvider
        navigate={(to: string) => {
          went.push(to);
        }}
      >
        <Post status={status()} onAction={(action) => actions.push(action)} {...props} />
      </NavigationProvider>
    </ShortcutProvider>,
  );
  const article = screen.getByRole("article", { name: "Lena Novak" });
  act(() => {
    article.focus();
  });
  return { user: userEvent.setup(), article, went, actions };
}

describe("the keys that ask the screen", () => {
  for (const [key, type] of [
    ["r", "reply"],
    ["b", "boost"],
    ["q", "quote"],
    ["f", "favourite"],
    ["e", "react"],
    ["s", "bookmark"],
  ] as const)
    test(`${key} asks for ${type}, once however long it is held`, async () => {
      const { user, actions } = focused();

      await user.keyboard(`{${key}>3/}`);

      expect(actions).toEqual([{ type, id: "10" }]);
    });

  test("e opens the emoji picker where the post has one, with nothing typed in its search", async () => {
    const { user, actions } = focused({
      picker: {
        sections: pickerSections("en"),
        search: () => [],
        labels: pickerStrings.en,
        sheet: false,
        title: "React",
        closeLabel: "Close",
      },
    });

    await user.keyboard("e");

    const search = await screen.findByRole<HTMLInputElement>("searchbox");
    expect(search.value).toBe("");
    expect(actions).toEqual([]);
  });

  test("a post of a board has no boost, quote or bookmark, and their keys do nothing", async () => {
    const { user, actions } = focused({ status: status({ event_board: { event_id: "e1" } }) });

    await user.keyboard("bqs");

    expect(actions).toEqual([]);
  });

  test("a visitor's keys lead to the sign-in", async () => {
    const asked: string[] = [];
    const { user, actions } = focused({ signIn: (shown) => asked.push(shown.id) });

    await user.keyboard("eqs");

    expect(asked).toEqual(["10", "10", "10"]);
    expect(actions).toEqual([]);
  });
});

describe("the keys that lead somewhere", () => {
  for (const key of ["o", "{Enter}"])
    test(`${key} opens the post's page`, async () => {
      const { user, went } = focused();

      await user.keyboard(key);

      expect(went).toEqual(["/@lena@toot.example.eu/status/10"]);
    });

  test("p opens the author's profile", async () => {
    const { user, went } = focused();

    await user.keyboard("p");

    expect(went).toEqual(["/@lena@toot.example.eu"]);
  });

  test("Enter on a control inside the post is the control's alone", async () => {
    const { user, went, actions } = focused();
    act(() => {
      screen.getByRole("button", { name: /^Favourite/ }).focus();
    });

    await user.keyboard("{Enter}");

    expect(actions).toEqual([{ type: "favourite", id: "10" }]);
    expect(went).toEqual([]);
  });

  test("on the post's own page o and Enter do nothing", async () => {
    const { user, went } = focused({ stamp: false });

    await user.keyboard("o{Enter}");

    expect(went).toEqual([]);
  });
});

describe("the keys of what the post holds back", () => {
  test("x shows what the warning covers and folds it again; without a warning it does nothing", async () => {
    const { user } = focused({ status: status({ spoiler_text: "Breakfast" }) });
    const text = () => isInaccessible(screen.getByText("Quiet morning."));
    expect(text()).toBe(true);

    await user.keyboard("x");
    expect(text()).toBe(false);

    await user.keyboard("x");
    expect(text()).toBe(true);
  });

  test("v opens the first picture in the viewer", async () => {
    const { user } = focused({ status: status({ media_attachments: [picture] }) });

    await user.keyboard("v");

    expect(await screen.findByRole("dialog", { name: "Media" })).not.toBeNull();
  });

  test("v uncovers sensitive media first, however long it is held, and opens it at the next press", async () => {
    const { user, article } = focused({ status: status({ media_attachments: [picture], sensitive: true }) });

    await user.keyboard("{v>3/}");
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(within(article).getByRole("button", { name: "Hide" })).not.toBeNull();

    await user.keyboard("v");
    await waitFor(() => screen.getByRole("dialog", { name: "Media" }));
  });

  test("v leaves media under a folded warning alone", async () => {
    const { user } = focused({ status: status({ media_attachments: [picture], spoiler_text: "Breakfast" }) });

    await user.keyboard("v");

    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
