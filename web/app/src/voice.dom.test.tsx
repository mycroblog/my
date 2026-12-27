// SPDX-License-Identifier: AGPL-3.0-only

// A voice chat room's page for the listener, on the fake API with the calls on fakes: Join takes the focus to the
// room's controls and the page shows no call bar of its own, which the other screens show without a microphone for a
// listener; a room that ends while the reader is elsewhere is told by a toast once, and its page then says it ended,
// with no Join and no lists, the column beside the timeline listing it no more; the list says the voice chat is off
// while it is; the first call on a phone warns that it ends in the background; and a visitor reads the summary of a room the server shows, with the sign-in that leads into it.

import { expect, onTestFinished, test } from "bun:test";
import { screen, waitFor, within } from "@testing-library/react";
import { main, renderApp } from "./test/app";
import { callsOnFakes } from "./test/call";
import { fakeApp } from "./test/server";

/** The bars of the call the shell shows, each a group named by its room. */
const bars = (room: string) => screen.queryAllByRole("group", { name: room });

test("Join takes the focus to the room's controls; the room's page shows no call bar, the others a listener's, without a microphone", async () => {
  const calls = callsOnFakes();
  const on = fakeApp();
  const id = on.fake.voice.roomId(0);
  const app = await renderApp(`/voice/${id}`, { on });
  const room = "Morning coffee chat";

  await app.user.click(await main().findByRole("button", { name: "Join" }));
  await calls.clock.advance(0);
  const controls = await screen.findByRole("toolbar", { name: "Room controls" });
  await waitFor(() => {
    expect(controls.contains(app.focused())).toBe(true);
  });
  expect(bars(room)).toHaveLength(0);

  await app.navigate("/lists");
  await waitFor(() => {
    expect(bars(room).length).toBeGreaterThan(0);
  });
  for (const bar of bars(room)) {
    expect(within(bar).queryAllByRole("button", { name: /^(Mute|Unmute)$/ })).toHaveLength(0);
    expect(within(bar).getByRole("button", { name: "Leave" })).toBeDefined();
  }
});

test("the first call on a phone warns that it ends in the background, once per device; a computer's never does", async () => {
  const key = "my:call-background-told";
  const device = Reflect.get(window, "navigator") as object;
  const agent = Object.getOwnPropertyDescriptor(device, "userAgent");
  const calls = callsOnFakes();
  const on = fakeApp();
  const app = await renderApp(`/voice/${on.fake.voice.roomId(0)}`, { on });
  const join = async () => {
    await app.user.click(await main().findByRole("button", { name: "Join" }));
    await calls.clock.advance(0);
    await main().findByRole("toolbar", { name: "Room controls", hidden: true });
  };
  const leave = async () => {
    await app.user.click(main().getByRole("button", { name: "Leave" }));
    await calls.clock.advance(0);
  };
  const warning = () => screen.queryByRole("alertdialog", { name: /ends in the background/ });

  await join();
  expect(warning()).toBeNull();
  await leave();

  Object.defineProperty(device, "userAgent", {
    configurable: true,
    value:
      "Mozilla/5.0 (Linux; Android 15; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36",
  });
  onTestFinished(() => {
    if (agent === undefined) Reflect.deleteProperty(device, "userAgent");
    else Object.defineProperty(device, "userAgent", agent);
    localStorage.removeItem(key);
  });
  await join();
  await app.user.click(within(await screen.findByRole("alertdialog")).getByRole("button", { name: "OK" }));
  await waitFor(() => {
    expect(warning()).toBeNull();
  });
  await leave();
  await join();
  expect(warning()).toBeNull();
});

test("what the browser does to the microphone is chosen in the sound settings, kept for the next call, and undone when refused", async () => {
  const calls = callsOnFakes();
  const on = fakeApp();
  // A room where the reader may speak: only they choose what their microphone does.
  const id = on.fake.voice.roomId(1);
  const app = await renderApp(`/voice/${id}`, { on });
  const settings = async () => within(await screen.findByRole("dialog", { name: "Sound settings" }));
  const join = async () => {
    await app.user.click(await main().findByRole("button", { name: "Join" }));
    await calls.clock.advance(0);
    await screen.findByRole("toolbar", { name: "Room controls" });
    await app.user.click(main().getByRole("button", { name: "Sound settings" }));
  };
  const noise = async () => (await settings()).findByRole("checkbox", { name: "Reduce background noise" });
  const all = { noiseSuppression: true, autoGainControl: true, echoCancellation: true };
  const isOn = async () => (await noise()).matches(":checked");

  await join();
  expect(calls.sessions.at(-1)?.processings).toEqual([all]);
  expect(await isOn()).toBe(true);
  await app.user.click(await noise());
  expect(calls.sessions.at(-1)?.processings.at(-1)).toEqual({ ...all, noiseSuppression: false });
  expect(await isOn()).toBe(false);

  await app.user.keyboard("{Escape}");
  await app.user.click(await main().findByRole("button", { name: "Leave" }));
  await calls.clock.advance(0);
  await join();
  expect(calls.sessions).toHaveLength(2);
  expect(calls.sessions.at(-1)?.processings).toEqual([{ ...all, noiseSuppression: false }]);
  expect(await isOn()).toBe(false);

  calls.sessions.at(-1)?.refuseProcessing();
  await app.user.click(await noise());
  const said = (await settings()).getByRole("status");
  await waitFor(() => {
    expect(said.textContent).toContain("The microphone could not be changed. Try again.");
  });
  expect(await isOn()).toBe(false);
  // The device keeps what it had.
  expect(localStorage.getItem("my:microphone-processing-off")).toBe("noiseSuppression");
  localStorage.removeItem("my:microphone-processing-off");
});

test("a reaction with a custom emoji that the picker does not list shows its image over the stage", async () => {
  const calls = callsOnFakes();
  const on = fakeApp();
  const id = on.fake.voice.roomId(0);
  const app = await renderApp(`/voice/${id}`, { on });
  await app.user.click(await main().findByRole("button", { name: "Join" }));
  await calls.clock.advance(0);
  await screen.findByRole("toolbar", { name: "Room controls" });

  const secretcat = {
    shortcode: "secretcat",
    url: "https://cdn.example/a.png",
    static_url: "https://cdn.example/a.png",
  };
  app.fake.voice.send({
    event: "reaction",
    data: { participant: "p1", emoji: ":secretcat:", custom_emoji: secretcat },
  });
  // The reactions are hidden from assistive technology (ReactionFlow): the image is found among what it hides.
  const image = await main().findByRole("img", { name: ":secretcat:", hidden: true });
  expect(image.getAttribute("src")).toBe(secretcat.static_url);
});

test("a room that ends while the reader is elsewhere is told once; its page says it ended, with no Join, and the column lists it no more", async () => {
  const calls = callsOnFakes();
  const on = fakeApp();
  const id = on.fake.voice.roomId(0);
  const app = await renderApp(`/voice/${id}`, { on });
  const room = "Morning coffee chat";
  await app.user.click(await main().findByRole("button", { name: "Join" }));
  await calls.clock.advance(0);
  await screen.findByRole("toolbar", { name: "Room controls" });
  await app.navigate("/");

  app.fake.voice.send({ event: "ended", data: { reason: "host" } });
  const toast = await screen.findByText(`The host ended ${room}.`, { exact: false });
  expect(toast).toBeDefined();
  await waitFor(() => {
    expect(screen.queryAllByRole("link", { name: new RegExp(`^${room}`) })).toHaveLength(0);
  });

  await app.navigate(`/voice/${id}`);
  expect(await main().findByRole("heading", { level: 2, name: room })).toBeDefined();
  // Said for the eye, and once in the page's live region.
  expect(main().getByText(`The host ended ${room}.`, { selector: "p" })).toBeDefined();
  expect(main().queryAllByRole("button", { name: "Join" })).toHaveLength(0);
  expect(main().queryAllByRole("list", { name: "Listeners" })).toHaveLength(0);

  // The room's page said it: the toast does not come back on the next screen.
  await app.navigate("/lists");
  expect(screen.queryAllByText(`The host ended ${room}.`, { exact: false })).toHaveLength(0);
});

test("the rooms' screen says the voice chat is off while it is, and reads no room", async () => {
  const on = fakeApp({ voiceOff: true });
  const rooms = on.fake.script("GET /voice/rooms");
  await renderApp("/voice", { on });

  expect(await main().findByText("Voice chat is not available on this server.")).toBeDefined();
  expect(rooms.seen).toHaveLength(0);
});

test("the profile of a room's host shows the room where they host, which leads to it", async () => {
  const on = fakeApp();
  const id = on.fake.voice.roomId(0);
  await renderApp("/@sam", { on });

  const entry = await main().findByRole("link", { name: /^Morning coffee chat/ });
  expect(entry.getAttribute("href")).toBe(`/voice/${id}`);
});

test("a visitor reads the summary of a room the server shows, and the sign-in that leads into it", async () => {
  const on = fakeApp({ visitor: true, voiceSummaries: true });
  const id = on.fake.voice.roomId(0);
  await renderApp(`/voice/${id}`, { on });

  expect(await main().findByRole("heading", { level: 2, name: "Morning coffee chat" })).toBeDefined();
  expect(main().getByRole("button", { name: "Sign in to join" })).toBeDefined();
});
