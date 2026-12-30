// SPDX-License-Identifier: AGPL-3.0-only

// The one keymap of the web client (ADR-0025 §4): which keys run which action, by the action's ID, which AppRoot
// gives ShortcutProvider. The keys follow other fediverse clients, and none is one the browser keeps (Ctrl or ⌘ with
// N, T or W), which the provider refuses. timeline.next and timeline.previous are bound by the column of
// @my/app-components, compose.open, list.next, list.previous and timeline.newest by the app's frame, the go actions by
// its places (shell/go.tsx), and the call actions by the voice chat of @my/app-features. j and k move through the rows
// of a screen's list, and j from outside a timeline enters it, where the timeline's own keys take over.

import type { Keymap } from "@my/design-system";

export const keymap = {
  "shortcuts.help": { keys: ["?"] },
  "compose.open": { keys: ["n"] },
  "list.next": { keys: ["j"] },
  "list.previous": { keys: ["k"] },
  "timeline.newest": { keys: ["."] },
  "call.join": { keys: ["c j"] },
  "call.microphone": { keys: ["c m"] },
  "call.hand": { keys: ["c h"] },
  "call.react": { keys: ["c r"] },
  "call.leave": { keys: ["c l"] },
  "go.home": { keys: ["g h"] },
  "go.notifications": { keys: ["g n"] },
  "go.local": { keys: ["g l"] },
  "go.federated": { keys: ["g t"] },
  "go.direct_messages": { keys: ["g d"] },
  "go.favourites": { keys: ["g f"] },
  "go.bookmarks": { keys: ["g b"] },
  "go.lists": { keys: ["g i"] },
  "go.voice_rooms": { keys: ["g v"] },
  "go.events": { keys: ["g e"] },
  "go.follow_requests": { keys: ["g r"] },
  "go.blocked": { keys: ["g k"] },
  "go.muted": { keys: ["g m"] },
  "go.settings": { keys: ["g s"] },
  "timeline.next": { keys: ["j", "ArrowDown"] },
  "timeline.previous": { keys: ["k", "ArrowUp"] },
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
