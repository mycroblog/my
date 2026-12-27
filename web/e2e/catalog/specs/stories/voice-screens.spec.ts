// SPDX-License-Identifier: AGPL-3.0-only

// The stories of the voice chat rooms' screens (web/app/src/voice.stories.tsx) each show the state they are named by,
// on the fake API: the list's own states, a room's loading and failure, the reader's place in a room (a hand raised,
// speaking, the sound held back, the microphone refused), why the call ended told on another screen, the visitor's
// page and the voice chat off. What the screens do from each state is the app's route tests'
// (web/app/src/voice.dom.test.tsx); this is that the catalog shows each state for a review and a shot.

import type { Page } from "@playwright/test";
import { expect, pc, test } from "../test";

/** The story of the screens of the voice chat rooms named `name`. */
const story = (name: string) => `screens-voice-chat-rooms--${name}`;

/** The rooms the fake lists, as the list shows them. */
const roomsOpen = (page: Page) =>
  page.getByRole("main").getByRole("list", { name: "Rooms open now", exact: true }).getByRole("link");

/** The room's controls of a reader in it. */
const controls = (page: Page) => page.getByRole("main").getByRole("toolbar", { name: "Room controls", exact: true });

/** The raised hands over the controls, as a host and the co-hosts see them. */
const band = (page: Page) => page.getByRole("main").getByRole("list", { name: "Raised hands", exact: true });

/** The bar of the call on another screen, beside the rail at a computer's width. */
const bar = (page: Page) => page.getByRole("group", { name: /^(?:Morning coffee chat|Photo walk planning: .+)$/ });

// A line of a room is said twice in its main: shown where it belongs, and in the one live region it is spoken from.
const states: readonly (readonly [string, (page: Page) => Promise<void>])[] = [
  [
    "rooms",
    async (page) => {
      await expect(roomsOpen(page)).toHaveCount(4);
    },
  ],
  [
    "rooms-empty",
    async (page) => {
      await expect(
        page.getByRole("main").getByRole("heading", { level: 1, name: "Voice chat rooms", exact: true }),
      ).toBeVisible();
      await expect(roomsOpen(page)).toHaveCount(0);
    },
  ],
  [
    "rooms-loading",
    async (page) => {
      await expect(page.getByRole("main").getByRole("status")).toHaveCount(1);
      await expect(roomsOpen(page)).toHaveCount(0);
    },
  ],
  [
    "rooms-error",
    async (page) => {
      await expect(page.getByRole("main").getByRole("alert")).toHaveText(
        /^The rooms could not be loaded\.\s*Try again$/,
      );
      await expect(roomsOpen(page)).toHaveCount(0);
    },
  ],
  [
    "room-loading",
    async (page) => {
      await expect(page.getByRole("main").getByText(/^Loading the room…$/)).toBeVisible();
    },
  ],
  [
    "room-error",
    async (page) => {
      await expect(page.getByRole("main").getByRole("alert")).toHaveText(
        /^The room could not be loaded\.\s*Try again$/,
      );
    },
  ],
  [
    "hand-raised",
    async (page) => {
      await expect(controls(page).getByRole("button", { name: "Lower hand", exact: true })).toBeVisible();
    },
  ],
  [
    "speaking",
    async (page) => {
      await expect(controls(page).getByRole("button", { name: "Mute", exact: true })).toBeVisible();
      await expect(controls(page).getByRole("button", { name: "Sound settings", exact: true })).toBeVisible();
    },
  ],
  [
    "sound-settings",
    async (page) => {
      const settings = page.getByRole("dialog", { name: "Sound settings", exact: true });
      await expect(
        settings.getByRole("button", { name: "Stop speaking and go back to listening", exact: true }),
      ).toBeVisible();
    },
  ],
  [
    "sound-settings-listening",
    async (page) => {
      const settings = page.getByRole("dialog", { name: "Sound settings", exact: true });
      await expect(settings.getByRole("combobox", { name: "Sound output", exact: true })).toBeVisible();
      await expect(settings.getByRole("combobox", { name: "Microphone", exact: true })).toHaveCount(0);
    },
  ],
  [
    "sound-settings-hosting",
    async (page) => {
      const settings = page.getByRole("dialog", { name: "Sound settings", exact: true });
      await expect(settings.getByRole("combobox", { name: "Microphone", exact: true })).toBeVisible();
      await expect(settings.getByRole("button", { name: "Unmute", exact: true })).toBeVisible();
      await expect(
        settings.getByRole("checkbox", { name: "Play a sound when someone raises a hand", exact: true }),
      ).toBeChecked();
    },
  ],
  [
    "let-speak",
    async (page) => {
      await expect(controls(page).getByRole("button", { name: "Speak", exact: true })).toBeVisible();
      await expect(
        page.getByRole("main").getByText(/^You can speak now\. Press Speak to turn your microphone on\.$/),
      ).toHaveCount(2);
    },
  ],
  [
    "hand-declined",
    async (page) => {
      await expect(controls(page).getByRole("button", { name: "Raise hand", exact: true })).toBeVisible();
      await expect(
        page
          .getByRole("main")
          .getByText(/^Your raised hand was not taken up this time\. You can raise it again later\.$/),
      ).toHaveCount(2);
    },
  ],
  [
    "microphone-lost",
    async (page) => {
      await expect(
        page
          .getByRole("main")
          .getByText(/^The microphone you chose was disconnected\. The call uses the system default now\.$/),
      ).toHaveCount(2);
    },
  ],
  [
    "hosting-hands",
    async (page) => {
      await expect(band(page).getByRole("listitem")).toHaveCount(1);
      await expect(page.getByRole("main").getByRole("button", { name: "2 more", exact: true })).toBeVisible();
    },
  ],
  [
    "hosting-hands-unfolded",
    async (page) => {
      await expect(band(page).getByRole("listitem")).toHaveCount(3);
    },
  ],
  [
    "hands-elsewhere",
    async (page) => {
      await expect(bar(page)).toContainText("3 hands raised");
    },
  ],
  [
    "hosting-elsewhere",
    async (page) => {
      await expect(bar(page)).toContainText(/host/i);
      await expect(bar(page)).not.toContainText("raised");
    },
  ],
  [
    "let-speak-elsewhere",
    async (page) => {
      await expect(bar(page)).toContainText("You can speak now");
    },
  ],
  [
    "sound-held",
    async (page) => {
      await expect(page.getByRole("main").getByText(/^The browser is holding the room's sound back\.$/)).toHaveCount(2);
      await expect(page.getByRole("main").getByRole("button", { name: "Hear the room", exact: true })).toBeVisible();
    },
  ],
  [
    "microphone-refused",
    async (page) => {
      await expect(
        page
          .getByRole("main")
          .getByText(
            /^The browser was not allowed to use your microphone\. Allow it in the site's settings, then try again\.$/,
          ),
      ).toHaveCount(2);
      await expect(controls(page).getByRole("button", { name: "Unmute", exact: true })).toBeVisible();
    },
  ],
  [
    "unavailable",
    async (page) => {
      await expect(page.getByRole("main").getByText(/^You can no longer be in Morning coffee chat\.$/)).toHaveCount(2);
      await expect(page.getByRole("main").getByRole("list")).toHaveCount(0);
    },
  ],
  [
    "removed-elsewhere",
    async (page) => {
      await expect(
        page.getByRole("main").getByRole("heading", { level: 1, name: "Notifications", exact: true }),
      ).toBeVisible();
      await expect(
        page.getByRole("status").filter({ hasText: /^A host removed you from Morning coffee chat\./ }),
      ).toHaveCount(1);
      await expect(page.getByRole("button", { name: "Open the room", exact: true })).toBeVisible();
    },
  ],
  [
    "visitor",
    async (page) => {
      await expect(page.getByRole("main").getByRole("button", { name: "Sign in to join", exact: true })).toBeVisible();
      await expect(page.getByRole("main").getByRole("list")).toHaveCount(0);
    },
  ],
  [
    "voice-off",
    async (page) => {
      await expect(
        page.getByRole("main").getByText(/^Voice chat is (off|not available) on this server\.$/),
      ).toBeVisible();
    },
  ],
];

// One page walks the stories, a step each: a page of its own per story would cost the catalog's run its time limit.
test("each story of the voice chat rooms shows its state", async ({ page, open }) => {
  for (const [name, shows] of states)
    await test.step(name, async () => {
      await open(story(name), { width: pc });
      await shows(page);
    });
});
