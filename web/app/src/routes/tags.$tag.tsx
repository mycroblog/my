// SPDX-License-Identifier: AGPL-3.0-only

// The timeline of a hashtag, at /tags/{tag}, reached from a hashtag in a post (FR-203): no place of the navigation, so
// back goes where the reader came from, or home when the hashtag was the first screen. A visitor reads it too, as the
// server shows a hashtag's public posts to everyone; following it and the actions of its posts that need an account
// lead them to the app's sign-in, which comes back to the hashtag or the post (ADR-0090 §16).

import { loadTagTimeline, TagTimeline } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { TimelineComposer } from "../shell/composer-on-screen";
import { ScreenHeading } from "../shell/heading";
import { useVisitorSignIn } from "../shell/visitor";
import { useBack } from "../shell/back";

export const Route = createFileRoute("/tags/$tag")({
  loader: ({ context, params }) => {
    screenLoad(context, (data) => loadTagTimeline(data, params.tag));
  },
  component: TagScreen,
  // Back on a hashtag, the reader is where they left its timeline.
  staticData: { scroll: "restore" },
});

const route = getRouteApi("/tags/$tag");

function TagScreen() {
  const { data } = route.useRouteContext();
  const { tag } = route.useParams();
  const back = useBack("/");
  const t = useStrings();
  const signIn = useVisitorSignIn(data !== null);
  return (
    <>
      <ScreenHeading>{t("app.tag", { name: tag })}</ScreenHeading>
      {data !== null && <TimelineComposer />}
      <TagTimeline key={tag} name={tag} signIn={signIn} onBack={back} />
    </>
  );
}
