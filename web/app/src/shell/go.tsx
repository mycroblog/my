// SPDX-License-Identifier: AGPL-3.0-only

// Going to a screen: how a navigation goes to an address of the app, and the keys that do (`g`, then a letter;
// keymap.ts), for the places the reader's navigation offers and, for a reader with an account, the lists the navigation
// does not hold: the follow requests, and the accounts they blocked and muted.

import { followRequestsPath } from "@my/app-components";
import type { NavigationOrder, NavigationPlace } from "@my/app-data";
import { showNewest, useAction } from "@my/design-system";
import { useRouter } from "@tanstack/react-router";
import { useStrings } from "../locale";
import type { MessageId } from "../messages.gen";
import { navigationPaths, placeOf } from "./places";

/** Goes to `href`; the place of the navigation already shown, chosen again, shows its newest. */
export function goTo(router: ReturnType<typeof useRouter>, href: string): void {
  if (navigationPaths.has(href) && href === router.state.location.href) showNewest(document);
  else void router.navigate({ href });
}

/** The places of the navigation with keys. */
const keyedPlaces = [
  "home",
  "notifications",
  "local",
  "federated",
  "direct_messages",
  "favourites",
  "bookmarks",
  "lists",
  "voice_rooms",
  "events",
  "settings",
] as const satisfies readonly NavigationPlace[];

const keyed: ReadonlySet<NavigationPlace> = new Set<NavigationPlace>(keyedPlaces);

/** The lists with keys that are no place of the navigation. */
const lists = [
  { id: "follow_requests", href: followRequestsPath, label: "app.go_follow_requests" },
  { id: "blocked", href: "/settings/relationships/blocked", label: "app.go_blocked" },
  { id: "muted", href: "/settings/relationships/muted", label: "app.go_muted" },
] as const satisfies readonly { id: string; href: string; label: MessageId }[];

/** The ID of an action that goes to a screen. */
type GoId = `go.${(typeof keyedPlaces)[number] | (typeof lists)[number]["id"]}`;

/** The name of each action that goes to a screen: the screen's. */
export const goNames = Object.fromEntries([
  ...keyedPlaces.map((place) => [`go.${place}`, placeOf(place).label]),
  ...lists.map(({ id, label }) => [`go.${id}`, label]),
]) as Readonly<Record<GoId, MessageId>>;

/** The keys of one screen, listed by its name. */
function GoToKey({ id, href, label }: { id: string; href: string; label: MessageId }) {
  const t = useStrings();
  const router = useRouter();
  useAction(
    `go.${id}`,
    () => {
      goTo(router, href);
    },
    { scope: "screen", label: t(label), group: "go", groupLabel: t("app.go") },
  );
  return null;
}

/** The keys of every screen the reader may go to: the places `order` shows, and the lists of a reader with an account. */
export function GoToKeys({ order, signedIn }: { order: NavigationOrder; signedIn: boolean }) {
  const places = [...order.bar, ...order.menu].filter((place) => keyed.has(place));
  return (
    <>
      {places.map((place) => (
        <GoToKey key={place} id={place} href={placeOf(place).href} label={placeOf(place).label} />
      ))}
      {signedIn && lists.map((list) => <GoToKey key={list.id} {...list} />)}
    </>
  );
}
