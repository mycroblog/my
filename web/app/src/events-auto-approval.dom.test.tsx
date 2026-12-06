// SPDX-License-Identifier: AGPL-3.0-only

// An event that approves its attendees automatically (ADR-0161 §6, #3813), on the fake API. In the event's form, the
// box "Approve everyone who answers going or maybe" shows only while the places in person and online are shown to
// the approved attendees alone; a new event starts with it off and an edited one with its saved setting, for the
// organizer and a co-organizer alike; creating sends the setting always, a change only when it changed. Through the
// fake server: an attendee who answers going on an automatic event sees its place at once, and turning the setting on
// approves those who answered. What the form looks like is the stories' (EditAutoApproval, EditEvent, CreateEvent).

import { scenario, type FakeEventPlan, type FakeOptions } from "@my/e2e/fake";
import { describe, expect, test } from "bun:test";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { main, renderApp, words } from "./test/app";
import { fakeApp } from "./test/server";

const box = "Approve everyone who answers going or maybe";
const hint =
  "Those who answered already are approved too. Anyone whose approval you removed stays unapproved until you approve them again. Turning this off keeps the approvals.";
const approvedOnly = /^Only attendees you approve/;
const everyone = /^Everyone who sees the event/;

/** The form's box of the automatic approval, or null where it is not offered. */
const autoBox = () => main().queryByRole<HTMLInputElement>("checkbox", { name: box });

/** The box, which must be offered. */
function theBox(): HTMLInputElement {
  const found = autoBox();
  if (found === null) throw new Error(`test: no checkbox "${box}" in ${words(screen.getByRole("main"))}`);
  return found;
}

/** The text of what describes `element`. */
const describedBy = (element: Element) =>
  (element.getAttribute("aria-describedby") ?? "")
    .split(" ")
    .filter((id) => id !== "")
    .map((id) => words(document.getElementById(id) ?? document.createElement("p")))
    .join(" ");

/** The server with the events of `plans` beside the scenario's. */
const withEvents = (...plans: FakeEventPlan[]): FakeOptions => ({
  seed: { ...scenario, events: [...scenario.events, ...plans] },
});

/** The story EditAutoApproval's event: the reader organizes it, and it approves its attendees automatically. */
const autoApproved: FakeEventPlan = {
  key: "own-auto",
  organizer: "yuki",
  title: "Board game evening",
  description: "Bring a game you like to teach.",
  timeZone: "Asia/Tokyo",
  inDays: 9,
  hour: 18,
  hours: 3,
  places: [{ kind: "physical", name: "The corner café", address: "2-3 Station Street" }],
  attendeeApproval: "automatic",
  attendees: [{ by: "sam", answer: "going", approved: true }],
};

/** An event of sam's in person, shown to the approved attendees alone, that the reader has not answered. */
const samsEvening = (attendeeApproval: "automatic" | "manual"): FakeEventPlan => ({
  key: `sams-${attendeeApproval}`,
  organizer: "sam",
  title: `Pottery evening (${attendeeApproval})`,
  description: "Clay and tea.",
  timeZone: "Asia/Tokyo",
  inDays: 6,
  hour: 18,
  hours: 2,
  placeDisclosure: "approved",
  places: [{ kind: "physical", name: "Sam's studio", address: "7-7 Kiln Lane" }],
  attendeeApproval,
});

/** Renders the app at the form that changes the fake's event of `key`, once its heading shows. */
async function editing(key: string, options: FakeOptions = {}) {
  const on = fakeApp(options);
  const id = on.fake.events.id(key);
  const app = await renderApp(`/events/${id}/edit`, { on });
  await main().findByRole("heading", { name: "Change the event", level: 2 });
  return { app, id, on };
}

/** Renders the form that creates an event, once its title shows. */
async function creating() {
  const on = fakeApp();
  const create = on.fake.script("POST /events");
  const app = await renderApp("/events/new", { on });
  await main().findByRole("textbox", { name: "Title" });
  return { app, create, on };
}

describe("the box in the form that creates an event", () => {
  test("shows only while the places in person and online are shown to the approved attendees alone", async () => {
    const { app } = await creating();
    // No place yet: no choice of who sees them, and no box.
    expect(main().queryAllByRole("radiogroup", { name: /^Who sees the places/ })).toHaveLength(0);
    expect(autoBox()).toBeNull();
    for (const place of ["In person", "Online"]) {
      const chosen = main().getByRole("checkbox", { name: place });
      await app.user.click(chosen);
      const disclosure = main().getByRole("radiogroup", { name: /^Who sees the places/ });
      await app.user.click(within(disclosure).getByRole("radio", { name: approvedOnly }));
      expect(theBox()).not.toBeNull();
      await app.user.click(within(disclosure).getByRole("radio", { name: everyone }));
      expect(autoBox()).toBeNull();
      await app.user.click(within(disclosure).getByRole("radio", { name: approvedOnly }));
      expect(theBox()).not.toBeNull();
      // Without the place, the box goes with the choice.
      await app.user.click(chosen);
      expect(autoBox()).toBeNull();
    }
  });

  test("starts unchecked, and is described by what turning it on does", async () => {
    const { app } = await creating();
    await app.user.click(main().getByRole("checkbox", { name: "In person" }));
    await app.user.click(main().getByRole("radio", { name: approvedOnly }));
    const auto = theBox();
    expect(auto.checked).toBe(false);
    expect(auto.value).toBe("automatic");
    expect(auto.name).toBe("attendee_approval");
    expect(describedBy(auto)).toContain(hint);
  });

  /** Fills the form with a title and a place in person shown to the approved attendees, and returns the box. */
  async function filled(app: Awaited<ReturnType<typeof renderApp>>) {
    await app.user.type(main().getByRole("textbox", { name: "Title" }), "Pottery");
    await app.user.click(main().getByRole("checkbox", { name: "In person" }));
    await app.user.type(main().getByRole("textbox", { name: "Name" }), "The studio");
    await app.user.type(main().getByRole("textbox", { name: "Address" }), "7-7 Kiln Lane");
    await app.user.click(main().getByRole("radio", { name: approvedOnly }));
    return theBox();
  }

  test("left unchecked, creating sends attendee_approval manual", async () => {
    const { app, create } = await creating();
    await filled(app);
    await app.user.click(main().getByRole("button", { name: "Create the event" }));
    const sent = await create.arrived();
    expect(sent.body.attendee_approval).toBe("manual");
  });

  test("checked, creating sends attendee_approval automatic, which the event holds", async () => {
    const { app, create, on } = await creating();
    await app.user.click(await filled(app));
    expect(theBox().checked).toBe(true);
    await app.user.click(main().getByRole("button", { name: "Create the event" }));
    const sent = await create.arrived();
    expect(sent.body.attendee_approval).toBe("automatic");
    await main().findByRole("heading", { name: "Pottery", level: 2 });
    expect(on.fake.events.shown("Pottery")?.attendee_approval).toBe("automatic");
  });

  test("an event with no place in person or online is created with attendee_approval sent all the same", async () => {
    const { app, create } = await creating();
    await app.user.type(main().getByRole("textbox", { name: "Title" }), "Tea");
    await app.user.click(main().getByRole("button", { name: "Create the event" }));
    const sent = await create.arrived();
    expect(sent.body.attendee_approval).toBe("manual");
  });
});

describe("the box in the form that changes an event", () => {
  test("an event that approves automatically shows it checked to its organizer", async () => {
    await editing("own-auto", withEvents(autoApproved));
    const auto = theBox();
    expect(auto.checked).toBe(true);
    expect(describedBy(auto)).toContain(hint);
  });

  test("an event approved by hand shows it unchecked to its organizer", async () => {
    await editing("photo-walk");
    expect(theBox().checked).toBe(false);
  });

  test("a co-organizer is offered it too, with the event's setting", async () => {
    await editing("bread-class");
    expect(theBox().checked).toBe(false);
    cleanup();
    await editing("co-auto", withEvents({ ...autoApproved, key: "co-auto", organizer: "sam", coorganizers: ["yuki"] }));
    expect(theBox().checked).toBe(true);
  });

  test("an event whose places everyone who sees it sees does not offer it", async () => {
    await editing("own-open", withEvents({ ...autoApproved, key: "own-open", placeDisclosure: "viewers" }));
    await main().findByRole("radiogroup", { name: /^Who sees the places/ });
    expect(autoBox()).toBeNull();
  });

  test("a change of the title alone sends no attendee_approval", async () => {
    const { app } = await editing("own-auto", withEvents(autoApproved));
    const patch = app.fake.script("PATCH /events/{id}");
    await app.user.type(main().getByRole("textbox", { name: "Title" }), "!");
    await app.user.click(main().getByRole("button", { name: "Save" }));
    const sent = await patch.arrived();
    expect(sent.body.title).toBe("Board game evening!");
    expect(sent.body.attendee_approval).toBeUndefined();
  });

  test("checked and unchecked again sends no attendee_approval", async () => {
    const { app } = await editing("photo-walk");
    const patch = app.fake.script("PATCH /events/{id}");
    await app.user.click(theBox());
    await app.user.click(theBox());
    await app.user.type(main().getByRole("textbox", { name: "Title" }), "!");
    await app.user.click(main().getByRole("button", { name: "Save" }));
    const sent = await patch.arrived();
    expect(sent.body.attendee_approval).toBeUndefined();
  });

  for (const [what, key, options, sends] of [
    ["checked on an event approved by hand", "photo-walk", {}, "automatic"],
    ["unchecked on an event approved automatically", "own-auto", withEvents(autoApproved), "manual"],
  ] as const)
    test(`${what}, a change sends attendee_approval ${sends}, which the event holds`, async () => {
      const { app, on } = await editing(key, options);
      const patch = app.fake.script("PATCH /events/{id}");
      await app.user.click(theBox());
      await app.user.click(main().getByRole("button", { name: "Save" }));
      const sent = await patch.arrived();
      expect(sent.body.attendee_approval).toBe(sends);
      await patch.served();
      await waitFor(() => {
        expect(on.fake.events.shown(key)?.attendee_approval).toBe(sends);
      });
    });
});

describe("on the fake server", () => {
  /** Renders the page of the event of `plan`, and returns the reader's answers. */
  async function atPage(plan: FakeEventPlan) {
    const on = fakeApp(withEvents(plan));
    const app = await renderApp(`/events/${on.fake.events.id(plan.key)}`, { on });
    await main().findByRole("heading", { name: plan.title, level: 2 });
    return { app, answers: main().getByRole("radiogroup", { name: "Your answer" }) };
  }

  test("an attendee who answers going on an event that approves automatically sees its held-back place at once", async () => {
    const { app, answers } = await atPage(samsEvening("automatic"));
    expect(words(screen.getByRole("main"))).not.toContain("7-7 Kiln Lane");
    await app.user.click(within(answers).getByRole("radio", { name: "Going" }));
    await waitFor(() => {
      expect(words(screen.getByRole("main"))).toContain("7-7 Kiln Lane");
    });
  });

  test("an attendee who answers going on an event approved by hand still waits, the place held back", async () => {
    const { app, answers } = await atPage(samsEvening("manual"));
    await app.user.click(within(answers).getByRole("radio", { name: "Going" }));
    // The answer is saved and drawn anew, with the event read again.
    await waitFor(() => {
      const going = within(main().getByRole("radiogroup", { name: "Your answer" })).getByRole("radio", {
        name: "Going",
      });
      expect((going as HTMLInputElement).checked).toBe(true);
    });
    await waitFor(() => {
      expect(app.data.queryClient.isFetching()).toBe(0);
    });
    expect(words(screen.getByRole("main"))).not.toContain("7-7 Kiln Lane");
  });

  test("turning it on in the form approves those who answered going or maybe, which the event's page shows", async () => {
    const { app, id } = await editing("bread-class");
    const patch = app.fake.script("PATCH /events/{id}");
    await app.user.click(theBox());
    await app.user.click(main().getByRole("button", { name: "Save" }));
    await patch.served();
    await app.navigate(`/events/${id}`);
    await main().findByRole("heading", { name: "Sourdough class", level: 2 });
    // Layla (going) and Marco (maybe) waited; now neither does, and no Approve is offered.
    await waitFor(() => {
      expect(main().queryAllByText("Waiting for approval")).toHaveLength(0);
    });
    expect(main().queryAllByRole("button", { name: /^Approve / })).toHaveLength(0);
    expect(main().getAllByText("Approved").length).toBeGreaterThanOrEqual(3);
  });
});
