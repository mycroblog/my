// SPDX-License-Identifier: AGPL-3.0-only

// The words of the features' own screens, for a sample that draws one outside its screen (the scenes of the server's
// landing page, web/app): a voice chat room, an event, a notification, and the menu about an account, each in the
// words its screen says, so that a sample never words a screen its own way.

import { useLocale } from "@my/design-system";
import { stringsIn } from "./locale";

/** The words of the screens a sample draws. */
export type SampleWords = {
  readonly room: {
    readonly speakers: string;
    readonly listeners: string;
    readonly host: string;
    readonly speaking: string;
    readonly hand: string;
    /** The controls of someone in the room who listens: their toolbar's name, and what each does. */
    readonly controls: string;
    readonly raiseHand: string;
    readonly react: string;
    readonly leave: string;
  };
  readonly event: {
    readonly where: string;
    readonly inPerson: string;
    readonly voiceRoom: string;
    readonly roomOpens: string;
    readonly yourAnswer: string;
    readonly answers: { readonly yes: string; readonly maybe: string; readonly no: string };
  };
  /** The sentence of the notification of a mention by `name`. */
  readonly mentioned: (name: string) => string;
  readonly menu: { readonly mute: string; readonly block: string; readonly report: string };
};

/** The words of the screens a sample draws, in the reader's locale. */
export function useSampleWords(): SampleWords {
  const { t } = stringsIn(useLocale().locale);
  return {
    room: {
      speakers: t("voice.speakers"),
      listeners: t("voice.listeners"),
      host: t("voice.role_host"),
      speaking: t("voice.speaking"),
      hand: t("voice.hand"),
      controls: t("voice.controls"),
      raiseHand: t("voice.raise_hand"),
      react: t("voice.react"),
      leave: t("voice.leave"),
    },
    event: {
      where: t("events.where"),
      inPerson: t("events.place_physical"),
      voiceRoom: t("events.place_voice"),
      roomOpens: t("events.room_opens"),
      yourAnswer: t("events.your_answer"),
      answers: {
        yes: t("events.answer", { answer: "going" }),
        maybe: t("events.answer", { answer: "maybe" }),
        no: t("events.answer", { answer: "declined" }),
      },
    },
    mentioned: (name) => t("notifications.kind.mention", { name }),
    menu: { mute: t("profile.mute"), block: t("profile.block"), report: t("report.menu") },
  };
}
