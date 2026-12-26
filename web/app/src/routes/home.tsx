// SPDX-License-Identifier: AGPL-3.0-only

// The home screen, at /home: the home timeline of the signed-in reader, under a line that counts the unread
// announcements where no column beside it holds them (ADR-0125 §4), and, for a reader who keeps the composer on the
// screen, under the composer, first in the main column (ADR-0110 §11, shell/composer-on-screen.tsx). Without a
// session it asks the reader to sign in.

import { HomeTimeline, loadHomeTimeline } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { UnreadAnnouncements } from "../shell/around";
import { TimelineComposer } from "../shell/composer-on-screen";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";

export const Route = createFileRoute("/home")({
  loader: ({ context }) => {
    screenLoad(context, loadHomeTimeline);
  },
  component: Home,
  // A place of the navigation opens at its newest; going back to the home timeline, the reader is where they left it.
  staticData: { scroll: "back" },
});

const route = getRouteApi("/home");

function Home() {
  const { data } = route.useRouteContext();
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.home")}</ScreenHeading>
      {data === null ? (
        <SignedOut />
      ) : (
        <>
          <TimelineComposer home />
          <UnreadAnnouncements />
          <HomeTimeline />
        </>
      )}
    </>
  );
}
