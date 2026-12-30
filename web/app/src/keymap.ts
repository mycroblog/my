// SPDX-License-Identifier: AGPL-3.0-only

// The one keymap of the web client (ADR-0025 §4): which keys run which action, by the action's ID, which AppRoot
// gives ShortcutProvider. The keys follow other fediverse clients, and none is one the browser keeps (Ctrl or ⌘ with
// N, T or W), which the provider refuses. timeline.next and timeline.previous are bound by the column of
// @my/app-components, compose.open, timeline.enter and timeline.newest by the
// app's frame: j enters the timeline while the focus is outside its posts, and moves on inside it.

import type { Keymap } from "@my/design-system";

export const keymap = {
  "shortcuts.help": { keys: ["?"] },
  "compose.open": { keys: ["n"] },
  "timeline.enter": { keys: ["j"] },
  "timeline.next": { keys: ["j", "ArrowDown"] },
  "timeline.previous": { keys: ["k", "ArrowUp"] },
  "timeline.newest": { keys: ["."] },
  "post.open": { keys: ["o", "Enter"] },
  "post.reply": { keys: ["r"] },
  "post.boost": { keys: ["b"] },
  "post.quote": { keys: ["q"] },
  "post.favourite": { keys: ["f"] },
  "post.react": { keys: ["e"] },
  "post.bookmark": { keys: ["s"] },
  "post.author": { keys: ["p"] },
  "post.warning": { keys: ["x"] },
  "post.media": { keys: ["v"] },
  "post.more": { keys: ["m"] },
} as const satisfies Keymap;
