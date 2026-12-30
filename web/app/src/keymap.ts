// SPDX-License-Identifier: AGPL-3.0-only

// The one keymap of the web client (ADR-0025 §4): which keys run which action, by the action's ID, which AppRoot
// gives ShortcutProvider. The keys follow other fediverse clients, and none is one the browser keeps (Ctrl or ⌘ with
// N, T or W), which the provider refuses. timeline.next and timeline.previous are bound by the column of
// @my/app-components, compose.open, timeline.enter and timeline.newest by the
// app's frame, and the go actions by its places (shell/go.tsx): j enters the timeline while the focus is outside its posts, and moves on inside it.

import type { Keymap } from "@my/design-system";

export const keymap = {
  "shortcuts.help": { keys: ["?"] },
  "compose.open": { keys: ["n"] },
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
