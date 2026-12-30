// SPDX-License-Identifier: AGPL-3.0-only

// The keyboard shortcuts as the settings list them: every action of the keymap by its name, whatever the screen shows,
// in groups. An action of the keymap with no name here does not compile.

import { usePostActionNames } from "@my/app-components";
import { useCallActionNames, type ShortcutActions } from "@my/app-features";
import { useShortcutHelpName } from "@my/design-system";
import { keymap, type ActionId } from "../keymap";
import { useStrings } from "../locale";
import { goNames } from "./go";

/** The keymap and the names of its actions, in the reader's language. */
export function useShortcutActions(): ShortcutActions {
  const t = useStrings();
  const { post, timeline } = usePostActionNames();
  const call = useCallActionNames();
  const app = {
    "shortcuts.help": useShortcutHelpName(),
    "compose.open": t("app.compose"),
    "list.next": t("app.next_item"),
    "list.previous": t("app.previous_item"),
    "timeline.newest": t("app.newest"),
  };
  const go = Object.fromEntries(Object.entries(goNames).map(([id, name]) => [id, t(name)])) as Record<
    keyof typeof goNames,
    string
  >;
  return {
    keymap,
    names: { ...app, ...go, ...timeline.names, ...post.names, ...call.names } satisfies Record<ActionId, string>,
    groups: [
      { heading: t("app.shortcuts_everywhere"), names: app },
      { heading: t("app.go"), names: go },
      timeline,
      post,
      call,
    ],
  };
}
