// SPDX-License-Identifier: AGPL-3.0-only

// The words of the features' own screens, for a sample that draws one outside its screen (the scenes of the landing
// pages, web/app): a voice chat room, an event, a notification, the menu about an account, the moderators' reports
// and audit log, and the supporters' page, each in the words its screen says, so that a sample never words a screen
// its own way.

import type { reportCategories } from "@my/app-data";
import { useLocale } from "@my/design-system";
import type { ReactNode } from "react";
import { stringsIn } from "./locale";
import { formatParts } from "./slots";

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
  /** The moderators' queue of reports, what a report's screen offers to do, and the audit log. */
  readonly reports: {
    /** The queue's name, and the names of its columns. */
    readonly table: string;
    readonly columns: {
      readonly account: string;
      readonly category: string;
      readonly filed: string;
      readonly state: string;
    };
    readonly category: (category: (typeof reportCategories)[number]) => string;
    /** Who filed a report, by their `handle`. */
    readonly by: (handle: string) => string;
    readonly open: string;
    readonly assignedYou: string;
    /** What the screen of a report the reader handles offers: Unassign, and Resolve with the two ways of its menu. */
    readonly unassign: string;
    readonly resolve: string;
    readonly actioned: string;
    readonly dismissed: string;
    readonly auditLog: string;
    /** The audit log's sentence of a report a moderator took, around who took it and whom the report is about. */
    readonly assigned: (names: { readonly actor: ReactNode; readonly target: ReactNode }) => ReactNode;
  };
  /** The supporters' page: the heading of its plans, and of its list of supporters. */
  readonly supporters: { readonly plans: string; readonly list: string };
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
    reports: {
      table: t("staff.reports.table"),
      columns: {
        account: t("staff.reports.column.account"),
        category: t("staff.reports.column.category"),
        filed: t("staff.reports.column.filed"),
        state: t("staff.reports.column.state"),
      },
      category: (category) => t("staff.report.category", { category }),
      by: (handle) => t("staff.reports.by", { handle }),
      open: t("staff.report.state.open"),
      assignedYou: t("staff.report.state.assigned_you"),
      unassign: t("staff.report.unassign"),
      resolve: t("staff.report.resolve"),
      actioned: t("staff.report.resolve.actioned"),
      dismissed: t("staff.report.resolve.dismissed"),
      auditLog: t("staff_audit.entry.audit_log"),
      assigned: (names) => formatParts(t, "staff_audit.action.report_assigned", {}, names),
    },
    supporters: { plans: t("supporters.plans"), list: t("supporters.list") },
  };
}
