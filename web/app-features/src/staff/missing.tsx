// SPDX-License-Identifier: AGPL-3.0-only

// In a screen's place, at an address of the staff's screens that names none open to the reader.

import { FeedNotice, TextLink } from "@my/design-system";
import type { ReactNode } from "react";
import { staffRootPath, type StaffArea } from "./entries";
import { useStaffStrings } from "./parts";

/** The words of the way to the root of each area. */
const rootWords = { moderation: "staff.missing.moderation", admin: "staff.missing.admin" } as const;

/**
 * In a screen's place, at an address of `area` that names no screen open to the reader (none, or one their
 * permissions do not open): it says so once, with the link to the area's root.
 */
export function StaffMissing({ area }: { area: StaffArea }): ReactNode {
  const { t } = useStaffStrings();
  return (
    <FeedNotice alert lead action={<TextLink href={staffRootPath(area)}>{t(rootWords[area])}</TextLink>}>
      {t("staff.missing")}
    </FeedNotice>
  );
}
