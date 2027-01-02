// SPDX-License-Identifier: AGPL-3.0-only

// A post of the reader's that the automated review refused, at /settings/account/status/refused-posts/{decision}, the
// screen under Account status where the refusal is appealed (ADR-0147 §9). Apps of other makers open this address with
// the `hook_decision_id` of the refusal (docs/developers/errors.md), so it does not change. Back goes to Account
// status. Leaving it with an appeal written and not sent is held back until the reader says whether to
// (unsaved-guard.ts). Without a session, as a link from an app may find the browser, it asks the reader to sign in
// and comes back here.

import { loadRefusedPost, RefusedPostScreen, useRefusedPostTitle } from "@my/app-features";
import { createFileRoute, getRouteApi, useRouter } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";
import { useUnsavedGuard } from "../unsaved-guard";

export const Route = createFileRoute("/settings/account/status/refused-posts/$id")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadRefusedPost(data, params.id));
  },
  component: RefusedPostRoute,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/settings/account/status/refused-posts/$id");

/** The refused post, for a signed-in reader, and the router held while an appeal is written and not sent. */
function Refused({ id }: { id: string }) {
  const router = useRouter();
  const { onUnsaved, leaving } = useUnsavedGuard();
  return (
    <RefusedPostScreen
      id={id}
      onBack={() => {
        void router.navigate({ to: "/settings/account/status" });
      }}
      onUnsaved={onUnsaved}
      leaving={leaving}
    />
  );
}

function RefusedPostRoute() {
  const { data } = route.useRouteContext();
  const { id } = route.useParams();
  const title = useRefusedPostTitle();
  return (
    <>
      <ScreenHeading>{title}</ScreenHeading>
      {data === null ? (
        <SignedOut returnTo={`/settings/account/status/refused-posts/${encodeURIComponent(id)}`} />
      ) : (
        <Refused key={id} id={id} />
      )}
    </>
  );
}
