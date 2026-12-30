// SPDX-License-Identifier: AGPL-3.0-only

// The app's shell (ADR-0025 §3, §4, ADR-0110 §11): what goes in each region of the design system's frame. The places
// follow the reader's order (places.ts, app-data's navigation-order.ts), the places the server offers alone, then the
// places of the reader's rights, with the unread notifications, the unread direct messages and what awaits the
// moderators on their places. The rail and the sidebar hold the mark (the instance's logo when it has one), the primary
// action under it (a new post, or signing in without a session; New article under it for a reader who may write
// articles, who on a phone finds it first in the menu's sheet and in the floating new post's menu, by a long press or
// a right click), the places before the order's divider, Menu with the places after it, those of the rights and the
// server's pages, and the bar of the call the reader is in at their end; the tab bar on a phone holds the first five
// places before the divider and Menu, which holds the rest. Menu counts the unread direct messages while their place
// is inside it and is marked while something waits inside, at every width; the call's bar stands above the tab bar. On a phone a new post
// floats over the tab bar on the timelines and the profiles alone, and signing in, with its label, on every screen. The
// server's notices stand at the top of the main column, the update's toast and that of a setting that was not saved in
// the dock; the column beside the main one
// holds what is around the reader, beside a screen of the settings their menu (settings.tsx), the settings staying
// the marked place, and beside a report the page of the moderators' queue it was opened from (staff.tsx). Where the reader is comes from the router; the frame lays the regions out by the
// viewport, and every menu and the emoji picker of a post and of the composer open as a sheet on a phone's, where a
// timeline is read anew by a pull from its top (viewport.ts). Where the composer is kept on the screen
// (composer-on-screen.tsx), New post only gives it the caret, wherever it is asked from (the frame's action and its key,
// a timeline's empty state, Undo of a discarded post), and the frame's action says so: it leads there, and Post is the
// screen's primary action.

import wordmarkDark from "../../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../../brand/Wordmark-Primary-Color.svg";
import {
  useArticleAuthoring,
  useInstance,
  useNavigationOrder,
  useNotificationSounds,
  useRights,
  useUnreadConversations,
  useUnreadNotifications,
  useStreamState,
  type Instance,
  type StreamState,
} from "@my/app-data";
import {
  CallEnds,
  ComposeLayer,
  giveComposerCaret,
  CallBarKeys,
  leaveCall,
  leaveNeedsChoice,
  askLeave,
  muteCall,
  PostActions,
  resumeCallPlayback,
  UnsavedSettings,
  useCall,
  useHandSounds,
  useStaffWaiting,
  useVoiceCallState,
  type Call,
  type ComposeOpening,
} from "@my/app-features";
import { useHeadcount, voiceRoomPath } from "@my/app-components";
import {
  CallBar,
  Frame,
  FeedPulls,
  FrameAction,
  FrameActions,
  FrameDock,
  FrameMain,
  FrameMark,
  FrameSide,
  FrameStream,
  MenuGroup,
  MenuItem,
  MenuSheet,
  NavItem,
  NavList,
  NavMenu,
  moveItemFocus,
  showNewest,
  useAction,
  useLocale,
} from "@my/design-system";
import { playHandSound, playSound, showAppBadge } from "@my/platform";
import { useRouter, useRouterState } from "@tanstack/react-router";
import { useEffect, type ReactNode } from "react";
import { useStrings } from "../locale";
import { signInReturningTo } from "../sign-in";
import { editArticlePath, newArticlePath } from "./article";
import { Around, ServerFooter } from "./around";
import { useCompose } from "./compose";
import { GoToKeys } from "./go";
import { useHoldsComposer } from "./composer-on-screen";
import { ServerBanners, UpdateToast } from "./notices";
import { composesAt, isPlaceAt, navigationFor, phoneTabs, signInPlace, type Place } from "./places";
import { SettingsAside, settingsEntryAt } from "./settings";
import { ReportAside, reportAt } from "./staff";
import { useNarrowViewport } from "./viewport";

/** The article editor, first in the menu's sheet on a phone, where New post floats alone. */
const articlePlace: Place = { href: "/articles/new", icon: "article", label: "app.compose.article" };

/**
 * The app's badge, where the platform has one (an installed app): the reader's unread notifications, cleared at none
 * and on leaving. It draws nothing.
 */
function AppBadge() {
  const count = useUnreadNotifications();
  useEffect(() => {
    if (count === undefined) return;
    showAppBadge(count);
    return () => {
      showAppBadge(0);
    };
  }, [count]);
  return null;
}

/** Plays the app's sound; the platform says whether the page may. */
const sound = () => {
  void playSound();
};

/**
 * The notification sound (ADR-0086 §12): played when the stream brings a notification of a kind the reader lets sound
 * on this device, once for a burst. It draws nothing.
 */
function NotificationSound() {
  useNotificationSounds(sound);
  return null;
}

/** Plays the sound of a raised hand where the call plays: on the reader's own output alone, never into the call. */
const handSound = (output: string) => {
  void playHandSound(output);
};

/** The sound of a hand raised in the voice chat room the reader hosts or co-hosts, on every screen. It draws nothing. */
function HandSound() {
  useHandSounds(handSound);
  return null;
}

/** A place whose badge counts the reader's unread notifications. */
function NotificationsPlace({ place, current }: { place: Place; current: boolean }) {
  const t = useStrings();
  const count = useUnreadNotifications();
  return (
    <NavItem
      href={place.href}
      icon={place.icon}
      label={t(place.label)}
      current={current}
      count={count}
      countLabel={count === undefined ? undefined : t("app.notifications_count", { count })}
    />
  );
}

/** A place whose badge counts the reader's unread conversations of direct messages. */
function DirectPlace({ place, current }: { place: Place; current: boolean }) {
  const t = useStrings();
  const count = useUnreadConversations();
  return (
    <NavItem
      href={place.href}
      icon={place.icon}
      label={t(place.label)}
      current={current}
      count={count}
      countLabel={count === undefined ? undefined : t("app.direct_messages_count", { count })}
    />
  );
}

/** What the stream's mark says of its state: its name for a screen reader and its tooltip. */
function streamLabel(t: ReturnType<typeof useStrings>, state: StreamState): string {
  switch (state) {
    case "connecting":
      return t("app.stream_connecting");
    case "open":
      return t("app.stream_open");
    case "reconnecting":
      return t("app.stream_reconnecting");
    case "stopped":
      return t("app.stream_stopped");
  }
}

/**
 * Menu, at every width: it counts the reader's unread conversations of direct messages while their place is inside it
 * (`direct`), and is marked while something waits for them as a moderator, whose place is inside it; what it counts
 * and what waits are said after its name.
 */
function PlacesMenu({
  signedIn,
  direct,
  footer,
  children,
}: {
  signedIn: boolean;
  direct: boolean;
  footer: ReactNode;
  children: ReactNode;
}) {
  const t = useStrings();
  const { locale } = useLocale();
  const waiting = useStaffWaiting("moderation", signedIn) ?? 0;
  // The count is read whatever `direct` says (another navigation may show it from the same cache), and shown only while
  // the place is inside this menu.
  const count = useUnreadConversations(signedIn) ?? 0;
  const unread = direct ? count : 0;
  const said = [
    ...(unread > 0 ? [t("app.menu_direct", { count: unread })] : []),
    ...(waiting > 0 ? [t("app.menu_marked", { count: waiting })] : []),
  ];
  return (
    <NavMenu
      label={t("app.menu")}
      marked={waiting > 0}
      count={unread > 0 ? unread : undefined}
      markLabel={said.length === 0 ? undefined : new Intl.ListFormat(locale, { type: "conjunction" }).format(said)}
      footer={footer}
    >
      {children}
    </NavMenu>
  );
}

/** A place whose badge counts what awaits the reader as a moderator. */
function ModerationPlace({ place, current }: { place: Place; current: boolean }) {
  const t = useStrings();
  const count = useStaffWaiting("moderation");
  return (
    <NavItem
      href={place.href}
      icon={place.icon}
      label={t(place.label)}
      current={current}
      count={count}
      countLabel={count === undefined ? undefined : t("app.moderation_count", { count })}
    />
  );
}

/** The places of a list, the one at `pathname` current. */
function Places({ items, pathname }: { items: readonly Place[]; pathname: string }) {
  const t = useStrings();
  return items.map((place) => {
    const current = isPlaceAt(place, pathname);
    if (place.count === "notifications") return <NotificationsPlace key={place.href} place={place} current={current} />;
    if (place.count === "direct") return <DirectPlace key={place.href} place={place} current={current} />;
    if (place.count === "moderation") return <ModerationPlace key={place.href} place={place} current={current} />;
    return <NavItem key={place.href} href={place.href} icon={place.icon} label={t(place.label)} current={current} />;
  });
}

/** A list of places, or nothing when it has none. */
function PlaceList({ items, pathname }: { items: readonly Place[]; pathname: string }) {
  if (items.length === 0) return null;
  return (
    <NavList>
      <Places items={items} pathname={pathname} />
    </NavList>
  );
}

/** Leaves the call from another screen than its room's; a host with others in it chooses there who hosts next, or ends it. */
function leaveFromBar(onOpen: (href: string) => void): void {
  const room = leaveNeedsChoice();
  if (room === null) {
    leaveCall();
    return;
  }
  askLeave(room);
  onOpen(voiceRoomPath(room));
}

/**
 * The bar of the call the reader is in: the room, how many are in it and who hosts it, the microphone, and leaving. In
 * the place of the host stands what matters more, the first that is so: that the call connects, that a host muted the
 * reader, how many raised hands wait for them, that they were let speak. While the browser holds the call's sound back, the bar's Hear
 * the room plays it, as does the reader's next tap or key anywhere on the page.
 */
function CallSlot({ call, onOpen }: { call: Call; onOpen: (href: string) => void }) {
  const t = useStrings();
  const count = useHeadcount(call.participants);
  const mutedBy = useVoiceCallState()?.mutedBy ?? null;
  const blocked = call.playbackBlocked === true;
  useEffect(() => {
    if (!blocked) return undefined;
    const resume = () => {
      resumeCallPlayback();
    };
    document.addEventListener("pointerdown", resume, true);
    document.addEventListener("keydown", resume, true);
    return () => {
      document.removeEventListener("pointerdown", resume, true);
      document.removeEventListener("keydown", resume, true);
    };
  }, [blocked]);
  const busy = call.phase === "connecting" || call.phase === "reconnecting";
  const muted = mutedBy !== null && call.muted;
  const hands = call.hands ?? 0;
  const mark =
    busy || muted
      ? undefined
      : hands > 0
        ? { icon: "hand" as const, figure: String(hands) }
        : call.maySpeak === true
          ? { icon: "microphone" as const }
          : undefined;
  const detail =
    call.phase === "connecting"
      ? t("app.call_connecting")
      : call.phase === "reconnecting"
        ? t("app.call_reconnecting")
        : muted
          ? t("app.call_muted_by_host")
          : hands > 0
            ? t("app.call_hands", { count: hands })
            : call.maySpeak === true
              ? t("app.call_may_speak")
              : call.hosting === true
                ? t("app.call_hosting")
                : t("app.call_host", { host: call.host });
  return (
    <CallBar
      href={voiceRoomPath(call.roomId)}
      room={call.room}
      count={count}
      detail={detail}
      mark={mark}
      busy={busy}
      hear={blocked ? { label: t("app.call_hear"), onPress: resumeCallPlayback } : undefined}
      muted={call.muted}
      micLabel={t(call.muted ? "app.call_unmute" : "app.call_mute")}
      // A listener has no microphone to turn on: only a speaker sends.
      onMic={
        call.speaks === false
          ? undefined
          : () => {
              muteCall(!call.muted);
            }
      }
      leaveLabel={t("app.call_leave")}
      onLeave={() => {
        leaveFromBar(onOpen);
      }}
    />
  );
}

/** The mark of the rail: the instance's own logos, else the built-in wordmark, named by the instance. */
function Mark({ instance, serverName }: { instance: Instance | undefined; serverName: string }) {
  return (
    <FrameMark
      href="/"
      label={instance?.name ?? serverName}
      light={wordmarkLight}
      dark={wordmarkDark}
      logo={instance?.logo?.svg_url}
      logoDark={instance?.logo_dark?.svg_url}
    />
  );
}

/**
 * The shell around the screen at `pathname`, and the composer over it, which the primary action opens (a screen of its
 * own on a phone, a dialog from `tablet`), as a post's Reply and Quote do on every screen (PostActions); without a
 * session the primary action leads to the sign-in. `serverName` names the server until the instance answered.
 */
export function Shell({
  pathname,
  signedIn,
  serverName,
  children,
}: {
  pathname: string;
  signedIn: boolean;
  serverName: string;
  children: ReactNode;
}) {
  const t = useStrings();
  const instance = useInstance();
  // The state of the session's stream, at the top end of the frame: whether new posts arrive live.
  const stream = useStreamState();
  const rights = useRights(signedIn);
  const call = useCall();
  const { target, open: openLayer, close } = useCompose();
  // A new post is written in the composer kept on the screen where one stands: it takes the caret, and nothing opens.
  const open = (to: ComposeOpening) => {
    if (to.kind === "new" && giveComposerCaret()) return;
    openLayer(to);
  };
  const stands = useHoldsComposer(pathname) && signedIn;
  const narrow = useNarrowViewport();
  const router = useRouter();
  const writesArticles = useArticleAuthoring(signedIn) === true;
  const openCompose = () => {
    open({ kind: "new" });
  };
  const go = (href: string) => {
    void router.navigate({ href });
  };
  // A visitor's sign-in comes back to the page it was asked from.
  const here = useRouterState({ select: (state) => state.location.pathname + state.location.searchStr });
  const signInHref = signInReturningTo(here);
  const signIn = () => {
    location.assign(signInHref);
  };
  const compose = useAction("compose.open", signedIn ? openCompose : signIn, {
    scope: "screen",
    label: t("app.compose"),
  });
  // Through the rows of a list, and from outside the posts into them; inside them, the timeline's own keys act first.
  useAction("list.next", ({ repeat }) => moveItemFocus(document, 1, { repeat }), {
    scope: "screen",
    label: t("app.next_item"),
  });
  useAction("list.previous", ({ repeat }) => moveItemFocus(document, -1, { repeat }), {
    scope: "screen",
    label: t("app.previous_item"),
  });
  // The newest of the screen, as choosing its place in the navigation again shows it.
  useAction(
    "timeline.newest",
    () => {
      showNewest(document);
    },
    { scope: "screen", label: t("app.newest") },
  );
  // What the primary action writes, in its menu: a post, and an article, for a reader the server lets write them.
  const composeMenu = writesArticles
    ? {
        label: t("app.compose.menu"),
        children: (
          <MenuGroup>
            <MenuItem id="post" icon="compose" onAction={openCompose}>
              {t("app.compose")}
            </MenuItem>
            <MenuItem
              id="article"
              icon="article"
              onAction={() => {
                go(newArticlePath());
              }}
            >
              {t("app.compose.article")}
            </MenuItem>
          </MenuGroup>
        ),
      }
    : undefined;
  const newPost = (menu: typeof composeMenu) => (
    <FrameAction
      icon="compose"
      label={t("app.compose")}
      onPress={openCompose}
      leads={stands}
      menu={menu}
      {...compose}
    />
  );
  // In the rail and the sidebar, New article stands under New post, for a reader the server lets write articles.
  const primary = !signedIn ? (
    <FrameAction icon="signIn" label={t("app.sign_in_action")} onPress={signIn} />
  ) : writesArticles ? (
    <FrameActions>
      {newPost(undefined)}
      <FrameAction
        icon="article"
        label={t("app.compose.article")}
        secondary
        onPress={() => {
          go(newArticlePath());
        }}
      />
    </FrameActions>
  ) : (
    newPost(undefined)
  );
  const { order } = useNavigationOrder(signedIn);
  const { bar, menu, rights: staff } = navigationFor(order, rights);
  const tabs = bar.slice(0, phoneTabs);
  // A visitor's menu leads to the sign-in.
  const signInPlaces = signedIn ? [] : [signInPlace(signInHref)];
  const holdsDirect = (places: readonly Place[]) => places.some((place) => place.count === "direct");
  // The room's own page holds its controls: the bar would only repeat them, with a second Leave.
  const barred = call === null || pathname === voiceRoomPath(call.roomId) ? undefined : call;
  const callBar = barred && <CallSlot call={barred} onOpen={go} />;
  const footer = <ServerFooter instance={instance} />;
  return (
    <MenuSheet sheet={narrow}>
      <FeedPulls on={narrow}>
        {signedIn && <AppBadge />}
        {signedIn && <NotificationSound />}
        {signedIn && <HandSound />}
        <GoToKeys order={order} signedIn={signedIn} />
        {barred && (
          <CallBarKeys
            call={barred}
            onLeave={() => {
              leaveFromBar(go);
            }}
          />
        )}
        <Frame>
          <FrameSide label={t("app.navigation")}>
            <Mark instance={instance} serverName={serverName} />
            {primary}
            <PlaceList items={bar} pathname={pathname} />
            {/* The rail and the sidebar hold the places before the divider; their menu the rest, then the rights'. */}
            <NavList>
              <PlacesMenu signedIn={signedIn} direct={holdsDirect(menu)} footer={footer}>
                <PlaceList items={menu} pathname={pathname} />
                <PlaceList items={staff} pathname={pathname} />
                <PlaceList items={signInPlaces} pathname={pathname} />
              </PlacesMenu>
            </NavList>
            {callBar}
          </FrameSide>
          {signedIn && stream !== undefined && <FrameStream state={stream} label={streamLabel(t, stream)} />}
          <FrameMain>
            <ServerBanners instance={instance} />
            {/* A reader without an account copies, shares and opens posts too; the rest leads them to sign in. */}
            <PostActions
              onCompose={signedIn ? open : undefined}
              onEditArticle={(id) => {
                go(editArticlePath(id));
              }}
              sheet={narrow}
            >
              {children}
            </PostActions>
          </FrameMain>
          {signedIn && settingsEntryAt(pathname) !== undefined ? (
            <SettingsAside pathname={pathname} instance={instance} />
          ) : signedIn && reportAt(pathname) !== undefined ? (
            <ReportAside id={reportAt(pathname) ?? ""} pathname={pathname} instance={instance} />
          ) : (
            <Around signedIn={signedIn} pathname={pathname} instance={instance} />
          )}
          <FrameDock
            label={t("app.navigation")}
            tabs={
              <NavList>
                <Places items={tabs} pathname={pathname} />
                <PlacesMenu signedIn={signedIn} direct={!holdsDirect(tabs)} footer={footer}>
                  <PlaceList items={writesArticles ? [articlePlace] : []} pathname={pathname} />
                  <PlaceList items={bar.slice(phoneTabs)} pathname={pathname} />
                  <PlaceList items={menu} pathname={pathname} />
                  <PlaceList items={staff} pathname={pathname} />
                  <PlaceList items={signInPlaces} pathname={pathname} />
                </PlacesMenu>
              </NavList>
            }
            call={callBar}
            action={
              signedIn ? (
                composesAt(pathname) ? (
                  // On a phone, New post floats alone; its menu (New post, New article) and the menu's sheet hold New article.
                  newPost(composeMenu)
                ) : undefined
              ) : (
                <FrameAction icon="signIn" label={t("app.sign_in_action")} labelled onPress={signIn} />
              )
            }
            toasts={
              <>
                {signedIn && <UnsavedSettings onOpen={go} />}
                {signedIn && <CallEnds pathname={pathname} onOpen={go} />}
                <UpdateToast inCall={call !== null} />
              </>
            }
          />
          {signedIn && (
            <ComposeLayer
              target={target}
              onOpen={open}
              onClose={close}
              onOpenArticle={(id) => {
                go(newArticlePath(id));
              }}
              phone="screen"
              pickerSheet={narrow}
            />
          )}
        </Frame>
      </FeedPulls>
    </MenuSheet>
  );
}
