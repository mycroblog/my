// SPDX-License-Identifier: AGPL-3.0-only

// The invitations of an event, at /events/{id}/invitations, which the event's menu leads its organizers to (ADR-0161
// §4, FR-944): back goes to the event's page. Without a session it asks the reader to sign in.

import { EventInvitationsScreen, loadEvent } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";
import { useBack } from "../shell/back";

export const Route = createFileRoute("/events/$id_/invitations")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadEvent(data, params.id));
  },
  component: InvitationsScreen,
  staticData: { scroll: "top" },
});

const route = getRouteApi("/events/$id_/invitations");

function InvitationsScreen() {
  const { data } = route.useRouteContext();
  const { id } = route.useParams();
  const back = useBack(`/events/${id}`);
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.event_invitations")}</ScreenHeading>
      {data === null ? <SignedOut /> : <EventInvitationsScreen key={id} id={id} onBack={back} />}
    </>
  );
}
