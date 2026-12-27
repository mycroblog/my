// SPDX-License-Identifier: AGPL-3.0-only

// A block among the people of a voice chat room on the real server (ADR-0100 §18, #4267): someone in the room is told,
// as a person they block joins it, that someone they block is there, and is told so before joining as well; the person
// blocked is in the room with them and reads nothing of it. What the page says in each case is the route tests' on the
// fake (web/app, voice-blocks.dom.test.tsx).

import { VoiceRoom } from "./screens";
import type { Person } from "../src/scenario";
import { expect, test } from "./test";

// Chromium's fake microphone, taken without asking.
test.use({
  launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"] },
  permissions: ["microphone"],
});

const blocks = "Someone you block is in this room.";

test("someone in a room is told as a person they block joins it, and that person is told nothing", async ({
  page,
  browser,
  baseURL,
  signedIn,
  fresh,
}) => {
  const host = await fresh.person({ admin: true });
  const bob = await fresh.person();
  const carol = await fresh.person();
  await fresh.block(bob, carol);
  const { id } = await fresh.voiceRoom(host, { name: "Tea room" });

  await signedIn(page, bob);
  const asBob = new VoiceRoom(page, id);
  await asBob.open();
  await asBob.join.click();
  await expect(asBob.leave).toBeEnabled();
  await expect(asBob.participant(host.displayName)).toBeVisible();
  await expect(asBob.saying(blocks)).toHaveCount(0);

  /** The room in a browser of its own for `p`, from an address of its own. */
  const roomFor = async (p: Person, address: string) => {
    const context = await browser.newContext({
      ...(baseURL === undefined ? {} : { baseURL }),
      permissions: ["microphone"],
      extraHTTPHeaders: { "X-Forwarded-For": address },
    });
    const opened = await context.newPage();
    await signedIn(opened, p);
    const room = new VoiceRoom(opened, id);
    await room.open();
    return { context, room };
  };
  const { context, room: asCarol } = await roomFor(carol, "198.19.250.7");
  // Bob is in the room before Carol joins it, and she is told nothing.
  await expect(asCarol.participant(bob.displayName)).toBeVisible();
  await expect(asCarol.join).toBeVisible();
  await expect(asCarol.saying("Someone you ")).toHaveCount(0);
  await asCarol.join.click();
  await expect(asCarol.leave).toBeEnabled();

  // Bob is told as she joins, on the page he has open; both see each other in the room, unmarked.
  await expect(asBob.participant(carol.displayName)).toHaveAccessibleName(carol.displayName);
  await expect(asBob.saying(blocks)).toHaveCount(1);
  await expect(asCarol.participant(bob.displayName)).toHaveAccessibleName(bob.displayName);
  await expect(asCarol.saying("Someone you ")).toHaveCount(0);

  // Out of the room, he is told before he would join again.
  await asBob.leave.click();
  await expect(asBob.join).toBeVisible();
  await expect(asBob.saying(blocks)).toHaveCount(1);
  await context.close();
});
