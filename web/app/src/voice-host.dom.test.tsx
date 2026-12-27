// SPDX-License-Identifier: AGPL-3.0-only

// A voice chat room for its host and its listeners, on the fake API with the calls on fakes: a listener a host lets
// speak gets Speak in place of Raise hand; the host's leave dialog keeps whom it chose by who they are, and says when
// they left; the call's bar of another screen leads the host to that dialog; a removal asked from a tile ends with the
// focus on the room's controls and its result said; a room the host ends shows as ended at once, with no Join; the
// form opens a room whose name the server counts by characters, not UTF-16 units, and says a refused start post under
// its text with the way on; and the settings of a room that ended say so, with nothing to try again.
// And the raised hands (ADR-0100 §5): the band over the controls, its order, what an answer leaves in it and what one
// that failed says; the short sound of a hand, on every screen, for the host and the co-hosts alone; and what the
// call's bar says of them on another screen.

import { expect, onTestFinished, test } from "bun:test";
import { joinRoom } from "@my/app-features";
import { screen, waitFor, within } from "@testing-library/react";
import { heldWaitsOf, main, renderApp, words, type TestApp } from "./test/app";
import { pageAudio } from "./test/audio";
import { callsOnFakes, type FakeCalls } from "./test/call";
import { fakeApp } from "./test/server";

/** The name the room's tiles and the dialogs call the participant of `username`. */
async function nameOf(app: TestApp, room: string, username: string): Promise<string> {
  const { data } = await app.data.api.GET("/voice/rooms/{id}", { params: { path: { id: room } } });
  const p = data?.participants.find((q) => q.account.username === username);
  if (p === undefined) throw new Error(`test: ${username} is not in the room`);
  return p.account.display_name || p.account.username;
}

/** Renders the room at `index` of the fake's list, and joins it as the page's Join does. */
async function joined(calls: FakeCalls, index: number) {
  const on = fakeApp();
  const id = on.fake.voice.roomId(index);
  const app = await renderApp(`/voice/${id}`, { on });
  await app.user.click(await main().findByRole("button", { name: "Join" }));
  await calls.clock.advance(0);
  await screen.findByRole("toolbar", { name: "Room controls" });
  return { app, id };
}

/** The room's controls. */
const controls = () => within(screen.getByRole("toolbar", { name: "Room controls" }));

/** The tile of the participant named `name`, a button for a host who may act on them. */
const tile = (name: string) => main().getByRole("button", { name: new RegExp(`^${name}(?:, .*)?$`) });

test("a listener a host lets speak gets Speak in place of Raise hand, on the page open", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 0);
  expect(await controls().findByRole("button", { name: "Raise hand" })).toBeDefined();

  app.fake.voice.grantReader();
  await calls.clock.advance(0);
  expect(await controls().findByRole("button", { name: "Speak" })).toBeDefined();
  expect(controls().queryAllByRole("button", { name: "Raise hand" })).toHaveLength(0);
});

test("the host's leave dialog keeps whom it chose as others come and go, and says so when they leave", async () => {
  const calls = callsOnFakes();
  const { app, id } = await joined(calls, 2);
  const mio = await nameOf(app, id, "mio");
  await app.user.click(controls().getByRole("button", { name: "Leave" }));
  const dialog = within(await screen.findByRole("dialog"));
  await app.user.click(dialog.getByRole("radio", { name: new RegExp(mio) }));

  // Someone listed before the one chosen leaves: the choice stays on them.
  app.fake.voice.participantLeaves(app.fake.accountId("hana"));
  await calls.clock.advance(0);
  await waitFor(() => {
    expect(dialog.getByRole<HTMLInputElement>("radio", { name: new RegExp(mio) }).checked).toBe(true);
  });

  // The one chosen leaves: nothing is chosen, the dialog says why, and nothing is sent.
  app.fake.voice.participantLeaves(app.fake.accountId("mio"));
  await calls.clock.advance(0);
  expect(await dialog.findByText(`${mio} left the room. Choose someone else, or end the room.`)).toBeDefined();
  expect(dialog.getByRole("button", { name: "Hand over and leave" }).hasAttribute("disabled")).toBe(true);
});

test("the call's bar of another screen leads the host of others to the room's choice of who hosts next", async () => {
  const calls = callsOnFakes();
  const { app, id } = await joined(calls, 2);
  await app.navigate("/lists");
  const [bar] = await screen.findAllByRole("group", { name: /^Photo walk planning/ });
  if (bar === undefined) throw new Error("test: no bar of the call");
  await app.user.click(within(bar).getByRole("button", { name: "Leave" }));

  await app.arrived(`/voice/${id}`);
  expect(await screen.findByRole("dialog", { name: "Who hosts the room next?" })).toBeDefined();
  expect(app.fake.voice.joined()?.room).toBe(id);
});

test("a removal asked from a tile ends with the focus on the room's controls and its result said", async () => {
  const calls = callsOnFakes();
  const { app, id } = await joined(calls, 2);
  const kai = await nameOf(app, id, "kai");
  await app.user.click(tile(kai));
  await app.user.click(await screen.findByRole("menuitem", { name: "Remove from the room…" }));
  const dialog = within(await screen.findByRole("alertdialog"));
  await app.user.click(dialog.getByRole("button", { name: "Remove" }));

  expect(await screen.findByText(`You removed ${kai} from the room.`)).toBeDefined();
  await waitFor(() => {
    expect(screen.getByRole("toolbar", { name: "Room controls" }).contains(app.focused())).toBe(true);
  });
  expect(main().queryAllByRole("button", { name: new RegExp(`^${kai}(?:, .*)?$`) })).toHaveLength(0);
});

/** The rows of the band of raised hands over the controls, in its order, as a reader reads them; none without a band. */
const rows = (): string[] => {
  const band = main().queryByRole("list", { name: "Raised hands" });
  return band === null ? [] : within(band).getAllByRole("listitem").map(words);
};

/** What a row of the band says while the reader may answer the hand of `name`. */
const waiting = (name: string) => `${name}DeclineLet speak`;

/** Waits until the rows of the band read as `expected`. */
const rowsRead = (expected: readonly string[]) =>
  waitFor(() => {
    expect(rows()).toEqual([...expected]);
  });

/** Where the screen shows `sentence`, besides the page's live region, which speaks it and keeps its last words. */
const shown = (sentence: string | RegExp) =>
  main()
    .queryAllByText(sentence)
    .filter((line) => line.closest('[role="status"]') === null);

/** The button of the band that lets `name` speak. */
const letSpeak = (name: string) => main().getByRole("button", { name: `Let speak: ${name}` });

/** The call told of the hands: it waits 200 ms after a hand rises. */
const toldOfHands = (calls: FakeCalls) => calls.clock.advance(300);

test("the band shows the hands in the order they rose, whoever joined first, one without a time last, and one raised again at the end", async () => {
  const waits = heldWaitsOf(3_000);
  const calls = callsOnFakes();
  const { app, id } = await joined(calls, 2);
  const { voice } = app.fake;
  const [marco, kai, sam] = ["marco", "kai", "sam"].map((name) => app.fake.accountId(name)) as [string, string, string];
  await rowsRead([waiting("Ren 蓮")]);
  expect(shown("1 hand raised")).toHaveLength(1);

  // Kai joined before Marco, and raises after; Sam's comes as a server of an earlier version says it, without a time.
  voice.participantJoins(id, "sam");
  voice.handRises(marco, new Date(Date.now() - 20_000));
  voice.handRises(kai, new Date(Date.now() - 10_000));
  voice.handRises(sam, null);
  await toldOfHands(calls);
  await rowsRead([waiting("Ren 蓮")]);
  const unfold = async () => {
    await app.user.click(await main().findByRole("button", { name: "3 more" }));
  };
  await unfold();
  const inOrder = ["Ren 蓮", "Marco", "Kai", "Sam Rivera"].map(waiting);
  await rowsRead(inOrder);
  // The room drawn anew, as for one who comes back to it, gives the same order.
  await app.navigate("/lists");
  await app.navigate(`/voice/${id}`);
  await unfold();
  await rowsRead(inOrder);

  // Marco lowers the hand and raises it again: a new wait at the end, the old one settled in its place.
  voice.handFalls(marco);
  voice.handRises(marco);
  await toldOfHands(calls);
  await rowsRead([waiting("Ren 蓮"), "MarcoHand lowered", waiting("Kai"), waiting("Sam Rivera"), waiting("Marco")]);

  // Nothing shows once none is up.
  for (const name of ["ren", "kai", "marco", "sam"]) voice.handFalls(app.fake.accountId(name));
  await toldOfHands(calls);
  await waitFor(() => {
    expect(rows().filter((row) => row.endsWith("Let speak"))).toEqual([]);
  });
  await waitFor(() => {
    waits.pass();
    expect(rows()).toEqual([]);
  });
  expect(shown(/^\d hands? raised$/)).toHaveLength(0);
});

test("a hand answered stays in its place for three seconds whatever changes in the room, then gives it to the next, the focus on no answer", async () => {
  const waits = heldWaitsOf(3_000);
  const calls = callsOnFakes();
  const { app, id } = await joined(calls, 2);
  const { voice } = app.fake;
  voice.handRises(app.fake.accountId("marco"));
  await toldOfHands(calls);
  await main().findByRole("button", { name: "1 more" });
  const grants = app.fake.script("POST /voice/rooms/{id}/participants/{account_id}/speaking_permission");

  await app.user.click(letSpeak("Ren 蓮"));
  await grants.served();
  await rowsRead(["Ren 蓮Can speak now"]);
  // Someone joins and someone talks meanwhile, and the row stays.
  voice.participantJoins(id, "sam");
  voice.send({ event: "mic", data: { participant: app.fake.accountId("mio"), on: true } });
  await calls.clock.advance(0);
  expect(await main().findByRole("button", { name: /^Sam Rivera/ })).toBeDefined();
  expect(rows()).toEqual(["Ren 蓮Can speak now"]);

  expect(waits.pass()).toBeGreaterThan(0);
  await rowsRead([waiting("Marco")]);
  // The button that had the focus went away: the focus is kept in the room, and on no answer of the next hand.
  await waitFor(() => {
    expect(screen.getByRole("main").contains(app.focused())).toBe(true);
  });
  expect(app.focused()?.matches("button")).toBe(false);
  expect(grants.seen).toHaveLength(1);
});

test("an answer that failed gives the buttons back and says so, and answering again takes the line away", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  const failed = "Declining the raised hand of Ren 蓮 did not finish. Try again.";
  const said = () => shown(failed);
  const decline = () => main().getByRole("button", { name: "Decline: Ren 蓮" });
  const route = "DELETE /voice/rooms/{id}/participants/{account_id}/hand" as const;
  app.fake.script(route, { fail: 500, times: 1 });
  await app.user.click(decline());
  await waitFor(() => {
    expect(said()).toHaveLength(1);
  });
  await rowsRead([waiting("Ren 蓮")]);

  const again = app.fake.script(route, { hold: "request" });
  await app.user.click(decline());
  await again.arrived();
  await waitFor(() => {
    expect(said()).toHaveLength(0);
  });
  again.release();
  await rowsRead(["Ren 蓮Declined"]);
  expect(said()).toHaveLength(0);
});

test("a hand that another host answers while the reader's answer is on its way settles once, with nothing said to have failed", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  const grant = app.fake.script("POST /voice/rooms/{id}/participants/{account_id}/speaking_permission", {
    hold: "request",
  });
  await app.user.click(letSpeak("Ren 蓮"));
  await grant.arrived();
  app.fake.voice.handFalls(app.fake.accountId("ren"));
  await calls.clock.advance(0);
  grant.release();
  await grant.served();
  await calls.clock.advance(0);
  await rowsRead(["Ren 蓮Can speak now"]);
  expect(words(screen.getByRole("main"))).not.toContain("did not finish");
});

test("a short sound tells the host of a raised hand, once for a burst, on another screen too, and of none that was up before", async () => {
  const audio = pageAudio();
  const calls = callsOnFakes();
  const { app, id } = await joined(calls, 2);
  const { voice } = app.fake;
  const up = (name: string) => {
    voice.handRises(app.fake.accountId(name));
  };
  voice.participantJoins(id, "sam");
  // Ren's hand was up before the host joined.
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toHaveLength(0);

  // Each hand of a burst holds the quiet on: the last comes four seconds after the first.
  up("kai");
  await calls.clock.advance(2_000);
  expect(audio.sounds()).toHaveLength(1);
  up("marco");
  await calls.clock.advance(2_000);
  up("sam");
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toHaveLength(1);

  await app.navigate("/lists");
  voice.handFalls(app.fake.accountId("kai"));
  up("kai");
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toHaveLength(2);

  // The stream that comes back says every hand again, none of them new.
  voice.drop();
  await calls.clock.advance(5_000);
  expect(voice.opened()).toBe(2);
  expect(audio.sounds()).toHaveLength(2);
});

test("the sound of a hand is turned off in the sound settings, and the device keeps that", async () => {
  onTestFinished(() => {
    localStorage.removeItem("my:hand-sound");
  });
  const audio = pageAudio();
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  const choice = async () => {
    await app.user.click(controls().getByRole("button", { name: "Sound settings" }));
    const settings = within(await screen.findByRole("dialog", { name: "Sound settings" }));
    return settings.findByRole<HTMLInputElement>("checkbox", { name: "Play a sound when someone raises a hand" });
  };
  const sound = await choice();
  expect(sound.checked).toBe(true);
  await app.user.click(sound);
  await app.user.keyboard("{Escape}");
  app.fake.voice.handRises(app.fake.accountId("kai"));
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toHaveLength(0);
  expect(localStorage.getItem("my:hand-sound")).toBe("off");

  const kept = await choice();
  expect(kept.checked).toBe(false);
  await app.user.click(kept);
  await app.user.keyboard("{Escape}");
  app.fake.voice.handRises(app.fake.accountId("marco"));
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toHaveLength(1);
});

test("a listener hears no hand, their own neither, and sees no band; named co-host, they do", async () => {
  const audio = pageAudio();
  const calls = callsOnFakes();
  const { app } = await joined(calls, 0);
  await app.user.click(controls().getByRole("button", { name: "Raise hand" }));
  await controls().findByRole("button", { name: "Lower hand" });
  app.fake.voice.handRises(app.fake.accountId("kai"));
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toHaveLength(0);
  expect(rows()).toEqual([]);

  // The hands that were up are shown, and only the next one is told.
  app.fake.voice.cohostReader();
  await calls.clock.advance(5_000);
  await rowsRead([waiting("ليلى Layla")]);
  expect(audio.sounds()).toHaveLength(0);
  app.fake.voice.handRises(app.fake.accountId("marco"));
  await calls.clock.advance(5_000);
  expect(audio.sounds()).toHaveLength(1);
});

/** What the call's bar says on another screen; the shell keeps one per width, which say the same. */
const barSays = (sentence: string | RegExp) =>
  waitFor(() => {
    const said = screen.getAllByRole("group", { name: /^(Morning coffee chat|Photo walk planning)/ }).map(words);
    for (const text of said) expect(text).toMatch(sentence);
  });

test("the call's bar on another screen says how many hands are up to the host, and that they host once none is", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  await app.navigate("/lists");
  await barSays("1 hand raised");
  app.fake.voice.handRises(app.fake.accountId("kai"));
  await toldOfHands(calls);
  await barSays("2 hands raised");

  // What the call goes through comes first, and the hands again after it.
  app.fake.voice.drop();
  await calls.clock.advance(0);
  await barSays(/^(?!.*hands? raised).*Reconnecting/);
  await calls.clock.advance(1_000);
  await barSays("2 hands raised");

  for (const name of ["ren", "kai"]) app.fake.voice.handFalls(app.fake.accountId(name));
  await toldOfHands(calls);
  await barSays(/^(?!.*raised).*host/i);
});

test("the call's bar says that the call connects before the hands that are up", async () => {
  const calls = callsOnFakes();
  const app = await renderApp("/lists");
  const stream = app.fake.script("GET /voice/rooms/{id}/stream", { hold: "request", times: 1 });
  await joinRoom(app.data, app.fake.voice.roomId(2));
  await stream.arrived();
  await waitFor(() => {
    expect(screen.queryAllByRole("group", { name: /^Photo walk planning/ }).length).toBeGreaterThan(0);
  });
  await barSays(/^(?!.*raised).*Connecting/);
  stream.release();
  await calls.clock.advance(0);
  await barSays("1 hand raised");
});

test("the call's bar tells a co-host whom a host muted that, before the hands that are up", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 0);
  app.fake.voice.cohostReader();
  await calls.clock.advance(0);
  await app.user.click(await controls().findByRole("button", { name: "Speak" }));
  await controls().findByRole("button", { name: /^(Mute|Unmute)$/ });
  await app.navigate("/lists");
  await barSays("1 hand raised");
  app.fake.voice.send({ event: "muted", data: { by: app.fake.accountId("sam") } });
  await calls.clock.advance(0);
  await barSays(/^(?!.*raised).*muted/i);
});

test("a room the host ends shows as ended at once, never with Join", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  await app.user.click(main().getByRole("button", { name: "Manage the room" }));
  await app.user.click(await screen.findByRole("menuitem", { name: "End the room…" }));
  const dialog = within(await screen.findByRole("alertdialog"));
  const joins: number[] = [];
  const watch = new MutationObserver(() => {
    joins.push(main().queryAllByRole("button", { name: "Join" }).length);
  });
  watch.observe(screen.getByRole("main"), { childList: true, subtree: true });
  await app.user.click(dialog.getByRole("button", { name: "End the room" }));

  expect(await main().findByText("This room has ended.")).toBeDefined();
  watch.disconnect();
  expect(joins.every((n) => n === 0)).toBe(true);
});

test("the form opens a room of a name 100 characters long in emoji, and says a refused start post under its text", async () => {
  callsOnFakes();
  const app = await renderApp("/voice/new");
  const name = await main().findByRole("textbox", { name: "Name" });
  // 100 characters, 200 UTF-16 units: the server counts the characters.
  await app.user.click(name);
  await app.user.paste("🎨".repeat(100));
  const post = main().getByRole("textbox", { name: "Text of the post" });
  await app.user.clear(post);
  await app.user.click(post);
  await app.user.paste("a".repeat(501));
  await app.user.click(main().getByRole("button", { name: "Open and join" }));

  const said = await main().findByText(/To open the room without it, untick the start post\.$/);
  // It describes the post's text, which it stands under.
  expect(post.getAttribute("aria-describedby")?.split(" ")).toContain(said.closest("[id]")?.id);
  expect(main().queryAllByText("Correct what is marked, then try again.", { exact: false }).length).toBeGreaterThan(0);

  await app.user.click(main().getByRole("checkbox", { name: "Post to this server that the room is open" }));
  await app.user.click(main().getByRole("button", { name: "Open and join" }));
  await waitFor(() => {
    expect(app.path()).toMatch(/^\/voice\/(?!new$)[^/]+$/);
  });
});

test("the settings and the invitations of a room that ended say so, with nothing to try again", async () => {
  const on = fakeApp();
  const id = on.fake.voice.endedRoomId();
  const app = await renderApp(`/voice/${id}/settings`, { on });
  expect(
    await main().findByText("This room has ended, so its settings and invitations are gone with it."),
  ).toBeDefined();
  expect(main().queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
  await app.navigate(`/voice/${id}/invitations`);
  expect(
    await main().findByText("This room has ended, so its settings and invitations are gone with it."),
  ).toBeDefined();
  expect(main().queryAllByRole("button", { name: "Try again" })).toHaveLength(0);
});

test("the line of an answer that failed goes with the hand it was about", async () => {
  const waits = heldWaitsOf(3_000);
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  const failed = "Declining the raised hand of Ren 蓮 did not finish. Try again.";
  app.fake.script("DELETE /voice/rooms/{id}/participants/{account_id}/hand", { fail: 500, times: 1 });
  await app.user.click(main().getByRole("button", { name: "Decline: Ren 蓮" }));
  await waitFor(() => {
    expect(shown(failed)).toHaveLength(1);
  });
  // Another's hand is no reason for it to go.
  app.fake.voice.handRises(app.fake.accountId("marco"));
  await toldOfHands(calls);
  await main().findByRole("button", { name: "1 more" });
  app.fake.voice.handFalls(app.fake.accountId("marco"));
  await toldOfHands(calls);
  expect(shown(failed)).toHaveLength(1);

  app.fake.voice.handFalls(app.fake.accountId("ren"));
  await toldOfHands(calls);
  await waitFor(() => {
    waits.pass();
    expect(rows()).toEqual([]);
  });
  await waitFor(() => {
    expect(shown(failed)).toHaveLength(0);
  });
});

test("an answer that fails after its hand went down says only that it went down", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  const grant = app.fake.script("POST /voice/rooms/{id}/participants/{account_id}/speaking_permission", {
    hold: "request",
    fail: 500,
  });
  await app.user.click(letSpeak("Ren 蓮"));
  await grant.arrived();
  app.fake.voice.handFalls(app.fake.accountId("ren"));
  await calls.clock.advance(0);
  grant.release();
  await rowsRead(["Ren 蓮Hand lowered"]);
  expect(shown(/did not finish/)).toHaveLength(0);
});

test("a hand another host let speak never reads as declined", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  const decline = app.fake.script("DELETE /voice/rooms/{id}/participants/{account_id}/hand", { hold: "request" });
  await app.user.click(main().getByRole("button", { name: "Decline: Ren 蓮" }));
  await decline.arrived();
  app.fake.voice.participantSpeaks(app.fake.accountId("ren"));
  await calls.clock.advance(0);
  await waitFor(() => {
    expect(
      within(main().getByRole("list", { name: "Speakers" })).getAllByRole("button", { name: /^Ren/ }),
    ).toHaveLength(1);
  });
  expect(rows()).not.toContain("Ren 蓮Declined");
  decline.release();
  await decline.served();
  await calls.clock.advance(0);
  await rowsRead(["Ren 蓮Hand lowered"]);
});

test("a hand another host declined does not read as let speak before the server took the reader's answer", async () => {
  const calls = callsOnFakes();
  const { app } = await joined(calls, 2);
  app.fake.voice.handRises(app.fake.accountId("marco"));
  await toldOfHands(calls);
  await app.user.click(await main().findByRole("button", { name: "1 more" }));
  const grant = app.fake.script("POST /voice/rooms/{id}/participants/{account_id}/speaking_permission", {
    hold: "request",
  });
  await app.user.click(letSpeak("Ren 蓮"));
  await grant.arrived();
  // Both hands go down, so Marco's row says the room was told.
  for (const name of ["ren", "marco"]) app.fake.voice.handFalls(app.fake.accountId(name));
  await toldOfHands(calls);
  await waitFor(() => {
    expect(rows()).toContain("MarcoHand lowered");
  });
  expect(rows()).not.toContain("Ren 蓮Can speak now");
  grant.release();
  await grant.served();
  await waitFor(() => {
    expect(rows()).toContain("Ren 蓮Can speak now");
  });
});
