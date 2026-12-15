// SPDX-License-Identifier: AGPL-3.0-only

// The reader's favourites, at /favourites, a place of the navigation beside the bookmarks (ADR-0110 §11): the posts
// they favourited, the newest favourite first. Without a session it asks the reader to sign in.

import { Favourites, loadFavourites } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";

export const Route = createFileRoute("/favourites")({
  loader: ({ context }) => {
    screenLoad(context, loadFavourites);
  },
  component: FavouritesScreen,
  // A place of the navigation opens at the newest; going back to the favourites, the reader is where they left it.
  staticData: { scroll: "back" },
});

const route = getRouteApi("/favourites");

function FavouritesScreen() {
  const { data } = route.useRouteContext();
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.favourites")}</ScreenHeading>
      {data === null ? <SignedOut /> : <Favourites />}
    </>
  );
}
