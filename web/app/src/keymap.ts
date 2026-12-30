// SPDX-License-Identifier: AGPL-3.0-only

// The one keymap of the web client (ADR-0025 §4): which keys run which action, by the action's ID, which AppRoot
// gives ShortcutProvider. The keys follow other fediverse clients, and none is one the browser keeps (Ctrl or ⌘ with
// N, T or W), which the provider refuses. timeline.next and timeline.previous are bound by the column of
// @my/app-components, compose.open, list.next, list.previous and timeline.newest by the app's frame, the go actions by
// its places (shell/go.tsx), and the call actions by the voice chat of @my/app-features. j and k move through the rows
// of a screen's list, and j from outside a timeline enters it, where the timeline's own keys take over.
//
// It is the default: the reader may choose other keys for those that are characters, on their device (key-choices.ts of
// @my/design-system). An action says where it acts (`scope`), by which its keys are kept apart from the others', and has
// its name for the settings in shell/shortcut-actions.ts, without which it does not compile. A new action may take any key
// no other has here: a reader who chose that key keeps it. An action's ID is what a choice is kept by, so it stays.

import type { ScopedKeymap } from "@my/design-system";

export const keymap = {
  "shortcuts.help": { keys: ["?"], scope: "screen" },
  "compose.open": { keys: ["n"], scope: "screen" },
  "list.next": { keys: ["j"], scope: "screen" },
  "list.previous": { keys: ["k"], scope: "screen" },
  "timeline.newest": { keys: ["."], scope: "screen" },
  "call.join": { keys: ["c j"], scope: "screen" },
  "call.microphone": { keys: ["c m"], scope: "screen" },
  "call.hand": { keys: ["c h"], scope: "screen" },
  "call.react": { keys: ["c r"], scope: "screen" },
  "call.leave": { keys: ["c l"], scope: "screen" },
  "go.home": { keys: ["g h"], scope: "screen" },
  "go.notifications": { keys: ["g n"], scope: "screen" },
  "go.local": { keys: ["g l"], scope: "screen" },
  "go.federated": { keys: ["g t"], scope: "screen" },
  "go.direct_messages": { keys: ["g d"], scope: "screen" },
  "go.favourites": { keys: ["g f"], scope: "screen" },
  "go.bookmarks": { keys: ["g b"], scope: "screen" },
  "go.lists": { keys: ["g i"], scope: "screen" },
  "go.voice_rooms": { keys: ["g v"], scope: "screen" },
  "go.events": { keys: ["g e"], scope: "screen" },
  "go.follow_requests": { keys: ["g r"], scope: "screen" },
  "go.blocked": { keys: ["g k"], scope: "screen" },
  "go.muted": { keys: ["g m"], scope: "screen" },
  "go.settings": { keys: ["g s"], scope: "screen" },
  "timeline.next": { keys: ["j", "ArrowDown"], scope: "focus", over: "list.next" },
  "timeline.previous": { keys: ["k", "ArrowUp"], scope: "focus", over: "list.previous" },
  "post.open": { keys: ["o", "Enter"], scope: "focus" },
  "post.reply": { keys: ["r"], scope: "focus" },
  "post.boost": { keys: ["b"], scope: "focus" },
  "post.quote": { keys: ["q"], scope: "focus" },
  "post.favourite": { keys: ["f"], scope: "focus" },
  "post.react": { keys: ["e"], scope: "focus" },
  "post.bookmark": { keys: ["s"], scope: "focus" },
  "post.author": { keys: ["p"], scope: "focus" },
  "post.warning": { keys: ["x"], scope: "focus" },
  "post.media": { keys: ["v"], scope: "focus" },
  "post.more": { keys: ["m"], scope: "focus" },
} as const satisfies ScopedKeymap;

/** The ID of an action of the keymap. */
export type ActionId = keyof typeof keymap;
