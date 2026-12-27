// SPDX-License-Identifier: AGPL-3.0-only

// Blocks and mutes among the people of a voice chat room (ADR-0100 §18, #4267), on the fake API with the calls on
// fakes. Before joining and in the call the page says that someone the reader blocks or mutes is in the room, also once
// they join later, which the live region says once: it marks nobody, counts nobody and stops nothing. The person
// blocked or muted reads nothing of it. Who can no longer be in a room reads that alone, on its page and in a toast.

import { expect, onTestFinished, test } from "bun:test";
import { changeRelationship } from "@my/app-data";
import { scenario, type FakeSeed } from "@my/e2e/fake";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type AppOptions, type TestApp } from "./test/app";
import { callsOnFakes, type FakeCalls } from "./test/call";
import { fakeApp } from "./test/server";

type Restriction = FakeSeed["restrictions"][number];

const blocks: Restriction = { kind: "block", by: "yuki", target: "quickdeals" };
const mutes: Restriction = { kind: "mute", by: "yuki", target: "kai" };

/** The scenario with these restrictions and no other. */
const only = (...restrictions: readonly Restriction[]): AppOptions => ({ seed: { ...scenario, restrictions } });

const said = {
  blocks: "Someone you block is in this room.",
  mutes: "Someone you mute is in this room.",
  both: "Someone you block or mute is in this room.",
  bothJa: "このルームに、あなたがブロックかミュートをしている人がいます。",
} as const;

/** The sentences the page shows of blocks and mutes, whatever each says; what its live region speaks is not shown. */
const notes = () =>
  main()
    .queryAllByRole("paragraph")
    .map((p) => words(p))
    .filter((text) => /block|mute|ブロック|ミュート/i.test(text));

/** The people of the room as their tiles name them, but for a microphone that is off, which only the call says. */
const tiles = () =>
  main()
    .queryAllByRole("list")
    .flatMap((list) => within(list).getAllByRole("img"))
    .map((tile) => tile.getAttribute("aria-label")?.replace(", Microphone off", ""));

/** Renders the page of the fake's room at `index`. */
async function atRoom(index: number, options: AppOptions = {}): Promise<TestApp & { id: string }> {
  const on = fakeApp(options);
  const id = on.fake.voice.roomId(index);
  const locale = options.locale ?? "en";
  const app = await renderApp(`/voice/${id}`, { on, locale });
  await main().findByRole("button", { name: locale === "ja" ? "参加する" : "Join" });
  return { ...app, id };
}

/** Joins the room of the page by its Join. */
async function join(app: TestApp, calls: FakeCalls) {
  await app.user.click(main().getByRole("button", { name: "Join" }));
  await calls.clock.advance(0);
  await main().findByRole("toolbar", { name: "Room controls" });
}

/** Keeps how often the page's live region came to say `sentence`, from now on. */
function spoken(sentence: string): () => number {
  const [region] = main().getAllByRole("status");
  if (region === undefined) throw new Error("test: the room has no live region");
  let says = words(region).includes(sentence);
  let times = 0;
  const watch = new MutationObserver(() => {
    const now = words(region).includes(sentence);
    if (now && !says) times += 1;
    says = now;
  });
  watch.observe(region, { childList: true, characterData: true, subtree: true });
  onTestFinished(() => {
    watch.disconnect();
  });
  return () => times;
}

test.each([
  ["someone the reader blocks", only(blocks), [said.blocks]],
  ["someone the reader mutes", only(mutes), [said.mutes]],
  ["both", only(blocks, mutes), [said.both]],
  ["nobody of these", only(), []],
] as const)(
  "with %s in the room, the page says so and no more, before joining and in the call",
  async (_, options, expected) => {
    const calls = callsOnFakes();
    const app = await atRoom(0, options);
    const before = tiles();
    const speakers = within(main().getByRole("list", { name: "Speakers" })).getAllByRole("listitem").length;
    expect(notes()).toEqual([...expected]);
    await join(app, calls);
    expect(notes()).toEqual([...expected]);
    // Everyone is listed as they were, the reader first among the listeners.
    expect(tiles()).toEqual(before.toSpliced(speakers, 0, "Yuki 雪, You"));
    expect(before).toContain("QuickDeals");
    expect(before).toContain("Kai");
  },
);

test("in Japanese the page says it in Japanese", async () => {
  await atRoom(0, { locale: "ja", preferences: { locale: "ja", locale_follows_browser: false } });
  expect(notes()).toEqual([said.bothJa]);
});

test("the note stands over Join before joining, and in the call under the room's head, over who is in it", async () => {
  const calls = callsOnFakes();
  const app = await atRoom(0);
  const follows = (a: Element, b: Element) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
  const note = () => main().getByText(said.both, { selector: "p" });
  const joinSays = main().getByText(/^When you join, your name shows in the list of participants/);
  expect(follows(joinSays, note())).toBe(true);
  expect(follows(note(), main().getByRole("button", { name: "Join" }))).toBe(true);
  expect(
    main()
      .getAllByRole("list")
      .some((list) => list.contains(note())),
  ).toBe(false);
  await join(app, calls);
  expect(follows(main().getByRole("heading", { name: /^.*Morning coffee chat/, level: 2 }), note())).toBe(true);
  expect(follows(note(), main().getByRole("list", { name: "Speakers" }))).toBe(true);
});

test("who joins later is told of on the page and once in the live region, whoever else joins then", async () => {
  const calls = callsOnFakes();
  const app = await atRoom(1);
  await join(app, calls);
  expect(notes()).toEqual([]);
  const times = spoken(said.blocks);
  const joins = async (username: string, name: string) => {
    app.fake.voice.participantJoins(app.id, username);
    await calls.clock.advance(0);
    await waitFor(() => {
      if (!tiles().includes(name)) throw new Error(`test: ${name} is not in the room`);
    });
  };
  await joins("quickdeals", "QuickDeals");
  await waitFor(() => {
    expect(times()).toBe(1);
  });
  expect(notes()).toEqual([said.blocks]);
  await joins("ren", "Ren 蓮");
  expect(times()).toBe(1);
  expect(notes()).toEqual([said.blocks]);
  // Someone muted joins as well: the one sentence says both.
  await joins("kai", "Kai");
  await waitFor(() => {
    expect(notes()).toEqual([said.both]);
  });
});

test("the page says it no longer once they left", async () => {
  const calls = callsOnFakes();
  const app = await atRoom(1);
  await join(app, calls);
  app.fake.voice.participantJoins(app.id, "quickdeals");
  await waitFor(() => {
    expect(notes()).toEqual([said.blocks]);
  });
  app.fake.voice.participantLeaves(app.fake.accountId("quickdeals"));
  await calls.clock.advance(0);
  await waitFor(() => {
    expect(notes()).toEqual([]);
  });
});

test.each([
  ["blocks", { kind: "block", by: "marco", target: "yuki" }],
  ["mutes", { kind: "mute", by: "marco", target: "yuki" }],
] as const)("someone in the room who %s the reader is not told of, and has no mark", async (_, restriction) => {
  const calls = callsOnFakes();
  const app = await atRoom(0, only(restriction));
  expect(tiles()).toContain("Marco");
  expect(notes()).toEqual([]);
  await join(app, calls);
  expect(tiles()).toContain("Marco");
  expect(notes()).toEqual([]);
});

// `blocked` is what a server of an earlier version says; both read alike.
test.each(["unavailable", "blocked"] as const)(
  "who can no longer be in the room (%s) reads that alone on its page: no reason, no list, no Join",
  async (reason) => {
    const calls = callsOnFakes();
    const app = await atRoom(0, only());
    await join(app, calls);
    app.fake.voice.send({ event: "removed", data: { reason } });
    await calls.clock.advance(0);
    await waitFor(() => {
      if (main().queryAllByRole("list").length > 0) throw new Error("test: the room is still shown");
    });
    const sentences = main()
      .getAllByRole("paragraph")
      .map((p) => words(p))
      .filter((text) => text !== "Voice chat rooms");
    expect(sentences).toEqual(["You can no longer be in Morning coffee chat."]);
    expect(main().queryAllByRole("button", { name: "Join" })).toHaveLength(0);
    expect(main().queryAllByRole("toolbar")).toHaveLength(0);
    expect(words(screen.getByRole("main"))).not.toMatch(/block/i);
  },
);

test("on another screen a toast says that the reader can no longer be in the room, and not why", async () => {
  const calls = callsOnFakes();
  const app = await atRoom(0, only());
  await join(app, calls);
  await app.navigate("/lists");
  app.fake.voice.send({ event: "removed", data: { reason: "unavailable" } });
  await calls.clock.advance(0);
  const toast = await waitFor(() => {
    const found = screen
      .getAllByRole("status")
      .find((status) => words(status).includes("You can no longer be in Morning coffee chat."));
    if (found === undefined) throw new Error("test: no toast says it");
    return found;
  });
  expect(words(toast)).not.toMatch(/block|because/i);
});

test.each(["block", "mute"] as const)("after a %s, the rooms are read again when next opened", async (change) => {
  const app = await renderApp("/voice");
  await main().findByRole("list", { name: "Rooms open now" });
  await app.navigate("/settings");
  const reads = app.fake.script("GET /voice/rooms");
  // Without a change the rooms read a moment ago are shown as they are.
  await app.navigate("/voice");
  expect(reads.seen).toHaveLength(0);
  await app.navigate("/settings");
  await changeRelationship(app.data, app.fake.accountId("ren"), change);
  await app.navigate("/voice");
  await reads.served();
});
