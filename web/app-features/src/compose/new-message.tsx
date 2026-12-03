// SPDX-License-Identifier: AGPL-3.0-only

// The box of a new direct message (FR-212, #3661), under the people the reader picked on the screen that starts one
// (conversations/new-conversation.tsx, which the app gives this box): a new post that is `direct` whatever else, with
// each of the people mentioned before what the reader writes, never in the text; nothing in it changes the audience,
// which its line says. Send cannot be used while no one is picked. Its box is a direct message's (direct-box.tsx).

import { useComposeSettings, type Status } from "@my/app-data";
import { useLocale } from "@my/design-system";
import { useEffect, useState } from "react";
import { stringsIn } from "../locale";
import { DirectBox, mentionsOf } from "./direct-box";
import { emptyDraft, type Draft } from "./model";
import { useComposer } from "./use-composer";

export type NewMessageBoxProps = {
  /** The handles (`acct`) of the people picked, whom it mentions, in the order picked. */
  people: readonly string[];
  /** Their names, as plain text ("Mika and Sora"); empty while no one is picked. */
  names: string;
  /** The emoji picker opens in a sheet (the app's choice on a phone's viewport), else in a popover. */
  pickerSheet?: boolean | undefined;
  /** Hears whether it is being sent, from the press of Send until the server refused it, or for good once posted. */
  onSending?: ((sending: boolean) => void) | undefined;
  /** Hears the post sent. */
  onPosted: (status: Status) => void;
};

/** The box of a new direct message to `people`. */
export function NewMessageBox({ people, names, pickerSheet = false, onSending, onPosted }: NewMessageBoxProps) {
  const { t } = stringsIn(useLocale().locale);
  const settings = useComposeSettings();
  const [initial] = useState<Draft>(() => ({
    ...emptyDraft({ kind: "new" }, settings, crypto.randomUUID()),
    visibility: "direct",
    mentions: mentionsOf(people),
  }));
  const c = useComposer(initial, { onPosted, onKept: () => undefined });
  const { draft, change } = c;
  // Whom it mentions is whom the reader picked, as they pick; it stays direct.
  const mentions = mentionsOf(people);
  useEffect(() => {
    if (draft.mentions !== mentions || draft.visibility !== "direct") change({ mentions, visibility: "direct" });
  }, [mentions, draft.mentions, draft.visibility, change]);
  const sending = c.phase.kind === "posting";
  useEffect(() => {
    onSending?.(sending);
  }, [sending, onSending]);
  const nobody = people.length === 0;
  return (
    <DirectBox
      composer={c}
      label={nobody ? t("conversations.new.title") : t("compose.in_place.form", { names })}
      to={t("compose.visibility.direct")}
      sendLabel={nobody ? t("compose.in_place.send") : t("compose.in_place.send_to", { names })}
      ready={!nobody}
      pickerSheet={pickerSheet}
    />
  );
}
