// SPDX-License-Identifier: AGPL-3.0-only

// The form that changes an event, at /events/{id}/edit, which the event's menu leads its organizers to (ADR-0161 §4,
// §5): Save, and back, go to the event's page. Without a session it asks the reader to sign in.

import { EventEditScreen, loadEvent } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";
import { useBack } from "../shell/back";

export const Route = createFileRoute("/events/$id_/edit")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadEvent(data, params.id));
  },
  component: EditScreen,
  // A form of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/events/$id_/edit");

function EditScreen() {
  const { data } = route.useRouteContext();
  const { id } = route.useParams();
  const back = useBack(`/events/${id}`);
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.event_edit")}</ScreenHeading>
      {data === null ? <SignedOut /> : <EventEditScreen key={id} id={id} onBack={back} />}
    </>
  );
}
