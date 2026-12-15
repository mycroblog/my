// SPDX-License-Identifier: AGPL-3.0-only

// Who follows an account, at /@user/followers (ADR-0018 §10): the tab of its followers on the screen of its lists,
// which the profile's count opens (shell/follows-screen.tsx).

import { loadFollows } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { screenLoad } from "../../screen-load";
import { FollowsScreen } from "../../shell/follows-screen";

export const Route = createFileRoute("/@{$acct}/followers")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadFollows(data, params.acct, "followers"));
  },
  component: Screen,
  staticData: { scroll: "top" },
});

const route = getRouteApi("/@{$acct}/followers");

function Screen() {
  const { data } = route.useRouteContext();
  const { acct } = route.useParams();
  return <FollowsScreen signedIn={data !== null} acct={acct} list="followers" />;
}
