// SPDX-License-Identifier: AGPL-3.0-only

// The screen of an entry of an area of the staff's at /<area>/<entry> (ADR-0058 §2), under its name, which reads its
// address's query and changes it. Only the entries' routes import it: it names the entries' chunks.

import { StaffEntryScreen, staffHref, useStaffTitle, type StaffArea } from "@my/app-features";
import { useLocation, useRouter } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { ScreenHeading } from "./heading";
import { SignedOut } from "./signed-out";
import { searchOfQuery } from "./staff";

function Entry({ area, entry }: { area: StaffArea; entry: string }) {
  const t = useStrings();
  const router = useRouter();
  const pathname = useLocation({ select: (l) => l.pathname });
  const query = useLocation({ select: (l) => l.searchStr });
  const title = useStaffTitle(area, entry);
  return (
    <>
      <ScreenHeading>{title ?? t(area === "moderation" ? "app.moderation" : "app.admin")}</ScreenHeading>
      <StaffEntryScreen
        area={area}
        entry={entry}
        search={searchOfQuery(query)}
        onSearch={(search) => {
          void router.navigate({ href: staffHref(pathname, search) });
        }}
        go={(href) => {
          void router.navigate({ href });
        }}
      />
    </>
  );
}

/** The screen of the entry of `area` at `entry` for a signed-in reader; without a session, the ask to sign in. */
export function StaffEntryPage({ area, entry, signedIn }: { area: StaffArea; entry: string; signedIn: boolean }) {
  const t = useStrings();
  if (signedIn) return <Entry key={`${area}/${entry}`} area={area} entry={entry} />;
  return (
    <>
      <ScreenHeading>{t(area === "moderation" ? "app.moderation" : "app.admin")}</ScreenHeading>
      <SignedOut returnTo={`/${area}/${entry}`} />
    </>
  );
}
