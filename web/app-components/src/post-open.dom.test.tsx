// SPDX-License-Identifier: AGPL-3.0-only

// A post's text opens the post's own page (#3959), and so does Show thread in its more menu (#3960): where each leads,
// what keeps its own press (a link, a mention, a hashtag, a selection, a modifier as on a link), and where neither is
// offered (the post's own page, a moderator's review). The navigation is the screen's, given through the design
// system's NavigationProvider; what a press inside the text that the part does not know of does is content.dom.test.tsx's.

import { afterEach, describe, expect, test } from "bun:test";
import { NavigationProvider } from "@my/design-system";
import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Post, type PostAction, type PostProps } from "./post";
import { inLocale, ken, status, type Part } from "./test/post";

/** The page's address before any test of the file, which a press the part leaves to the browser makes happy-dom follow. */
const page = document.URL;

afterEach(() => {
  cleanup();
  window.getSelection()?.removeAllRanges();
  const dom = Reflect.get(globalThis, "happyDOM") as { setURL: (url: string) => void };
  if (document.URL !== page) dom.setURL(page);
});

/** Lena's post's own page. */
const lenaPost = "/@lena@toot.example.eu/status/10";

/**
 * The post of `props` under the screen's navigation, for a reader of `locale`: its article, its text, the addresses
 * the screen was asked to open in place, and the actions the post asked of the screen.
 */
function opening(props: Partial<PostProps> = {}, locale = "en") {
  cleanup();
  const went: string[] = [];
  const actions: PostAction[] = [];
  inLocale(
    <NavigationProvider
      navigate={(to: string) => {
        went.push(to);
      }}
    >
      <Post status={status()} onAction={(action) => actions.push(action)} {...props} />
    </NavigationProvider>,
    locale,
  );
  const [article] = screen.getAllByRole("article");
  if (article === undefined) throw new Error("test: the post drew no article");
  return { article, part: within(article), text: within(article).getByText("Quiet morning."), went, actions };
}

/** The address of the time's link of the post, which leads to its page. */
const timeOf = (article: HTMLElement) =>
  within(article)
    .getAllByRole("link")
    .find((link) => within(link).queryAllByRole("time").length > 0);

describe("the text of a post in a timeline", () => {
  test("a click on it opens the post's own page, where its time's link leads", () => {
    const { article, text, went } = opening();

    fireEvent.click(text);

    expect(went).toEqual([lenaPost]);
    expect(timeOf(article)?.getAttribute("href")).toBe(lenaPost);
  });

  test("a tap on it opens the page too", async () => {
    const user = userEvent.setup();
    const { text, went } = opening();

    await user.pointer({ keys: "[TouchA]", target: text });

    expect(went).toEqual([lenaPost]);
  });

  test("the text of a boost opens the boosted post's page, not the boost's", () => {
    const { text, went } = opening({ status: status({ id: "20", account: ken, boost: status() }) });

    fireEvent.click(text);

    expect(went).toEqual([lenaPost]);
  });

  test("a link, a mention and a hashtag in the text keep their own press, and open no page of the post", () => {
    const { part, went } = opening({
      status: status({
        content:
          '<p>Quiet morning. <a href="https://blog.example/rye">the recipe</a> ' +
          '<span class="h-card"><a href="https://mstdn.example.jp/@mika" class="u-url mention">@<span>mika</span></a></span> ' +
          '<a href="https://toot.example.eu/tags/tea" class="mention hashtag" rel="tag">#<span>tea</span></a></p>',
        mentions: [{ id: "3", username: "mika", acct: "mika@mstdn.example.jp", url: "https://mstdn.example.jp/@mika" }],
      }),
    });

    // The browser's own following of a link, which happy-dom would make over the network, once the page heard the click.
    const follow = (event: Event) => {
      event.preventDefault();
    };
    window.addEventListener("click", follow);
    try {
      for (const name of ["the recipe", /mika/, /tea/]) fireEvent.click(part.getByRole("link", { name }));
    } finally {
      window.removeEventListener("click", follow);
    }

    expect(went).not.toContain(lenaPost);
  });

  test("a click that ends a selection of the text opens nothing; once the selection is gone, a click opens the page", () => {
    const { text, went } = opening();
    const selection = window.getSelection();
    if (selection === null) throw new Error("test: the document has no selection");
    const range = document.createRange();
    range.selectNodeContents(text);
    selection.removeAllRanges();
    selection.addRange(range);

    fireEvent.click(text);
    expect(went).toEqual([]);

    selection.removeAllRanges();
    fireEvent.click(text);
    expect(went).toEqual([lenaPost]);
  });

  test("a middle click on the text opens nothing", () => {
    const { text, went } = opening();

    fireEvent.mouseDown(text, { button: 1 });
    fireEvent.mouseUp(text, { button: 1 });
    fireEvent(text, new MouseEvent("auxclick", { bubbles: true, cancelable: true, button: 1 }));

    expect(went).toEqual([]);
    expect(document.URL).toBe(page);
  });

  for (const modifier of ["ctrlKey", "metaKey", "shiftKey"] as const)
    test(`a click with ${modifier} on the text does what it does on the time's link`, () => {
      const viaTime = opening();
      const time = timeOf(viaTime.article);
      if (time === undefined) throw new Error("test: the post has no time's link");
      fireEvent.click(time, { [modifier]: true });
      const byTime = { went: viaTime.went, url: document.URL };
      (Reflect.get(globalThis, "happyDOM") as { setURL: (url: string) => void }).setURL(page);

      const viaText = opening();
      fireEvent.click(viaText.text, { [modifier]: true });

      expect({ went: viaText.went, url: document.URL }).toEqual(byTime);
    });

  test("a click with Ctrl or Shift leaves the page to the browser, opening nothing in place", () => {
    for (const modifier of ["ctrlKey", "shiftKey"] as const) {
      const { text, went } = opening();
      fireEvent.click(text, { [modifier]: true });

      expect(went).toEqual([]);
    }
  });

  test("a pointer over the text says it may be pressed", () => {
    const { article, text } = opening();

    const pointer = text.closest(".cursor-pointer");
    expect(pointer !== null && article.contains(pointer)).toBe(true);
  });

  test("a press on the text shows the post pressed until the pointer lifts or the browser takes it", () => {
    const { article, text } = opening();
    expect(article.hasAttribute("data-pressed")).toBe(false);

    fireEvent.pointerDown(text, { button: 0 });
    expect(article.hasAttribute("data-pressed")).toBe(true);
    fireEvent.pointerUp(window);
    expect(article.hasAttribute("data-pressed")).toBe(false);

    fireEvent.pointerDown(text, { button: 0 });
    fireEvent.pointerCancel(window);
    expect(article.hasAttribute("data-pressed")).toBe(false);
  });

  test("the text adds no tab stop: the keyboard reaches the post's page by its time's link", async () => {
    const user = userEvent.setup();
    const { article, text } = opening();

    const stops: Element[] = [];
    for (let i = 0; i < 20; i++) {
      await user.tab();
      const focused = document.activeElement;
      if (focused === null || focused === document.body || stops.includes(focused)) break;
      stops.push(focused);
    }

    expect(stops).toContain(timeOf(article) as Element);
    expect(stops.filter((stop) => stop !== article && stop.contains(text))).toEqual([]);
    expect(text.closest("[tabindex]") === null || text.closest("[tabindex]") === article).toBe(true);
  });
});

describe("where the text leads nowhere", () => {
  for (const [where, props] of [
    ["on the post's own page", { stamp: false }],
    ["in a moderator's review", { review: true }],
  ] as const)
    test(`${where}, a click on the text opens nothing, and neither the pointer nor a press says it may`, () => {
      const { article, text, went } = opening(props);

      fireEvent.click(text);
      expect(went).toEqual([]);

      const pointer = text.closest(".cursor-pointer");
      expect(pointer === null || !article.contains(pointer)).toBe(true);
      fireEvent.pointerDown(text, { button: 0 });
      expect(article.hasAttribute("data-pressed")).toBe(false);
      fireEvent.pointerUp(window);
    });
});

describe("Show thread in the more menu", () => {
  /** The words of the more menu's items, once open. */
  const itemsOf = async (part: Part, user: ReturnType<typeof userEvent.setup>) => {
    await user.click(part.getByRole("button", { name: "More" }));
    return within(await screen.findByRole("menu")).getAllByRole("menuitem");
  };

  test("choosing it opens the post's own page, and asks the screen for nothing else", async () => {
    const user = userEvent.setup();
    const { part, went, actions } = opening();

    await user.click(part.getByRole("button", { name: "More" }));
    await user.click(await screen.findByRole("menuitem", { name: "Show thread" }));

    expect(went).toEqual([lenaPost]);
    expect(actions).toEqual([]);
  });

  test("a reader without an account has it too, and it opens the page rather than the sign-in", async () => {
    const user = userEvent.setup();
    const asking: string[] = [];
    const { part, went } = opening({ signIn: (pressed) => asking.push(pressed.id) });

    await user.click(part.getByRole("button", { name: "More" }));
    await user.click(await screen.findByRole("menuitem", { name: "Show thread" }));

    expect(went).toEqual([lenaPost]);
    expect(asking).toEqual([]);
  });

  test("the reader's own post has it too, after the bookmark", async () => {
    const user = userEvent.setup();
    const { part } = opening({ own: true });

    const names = (await itemsOf(part, user)).map((item) => item.textContent);

    expect(names.indexOf("Show thread")).toBe(names.indexOf("Bookmark") + 1);
  });

  test("on the post's own page it is not listed", async () => {
    const user = userEvent.setup();
    const { part } = opening({ stamp: false });

    const names = (await itemsOf(part, user)).map((item) => item.textContent);

    expect(names).toContain("Copy link");
    expect(names).not.toContain("Show thread");
  });

  test("in a moderator's review it is not listed", async () => {
    const user = userEvent.setup();
    const { part } = opening({ review: true });

    const more = part.queryByRole("button", { name: "More" });
    if (more !== null) {
      await user.click(more);
      expect(screen.queryByRole("menuitem", { name: "Show thread" })).toBeNull();
    }
    expect(screen.queryAllByText("Show thread")).toEqual([]);
  });

  test("it reads in every locale of the app, in en and ja and translated in the others", async () => {
    const user = userEvent.setup();
    const shown = new Map<string, string>();
    for (const locale of ["en", "ja", "de", "es", "fr", "pt-BR", "zh-CN", "zh-TW"]) {
      const { part, went } = opening({}, locale);
      // The more button is the last of the actions that open a menu, after the boost's.
      const more = part.getAllByRole("button", { expanded: false }).at(-1);
      if (more === undefined) throw new Error(`test: the post has no more menu in ${locale}`);
      await user.click(more);
      // Another's post's items: its link, its original page, sharing, the bookmark, then Show thread, last.
      const items = within(await screen.findByRole("menu")).getAllByRole("menuitem");
      const item = items.at(-1);
      expect(items).toHaveLength(5);
      shown.set(locale, item?.textContent.trim() ?? "");
      if (item !== undefined) await user.click(item);
      expect(went).toEqual([lenaPost]);
    }

    expect(shown.get("en")).toBe("Show thread");
    for (const [locale, words] of shown) {
      if (locale === "en") continue;
      expect({ locale, translated: words !== "" && words !== "Show thread" && !/[.{}]/.test(words) }).toEqual({
        locale,
        translated: true,
      });
    }
  });
});
