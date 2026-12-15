// SPDX-License-Identifier: AGPL-3.0-only

// The reader's lists, at /lists, a place of the menu (ADR-0013 §15): each list a row that opens its timeline, and New
// list, which `?create` (New list of a profile's Add to list) opens at once, `&add` naming the account (its handle) to
// offer for the list once made. Without a session it asks the reader to sign in.

import { ListIndex, loadLists } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";

export const Route = createFileRoute("/lists/")({
  validateSearch: (search: Record<string, unknown>): { create?: true; add?: string } => {
    if (search["create"] === undefined || search["create"] === false) return {};
    const add = search["add"];
    return typeof add === "string" && add !== "" ? { create: true, add } : { create: true };
  },
  loader: ({ context }) => {
    screenLoad(context, loadLists);
  },
  component: ListsScreen,
  // A place of the navigation opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/lists/");

function ListsScreen() {
  const { data } = route.useRouteContext();
  const { create, add } = route.useSearch();
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.lists")}</ScreenHeading>
      {data === null ? <SignedOut /> : <ListIndex create={create === true} add={add} />}
    </>
  );
}
