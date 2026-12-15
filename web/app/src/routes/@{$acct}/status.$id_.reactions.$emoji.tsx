// SPDX-License-Identifier: AGPL-3.0-only

// Who reacted to a post with one emoji, at /@user/status/id/reactions/emoji (the emoji a reaction's name: a Unicode
// emoji, or a custom one's shortcode), which the rows under a post on its own page lead to. Back goes to the post, or
// to where the reader came from. A visitor reads it too, as the server shows who reacted to a public post to everyone.

import { loadReactors, ReactorList } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../../locale";
import { screenLoad } from "../../screen-load";
import { ScreenHeading } from "../../shell/heading";
import { useBack } from "../../shell/back";

export const Route = createFileRoute("/@{$acct}/status/$id_/reactions/$emoji")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadReactors(data, params.id, params.emoji));
  },
  component: ReactorsScreen,
  staticData: { scroll: "top" },
});

const route = getRouteApi("/@{$acct}/status/$id_/reactions/$emoji");

function ReactorsScreen() {
  const { acct, id, emoji } = route.useParams();
  const back = useBack(`/@${acct}/status/${id}`);
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.reactors")}</ScreenHeading>
      <ReactorList key={`${id} ${emoji}`} id={id} emoji={emoji} onBack={back} />
    </>
  );
}
