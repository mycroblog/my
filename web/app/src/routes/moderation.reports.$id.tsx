// SPDX-License-Identifier: AGPL-3.0-only

// A report as a moderator opens it, at /moderation/reports/{id} (ADR-0058 §2), under the queue of reports: its query
// is the queue's the reader came from (its filters and page), which its way back and the column beside it keep. A
// reader whose permissions do not open the queue reads that the address names no screen open to them, as the queue's
// own address says. Without a session it asks the reader to sign in.

import { loadReport, viewerQuery } from "@my/app-data";
import { reportQueuePath } from "@my/app-components";
import {
  fetchReportQueueBeside,
  ReportScreen,
  StaffMissing,
  staffHref,
  useReportTitle,
  useStaffEntry,
  useStaffFacts,
} from "@my/app-features";
import { createFileRoute, getRouteApi, useLocation } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenCode, screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";
import { searchOfQuery } from "../shell/staff";
import { useBack } from "../shell/back";

export const Route = createFileRoute("/moderation/reports/$id")({
  loader: ({ context, params }) => {
    screenLoad(context, async (data) => {
      const viewer = await data.queryClient.query({ ...viewerQuery(data), staleTime: Infinity }).catch(() => undefined);
      if (viewer?.permissions.includes("manage_reports") === true) await loadReport(data, params.id);
    });
    // The queue beside the report, whose code comes with the route's.
    return screenCode(context, fetchReportQueueBeside);
  },
  component: ReportPage,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/moderation/reports/$id");

function Report({ id }: { id: string }) {
  const t = useStrings();
  const search = searchOfQuery(useLocation({ select: (l) => l.searchStr }));
  const back = useBack(staffHref(reportQueuePath, search));
  const title = useReportTitle(id);
  return (
    <>
      <ScreenHeading>{title ?? t("app.report")}</ScreenHeading>
      <ReportScreen key={id} id={id} search={search} onBack={back} />
    </>
  );
}

/** The report, unless the reader's permissions turn out not to open the queue: then that the address names no screen open to them. */
function Opened({ id }: { id: string }) {
  const t = useStrings();
  const known = useStaffFacts().known;
  const queue = useStaffEntry("moderation", "reports");
  if (known && queue === undefined)
    return (
      <>
        <ScreenHeading>{t("app.moderation")}</ScreenHeading>
        <StaffMissing area="moderation" />
      </>
    );
  return <Report id={id} />;
}

function ReportPage() {
  const { data } = route.useRouteContext();
  const { id } = route.useParams();
  const t = useStrings();
  if (data !== null) return <Opened id={id} />;
  return (
    <>
      <ScreenHeading>{t("app.report")}</ScreenHeading>
      <SignedOut returnTo={`/moderation/reports/${id}`} />
    </>
  );
}
