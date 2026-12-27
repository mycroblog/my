// SPDX-License-Identifier: AGPL-3.0-only

// Blocks and mutes among the people of an event (ADR-0161 §18, #4266), on the fake API. The page says over the answers,
// or over a date poll, that someone the reader blocks or mutes is among the people, before and after answering: it
// marks nobody, counts nobody and stops no answer. It says that some people cannot be shown, in place of the empty
// state where nobody else is listed. The person blocked or muted reads nothing of it. A change of a relationship reads
// the open event and the lists of events again.

import { describe, expect, test } from "bun:test";
import { changeRelationship } from "@my/app-data";
import { scenario, type FakeEventPlan, type FakeOptions, type FakeSeed } from "@my/e2e/fake";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words, type AppOptions } from "./test/app";
import { fakeApp } from "./test/server";

type Restriction = FakeSeed["restrictions"][number];

/** The reader blocks layla and mutes hana, and marco blocks the reader: each says one thing of the page. */
const blocksLayla: Restriction = { kind: "block", by: "yuki", target: "layla" };
const mutesHana: Restriction = { kind: "mute", by: "yuki", target: "hana" };
const marcoBlocks: Restriction = { kind: "block", by: "marco", target: "yuki" };

/** A server whose one event is mio's tea tasting, as `plan` changes it, with these restrictions and no other. */
const teaWith = (plan: Partial<FakeEventPlan>, restrictions: readonly Restriction[]): FakeOptions => ({
  seed: {
    ...scenario,
    restrictions,
    events: [
      {
        key: "tea",
        organizer: "mio",
        title: "Tea tasting",
        description: "",
        timeZone: "UTC",
        inDays: 6,
        hour: 12,
        hours: 1,
        ...plan,
      },
    ],
  },
});

/** Renders the page of the tea tasting on a server of `options`, once its people are read. */
async function atTea({ locale = "en", ...options }: AppOptions) {
  const on = fakeApp({ ...options, preferences: { locale, locale_follows_browser: false } });
  const app = await renderApp(`/events/${on.fake.events.id("tea")}`, { on, locale });
  await main().findByRole("heading", { name: "Tea tasting", level: 2 });
  await waitFor(() => {
    if (app.data.queryClient.isFetching() > 0) throw new Error("test: the page still reads");
  });
  return app;
}

const going = (...people: readonly string[]) => people.map((by) => ({ by, answer: "going" as const }));

/** The sentences of the page about blocks, mutes and people not shown, in their order, whatever each says. */
const notes = (locale = "en") =>
  main()
    .queryAllByRole("paragraph")
    .map((p) => words(p))
    .filter((text) => (locale === "ja" ? /ブロック|ミュート|表示できない/ : /block|mute|cannot be shown/i).test(text));

/** The one paragraph that says `sentence`. */
const paragraph = (sentence: string) => {
  const [found, ...more] = main()
    .queryAllByRole("paragraph")
    .filter((p) => words(p) === sentence);
  if (found === undefined || more.length > 0)
    throw new Error(`test: ${String(more.length + (found ? 1 : 0))} paragraphs say ${sentence}`);
  return found;
};

/** Whether the parts stand on the page in this order. */
const inOrder = (...parts: readonly Element[]) =>
  parts.every((part, i) => {
    const next = parts[i + 1];
    return next === undefined || (part.compareDocumentPosition(next) & Node.DOCUMENT_POSITION_FOLLOWING) !== 0;
  });

/** What each list of people says, by its name: its rows' words, and the names of their pictures and buttons. */
const people = () =>
  main()
    .queryAllByRole("list")
    .map((list) => ({
      list: list.getAttribute("aria-label"),
      rows: within(list)
        .getAllByRole("listitem")
        .map((row) => ({
          said: words(row),
          named: [...within(row).queryAllByRole("img"), ...within(row).queryAllByRole("button")].map(
            (part) => part.getAttribute("aria-label") ?? words(part),
          ),
          described: row.getAttribute("aria-describedby") ?? row.getAttribute("aria-description"),
        })),
    }));

const said = {
  en: {
    answer: "Your answer",
    going: "Going",
    blocks: "Someone you block is among the attendees.",
    mutes: "Someone you mute is among the attendees.",
    both: "Someone you block or mute is among the attendees.",
    unlisted: "Some attendees cannot be shown.",
  },
  ja: {
    answer: "あなたの出欠",
    going: "行く",
    blocks: "参加者の中に、あなたがブロックしている人がいます。",
    mutes: "参加者の中に、あなたがミュートしている人がいます。",
    both: "参加者の中に、あなたがブロックかミュートをしている人がいます。",
    unlisted: "表示できない参加者がいます。",
  },
} as const;

describe("the attendees of an event", () => {
  for (const locale of ["en", "ja"] as const) {
    const w = said[locale];
    const cases: readonly (readonly [string, readonly Restriction[], readonly string[]])[] = [
      ["someone the reader blocks", [blocksLayla], [w.blocks]],
      ["someone the reader mutes", [mutesHana], [w.mutes]],
      ["someone who blocks the reader", [marcoBlocks], [w.unlisted]],
      ["someone blocked and someone muted", [blocksLayla, mutesHana], [w.both]],
      ["all three", [blocksLayla, mutesHana, marcoBlocks], [w.both, w.unlisted]],
      ["nobody of these", [], []],
    ];
    test.each(cases)(
      `%s: the page says so and no more, before and after answering, in ${locale}`,
      async (_, by, expected) => {
        const app = await atTea({ ...teaWith({ attendees: going("sam", "layla", "hana", "marco") }, by), locale });
        expect(notes(locale)).toEqual([...expected]);

        const answers = main().getByRole("radiogroup", { name: w.answer });
        const choice = within(answers).getByRole("radio", { name: w.going });
        expect(choice.hasAttribute("disabled")).toBe(false);
        await app.user.click(choice);
        await waitFor(() => {
          if (app.fake.events.shown("tea")?.viewer.answer !== "going") throw new Error("test: the answer is not saved");
          if (!people().some((l) => l.rows.some((row) => row.said.includes("Yuki"))))
            throw new Error("test: the reader is not listed");
        });
        expect(notes(locale)).toEqual([...expected]);
      },
    );
  }

  test("the note stands between the heading of the answers and the answers, and the people not shown are told of after the lists", async () => {
    await atTea(teaWith({ attendees: going("sam", "layla", "marco") }, [blocksLayla, marcoBlocks]));
    const note = paragraph(said.en.blocks);
    const unlisted = paragraph(said.en.unlisted);
    const lists = main().getAllByRole("list");
    expect(
      inOrder(
        main().getByRole("heading", { name: "Your answer" }),
        note,
        main().getByRole("radiogroup", { name: "Your answer" }),
        ...lists,
        unlisted,
      ),
    ).toBe(true);
    // Neither is in a list of people, nor in a part of the page that holds a person's row alone.
    for (const line of [note, unlisted]) expect(lists.some((list) => list.contains(line))).toBe(false);
    expect(within(note.parentElement ?? note).queryAllByRole("listitem")).toHaveLength(0);
  });

  test("the lists say of a person blocked or muted what they say of anyone", async () => {
    const attendees = going("sam", "layla", "hana");
    await atTea(teaWith({ attendees }, []));
    const plain = people();
    cleanup();
    await atTea(teaWith({ attendees }, [blocksLayla, mutesHana]));
    expect(notes()).toEqual([said.en.both]);
    expect(people()).toEqual(plain);
  });

  test("a person who is not shown stays in the number of those going", async () => {
    await atTea(teaWith({ attendees: going("sam", "marco") }, [marcoBlocks]));
    const list = main().getByRole("list", { name: "Going (2)" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(1);
    expect(words(screen.getByRole("main"))).not.toContain("Marco");
  });

  test.each([
    ["en", said.en.unlisted, /No one answered/],
    ["ja", said.ja.unlisted, /まだ誰も/],
  ] as const)(
    "where nobody who answered can be shown, the page says that in place of that nobody answered, in %s",
    async (locale, sentence, empty) => {
      await atTea({ ...teaWith({ attendees: going("marco") }, [marcoBlocks]), locale });
      expect(notes(locale)).toEqual([sentence]);
      expect(words(screen.getByRole("main"))).not.toMatch(empty);
    },
  );

  test("where nobody answered, the page says that, and of nobody that they cannot be shown", async () => {
    await atTea(teaWith({}, [blocksLayla, mutesHana, marcoBlocks]));
    expect(notes()).toEqual([]);
    expect(words(screen.getByRole("main"))).toContain("No one answered going or maybe yet.");
  });

  test("someone who answered not going is not among the attendees", async () => {
    await atTea(teaWith({ attendees: [{ by: "layla", answer: "declined" }] }, [blocksLayla]));
    expect(notes()).toEqual([]);
  });

  test.each([
    ["blocked", "layla"],
    ["muted", "hana"],
  ])("the person %s reads nothing of it on the page", async (_, viewer) => {
    await atTea({ ...teaWith({ attendees: going("sam", "yuki", viewer) }, [blocksLayla, mutesHana]), viewer });
    // Who blocks them is left out as anyone who cannot be shown, without a reason; who mutes them is listed.
    expect(notes()).toEqual(viewer === "layla" ? [said.en.unlisted] : []);
  });
});

describe("the answers to a date poll", () => {
  const dates = [6, 7, 8].map((inDays) => ({ inDays, hour: 12, hours: 1 }));
  const votes = (...by: readonly (readonly [string, number])[]) =>
    by.map(([who, candidate]) => ({ by: who, candidate, vote: "yes" as const }));

  /** Unfolds who answered the poll's date at `index`, and what is then said of it. */
  async function unfolded(app: Awaited<ReturnType<typeof atTea>>, index: number): Promise<string> {
    const show = main().getAllByRole("button", { name: "Show" })[index];
    if (show === undefined) throw new Error(`test: the poll has no date ${String(index)}`);
    await app.user.click(show);
    const id = show.getAttribute("aria-controls");
    return waitFor(() => {
      const part = document.getElementById(id ?? "");
      if (part === null || words(part) === "") throw new Error("test: the date is not unfolded");
      if (app.data.queryClient.isFetching() > 0) throw new Error("test: the date is still read");
      return words(part);
    });
  }

  for (const [locale, heading, table, both, unlisted] of [
    [
      "en",
      "When can you go?",
      "Date poll",
      "Someone you block or mute answered this poll.",
      "Some answers cannot be shown.",
    ],
    [
      "ja",
      "都合のよい日時は？",
      "日程の調整",
      "答えた人の中に、あなたがブロックかミュートをしている人がいます。",
      "表示できない答えがあります。",
    ],
  ] as const)
    test(`the notes stand over and under the poll's table, before and after answering a date, in ${locale}`, async () => {
      const app = await atTea({
        ...teaWith({ candidates: dates, votes: votes(["layla", 0], ["hana", 1], ["marco", 1]) }, [
          blocksLayla,
          mutesHana,
          marcoBlocks,
        ]),
        locale,
      });
      const stands = () => {
        expect(notes(locale)).toEqual([both, unlisted]);
        const poll = main().getByRole("table", { name: table });
        expect(
          inOrder(main().getByRole("heading", { name: heading }), paragraph(both), poll, paragraph(unlisted)),
        ).toBe(true);
        expect([paragraph(both), paragraph(unlisted)].some((line) => poll.contains(line))).toBe(false);
      };
      stands();

      const written = app.fake.script("PUT /events/{id}/candidates/{candidate_id}/vote");
      const [first] = within(main().getByRole("table", { name: table })).getAllByRole("radiogroup");
      const [yes] = within(first ?? document.body).getAllByRole("radio");
      if (yes === undefined) throw new Error("test: the poll has no answer");
      await app.user.click(yes);
      await written.served();
      await waitFor(() => {
        if (!yes.matches(":checked")) throw new Error("test: the answer is not chosen");
      });
      stands();
    });

  test("a poll that someone the reader blocks answered says that alone", async () => {
    await atTea(teaWith({ candidates: dates, votes: votes(["layla", 0], ["sam", 0]) }, [blocksLayla]));
    expect(notes()).toEqual(["Someone you block answered this poll."]);
  });

  test("a poll that nobody of these answered says nothing of them", async () => {
    await atTea(teaWith({ candidates: dates, votes: votes(["sam", 0]) }, [blocksLayla, mutesHana, marcoBlocks]));
    expect(notes()).toEqual([]);
  });

  test("a date whose answers cannot be shown says that, and one nobody answered says that nobody did", async () => {
    const answered = { candidates: dates, votes: votes(["marco", 0]) };
    expect(await unfolded(await atTea(teaWith(answered, [marcoBlocks])), 0)).toBe("Some answers cannot be shown.");
    cleanup();
    expect(await unfolded(await atTea(teaWith(answered, [marcoBlocks])), 1)).toBe("No one answered this date yet.");
  });
});

describe("a change of a relationship", () => {
  const attendees = going("sam", "hana");

  test.each([
    ["a block", [], "block", said.en.blocks],
    ["an unblock", [{ kind: "block", by: "yuki", target: "sam" }], "unblock", undefined],
    ["a mute", [], "mute", said.en.mutes],
    ["a mute for a time", [], { mute: 3600 }, said.en.mutes],
    ["an unmute", [{ kind: "mute", by: "yuki", target: "sam" }], "unmute", undefined],
  ] as const)("%s of an attendee changes what the open page says", async (_, before, change, after) => {
    const app = await atTea(teaWith({ attendees }, before));
    expect(notes()).toHaveLength(after === undefined ? 1 : 0);
    await changeRelationship(app.data, app.fake.accountId("sam"), change);
    await waitFor(() => {
      if (notes().join() !== (after ?? "")) throw new Error(`test: the page says ${JSON.stringify(notes())}`);
    });
  });

  test("a block of the organizer takes the event from the column's list, and an unblock brings it back", async () => {
    const on = fakeApp(teaWith({}, []));
    const app = await renderApp("/lists", { on });
    const listed = () => screen.queryAllByRole("link", { name: /Tea tasting/ }).length;
    await waitFor(() => {
      if (listed() === 0) throw new Error("test: the column does not list the event");
    });
    await changeRelationship(app.data, app.fake.accountId("mio"), "block");
    await waitFor(() => {
      if (listed() !== 0) throw new Error("test: the column still lists the event");
    });
    await changeRelationship(app.data, app.fake.accountId("mio"), "unblock");
    await waitFor(() => {
      if (listed() === 0) throw new Error("test: the column does not list the event again");
    });
  });

  test.each(["mute", "unmute"] as const)("a %s reads the open list of events again", async (change) => {
    const on = fakeApp(teaWith({}, change === "unmute" ? [{ kind: "mute", by: "yuki", target: "mio" }] : []));
    const app = await renderApp("/events", { on });
    await main().findByRole("list", { name: "Upcoming events" });
    const reads = app.fake.script("GET /events");
    await changeRelationship(app.data, app.fake.accountId("mio"), change);
    await reads.served();
  });
});
