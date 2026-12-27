// SPDX-License-Identifier: AGPL-3.0-only

// The events for the attendee (ADR-0161 §5–§12, §15; FR-941–943, FR-946–948, FR-951, FR-952), on the fake server
// (app.samples.tsx): the list of the upcoming events, empty, loading and failing, and for a visitor; an event the reader
// goes to, approved, in another zone than theirs; one they may go to, not approved, its place hidden; one they are
// invited to and have not answered; one at its capacity; one they co-organize; a date poll; a voice place before the
// start, with its room open, and with a room that could not open; cancelled; ended; one the reader does not see; its
// page loading, failing, with long names, and for a visitor; its board for a writer, empty, for a reader who does not
// write, cancelled, and its address for a reader who may not read it; and the ways in: the profile of an organizer with their
// upcoming events, and the reminders in the settings, loading and failing.
// More of the upcoming events, an event's attendees and its invitations than a page holds, before and after Show more
// (pages.samples.ts, `more`).

//
// And for the organizer (#3238): the list without Create an event, the form that creates one (and its address for a
// reader who may not), changing an event as its organizer (and one that approves its attendees automatically) and as a
// co-organizer (and the address for another reader and for a cancelled event), the invitations and the co-organizers
// (and their addresses for a reader who does not choose them), and the voice room that could not open, said to its organizer; and an event whose organizer the reader
// may not see, in the list, on its page, in its form and at its co-organizers (#3387). The poll's dates' actions and the
// approvals show in Poll and CoOrganized, and none asked of its organizers in OrganizersAttending.

import { scenario, type FakeEventPlan } from "@my/e2e/fake";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, screenMeta } from "./app.samples";
import { manyAttending, manyEvents } from "./pages.samples";

const meta = {
  title: "Events",
  ...screenMeta,
  parameters: { ...screenMeta.parameters, ...screen({ at: "/events" }) },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The upcoming events the reader sees, the nearest first; a cancelled one stays where the server lists it. */
export const Events: Story = {};
export const EventsEmpty: Story = { parameters: screen({ at: "/events", state: "empty" }) };
export const EventsLoading: Story = { parameters: screen({ at: "/events", state: "loading" }) };
export const EventsError: Story = { parameters: screen({ at: "/events", state: "error" }) };
/** A visitor: the list asks them to sign in. */
export const EventsVisitor: Story = { parameters: screen({ at: "/events", signedOut: true }) };
/** More upcoming events than a page holds: Show more under the nearest twenty. */
export const EventsMany: Story = { parameters: screen({ at: "/events", server: manyEvents }) };
/** The same after Show more: the later events under the nearest twenty, and no Show more. */
export const EventsManyMore: Story = { parameters: screen({ at: "/events", server: manyEvents, more: true }) };

/**
 * An event the reader goes to, approved: its time in the reader's zone and in Paris, its places shown (a link that
 * leaves the site says where), Going chosen, the calendar file, its organizer and who is going and maybe.
 */
export const Going: Story = { parameters: screen({ at: "/events/{event:book-swap}" }) };
/** One the reader may go to, not approved: the place in person shows its kind alone, and that. */
export const MaybeNotApproved: Story = { parameters: screen({ at: "/events/{event:cooking-night}" }) };
/** An event the reader is invited to and has not answered: the line under the answers says answering shows their name. */
export const Invited: Story = { parameters: screen({ at: "/events/{event:garden-day}" }) };
/** At its capacity: Going cannot be chosen, and the line under the answers says why. */
export const Full: Story = { parameters: screen({ at: "/events/{event:tiny-concert}" }) };
/** One the reader co-organizes, for the organizer's followers, with a capacity: every place shows, its organizers. */
export const CoOrganized: Story = { parameters: screen({ at: "/events/{event:bread-class}" }) };
/**
 * The same with its organizer going and the reader, its co-organizer, maybe: neither waits for an approval nor carries
 * Approve or its menu (ADR-0161 §6).
 */
export const OrganizersAttending: Story = {
  parameters: screen({
    at: "/events/{event:bread-class}",
    server: {
      seed: {
        ...scenario,
        events: scenario.events.map((plan) =>
          plan.key === "bread-class"
            ? {
                ...plan,
                attendees: [
                  { by: "sam", answer: "going" as const },
                  ...(plan.attendees ?? []),
                  { by: "yuki", answer: "maybe" as const },
                ],
              }
            : plan,
        ),
      },
    },
  }),
};
/**
 * A date poll the reader organizes: no answer to the event and no calendar file, the dates' table with the reader's
 * answers, and who answered each date, folded.
 */
export const Poll: Story = { parameters: screen({ at: "/events/{event:photo-walk}" }) };
/** The scenario where the reader blocks layla and mutes hana, who answer events, and marco, who does too, blocks them. */
const amongPeople = {
  seed: {
    ...scenario,
    restrictions: [
      ...scenario.restrictions,
      { kind: "block" as const, by: "yuki", target: "layla" },
      { kind: "mute" as const, by: "yuki", target: "hana" },
      { kind: "block" as const, by: "marco", target: "yuki" },
    ],
  },
};
/** Someone the reader blocks and someone they mute among the attendees, and one who cannot be shown (§18). */
export const KnownPeople: Story = {
  parameters: screen({ at: "/events/{event:bread-class}", server: amongPeople }),
};
/** The same of those who answered a date poll. */
export const KnownPeoplePoll: Story = {
  parameters: screen({ at: "/events/{event:photo-walk}", server: amongPeople }),
};
/** A voice place before the start: its room opens then. */
export const VoiceBefore: Story = { parameters: screen({ at: "/events/{event:radio-hour}" }) };
/** A voice place whose room is open: Join the room, and the answers closed since the start. */
export const VoiceOpen: Story = { parameters: screen({ at: "/events/{event:coffee-voice}" }) };
/** A voice place whose room could not open at the start, and why; the event goes on. */
export const VoiceUnavailable: Story = { parameters: screen({ at: "/events/{event:trail-talk}" }) };
/** A cancelled event: who cancelled it and the organizer's note, the answers closed, its calendar file still offered. */
export const Cancelled: Story = { parameters: screen({ at: "/events/{event:flea-market}" }) };
/** An event that ended. */
export const Ended: Story = { parameters: screen({ at: "/events/{event:picnic}" }) };
/** An event the reader does not see: the page says so alone. */
export const NotSeen: Story = { parameters: screen({ at: "/events/{event:followers-brunch}" }) };
export const EventLoading: Story = { parameters: screen({ at: "/events/{event:book-swap}", state: "loading" }) };
export const EventError: Story = { parameters: screen({ at: "/events/{event:book-swap}", state: "error" }) };
/** Every name runs long. */
export const EventLong: Story = { parameters: screen({ at: "/events/{event:bread-class}", state: "long" }) };
/** A visitor: only this server's people see events, and Sign in; nothing of the event. */
export const EventVisitor: Story = { parameters: screen({ at: "/events/{event:book-swap}", signedOut: true }) };

// ---- The board (ADR-0161 §17), on the Board tab's address ----------------------------------------------------------

/** The board of an event the reader co-organizes: the bar that opens the composer, and its posts, newest first. */
export const BoardWriter: Story = { parameters: screen({ at: "/events/{event:bread-class}?tab=board" }) };
/** A board everyone who reads it writes on, with nothing on it yet. */
export const BoardEmpty: Story = { parameters: screen({ at: "/events/{event:cooking-night}?tab=board" }) };
/** A board only the organizers write on, for a reader going: who writes, in the bar's place. */
export const BoardReaderNotWriter: Story = { parameters: screen({ at: "/events/{event:book-swap}?tab=board" }) };
/** The board of a cancelled event: read-only, said in the bar's place. */
export const BoardCancelled: Story = { parameters: screen({ at: "/events/{event:flea-market}?tab=board" }) };
/** The Board tab's address for a reader who has not answered: no tabs and no sign of the board, at the event's address. */
export const BoardNotReader: Story = { parameters: screen({ at: "/events/{event:garden-day}?tab=board" }) };

/** The profile of an organizer: their upcoming events the reader sees, under the head. */
export const ProfileEvents: Story = { parameters: screen({ at: "/@sam" }) };

/** The reminders in the settings: the defaults, one day and one hour before, and the third none. */
export const Reminders: Story = { parameters: screen({ at: "/settings/events" }) };
export const RemindersLoading: Story = { parameters: screen({ at: "/settings/events", state: "loading" }) };
export const RemindersError: Story = { parameters: screen({ at: "/settings/events", state: "error" }) };

// ---- The organizer's side (ADR-0161 §3–§8, §10; FR-940–945, FR-948, FR-950, FR-952) --------------------------------

/** An event the reader organizes whose voice room could not open: they may not host rooms on this server. */
const unopened: FakeEventPlan = {
  key: "own-voice",
  organizer: "yuki",
  title: "Morning stretch",
  description: "Ten minutes, cameras off.",
  timeZone: "Asia/Tokyo",
  inDays: 0,
  hour: 0,
  hours: 1,
  startsInMinutes: -20,
  places: [{ kind: "voice", speakers: "everyone" }],
  room: "not_eligible",
};

/** An event the reader organized and cancelled. */
const cancelledOwn: FakeEventPlan = {
  key: "own-cancelled",
  organizer: "yuki",
  title: "Kite day",
  description: "On the dunes.",
  timeZone: "Asia/Tokyo",
  inDays: 6,
  hour: 10,
  hours: 3,
  cancelled: { reason: "organizer", note: "Too much wind." },
};

/** An event the reader organizes that approves its attendees automatically (ADR-0161 §6). */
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

/** The scenario with the reader's own events of these stories beside the fake's. */
const ownEvents = { seed: { ...scenario, events: [...scenario.events, unopened, cancelledOwn] } };

/** The events of a server where only some may create events: no Create an event for this reader. */
export const EventsCannotCreate: Story = {
  parameters: screen({ at: "/events", server: { eventCreators: "permitted" } }),
};
/**
 * The form that creates an event: its title, description, a fixed date tomorrow in the reader's zone, the time zone,
 * the places (the voice room offered to a reader who may host rooms), who sees the event, its capacity.
 */
export const CreateEvent: Story = { parameters: screen({ at: "/events/new" }) };
/** The form's address for a reader who may not create events. */
export const CreateEventNotAllowed: Story = {
  parameters: screen({ at: "/events/new", server: { eventCreators: "permitted" } }),
};
/** Changing an event the reader organizes whose date is polled: its settings, the poll left to its page. */
export const EditEvent: Story = { parameters: screen({ at: "/events/{event:photo-walk}/edit" }) };
/** Changing an event that approves its attendees automatically: the box checked under who sees the places. */
export const EditAutoApproval: Story = {
  parameters: screen({
    at: "/events/{event:own-auto}/edit",
    server: { seed: { ...scenario, events: [...scenario.events, autoApproved] } },
  }),
};
/** Changing an event the reader co-organizes: its places, and who sees it said, the organizer's to change. */
export const EditCoOrganized: Story = { parameters: screen({ at: "/events/{event:bread-class}/edit" }) };
/** The form's address for a reader who does not organize the event. */
export const EditNotOrganizer: Story = { parameters: screen({ at: "/events/{event:book-swap}/edit" }) };
/** The form's address of an event the reader cancelled. */
export const EditCancelled: Story = {
  parameters: screen({ at: "/events/{event:own-cancelled}/edit", server: ownEvents }),
};
/** The invitations of an event the reader co-organizes: one, with Revoke, and the search of who to invite. */
export const Invitations: Story = { parameters: screen({ at: "/events/{event:bread-class}/invitations" }) };
/** More invitations than a page holds: Show more under the first twenty. */
export const InvitationsMany: Story = {
  parameters: screen({ at: "/events/{event:bread-class}/invitations", server: manyAttending }),
};
/** The same after Show more: the rest under the first twenty, and no Show more. */
export const InvitationsManyMore: Story = {
  parameters: screen({ at: "/events/{event:bread-class}/invitations", server: manyAttending, more: true }),
};
/** An event more people go to than a page holds: Show more under the first twenty attendees. */
export const AttendeesMany: Story = {
  parameters: screen({ at: "/events/{event:bread-class}", server: manyAttending }),
};
/** The same after Show more: the rest under the first twenty, and no Show more. */
export const AttendeesManyMore: Story = {
  parameters: screen({ at: "/events/{event:bread-class}", server: manyAttending, more: true }),
};
/** None yet. */
export const InvitationsNone: Story = { parameters: screen({ at: "/events/{event:photo-walk}/invitations" }) };
/** The invitations' address of an event the reader does not organize. */
export const InvitationsNotOrganizer: Story = {
  parameters: screen({ at: "/events/{event:book-swap}/invitations" }),
};
/** The co-organizers of an event the reader organizes: one, with Remove, and the search of who to name. */
export const Coorganizers: Story = { parameters: screen({ at: "/events/{event:photo-walk}/coorganizers" }) };
/** The co-organizers' address for a co-organizer: only the organizer names them. */
export const CoorganizersNotOrganizer: Story = {
  parameters: screen({ at: "/events/{event:bread-class}/coorganizers" }),
};
/** The scenario with the organizer of the class the reader co-organizes one they may not see (suspended, hidden). */
const organizerUnavailable = {
  seed: {
    ...scenario,
    events: scenario.events.map((plan) =>
      plan.key === "bread-class" ? { ...plan, organizerUnavailable: true } : plan,
    ),
  },
};

/** The events, the class's line by an unavailable account. */
export const EventsOrganizerUnavailable: Story = {
  parameters: screen({ at: "/events", server: organizerUnavailable }),
};
/**
 * The class the reader co-organizes, its organizer one they may not see: an unavailable account among its organizers,
 * with no link, and who sees it said without a name.
 */
export const OrganizerUnavailable: Story = {
  parameters: screen({ at: "/events/{event:bread-class}", server: organizerUnavailable }),
};
/** Changing it: who sees it and who writes on its board said without the organizer's name. */
export const EditOrganizerUnavailable: Story = {
  parameters: screen({ at: "/events/{event:bread-class}/edit", server: organizerUnavailable }),
};
/** Its co-organizers' address for the reader: only the organizer names them, said without a name. */
export const CoorganizersOrganizerUnavailable: Story = {
  parameters: screen({ at: "/events/{event:bread-class}/coorganizers", server: organizerUnavailable }),
};
/** An event the reader organizes whose voice room could not open, said to them with why. */
export const VoiceUnavailableOrganizer: Story = {
  parameters: screen({
    at: "/events/{event:own-voice}",
    server: ownEvents,
  }),
};
