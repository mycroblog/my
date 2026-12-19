// SPDX-License-Identifier: AGPL-3.0-only

// The refetch of one URL's link card in the administration (#4145, ADR-0062 §6), on the fake API, as what follows a
// press and what each answer makes of the screen: a URL sent by Enter and by the button, whose result goes from waiting
// to the new card by itself, in a live region that was there before; why a fetch failed, each reason in its words, with
// the card that stays or that there is none, and when; a URL the server refuses, under its field with the focus on it,
// and a request that failed for another reason, which the field is not blamed for; when the screen reads again and when
// it stops, on a clock of the test's; the URL in the address; and the posts the app holds, which show the new card. Who
// the entry opens to is admin.dom.test.tsx's and operations-actions.dom.test.tsx's; which copies of a post take the new
// card, app-data's link-card-refetch.test.ts's; its line of the audit log, audit-log.dom.test.tsx's.

import type { LinkCardRefetch } from "@my/app-data";
import { scenario, type FakeApi, type FakeOptions } from "@my/e2e/fake";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, onTestFinished, setSystemTime, test } from "bun:test";
import { main, renderApp, words, type TestApp } from "./test/app";
import { fakeApp } from "./test/server";

type On = ReturnType<typeof fakeApp>;

/** A server whose link cards are on, as hana, its administrator, reads it. */
const server = (options: FakeOptions = {}) => fakeApp({ viewer: "hana", about: { linkCards: "obeys" }, ...options });

/** The URL of the fake's link card of `key`, as a post links it. */
const urlOf = (fake: FakeApi, key: string) => decodeURIComponent(fake.operations.id(`link:${key}`));

/** The address of the screen for `url`, or for none. */
const addressOf = (url?: string) => `/admin/link-cards${url === undefined ? "" : `?url=${encodeURIComponent(url)}`}`;

const field = () => main().getByRole<HTMLInputElement>("textbox", { name: "URL of the link" });
const outcome = () => words(main().getByRole("status"));

/** Waits until the app has no read on its way, and some turns more for what the answer changed to be drawn. */
async function settled(app: TestApp) {
  await waitFor(() => {
    if (app.data.queryClient.isFetching() > 0) throw new Error("test: the screen's reads are on their way");
  });
  for (let turn = 0; turn < 5; turn += 1) await new Promise((resolve) => setTimeout(resolve, 0));
}

/** The app at the screen for the link card of `key` on `on`, once it is read. */
async function atCard(on: On, key: string) {
  const app = await renderApp(addressOf(urlOf(on.fake, key)), { on });
  await settled(app);
  return app;
}

/** Writes `url` into the field in place of what it holds. */
async function write(app: TestApp, url: string) {
  await app.user.clear(field());
  await app.user.click(field());
  await app.user.paste(url);
}

const press = (app: TestApp) => app.user.click(main().getByRole("button", { name: "Fetch again" }));

/** Waits until the live region of the screen says words that start with `start`. */
const says = (start: string) =>
  waitFor(() => {
    if (!outcome().startsWith(start)) throw new Error(`test: the screen says ${outcome()}`);
  });

/** What describes the field: the words of the elements its `aria-describedby` names. */
const described = () =>
  (field().getAttribute("aria-describedby") ?? "").split(" ").flatMap((id) => {
    const part = document.getElementById(id);
    return part === null ? [] : [words(part)];
  });

/** The facts under the card, by term. */
const facts = () =>
  Object.fromEntries(
    main()
      .getAllByRole("term")
      .map((term) => [words(term), words(term.nextElementSibling ?? term)]),
  );

/** The words of the links of the screen that lead to `url`: the card in posts, where there is one. */
const cards = (url: string) =>
  main()
    .queryAllByRole("link")
    .filter((link) => link.getAttribute("href") === url)
    .map(words);

/** The moment the test's clock starts at. */
const noon = Date.UTC(2031, 4, 20, 12);

/**
 * The test's clock in place of the wall's, for what the app repeats every second or more: `pass(app, seconds)` moves
 * it, runs each repeat when it is due, and waits for what it read. `timesOf(read)` is when each of the requests that
 * `read` counts from now on came, in seconds since the clock started. Start it before the server is made.
 */
function testClock() {
  let now = noon;
  const tell = (time: number) => {
    now = time;
    setSystemTime(new Date(now));
  };
  tell(noon);
  const repeat = globalThis.setInterval;
  const giveUp = globalThis.clearInterval;
  const held = new Map<unknown, { ms: number; due: number; come: () => void }>();
  const holding = ((handler: TimerHandler, ms?: number, ...rest: unknown[]) => {
    if (typeof handler !== "function" || ms === undefined || ms < 1000) return repeat(handler, ms, ...rest);
    // A timer that never comes stands for the held one: what gives it up gives up the held repeat.
    const timer = repeat(() => undefined, 2 ** 31 - 1);
    held.set(timer, {
      ms,
      due: now + ms,
      come: () => {
        (handler as (...given: unknown[]) => void)(...rest);
      },
    });
    return timer;
  }) as typeof setInterval;
  globalThis.setInterval = Object.assign(holding, repeat);
  globalThis.clearInterval = ((timer?: Parameters<typeof clearInterval>[0]) => {
    held.delete(timer);
    giveUp(timer);
  }) as typeof clearInterval;
  onTestFinished(() => {
    for (const timer of held.keys()) giveUp(timer as Parameters<typeof clearInterval>[0]);
    globalThis.setInterval = repeat;
    globalThis.clearInterval = giveUp;
    setSystemTime();
  });
  const followed: { seen: readonly unknown[]; from: number; times: number[] }[] = [];
  return {
    timesOf: (read: { seen: readonly unknown[] }): readonly number[] => {
      const times: number[] = [];
      followed.push({ seen: read.seen, from: read.seen.length, times });
      return times;
    },
    pass: async (app: TestApp, seconds: number) => {
      const end = now + seconds * 1000;
      for (;;) {
        const [next] = [...held.values()].filter(({ due }) => due <= end).toSorted((a, b) => a.due - b.due);
        if (next === undefined) break;
        tell(next.due);
        next.due += next.ms;
        next.come();
        await settled(app);
        for (const { seen, from, times } of followed)
          while (times.length < seen.length - from) times.push((now - noon) / 1000);
      }
      tell(end);
    },
  };
}

// A URL sent.

for (const [how, send] of [
  ["Enter", (app: TestApp) => app.user.keyboard("{Enter}")],
  ["the button", press],
] as const)
  test(`${how} sends the URL, whose result goes from waiting to the new card by itself, in a live region there before`, async () => {
    const clock = testClock();
    const on = server();
    const url = urlOf(on.fake, "none");
    const sent = on.fake.script("POST /admin/link_cards/refetch");
    const app = await renderApp(addressOf(), { on });
    const region = main().getByRole("status");
    expect(words(region)).toBe("");

    await write(app, url);
    await send(app);

    await says("Waiting for the refetch to finish");
    expect(sent.seen.map(({ body }) => body)).toEqual([{ url }]);
    expect(app.path()).toBe(addressOf(url));
    expect(cards(url)).toEqual([]);

    await clock.pass(app, 3);

    await says("The card was replaced");
    expect(cards(url)).toHaveLength(1);
    expect(cards(url)[0]).toContain("Winter menu");
    expect([region.isConnected, main().getByRole("status") === region]).toEqual([true, true]);
    expect(sent.seen).toHaveLength(1);
  });

// Why a fetch failed.

type Failure = NonNullable<LinkCardRefetch["failure"]>;

/** What the screen says of each reason the API names; a reason the specification adds fails `web:typecheck`. */
const reasons: Record<Failure, string> = {
  unreachable:
    "The site could not be reached, or its address is not one this server connects to. Check that the page opens, then fetch again.",
  http_status: "The page answered with the status 418. Check that it opens without signing in, then fetch again.",
  unreadable: "The URL gave no HTML page that the server can read, and a card is made from one.",
  no_title: "The page gives no title, and a card needs one.",
  robots_txt:
    "The robots.txt of the site, or of one it redirects to, refuses the fetch, so the link gets no card. To fetch it anyway, set that domain to Ignore robots.txt in Link card domains.",
  robots_txt_unreadable:
    "The robots.txt of the site, or of one it redirects to, could not be read, so the page was not fetched. Fetch again later.",
  domain_rule:
    "A rule in Link card domains stops the fetch from the site, or from one it redirects to. Remove that rule, then fetch again.",
  domain_suspended:
    "The domain of the site, or of one it redirects to, is suspended. Lift that action in Domain actions, then fetch again.",
  held_back: "The limits on requests to the site held the fetch back until the server gave up. Fetch again later.",
  internal: "This server could not finish the fetch. Fetch again later.",
};

/** The screen on a fetch that failed as `failure`, with the page's status where it has one, for a link with no card. */
async function failedAs(failure: Failure, status?: number, on = server()) {
  on.fake.script("GET /admin/link_cards", {
    change: ({ refetch, ...card }) => ({
      ...card,
      refetch: {
        state: "failed" as const,
        requested_at: refetch?.requested_at ?? "",
        finished_at: refetch?.finished_at ?? "",
        failure,
        ...(status === undefined ? {} : { http_status: status }),
      },
    }),
  });
  await atCard(on, "none");
}

/** The entries of the staff's screens, each by the name and the address of the link to it. */
const linkCardDomains = ["Link card domains", "/admin/link-card-domains"];
const domainActions = ["Domain actions", "/moderation/domain-actions"];

/** The screen where each reason is dealt with, where one is. */
const remedies: Partial<Record<Failure, string[]>> = {
  robots_txt: linkCardDomains,
  domain_rule: linkCardDomains,
  domain_suspended: domainActions,
};

/** The links of the screen, each as its name and where it leads; a link without a card has no other link there. */
const links = () =>
  main()
    .queryAllByRole("link")
    .map((link) => [words(link), link.getAttribute("href")]);

for (const [failure, sentence] of Object.entries(reasons) as [Failure, string][])
  test(`a fetch that failed as ${failure} says so, and leads to the screen that deals with it alone`, async () => {
    await failedAs(failure, failure === "http_status" ? 418 : undefined);

    expect(outcome()).toStartWith(`No card could be made${sentence}`);
    const remedy = remedies[failure];
    expect(links()).toEqual(remedy === undefined ? [] : [remedy]);
  });

for (const [status, signIn] of [
  [403, true],
  [404, true],
  [428, true],
  [429, false],
  [499, true],
  [500, false],
  [503, false],
] as const)
  test(`a page that answered ${String(status)} is ${signIn ? "to be checked signed out" : "to be fetched later"}, its status named`, async () => {
    await failedAs("http_status", status);

    expect(outcome()).toContain(String(status));
    expect([/signing in/.test(outcome()), /later/.test(outcome())]).toEqual([signIn, !signIn]);
  });

for (const failure of ["robots_txt", "domain_rule"] as const)
  test(`a reader who may not change the rules is led to no screen by ${failure}, and is told why it failed`, async () => {
    const on = server();
    on.fake.script("GET /accounts/verify_credentials", {
      change: (account) => ({
        ...account,
        permissions: account.permissions.filter((permission) => permission !== "manage_settings"),
      }),
    });
    await failedAs(failure, undefined, on);

    expect(outcome()).toStartWith(`No card could be made${reasons[failure]}`);
    expect(links()).toEqual([]);
  });

test("a failed fetch shows the card that stays, when it was fetched, and when the fetch failed", async () => {
  testClock();
  const on = server();
  const url = urlOf(on.fake, "kept");
  on.fake.script("GET /admin/link_cards", {
    change: ({ refetch, ...card }) => ({
      ...card,
      ...(refetch === undefined
        ? {}
        : { refetch: { ...refetch, finished_at: new Date(noon + 2 * 60_000).toISOString() } }),
    }),
  });
  await atCard(on, "kept");

  expect(outcome()).toStartWith("The card was not replaced");
  expect(cards(url)).toHaveLength(1);
  expect(cards(url)[0]).toContain("Fishing boats returning to the inner harbour");
  expect(facts()).toMatchObject({ Fetched: "May 9, 2031, 12:00 PM", "Refetch failed": "May 20, 2031, 12:02 PM" });
});

test("a failed fetch of a link without a card says that posts show none, and when the fetch failed", async () => {
  testClock();
  const on = server();
  await atCard(on, "none");

  expect(main().getByText("Posts show this link without a card.")).toBeDefined();
  expect(cards(urlOf(on.fake, "none"))).toEqual([]);
  expect(facts()).toHaveProperty("Refetch failed", "May 20, 2031, 12:00 PM");
  expect(facts()).not.toHaveProperty("Fetched");
});

// What the server refuses.

const unknown =
  "No post on this server has a card for this URL. Copy the whole URL of the first link in the post, with everything after the ?.";

for (const [what, options, fail, sentence] of [
  ["a URL of no post (404)", {}, undefined, unknown],
  ["what is no URL (400)", {}, 400, unknown],
  [
    "a refetch while link cards are off (422)",
    { about: {} },
    undefined,
    "Link cards are off. Turn on Cards for links in Server settings, then fetch again.",
  ],
] as const)
  test(`${what} is refused under the field, with the focus on it`, async () => {
    const on = server(options);
    const sent = on.fake.script("POST /admin/link_cards/refetch", fail === undefined ? {} : { fail });
    const app = await renderApp(addressOf(), { on });

    await write(app, "https://nowhere.test/page");
    await press(app);

    await waitFor(() => {
      if (field().getAttribute("aria-invalid") !== "true") throw new Error("test: the field is not marked");
      if (app.focused() !== field()) throw new Error("test: the focus is not on the field");
    });
    expect(described()).toContain(sentence);
    expect(field().value).toBe("https://nowhere.test/page");
    expect(sent.seen).toHaveLength(1);
    expect([outcome(), screen.queryAllByRole("alert").map(words)]).toEqual(["", []]);
  });

for (const [fail, sentence] of [
  [403, "Your account no longer has the permission for this screen."],
  [429, "The refetch could not be started."],
  [500, "The refetch could not be started."],
  ["network", "The refetch could not be started."],
] as const)
  test(`a request that failed (${String(fail)}) says so, and not that the URL is refused`, async () => {
    const on = server();
    const url = urlOf(on.fake, "kept");
    on.fake.script("POST /admin/link_cards/refetch", { fail });
    const app = await renderApp(addressOf(), { on });

    await write(app, url);
    await press(app);

    await waitFor(() => {
      const alerts = screen.queryAllByRole("alert").map(words);
      if (!alerts.some((alert) => alert.startsWith(sentence)))
        throw new Error(`test: the alerts say ${alerts.join(" / ")}`);
    });
    expect(field().getAttribute("aria-invalid")).not.toBe("true");
    expect(words(screen.getByRole("main"))).not.toContain("No post on this server");
    expect(field().value).toBe(url);
  });

test("a card that could not be read is not a refusal of its URL, and Try again reads it", async () => {
  const on = server();
  const failing = on.fake.script("GET /admin/link_cards", { fail: 500 });
  const app = await atCard(on, "plain");
  const alert = main().getByRole("alert");
  expect(words(alert)).toStartWith("The card could not be loaded.");
  expect(field().getAttribute("aria-invalid")).not.toBe("true");

  failing.end();
  await app.user.click(within(alert).getByRole("button", { name: "Try again" }));

  await says("The card was replaced");
  expect(main().queryAllByRole("alert")).toHaveLength(0);
});

// Reading again while the refetch waits.

describe("while the refetch waits, the screen reads it again", () => {
  /** The screen on the fake's card of `key` at the clock's start, and when it reads the card after its first read. */
  async function reading(key: string) {
    const clock = testClock();
    const on = server();
    const reads = on.fake.script("GET /admin/link_cards");
    const app = await atCard(on, key);
    expect(reads.seen).toHaveLength(1);
    return { app, on, times: clock.timesOf(reads), pass: (seconds: number) => clock.pass(app, seconds) };
  }

  test("every 3 seconds in the first minute, then every 30", async () => {
    const { times, pass } = await reading("waiting");

    await pass(180);

    expect(times).toEqual([...Array.from({ length: 20 }, (_, i) => 3 * (i + 1)), 90, 120, 150, 180]);
    expect(outcome()).toStartWith("Waiting for the refetch to finish");
  });

  test("not before the time the server tries again at, which it says", async () => {
    const { times, pass } = await reading("held");
    expect(outcome()).toContain("May 20, 2031, 12:12 PM");

    await pass(12 * 60 - 1);
    expect(times).toEqual([]);

    await pass(1);
    expect(times).toEqual([12 * 60]);
  });

  for (const fail of [500, "network"] as const)
    test(`and goes on after a failure (${String(fail)}), keeping what it shows, until the new card is there`, async () => {
      const { app, on, times, pass } = await reading("none");
      await press(app);
      await says("Waiting for the refetch to finish");
      on.fake.script("GET /admin/link_cards", { fail, times: 2 });

      await pass(6);
      expect(times).toEqual([3, 6]);
      expect(outcome()).toStartWith("Waiting for the refetch to finish");

      await pass(3);
      await says("The card was replaced");
      expect(times).toEqual([3, 6, 9]);
    });

  test("and no more once it ended", async () => {
    const { app, times, pass } = await reading("none");
    await pass(300);
    expect(times).toEqual([]);

    await press(app);
    await says("Waiting for the refetch to finish");
    await pass(300);

    expect(times).toEqual([303]);
    expect(outcome()).toStartWith("The card was replaced");
  });

  test("and no more once the reader left", async () => {
    const { app, times, pass } = await reading("waiting");
    await pass(3);
    expect(times).toEqual([3]);

    await app.navigate("/admin");
    await pass(300);

    expect(times).toEqual([3]);
  });

  for (const fail of [400, 403, 404] as const)
    test(`and no more after a ${String(fail)}`, async () => {
      const { on, times, pass } = await reading("waiting");
      on.fake.script("GET /admin/link_cards", { fail });

      await pass(300);

      expect(times).toEqual([3]);
    });

  test("only while the tab is seen", async () => {
    const { times, pass } = await reading("waiting");
    let seen = true;
    Object.defineProperty(document, "visibilityState", {
      configurable: true,
      get: () => (seen ? "visible" : "hidden"),
    });
    const show = (now: boolean) => {
      seen = now;
      document.dispatchEvent(new Event("visibilitychange", { bubbles: true }));
    };
    onTestFinished(() => {
      cleanup();
      show(true);
      Reflect.deleteProperty(document, "visibilityState");
    });
    await pass(4);
    expect(times).toEqual([3]);

    show(false);
    await pass(32);
    expect(times).toEqual([3]);

    show(true);
    await pass(3);
    expect(times.length).toBeGreaterThan(1);
  });
});

// The URL in the address.

test("the address keeps the URL through a reload of the page", async () => {
  const on = server();
  const url = urlOf(on.fake, "kept");
  const app = await renderApp(addressOf(), { on });
  await write(app, url);
  await press(app);
  await app.arrived(addressOf(url));
  const at = app.path();

  cleanup();
  // The page loaded anew asks the server again: nothing of the first one's cache is left.
  on.data.queryClient.clear();
  await settled(await renderApp(at, { on }));

  expect(field().value).toBe(url);
  expect(cards(url)).toHaveLength(1);
});

test("Back shows the URL of before with its card", async () => {
  const on = server();
  const before = urlOf(on.fake, "plain");
  const after = urlOf(on.fake, "kept");
  const app = await atCard(on, "plain");
  await write(app, after);
  await press(app);
  await app.arrived(addressOf(after));
  await says("Waiting for the refetch to finish");

  await app.back();
  await settled(app);

  expect(app.path()).toBe(addressOf(before));
  expect(field().value).toBe(before);
  expect([cards(before).length, cards(after).length]).toEqual([1, 0]);
  expect(outcome()).toStartWith("The card was replaced");
});

test("an address with the URL of no post says so under the field", async () => {
  await settled(await renderApp(addressOf("https://nowhere.test/page"), { on: server() }));

  expect(field().value).toBe("https://nowhere.test/page");
  expect(field().getAttribute("aria-invalid")).toBe("true");
  expect(described()).toContain(unknown);
});

for (const [where, to] of [
  ["another screen", () => "/admin"],
  ["the card of another URL", (fake: FakeApi) => addressOf(urlOf(fake, "image"))],
] as const)
  test(`an answer that comes once the reader went back to ${where} does not bring them forward again`, async () => {
    const on = server();
    const late = on.fake.script("POST /admin/link_cards/refetch", { hold: "response" });
    const there = to(on.fake);
    const app = await renderApp(there, { on });
    await app.navigate(addressOf(urlOf(on.fake, "plain")));
    await write(app, urlOf(on.fake, "kept"));
    await press(app);
    await late.served();

    await app.back();
    const moves = app.moves().length;
    late.release();
    await settled(app);

    expect([app.path(), app.moves().length]).toEqual([there, moves]);
  });

// The posts the app holds.

test("a post on the home timeline shows the new card once the refetch succeeded, with the timeline not read again", async () => {
  const clock = testClock();
  const on = server({
    seed: {
      people: scenario.people,
      posts: [{ key: "menu", author: "hana", text: "Winter is here.", visibility: "public", language: "en" }],
    },
  });
  const url = urlOf(on.fake, "none");
  const old = { url, link_url: url, title: "Summer menu", description: "", site_name: "bakery.test" };
  const first = on.fake.script("GET /timelines/home", {
    change: (page) => ({ ...page, items: page.items.map((status) => ({ ...status, card: old })) }),
  });
  const app = await renderApp("/home", { on });
  expect(cards(url).map((card) => card.includes("Summer menu"))).toEqual([true]);
  // What the app reads of the timeline from here on has no answer.
  on.fake.script("GET /timelines/home", { hold: "request" });
  first.end();

  await app.navigate(addressOf(url));
  await settled(app);
  await press(app);
  await says("Waiting for the refetch to finish");
  await clock.pass(app, 3);
  await says("The card was replaced");
  await app.navigate("/home");

  await waitFor(() => {
    if (cards(url).length === 0) throw new Error("test: the post has no card");
  });
  expect(cards(url).map((card) => [card.includes("Winter menu"), card.includes("Summer menu")])).toEqual([
    [true, false],
  ]);
});
