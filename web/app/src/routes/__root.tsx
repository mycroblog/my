// SPDX-License-Identifier: AGPL-3.0-only

// The root of every screen: the app's shell around the screen's route, with the links of the design system's parts
// navigating through the router (but to the server's own pages, with a page load, and to the place of the navigation
// already shown, which shows its newest), unless the server's maintenance or its closure takes the place of every
// screen (ADR-0088 §2, §10). A visitor at /, and everyone at /landing, gets the landing page in place of the shell, and
// the article editor and the share and intents pages stand without it, their menus in a sheet on a phone as the
// shell's; the welcome step of a signed-in reader is a page of its own before the app, without the shell too. An
// address the app has no screen for shows its own heading inside the shell.

import { useInstance, usePermissions, useServerState, useWritesInFlight } from "@my/app-data";
import { useVoiceCall } from "@my/app-features";
import { MenuSheet, NavigationProvider, RestoringPosition, showNewest } from "@my/design-system";
import { watchKeyboardInset } from "@my/platform";
import { createRootRouteWithContext, Outlet, useRouter, useRouterState } from "@tanstack/react-router";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { RouterContext } from "../router";
import { isArticleEditor } from "../shell/article";
import { useFocusOnNavigation } from "../shell/heading";
import { Landing, useShowsLanding } from "../shell/landing";
import { navigationPaths } from "../shell/places";
import { NotFound } from "../shell/not-found";
import { ClosedPage, MaintenancePage, pageServer } from "../shell/pages";
import { useScreenScroll } from "../shell/scroll";
import { isSharePage } from "../shell/share";
import { Shell } from "../shell/shell";
import { useThemePreviewSheet } from "../shell/theme-preview";
import { useNarrowViewport } from "../shell/viewport";
import { useShowsWelcome } from "../shell/welcome";
import { isServerPage } from "../sign-in";

export const Route = createRootRouteWithContext<RouterContext>()({
  component: Root,
  notFoundComponent: NotFound,
  // An address with no screen opens at the top.
  staticData: { scroll: "top" },
});

/** Keeps `--keyboard-inset` at the height the software keyboard covers, where the platform measures it (Safari). */
function useKeyboardInset() {
  useEffect(
    () =>
      watchKeyboardInset((inset) => {
        document.documentElement.style.setProperty("--keyboard-inset", `${String(inset)}px`);
      }),
    [],
  );
}

/** Whether the reader is typing: the focus is on a field or an editable element. */
const typing = () => {
  const active = document.activeElement;
  return active instanceof HTMLElement && (active.isContentEditable || active.matches("input, textarea, select"));
};

/**
 * Loads the app again once the maintenance it showed has ended (ADR-0088 §10), so that the session and every screen
 * start anew from the server; not while a write is on its way, the reader is typing (ADR-0028 §13) or is in a call,
 * but once they stop. The maintenance page has taken the place of the shell and its composer meanwhile, so no screen's text is open
 * then; the page itself holds no field.
 */
function useReloadAfterMaintenance(underMaintenance: boolean) {
  const writing = useWritesInFlight();
  // A load would end the reader's call: it waits until the call ends.
  const calling = useVoiceCall() !== null;
  const was = useRef(underMaintenance);
  const [owed, setOwed] = useState(false);
  useEffect(() => {
    if (was.current && !underMaintenance) setOwed(true);
    was.current = underMaintenance;
  }, [underMaintenance]);
  useEffect(() => {
    if (!owed || writing || calling) return;
    const reloadWhenIdle = () => {
      if (!typing()) location.reload();
    };
    reloadWhenIdle();
    document.addEventListener("focusout", reloadWhenIdle);
    return () => {
      document.removeEventListener("focusout", reloadWhenIdle);
    };
  }, [owed, writing, calling]);
}

/** The address of the closure's screen, which the closed server still shows its administrators. */
const closurePath = "/admin/closure";

/** Whether `pathname` is the closure's screen or one under it. */
const isClosurePath = (pathname: string) => pathname === closurePath || pathname.startsWith(`${closurePath}/`);

/**
 * The page that takes the place of every screen, if one does: the maintenance while the server answers with it, and
 * for a signed-in reader the closed server, but on the closure's screens of an administrator who follows its progress.
 */
function ServerPage({ signedIn, pathname, children }: { signedIn: boolean; pathname: string; children: ReactNode }) {
  const { config } = Route.useRouteContext();
  const instance = useInstance();
  const { maintenance } = useServerState();
  const closes = usePermissions(signedIn).includes("manage_service_closure");
  useReloadAfterMaintenance(maintenance !== null);
  if (maintenance !== null) return <MaintenancePage maintenance={maintenance} />;
  const closure = instance?.closure;
  const closed = closure !== undefined && (closure.state === "closed" || closure.state === "delivery_completed");
  // The administrator who closed the server follows the deletion of its accounts on the closure's screen.
  if (closes && closed && isClosurePath(pathname)) return children;
  if (signedIn && closed)
    return (
      <ClosedPage
        server={pageServer(instance, config.instanceName)}
        closure={closure}
        progress={closes ? closurePath : undefined}
      />
    );
  return children;
}

/**
 * The screen at `pathname` in the app's shell; for a visitor at /, the landing page in its place, unless the server is
 * one person's, whose operator's profile is its first page while it can be shown (ADR-0152 §7); at /landing, the landing
 * page for everyone.
 */
function Screens({ pathname, signedIn, serverName }: { pathname: string; signedIn: boolean; serverName: string }) {
  // The query as the address wrote it, read again as it changes.
  useRouterState({ select: (state) => state.location.searchStr });
  const { query } = Route.useRouteContext();
  const operator = useInstance()?.single_user_account;
  const narrow = useNarrowViewport();
  const welcome = useShowsWelcome();
  const landing = useShowsLanding();
  if (!signedIn && pathname === "/" && operator === undefined) return <Landing serverName={serverName} />;
  if (landing) return <Outlet />;
  // The welcome step of a signed-in reader is a page of its own; a visitor is asked to sign in, in the shell.
  if (signedIn && welcome) return <Outlet />;
  // The article editor, and the share and intents pages, are screens of their own, with no navigation around them;
  // their menus and the composer's open as the shell's do, in a sheet on a phone.
  if (isArticleEditor(pathname) || isSharePage(pathname, query()))
    return (
      <MenuSheet sheet={narrow}>
        <Outlet />
      </MenuSheet>
    );
  return (
    <Shell pathname={pathname} signedIn={signedIn} serverName={serverName}>
      <Outlet />
    </Shell>
  );
}

function Root() {
  const router = useRouter();
  const pathname = useRouterState({ select: (state) => state.location.pathname });
  const { data, config } = Route.useRouteContext();
  const signedIn = data !== null;
  useFocusOnNavigation();
  const restoring = useScreenScroll();
  useKeyboardInset();
  useThemePreviewSheet();
  return (
    <NavigationProvider
      navigate={(href) => {
        if (isServerPage(href)) location.assign(href);
        // The place of the navigation already shown, chosen again, shows its newest.
        else if (navigationPaths.has(href) && href === router.state.location.href) showNewest(document);
        else void router.navigate({ href });
      }}
    >
      <ServerPage signedIn={signedIn} pathname={pathname}>
        <RestoringPosition value={restoring}>
          <Screens pathname={pathname} signedIn={signedIn} serverName={config.instanceName} />
        </RestoringPosition>
      </ServerPage>
    </NavigationProvider>
  );
}
