// SPDX-License-Identifier: AGPL-3.0-only

// One list of the settings' entry Relationships as a whole, at /settings/relationships/{list} (blocked, muted, servers,
// hashtags), the screen under the entry (ADR-0110 §5) that its section's door leads to: the list a page at a time;
// back goes to the entry. An address that names no list says so in the screen, under the entry's name. Without a
// session it asks the reader to sign in.

import { loadRelationshipSettings, RelationshipListScreen, useRelationshipListTitle } from "@my/app-features";
import { createFileRoute, getRouteApi, useRouter } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";

export const Route = createFileRoute("/settings/relationships/$list")({
  loader: ({ context }) => {
    screenLoad(context, loadRelationshipSettings);
  },
  component: RelationshipListRoute,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/settings/relationships/$list");

function RelationshipListRoute() {
  const { data } = route.useRouteContext();
  const { list } = route.useParams();
  const router = useRouter();
  const title = useRelationshipListTitle(list);
  return (
    <>
      <ScreenHeading>{title}</ScreenHeading>
      {data === null ? (
        <SignedOut />
      ) : (
        <RelationshipListScreen
          key={list}
          list={list}
          onBack={() => {
            void router.navigate({ to: "/settings/$entry", params: { entry: "relationships" } });
          }}
        />
      )}
    </>
  );
}
