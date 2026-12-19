// SPDX-License-Identifier: AGPL-3.0-only

// The screen at an entry's address, /<area>/<path> (ADR-0058 §2): the entry's; an address that names no screen open to
// the reader says so once, with the link to the area's root. Each screen is a chunk of its own, which the entry's
// route fetches, as the report's route does the queue beside the report. They are named here and not in the list of
// entries (entries.tsx), which the app's shell reads: what names a chunk is built anew with it, and what imports that
// too.

import { Placeholder } from "@my/design-system";
import type { ReactNode } from "react";
import { screenChunk, type ScreenChunk } from "../screen-chunk";
import {
  useStaffEntry,
  useStaffFacts,
  type StaffAddress,
  type StaffArea,
  type StaffEntryProps,
  type StaffPath,
} from "./entries";
import { StaffMissing } from "./missing";
import { useStaffStrings } from "./parts";
import { placeReportQueue } from "./reports/beside";

/** The screen of each entry. */
const screens: Readonly<Record<StaffPath, ScreenChunk<StaffEntryProps>>> = {
  reports: screenChunk(() => import("./reports/queue").then((m) => m.ReportQueueScreen)),
  settings: screenChunk(() => import("./settings/screen").then((m) => m.AdminSettingsScreen)),
  documents: screenChunk(() => import("./documents").then((m) => m.AdminDocumentsScreen)),
  rules: screenChunk(() => import("./rules").then((m) => m.AdminRulesScreen)),
  translation: screenChunk(() => import("./settings/translation").then((m) => m.TranslationSettingsScreen)),
  relays: screenChunk(() => import("./relays").then((m) => m.AdminRelaysScreen)),
  "login-providers": screenChunk(() => import("./login-providers").then((m) => m.AdminLoginProvidersScreen)),
  "oauth-apps": screenChunk(() => import("./oauth-apps").then((m) => m.AdminOAuthAppsScreen)),
  theme: screenChunk(() => import("./theme/screen").then((m) => m.AdminThemeScreen)),
  closure: screenChunk(() => import("./closure/screen").then((m) => m.AdminClosureScreen)),
  finance: screenChunk(() => import("./finance/overview").then((m) => m.FinanceAdminScreen)),
  supporters: screenChunk(() => import("./supporters/program").then((m) => m.SupportersAdminScreen)),
  roles: screenChunk(() => import("./server/roles").then((m) => m.AdminRolesScreen)),
  announcements: screenChunk(() => import("./server/announcements").then((m) => m.AdminAnnouncementsScreen)),
  "custom-emojis": screenChunk(() => import("./server/emoji").then((m) => m.AdminEmojiScreen)),
  webhooks: screenChunk(() => import("./server/webhooks").then((m) => m.AdminWebhooksScreen)),
  appeals: screenChunk(() => import("./accounts/appeals").then((m) => m.AppealQueueScreen)),
  registrations: screenChunk(() => import("./accounts/registrations").then((m) => m.RegistrationsScreen)),
  "hook-decisions": screenChunk(() => import("./accounts/hooks").then((m) => m.HookDecisionsScreen)),
  accounts: screenChunk(() => import("./accounts/search").then((m) => m.AccountSearchScreen)),
  "signup-blocks": screenChunk(() => import("./accounts/signup-blocks").then((m) => m.SignupBlocksScreen)),
  invites: screenChunk(() => import("./accounts/invites").then((m) => m.InvitesScreen)),
  "link-card-domains": screenChunk(() => import("./operations/link-cards").then((m) => m.LinkCardRulesScreen)),
  "link-cards": screenChunk(() => import("./operations/link-card-refetch").then((m) => m.LinkCardRefetchScreen)),
  jobs: screenChunk(() => import("./operations/jobs").then((m) => m.JobQueueScreen)),
  errors: screenChunk(() => import("./operations/errors").then((m) => m.ErrorGroupsScreen)),
  "ux-measurements": screenChunk(() => import("./operations/ux").then((m) => m.UXMeasurementsScreen)),
  "domain-actions": screenChunk(() => import("./domains/actions").then((m) => m.DomainActionsScreen)),
  instances: screenChunk(() => import("./domains/servers").then((m) => m.RemoteServersScreen)),
  "audit-log": screenChunk(() => import("./domains/audit").then((m) => m.AuditLogScreen)),
};

/** The same, by an address's path, which may name no entry. */
const screenOf = new Map<string, ScreenChunk<StaffEntryProps>>(Object.entries(screens));

/** Fetches the code of the screen of the entry at `path`, for its route to wait for; nothing to wait for once it is here. */
export const fetchStaffEntry = (path: string): Promise<void> | undefined => screenOf.get(path)?.load();

/** Fetches the code of every entry's screen, for the tests. */
export const fetchEveryStaffEntry = async (): Promise<void> => {
  await Promise.all(Object.values(screens).map(async (screen) => screen.load()));
};

/** Fetches the code of the queue beside a report, for the report's route; nothing stands there when it fails. */
export const fetchReportQueueBeside = (): Promise<void> =>
  import("./reports/queue").then(
    (m) => {
      placeReportQueue(m.ReportQueueBeside);
    },
    () => undefined,
  );

export type StaffEntryScreenProps = StaffAddress & { area: StaffArea; entry: string };

/** The screen of the entry of `area` at `entry`, or that the address names none open to the reader. */
export function StaffEntryScreen({ area, entry, ...address }: StaffEntryScreenProps): ReactNode {
  const { t } = useStaffStrings();
  const found = useStaffEntry(area, entry);
  if (!useStaffFacts().known)
    return <Placeholder place="section" state="loading" shape="row" label={t("staff.root.loading")} />;
  const Screen = screenOf.get(entry);
  if (found === undefined || Screen === undefined) return <StaffMissing area={area} />;
  return <Screen {...address} />;
}
