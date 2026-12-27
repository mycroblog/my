// SPDX-License-Identifier: AGPL-3.0-only

// A voice chat room's page for the listener, on the fake API with the calls on fakes: Join takes the focus to the
// room's controls and the page shows no call bar of its own, which the other screens show without a microphone for a
// listener; a room that ends while the reader is elsewhere is told by a toast once, and its page then says it ended,
// with no Join and no lists, the column beside the timeline listing it no more; the list says the voice chat is off
// while it is; what became of the reader's raised hand is said over the controls; the sound settings hold the
// microphone for one who may speak, with Mute and Stop speaking, and the output; the first call on a phone warns that it ends in the background; and a visitor reads the summary of a room the server shows, with the sign-in that leads into it.

import { expect, onTestFinished, test } from "bun:test";
import { queries, screen, waitFor, within, type BoundFunctions } from "@testing-library/react";
import { main, renderApp, words, type TestApp } from "./test/app";
import { audioDevices, pageAudio } from "./test/audio";
import { callsOnFakes, type FakeCalls } from "./test/call";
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

/** Renders the room at `index` of the fake's list, and joins it as the page's Join does. */
async function joined(calls: FakeCalls, index: number) {
  const on = fakeApp();
  const app = await renderApp(`/voice/${on.fake.voice.roomId(index)}`, { on });
  await app.user.click(await main().findByRole("button", { name: "Join" }));
  await calls.clock.advance(0);
  await screen.findByRole("toolbar", { name: "Room controls" });
  return app;
}

/** The room's controls. */
const controls = () => within(screen.getByRole("toolbar", { name: "Room controls" }));

/** Opens the sound settings from the room's controls. */
async function soundSettings(app: TestApp) {
  await app.user.click(controls().getByRole("button", { name: "Sound settings" }));
  return within(await screen.findByRole("dialog", { name: "Sound settings" }));
}

/** Where the screen shows `sentence`, besides the page's live region, which speaks it and keeps its last words. */
const shown = (sentence: string) =>
  main()
    .queryAllByText(sentence)
    .filter((line) => line.closest('[role="status"]') === null);

/** Waits until the screen shows `sentence` once, or not at all when `there` is false. */
const isShown = (sentence: string, there = true) =>
  waitFor(() => {
    expect(shown(sentence)).toHaveLength(there ? 1 : 0);
  });

test("the one who raised a hand is told that it is up, that it was declined, which they close, and that they may speak; nothing once they lower it", async () => {
  const calls = callsOnFakes();
  const app = await joined(calls, 0);
  const up = "Your hand is raised. The hosts can see it on their screens.";
  const declined = "Your raised hand was not taken up this time. You can raise it again later.";
  const granted = "You can speak now. Press Speak to turn your microphone on.";
  const press = async (name: string) => app.user.click(await controls().findByRole("button", { name }));

  await press("Raise hand");
  await isShown(up);
  await press("Lower hand");
  await isShown(up, false);
  await calls.clock.advance(300);
  expect([...shown(declined), ...shown(granted)]).toEqual([]);

  await press("Raise hand");
  await isShown(up);
  app.fake.voice.declineReader();
  await isShown(declined);
  expect(shown(up)).toEqual([]);
  await app.user.click(main().getByRole("button", { name: "Close" }));
  await isShown(declined, false);

  await press("Raise hand");
  await isShown(up);
  app.fake.voice.grantReader();
  await isShown(granted);
  expect(shown(up)).toEqual([]);
  await press("Speak");
  await isShown(granted, false);
});

test("the sound settings show the microphone only to one who may speak or asks to, and say that the browser cannot choose the output", async () => {
  const calls = callsOnFakes();
  const app = await joined(calls, 0);
  const headings = (settings: BoundFunctions<typeof queries>) =>
    settings.getAllByRole("heading").map((heading) => heading.textContent);

  const listening = await soundSettings(app);
  expect(headings(listening).filter((heading) => heading !== "Sound settings")).toEqual(["Sound output"]);
  expect(
    listening.getByText("This browser cannot choose where the sound plays. Change it in your device's settings."),
  ).toBeDefined();
  expect(listening.queryAllByRole("button", { name: /^(Mute|Unmute|Stop speaking.*)$/ })).toHaveLength(0);
  expect(listening.queryAllByRole("combobox")).toHaveLength(0);
  await app.user.keyboard("{Escape}");

  await app.user.click(controls().getByRole("button", { name: "Raise hand" }));
  await controls().findByRole("button", { name: "Lower hand" });
  const asking = await soundSettings(app);
  expect(asking.getByRole("combobox", { name: "Microphone" })).toBeDefined();
});

test("a speaker mutes and stops speaking in the sound settings, and stops from their own tile too", async () => {
  const calls = callsOnFakes();
  const app = await joined(calls, 1);
  const stop = "Stop speaking and go back to listening";
  const speak = async () => {
    await app.user.click(await controls().findByRole("button", { name: "Speak" }));
    await controls().findByRole("button", { name: "Mute" });
  };
  const listens = async () => {
    await controls().findByRole("button", { name: "Speak" });
    expect(main().getAllByRole("list", { name: "Listeners" }).map(words).join()).toContain("Yuki 雪");
  };

  await speak();
  const settings = await soundSettings(app);
  await app.user.click(settings.getByRole("button", { name: "Mute" }));
  expect(await settings.findByRole("button", { name: "Unmute" })).toBeDefined();
  expect(controls().getByRole("button", { name: "Unmute", hidden: true })).toBeDefined();
  await app.user.click(settings.getByRole("button", { name: stop }));
  await app.user.keyboard("{Escape}");
  await listens();

  await speak();
  await app.user.click(main().getByRole("button", { name: /^Yuki 雪, You/ }));
  await app.user.click(await screen.findByRole("menuitem", { name: /^Stop speaking/ }));
  await listens();
});

test("the chosen microphone going away is said over the controls, and closed", async () => {
  audioDevices({ audioinput: { default: "Default", "usb-1": "USB microphone" } });
  const calls = callsOnFakes();
  const app = await joined(calls, 1);
  await app.user.click(controls().getByRole("button", { name: "Speak" }));
  await controls().findByRole("button", { name: "Mute" });
  const settings = await soundSettings(app);
  const choice = settings.getByRole<HTMLSelectElement>("combobox", { name: "Microphone" });
  await within(choice).findByRole("option", { name: "USB microphone" });
  await app.user.selectOptions(choice, "USB microphone");
  await waitFor(() => {
    expect(choice.value).toBe("usb-1");
  });
  await app.user.keyboard("{Escape}");

  calls.sessions.at(-1)?.loseInput();
  const lost = "The microphone you chose was disconnected. The call uses the system default now.";
  await isShown(lost);
  await app.user.click(main().getByRole("button", { name: "Close" }));
  await isShown(lost, false);
});

test("the sound output chosen in the sound settings takes the room's sound, and the sound of a raised hand", async () => {
  audioDevices({ audiooutput: { default: "Default", "hp-1": "Headphones" } });
  const audio = pageAudio();
  const calls = callsOnFakes({ outputs: true });
  const app = await joined(calls, 2);
  const settings = await soundSettings(app);
  const choice = settings.getByRole<HTMLSelectElement>("combobox", { name: "Sound output" });
  await within(choice).findByRole("option", { name: "Headphones" });
  await app.user.selectOptions(choice, "Headphones");
  await waitFor(() => {
    expect(choice.value).toBe("hp-1");
  });
  expect(calls.sessions.at(-1)?.outputs.at(-1)).toBe("hp-1");

  app.fake.voice.handRises(app.fake.accountId("kai"));
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toEqual(["hp-1"]);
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
