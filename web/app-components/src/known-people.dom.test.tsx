// SPDX-License-Identifier: AGPL-3.0-only

// What the reader learns of the people of an event or a room: one sentence for a block, a mute or both, nothing for
// neither, and the sentence of those who cannot be shown; and what the confirmation of a block says beforehand.

import { expect, test } from "bun:test";
import { cleanup, screen } from "@testing-library/react";
import { BlockConfirm } from "./block-confirm";
import { KnownPeopleNote, UnlistedNote, type KnownPeople, type KnownPeoplePlace } from "./known-people";
import { inLocale } from "./test/post";

function said(place: KnownPeoplePlace, people: KnownPeople): string[] {
  cleanup();
  inLocale(<KnownPeopleNote place={place} {...people} />, "en");
  return screen.queryAllByRole("paragraph").map((p) => p.textContent);
}

test("one sentence says that someone the reader blocks, mutes, or both, is there", () => {
  expect(said("event", { blocks: true })).toEqual(["Someone you block is among the attendees."]);
  expect(said("event", { blocks: false, mutes: true })).toEqual(["Someone you mute is among the attendees."]);
  expect(said("poll", { blocks: true, mutes: true })).toEqual(["People you block or mute answered this poll."]);
  expect(said("room", { blocks: true })).toEqual(["Someone you block is in this room."]);
});

test("nothing is said while no one is, or while the server does not tell", () => {
  expect(said("event", { blocks: false, mutes: false })).toEqual([]);
  expect(said("room", {})).toEqual([]);
});

test("the attendees who cannot be shown are told of without a reason", () => {
  inLocale(<UnlistedNote place="event" />, "en");
  expect(screen.getByRole("paragraph").textContent).toBe("Some attendees cannot be shown.");
});

test("the confirmation of a block tells of the events for an account of this server alone", () => {
  const lines = (local: boolean) => {
    cleanup();
    inLocale(<BlockConfirm handle="@sam" local={local} layer={false} onCancel={() => {}} onConfirm={() => {}} />, "en");
    expect(screen.getByRole("alertdialog", { name: "Block @sam?" })).toBeDefined();
    return screen.getAllByRole("paragraph").map((p) => p.textContent);
  };
  expect(lines(true)).toHaveLength(3);
  expect(lines(true)[1]).toBe("You leave the upcoming events of theirs that you answered, and they leave yours.");
  expect(lines(false)).toHaveLength(2);
  expect(lines(false).join(" ")).not.toContain("event");
});
