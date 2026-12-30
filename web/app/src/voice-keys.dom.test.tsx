// SPDX-License-Identifier: AGPL-3.0-only

// The keys of a call (#4358): in the room and from another screen, each does what its button does, and none acts where
// its button does not show.

import { expect, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp } from "./test/app";
import { callsOnFakes } from "./test/call";
import { fakeApp } from "./test/server";

/** The page of the fake's room at `index`, before the reader joins it, and what joins it by the key. */
async function room(index: number) {
  const calls = callsOnFakes();
  const on = fakeApp();
  const app = await renderApp(`/voice/${on.fake.voice.roomId(index)}`, { on });
  await main().findByRole("button", { name: "Join" });
  const press = async (keys: string) => {
    await app.user.keyboard(keys);
    await calls.clock.advance(0);
  };
  const join = async () => {
    await press("cj");
    return within(await screen.findByRole("toolbar", { name: "Room controls" }));
  };
  return { app, press, join };
}

test("c j joins, c h raises and lowers a listener's hand, c m does nothing for them, and c l leaves", async () => {
  const { app, press, join } = await room(0);

  const controls = await join();
  await waitFor(() => {
    expect(screen.getByRole("toolbar", { name: "Room controls" }).contains(app.focused())).toBe(true);
  });
  await press("cm");
  expect(controls.queryByRole("button", { name: /mute/i })).toBeNull();
  await press("ch");
  await controls.findByRole("button", { name: "Lower hand" });
  await press("ch");
  await controls.findByRole("button", { name: "Raise hand" });

  await press("cl");
  expect(await main().findByRole("button", { name: "Join" })).toBeDefined();
});

test("c r opens the reactions", async () => {
  const { press, join } = await room(0);
  await join();

  await press("cr");

  expect(await screen.findByRole("dialog", { name: "React" })).toBeDefined();
});

test("c m speaks, mutes and unmutes one who may speak, in the room and from another screen, and says so", async () => {
  const { app, press, join } = await room(1);
  const controls = await join();
  if (controls.queryByRole("button", { name: "Speak" }) !== null) await press("cm");
  await controls.findByRole("button", { name: /^(Mute|Unmute)$/ });
  const said = (words: string) =>
    waitFor(() => {
      expect(screen.getAllByRole("status").some((place) => place.textContent.includes(words))).toBe(true);
    });
  const muted = controls.queryByRole("button", { name: "Unmute" }) !== null;

  await press("cm");
  await controls.findByRole("button", { name: muted ? "Mute" : "Unmute" });
  await said(muted ? "Unmuted" : "Muted");

  await app.navigate("/lists");
  await press("cm");
  await said(muted ? "Muted" : "Unmuted");
  expect(screen.getAllByRole("button", { name: muted ? "Unmute" : "Mute" }).length).toBeGreaterThan(0);

  await press("cl");
  await waitFor(() => {
    expect(screen.queryByRole("button", { name: "Leave" })).toBeNull();
  });
});

test("the list of shortcuts holds the keys that act now", async () => {
  const { app, press, join } = await room(0);
  const names = async () => {
    await app.user.keyboard("?");
    const list = await screen.findByRole("dialog", { name: "Keyboard shortcuts" });
    const rows = within(within(list).getByRole("region", { name: "Voice chat" })).getAllByRole("term");
    const labels = rows.map((row) => row.textContent);
    await app.user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    return labels;
  };

  expect(await names()).toEqual(["Join"]);
  await join();
  expect(await names()).toEqual(["Raise hand", "React", "Leave"]);
  await app.navigate("/lists");
  expect(await names()).toEqual(["Leave"]);
  await press("cl");
});
