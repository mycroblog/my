// SPDX-License-Identifier: AGPL-3.0-only

// A list's members, at /lists/{id}/members (ADR-0013 §11, §15), which the list's menu opens: back goes to the list's
// timeline. Without a session it asks the reader to sign in.

import { ListMembers, loadListMembers } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";
import { useBack } from "../shell/back";

export const Route = createFileRoute("/lists/$id_/members")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadListMembers(data, params.id));
  },
  component: MembersScreen,
  // A screen of its own opens at its top, where the field that adds is.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/lists/$id_/members");

function MembersScreen() {
  const { data } = route.useRouteContext();
  const { id } = route.useParams();
  const back = useBack(`/lists/${id}`);
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.list")}</ScreenHeading>
      {data === null ? <SignedOut /> : <ListMembers key={id} id={id} onBack={back} />}
    </>
  );
}
