// SPDX-License-Identifier: AGPL-3.0-only

// The keys of a call (`c`, then a letter; the app's keymap): each does what a control of the call does, where that
// control shows and can be pressed. The room's page declares those of its controls (room.tsx, room-foot.tsx); on the
// other screens the call's bar has the microphone and leaving (`CallBarKeys`).

import type { ActionNames } from "@my/app-components";
import { Spoken, useAction, useLocale } from "@my/design-system";
import { useState } from "react";
import { stringsIn } from "../locale";
import { muteCall, type Call } from "./store";

type CallKeyId = "join" | "microphone" | "hand" | "react" | "leave";

/** The names of the keys of a call apart from what a press does now, for the settings that change them. */
export function useCallActionNames(): ActionNames<`call.${CallKeyId}`> {
  const { t } = stringsIn(useLocale().locale);
  return {
    heading: t("voice.keys"),
    names: {
      "call.join": t("voice.join"),
      "call.microphone": t("voice.key_microphone"),
      "call.hand": t("voice.key_hand"),
      "call.react": t("voice.react"),
      "call.leave": t("voice.leave"),
    },
  };
}

/** The key of one control of the call, listed by the control's name (`label`), which says what a press does now. */
export function CallKey({ id, label, onPress }: { id: CallKeyId; label: string; onPress: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  useAction(
    `call.${id}`,
    () => {
      onPress();
    },
    { scope: "screen", label, group: "call", groupLabel: t("voice.keys") },
  );
  return null;
}

/**
 * The keys of the call's bar, on the screens that show it: the microphone, for one who speaks, and leaving. The focus
 * is elsewhere as they act, so what became of the microphone is said.
 */
export function CallBarKeys({ call, onLeave }: { call: Call; onLeave: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  const [told, setTold] = useState<{ words: string; n: number } | null>(null);
  return (
    <>
      {call.speaks !== false && (
        <CallKey
          id="microphone"
          label={t(call.muted ? "voice.unmute" : "voice.mute")}
          onPress={() => {
            muteCall(!call.muted);
            setTold((last) => ({
              words: t("voice.microphone_said", { state: call.muted ? "on" : "off" }),
              n: (last?.n ?? 0) + 1,
            }));
          }}
        />
      )}
      <CallKey id="leave" label={t("voice.leave")} onPress={onLeave} />
      <div role="status">{told !== null && <Spoken key={told.n}>{told.words}</Spoken>}</div>
    </>
  );
}
