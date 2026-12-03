// SPDX-License-Identifier: AGPL-3.0-only

// The reply in place at the end of a conversation of direct messages (FR-212): a reply to its latest post that keeps
// `direct` and its people, each of them mentioned before what the reader writes, which the line over the text names
// instead of the text holding them. Its box is a direct message's (direct-box.tsx): Reply sends it, and the box
// empties for the next one; a reply the server refuses keeps what was written and says why. A newer latest post
// arriving while the reader writes is what the reply answers then. Its logic is the composer's (use-composer.ts).

import { useComposeSettings, type Status } from "@my/app-data";
import { useLocale } from "@my/design-system";
import { useEffect, useState } from "react";
import { stringsIn } from "../locale";
import { DirectBox, mentionsOf } from "./direct-box";
import { emptyDraft, type Draft } from "./model";
import { useComposer } from "./use-composer";

export type InPlaceReplyProps = {
  /** The ID of the post it replies to: the conversation's latest. */
  to: string;
  /** The handles (`acct`) of the conversation's other accounts, whom it mentions. */
  people: readonly string[];
  /** The other accounts' names as the conversation's head lists them, as plain text ("Mika and Ren"). */
  names: string;
  /** The emoji picker opens in a sheet (the app's choice on a phone's viewport), else in a popover. */
  pickerSheet?: boolean | undefined;
  /** Hears each reply posted. */
  onPosted?: ((status: Status) => void) | undefined;
};

/** The reply in place, an empty one after each reply posted. */
export function InPlaceReply(props: InPlaceReplyProps) {
  const [round, setRound] = useState(0);
  return (
    <Box
      key={round}
      {...props}
      onPosted={(status) => {
        setRound(round + 1);
        props.onPosted?.(status);
      }}
    />
  );
}

function Box({ to, people, names, pickerSheet = false, onPosted }: InPlaceReplyProps) {
  const { t } = stringsIn(useLocale().locale);
  const settings = useComposeSettings();
  const [initial] = useState<Draft>(() => ({
    ...emptyDraft({ kind: "reply", id: to }, settings, crypto.randomUUID()),
    visibility: "direct",
    mentions: mentionsOf(people),
  }));
  const c = useComposer(initial, {
    onPosted: (status) => {
      onPosted?.(status);
    },
    onKept: () => undefined,
  });
  const { draft, change } = c;
  // A newer latest post, or the people with it, is what the reply answers and mentions from then on.
  const mentions = mentionsOf(people);
  const target = draft.target.kind === "reply" ? draft.target.id : undefined;
  useEffect(() => {
    if (target !== to || draft.mentions !== mentions) change({ target: { kind: "reply", id: to }, mentions });
  }, [to, mentions, target, draft.mentions, change]);
  return (
    <DirectBox
      composer={c}
      label={t("compose.in_place.form", { names })}
      to={t("compose.in_place.to", { names })}
      visibility={t("compose.visibility.direct")}
      sendLabel={t("compose.in_place.send_to", { names })}
      pickerSheet={pickerSheet}
    />
  );
}
