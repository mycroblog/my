// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from "bun:test";
import { navigationKind } from "./transitions";

const at = (pathname: string, index: number) => ({ pathname, state: { __TSR_index: index } });
/** A location an on-screen Back led to, in the history's place `index`. */
const back = (pathname: string, index: number) => ({ pathname, state: { __TSR_index: index, back: true } });

test("the first screen and a change of the address alone do not move", () => {
  expect(navigationKind({ toLocation: at("/", 0) })).toBe("none");
  expect(navigationKind({ fromLocation: at("/", 0), toLocation: at("/", 1) })).toBe("none");
});

test("one place of the navigation changes to another with no move, forward and back", () => {
  expect(navigationKind({ fromLocation: at("/", 0), toLocation: at("/notifications", 1) })).toBe("none");
  expect(navigationKind({ fromLocation: at("/notifications", 1), toLocation: at("/", 0) })).toBe("none");
});

test("elsewhere a navigation pushes, and going back in the history pops", () => {
  expect(navigationKind({ fromLocation: at("/", 0), toLocation: at("/@alice", 1) })).toBe("push");
  expect(navigationKind({ fromLocation: at("/@alice", 1), toLocation: at("/", 0) })).toBe("pop");
});

test("a post and a profile push from the timeline and the notifications, and pop back to them", () => {
  const post = "/@alice@remote.example/status/0190a5d0-0000-7000-8000-000000000001";
  expect(navigationKind({ fromLocation: at("/", 0), toLocation: at(post, 1) })).toBe("push");
  expect(navigationKind({ fromLocation: at(post, 1), toLocation: at("/@alice@remote.example", 2) })).toBe("push");
  expect(navigationKind({ fromLocation: at("/@alice@remote.example", 2), toLocation: at(post, 1) })).toBe("pop");
  expect(navigationKind({ fromLocation: at(post, 1), toLocation: at("/", 0) })).toBe("pop");
  expect(navigationKind({ fromLocation: at("/notifications", 0), toLocation: at("/@bob", 1) })).toBe("push");
  expect(navigationKind({ fromLocation: at("/@bob", 1), toLocation: at("/notifications", 0) })).toBe("pop");
});

test("the sign-in opens by a page load, as a first screen, and a move to it within the app pushes", () => {
  expect(navigationKind({ toLocation: at("/login", 0) })).toBe("none");
  expect(navigationKind({ toLocation: at("/login/callback", 0) })).toBe("none");
  expect(navigationKind({ fromLocation: at("/", 0), toLocation: at("/login", 1) })).toBe("push");
});

test("a new direct message pushes from the list, the conversation sent pushes in its place, and back pops", () => {
  const conversation = "/conversations/0190a5d0-0000-7000-8000-000000000002";
  expect(navigationKind({ fromLocation: at("/conversations", 0), toLocation: at("/conversations/new", 1) })).toBe(
    "push",
  );
  expect(navigationKind({ fromLocation: at("/conversations/new", 1), toLocation: at("/conversations", 0) })).toBe(
    "pop",
  );
  // Sent, the conversation takes the new message's place in the history: deeper still, at the same index.
  expect(navigationKind({ fromLocation: at("/conversations/new", 1), toLocation: at(conversation, 1) })).toBe("push");
  expect(navigationKind({ fromLocation: at(conversation, 1), toLocation: at("/conversations", 0) })).toBe("pop");
});

test("an on-screen Back pops to its parent whatever the history's index: in the screen's place, or after it", () => {
  const conversation = "/conversations/0190a5d0-0000-7000-8000-000000000002";
  // Opened directly, the screen has nothing behind it: the parent takes its place.
  expect(navigationKind({ fromLocation: at(conversation, 0), toLocation: back("/conversations", 0) })).toBe("pop");
  expect(navigationKind({ fromLocation: at("/settings/display", 0), toLocation: back("/settings", 0) })).toBe("pop");
  expect(
    navigationKind({ fromLocation: at("/settings/filters/new", 3), toLocation: back("/settings/filters", 3) }),
  ).toBe("pop");
  // At a later index, as a push would leave it, the parent still comes back.
  expect(navigationKind({ fromLocation: at(conversation, 0), toLocation: back("/conversations", 1) })).toBe("pop");
  // Without the mark, the same change moves deeper.
  expect(navigationKind({ fromLocation: at(conversation, 0), toLocation: at("/conversations", 0) })).toBe("push");
  expect(navigationKind({ fromLocation: at(conversation, 0), toLocation: at("/conversations", 1) })).toBe("push");
});

test("a navigation moves in three kinds: push, pop, or none; no change replaces the screen with a crossfade", () => {
  // @ts-expect-error -- `replace` is no kind of a navigation's move.
  const replace: ReturnType<typeof navigationKind> = "replace";
  expect(["push", "pop", "none"]).not.toContain(replace);
});

test("the mark of a Back moves neither a change between places nor a change of the address alone", () => {
  expect(navigationKind({ fromLocation: at("/notifications", 0), toLocation: back("/", 0) })).toBe("none");
  expect(navigationKind({ fromLocation: at("/", 0), toLocation: back("/notifications", 1) })).toBe("none");
  expect(navigationKind({ fromLocation: at("/settings", 0), toLocation: back("/settings", 0) })).toBe("none");
  expect(navigationKind({ toLocation: back("/conversations", 0) })).toBe("none");
});
