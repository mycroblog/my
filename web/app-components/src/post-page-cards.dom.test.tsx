// SPDX-License-Identifier: AGPL-3.0-only

// What a post shows of the page of this server its text links to (ADR-0062 §21): one card at most, in place of a link
// card, and none beside media, a poll or a quote; the trailing link left out of the text only where it names the page
// of the card drawn; what the cards of an event, a post, an article and a profile say; and what a press on one does.
// What each card is by itself is page-cards.dom.test.tsx's, a voice chat room's post-room.dom.test.tsx's.

import { afterEach, describe, expect, spyOn, test } from "bun:test";
import { NavigationProvider } from "@my/design-system";
import { cleanup, fireEvent, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Post } from "./post";
import { ServerDomain } from "./post-content";
import type { PostEvent, PostLinkedAccount, PostLinkedStatus, PostStatus, PostVoiceRoom } from "./status";
import { inLocale, ken, lena, status } from "./test/post";

/** The page's address before any test of the file, which a press left to the browser would make happy-dom follow. */
const page = document.URL;
const zone = process.env["TZ"];

afterEach(() => {
  cleanup();
  if (zone === undefined) delete process.env["TZ"];
  else process.env["TZ"] = zone;
  const dom = Reflect.get(globalThis, "happyDOM") as { setURL: (url: string) => void };
  if (document.URL !== page) dom.setURL(page);
});

const mika = { ...ken, id: "3", username: "mika", acct: "mika", display_name: "Mika", emojis: [] };
const event: PostEvent = {
  id: "7",
  title: "Winter meetup",
  starts_at: "2096-11-21T12:00:00Z",
  ends_at: "2096-11-21T14:00:00Z",
  time_zone: "Asia/Tokyo",
  state: "scheduled",
  organizer: mika,
};
const linked: PostLinkedStatus = { id: "9", account: mika, excerpt: "Good morning, harbour.", sensitive: false };
const profile: PostLinkedAccount = { ...mika, note: "<p>Radio at night.</p>" };
const room: PostVoiceRoom = {
  id: "5",
  state: "open",
  name: "Morning coffee",
  host: mika,
  speakers: [],
  participants_count: 3,
};
const outside = "https://blog.example/posts/rye";
const card = { url: outside, title: "Rye bread", description: "", site_name: "blog.example", link_url: outside };
const image = { url: "https://my.example/proxy/a.webp", width: 1200, height: 600, description: "A calm sea" };

const here = (path: string) => `https://my.example${path}`;
const link = (url: string) => `<a href="${url}">${url}</a>`;
/** A text that ends with the link to `url`, and one with it in the middle. */
const ending = (url: string) => `<p>Come along</p><p>${link(url)}</p>`;
const midText = (url: string) => `<p>Look at ${link(url)} today</p>`;

/** The three pages, each with what a status holds of it, and its address in the app. */
const pages = [
  { kind: "event", fields: { event }, path: "/events/7" },
  { kind: "post", fields: { linked_status: linked }, path: "/@mika/status/9" },
  { kind: "profile", fields: { linked_account: profile }, path: "/@mika" },
] as const;

/** Lena's post of `over` read on my.example by a reader of `locale`, alone in the document, and where it was led. */
function post(over: Partial<PostStatus>, locale = "en") {
  cleanup();
  const went: string[] = [];
  inLocale(
    <NavigationProvider
      navigate={(to: string) => {
        went.push(to);
      }}
    >
      <ServerDomain value="my.example">
        <Post status={status(over)} onAction={() => undefined} />
      </ServerDomain>
    </NavigationProvider>,
    locale,
  );
  const [article] = screen.getAllByRole("article");
  if (article === undefined) throw new Error("test: the post drew no article");
  return { article, part: within(article), went };
}

const marks = [0x2060, 0x2068, 0x2069].map((mark) => String.fromCodePoint(mark));
/** `text` without the marks that isolate a name or join words, each run of spaces as one. */
const plain = (text: string) =>
  marks
    .reduce((kept, mark) => kept.replaceAll(mark, ""), text)
    .replace(/\s+/g, " ")
    .trim();

/** Where the links of the text of `article` lead: those that say an address. */
const inText = (article: HTMLElement) =>
  within(article)
    .queryAllByRole("link")
    .filter((a) => /^(?:https?:\/\/)?[a-z.]+\.example(?:\.eu)?\//.test(plain(a.textContent)))
    .map((a) => a.getAttribute("href"));

/** Which cards `article` draws, each told by a word of its own. */
const drawn = (article: HTMLElement) =>
  (
    [
      ["room", "Morning coffee"],
      ["event", "Winter meetup"],
      ["post", "Good morning, harbour."],
      ["profile", "Radio at night."],
      ["outside", "Rye bread"],
    ] as const
  )
    .filter(([, word]) => article.textContent.includes(word))
    .map(([kind]) => kind);

/** Whether `name` is a card's whose `kind` ("Event", "Post"…) is its first word, or the first after its picture's. */
const isCard = (name: string, kind: string) =>
  plain(name).startsWith(`${kind} `) || plain(name).startsWith(`${image.description} ${kind} `);

/** The card of `article`, by its `kind`. */
const cardOf = (article: HTMLElement, kind: string) =>
  within(article).getByRole("link", { name: (name) => isCard(name, kind) });

/** The accessible name of the card of a post of `over`, by its `kind`. */
function nameOf(over: Partial<PostStatus>, kind: string, locale = "en"): string {
  let found = "";
  within(post(over, locale).article).getByRole("link", {
    name: (name) => {
      if (isCard(name, kind)) found = plain(name);
      return isCard(name, kind);
    },
  });
  return found;
}

describe("which card a post draws", () => {
  for (const { kind, fields, path } of pages) {
    test(`the ${kind} of its link in place of the card of an outside page`, () => {
      expect(drawn(post({ content: ending(here(path)), ...fields, card }).article)).toEqual([kind]);
    });

    test(`no ${kind} beside media, a poll or a quote, and the link stays`, () => {
      const beside: Record<string, Partial<PostStatus>> = {
        media: {
          media_attachments: [{ id: "m", type: "image", preview_url: "https://m.example/s.webp", description: "Soup" }],
        },
        poll: {
          poll: {
            id: "p",
            expires_at: new Date(Date.now() + 86_400_000).toISOString(),
            expired: false,
            multiple: false,
            votes_count: 0,
            voters_count: 0,
            options: [
              { title: "Yes", votes_count: 0 },
              { title: "No", votes_count: 0 },
            ],
          },
        },
        quote: { quote: { state: "accepted", quoted_status: status({ id: "11", account: ken }) } },
      };
      for (const [what, over] of Object.entries(beside)) {
        const { article } = post({ content: ending(here(path)), ...fields, ...over });
        expect({ what, drawn: drawn(article), links: inText(article) }).toEqual({
          what,
          drawn: [],
          links: [here(path)],
        });
      }
    });

    test(`no ${kind} inside a quoted post, whose link stays`, () => {
      const quoted = status({ id: "11", account: ken, content: ending(here(path)), ...fields });
      const { article } = post({ quote: { state: "accepted", quoted_status: quoted } });

      expect(drawn(article)).toEqual([]);
      expect(plain(article.textContent)).toContain("Come along");
      expect(plain(article.textContent)).toContain(`my.example${path}`);
    });

    test(`the ${kind} behind a content warning exactly where the card of an outside page is`, () => {
      const outsideOne = post({ spoiler_text: "Plans", content: ending(outside), card }).article;
      const hidden = drawn(outsideOne).length === 0;
      const { article } = post({ spoiler_text: "Plans", content: ending(here(path)), ...fields });

      expect(drawn(article).length === 0).toBe(hidden);
    });
  }

  test("one alone where a status holds several", () => {
    const all = { voice_room: room, event, linked_status: linked, linked_account: profile, card };
    for (const over of [all, { ...all, voice_room: undefined }, { linked_status: linked, linked_account: profile }])
      expect(drawn(post({ content: "<p>All of them</p>", ...over }).article)).toHaveLength(1);
  });

  test("the card of an outside page where the status holds no page of this server", () => {
    expect(drawn(post({ content: ending(outside), card }).article)).toEqual(["outside"]);
  });
});

describe("the trailing link", () => {
  for (const { kind, fields, path } of pages) {
    test(`to the ${kind} of the card leaves the text, and the words before it stay`, () => {
      const { article, part } = post({ content: ending(here(path)), ...fields });

      expect(inText(article)).toEqual([]);
      expect(part.getByText("Come along")).not.toBeNull();
      expect(drawn(article)).toEqual([kind]);
    });

    test(`to the ${kind} stays in the middle of the text, and leaves its end where it is there twice`, () => {
      expect(inText(post({ content: midText(here(path)), ...fields }).article)).toEqual([here(path)]);
      const twice = post({ content: midText(here(path)) + `<p>${link(here(path))}</p>`, ...fields });
      expect(inText(twice.article)).toEqual([here(path)]);
    });

    test(`to another page stays under the card of the ${kind}`, () => {
      for (const other of [
        here("/events/8"),
        here("/@mika/status/10"),
        here("/@mio"),
        here(`${path}/more`),
        here("/tags/tea"),
        `https://other.example${path}`,
        outside,
      ]) {
        const { article } = post({ content: midText(here(path)) + `<p>${link(other)}</p>`, ...fields, card });
        expect({ other, links: inText(article), drawn: drawn(article) }).toEqual({
          other,
          links: [here(path), other],
          drawn: [kind],
        });
      }
    });

    test(`stays, and so does the post, where the card of the ${kind} cannot be drawn`, () => {
      const said = spyOn(console, "error").mockImplementation(() => undefined);
      try {
        // What no server answers, cast: a page without the account every card names.
        const broken = {
          event: { event: { ...event, organizer: undefined } },
          post: { linked_status: { ...linked, account: undefined } },
          profile: { linked_account: { ...profile, emojis: 5, avatar: 5, note: 5 } },
        }[kind] as unknown as Partial<PostStatus>;
        const { article, part } = post({ content: ending(here(path)), ...broken });

        expect(drawn(article)).toEqual([]);
        expect(part.getByText("Come along")).not.toBeNull();
        expect(inText(article)).toEqual([here(path)]);
        expect(part.getByRole("button", { name: /^Favourite/ })).not.toBeNull();
      } finally {
        said.mockRestore();
      }
    });
  }

  test("to a profile is known by its handle, in any case, with the server's domain and without", () => {
    for (const handle of ["/@mika", "/@MIKA", "/@mika@my.example", "/@Mika@MY.example"])
      expect({
        handle,
        links: inText(post({ content: ending(here(handle)), linked_account: profile }).article),
      }).toEqual({ handle, links: [] });
    expect(inText(post({ content: ending(here("/@mika@toot.example.eu")), linked_account: profile }).article)).toEqual([
      here("/@mika@toot.example.eu"),
    ]);
  });

  test("to the profile of an account of another server is known by its whole handle alone", () => {
    const linked_account = { ...lena, note: "<p>Radio at night.</p>" };
    const trailing = (path: string) => inText(post({ content: ending(here(path)), linked_account }).article);

    expect(trailing("/@lena@toot.example.eu")).toEqual([]);
    expect(trailing("/@lena")).toEqual([here("/@lena")]);
  });

  test("to a post is known by its ID, whatever the handle, and a link to its author stays", () => {
    const trailing = (path: string) => inText(post({ content: ending(here(path)), linked_status: linked }).article);

    expect(trailing("/@mika@my.example/status/9")).toEqual([]);
    expect(trailing("/@someone_else/status/9")).toEqual([]);
    expect(trailing("/@mika")).toEqual([here("/@mika")]);
  });
});

describe("a press on the card", () => {
  const kinds = { event: "Event", post: "Post", profile: "Profile" };

  for (const { kind, fields, path } of pages) {
    test(`a click opens the ${kind} in the app, and not the post around it`, () => {
      const { article, went } = post({ content: ending(here(path)), ...fields });

      // An event whose default was prevented is not the browser's to follow: `fireEvent` answers false for it.
      expect(fireEvent.click(cardOf(article, kinds[kind]))).toBe(false);
      expect(went).toEqual([path]);
    });

    test(`a click with Ctrl, Cmd or Shift, or of the middle button, on the ${kind} is the browser's`, () => {
      // happy-dom follows a link by `window.open`, and so would the post around the card.
      const opened = spyOn(window, "open").mockImplementation(() => null);
      try {
        const presses = {
          ctrl: (target: Element) => fireEvent.click(target, { ctrlKey: true }),
          cmd: (target: Element) => fireEvent.click(target, { metaKey: true }),
          shift: (target: Element) => fireEvent.click(target, { shiftKey: true }),
          middle: (target: Element) =>
            fireEvent(target, new MouseEvent("auxclick", { bubbles: true, cancelable: true, button: 1 })),
        };
        for (const [how, press] of Object.entries(presses)) {
          const { article, went } = post({ content: ending(here(path)), ...fields });

          expect({ how, browsers: press(cardOf(article, kinds[kind])), went }).toEqual({
            how,
            browsers: true,
            went: [],
          });
        }
        expect(opened.mock.calls.map(([url]) => String(url)).filter((url) => !url.endsWith(path))).toEqual([]);
      } finally {
        opened.mockRestore();
      }
    });

    test(`the keyboard reaches the ${kind} once, and Enter opens it`, async () => {
      const user = userEvent.setup();
      const { article, went } = post({ content: ending(here(path)), ...fields });
      const target = cardOf(article, kinds[kind]);

      let stops = 0;
      for (let i = 0; i < 20; i += 1) {
        await user.tab();
        if (document.activeElement === document.body) break;
        if (target.contains(document.activeElement)) {
          stops += 1;
          await user.keyboard("{Enter}");
        }
      }

      expect(stops).toBe(1);
      expect(went).toEqual([path]);
    });
  }
});

describe("an event's card", () => {
  test("says its date in the reader's zone, and the time in its own, with no second time where they are one", () => {
    // 12:00 in UTC: 4 AM in Los Angeles, 9 PM in Tokyo.
    process.env["TZ"] = "America/Los_Angeles";
    const there = nameOf({ event }, "Event");
    expect(there).toMatch(/Nov 21, 4:00 – 6:00 AM/);
    expect(there).toMatch(/9:00 PM \(Tokyo\)/);

    const own = nameOf({ event: { ...event, time_zone: "America/Los_Angeles" } }, "Event");
    expect(own).toMatch(/Nov 21, 4:00 – 6:00 AM/);
    expect(own).not.toMatch(/\(/);
  });

  test("says that it was cancelled, that it ended or that its date is polled, and nothing for one ahead", () => {
    const past = { starts_at: "2025-01-01T10:00:00Z", ends_at: "2025-01-01T12:00:00Z" };
    const states = (over: Partial<PostEvent>) => {
      const { part } = post({ event: { ...event, ...over } });
      return ["Cancelled", "Ended", "Date to be decided"].filter((word) => part.queryByText(word) !== null);
    };

    expect(states({})).toEqual([]);
    expect(states({ state: "canceled" })).toEqual(["Cancelled"]);
    expect(states({ ...past, state: "canceled" })).toEqual(["Cancelled"]);
    expect(states(past)).toEqual(["Ended"]);
    // The dates of a poll are not the event's: neither a time nor an end is said of them.
    expect(states({ ...past, state: "unscheduled" })).toEqual(["Date to be decided"]);
    expect(nameOf({ event: { ...event, state: "unscheduled" } }, "Event")).not.toMatch(/\d/);
  });

  test("says no place, even of an answer that would hold one", () => {
    // A member no specification holds, cast: the card is not to say it if one came.
    const placed = { ...event, places: [{ kind: "physical", name: "Harbour hall", address: "Pier 4" }] } as PostEvent;
    const { article } = post({ content: ending(here("/events/7")), event: placed });

    expect(article.textContent).not.toMatch(/Harbour hall|Pier 4/);
  });

  test("speaks of its organizer as the organizer, in en and ja, and of one the reader may not see", () => {
    const gone = { ...mika, username: "", acct: "", display_name: "", unavailable: true };

    expect(nameOf({ event }, "Event")).toEndWith(" By Mika");
    expect(nameOf({ event }, "イベント", "ja")).toEndWith(" 主催: Mika");
    expect(nameOf({ event: { ...event, organizer: gone } }, "Event")).toEndWith(" By an unavailable account");
    expect(nameOf({ event: { ...event, organizer: gone } }, "イベント", "ja")).toEndWith(
      " 主催: 表示できないアカウント",
    );
  });
});

describe("a post's card", () => {
  const over = (more: Partial<PostLinkedStatus>) => ({ linked_status: { ...linked, ...more } });

  test("reads as a link to a post by its author, and not as a quote of it", () => {
    const { article, part } = post(over({}));

    expect(nameOf(over({}), "Post")).toBe("Post Good morning, harbour. by Mika");
    expect(nameOf(over({}), "投稿", "ja")).toBe("投稿 Good morning, harbour. 著者: Mika");
    expect(within(article).queryAllByRole("article")).toEqual([]);
    expect(part.queryAllByRole("blockquote")).toEqual([]);
  });

  test("says its content warning alone, with nothing of what is behind it", () => {
    const warned = over({ excerpt: "", content_warning: "The finale", sensitive: true });

    expect(nameOf(warned, "Post")).toBe("Post The finale by Mika");
    expect(part(warned)).toEqual([]);
  });

  test("says that its media are sensitive, with its text and without, and shows none", () => {
    expect(nameOf(over({ sensitive: true }), "Post")).toBe("Post Good morning, harbour. Sensitive media by Mika");
    expect(nameOf(over({ excerpt: "", sensitive: true }), "Post")).toBe("Post Sensitive media by Mika");
    expect(nameOf(over({ sensitive: true }), "投稿", "ja")).toContain("センシティブなメディア");
    expect(part(over({ sensitive: true }))).toEqual([]);
  });

  test("shows one picture, with its text and without", () => {
    expect(part(over({ image }))).toEqual([image.url]);
    expect(part(over({ image, excerpt: "" }))).toEqual([image.url]);
    expect(nameOf(over({ image, excerpt: "" }), "Post")).toEndWith("by Mika");
  });

  test("covers its picture in a post that is sensitive", () => {
    expect(part({ ...over({ image }), sensitive: true })).toEqual([]);
  });

  test("of an article says its title and its summary, and calls it an article in en and ja", () => {
    const article = over({ title: "Five years", excerpt: "What it cost.", image });

    expect(nameOf(article, "Article")).toBe("A calm sea Article Five years What it cost. by Mika");
    expect(nameOf(over({ title: "Five years", excerpt: "" }), "Article")).toBe("Article Five years by Mika");
    expect(nameOf(article, "記事", "ja")).toContain("Five years");
    expect(part(article)).toEqual([image.url]);
  });

  test("shows markup in its texts as the characters it is", () => {
    const marked = over({ title: "<b>Bold</b>", excerpt: "<img src=x> & co" });

    expect(nameOf(marked, "Article")).toBe("Article <b>Bold</b> <img src=x> & co by Mika");
    expect(part(marked)).toEqual([]);
  });

  /** The addresses of the pictures the post of `fields` shows, but for its author's avatar. */
  function part(fields: Partial<PostStatus>): (string | null)[] {
    return Array.from(post(fields).article.getElementsByTagName("img"), (img) => img.getAttribute("src")).filter(
      (src) => src !== mika.avatar?.small.url,
    );
  }
});

describe("a profile's card", () => {
  const of = (note: string) => ({ linked_account: { ...mika, note } });

  test("says the name and the whole handle, and the bio or nothing for none", () => {
    expect(nameOf(of("<p>Radio at night.</p>"), "Profile")).toBe("Profile Mika @mika@my.example Radio at night.");
    expect(nameOf(of(""), "Profile")).toBe("Profile Mika @mika@my.example");
    expect(nameOf(of("<p></p>"), "Profile")).toBe("Profile Mika @mika@my.example");
    expect(nameOf(of(""), "プロフィール", "ja")).toBe("プロフィール Mika @mika@my.example");
  });

  test("says the bio as plain text: its links are no links, its markup draws nothing, and its escapes are characters", () => {
    const note =
      '<p>Tea &amp; <a href="https://books.example/x">books</a> &lt;b&gt;bold&lt;/b&gt;</p>' +
      '<p>Slowly<br>on purpose</p><img src="https://track.example/p.gif">';
    const { article, part } = post(of(note));

    expect(nameOf(of(note), "Profile")).toEndWith("Tea & books <b>bold</b> Slowly on purpose");
    expect(part.queryByRole("link", { name: "books" })).toBeNull();
    expect(article.innerHTML).not.toContain("track.example");
    expect(article.innerHTML).not.toContain("books.example");
  });
});
