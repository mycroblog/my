// SPDX-License-Identifier: AGPL-3.0-only

// The share page, at /share: another site's share button, a bookmarklet or an app hands a post to the reader, and the
// composer opens filled from the query (@my/app-features' parseShare reads its names), over a bare page of its own. The
// query is read as the address wrote it, never as the router parses it: an ID of 19 digits would lose its last ones,
// and `text=2026` would come as a number. A reader without a session signs in first and comes back to it.
//
// The post it answers (a reply or a quote) is looked up first; one not found opens the composer as a new post, with a
// line over its text that says so. Posted, or saved as a draft or scheduled, the page offers to close the window or go
// home; closed without posting, the text stays in the tab, and Back to your post opens it again.

import { useInstance } from "@my/app-data";
import { ComposeLayer, parseShare, useSharedOpening, type ComposeHanded, type ComposeLeft } from "@my/app-features";
import { createFileRoute, redirect, useLocation, useRouter } from "@tanstack/react-router";
import { useState } from "react";
import { useStrings } from "../locale";
import { useCompose } from "../shell/compose";
import { queryOf, SharePage, sharePath, shareTitle, useCloseWindow, type ShareState } from "../shell/share";
import { useDocumentTitle } from "../shell/title";
import { useNarrowViewport } from "../shell/viewport";
import { signInReturningTo } from "../sign-in";

export const Route = createFileRoute("/share")({
  beforeLoad: ({ context, location }) => {
    if (context.data !== null) return;
    // eslint-disable-next-line typescript/only-throw-error -- a redirect is thrown, as the router asks
    throw redirect({ href: signInReturningTo(`${sharePath}${location.searchStr}`), replace: true });
  },
  component: Share,
  staticData: { scroll: "top" },
});

function Share() {
  const t = useStrings();
  const router = useRouter();
  const { config } = Route.useRouteContext();
  const instance = useInstance();
  const narrow = useNarrowViewport();
  const searchStr = useLocation({ select: (l) => l.searchStr });
  const [shared] = useState(() => parseShare(queryOf(searchStr)));
  const found = useSharedOpening(shared);
  const { target, open, close } = useCompose();
  // The opening the page made once the post to answer was settled, and how its composer was last left.
  const [first, setFirst] = useState<ComposeHanded | undefined>(undefined);
  const [left, setLeft] = useState<ComposeLeft | undefined>(undefined);
  const window_ = useCloseWindow();
  const openHanded = (opening: ComposeHanded) => {
    setLeft(undefined);
    open({ ...opening, onLeft: setLeft });
  };
  if (found !== undefined && first === undefined) {
    setFirst(found);
    openHanded(found);
  }
  // The post to answer was asked for, and the composer opened as a new post.
  const missed = shared.to !== undefined && first?.target.kind === "new" ? shared.to.kind : undefined;
  const state: ShareState =
    first === undefined
      ? { kind: "looking-up", answer: shared.to?.kind ?? "reply" }
      : left === undefined || target !== undefined
        ? { kind: "composing", as: first.target.kind }
        : { kind: left === "posted" ? "posted" : left === "kept" ? "saved" : "left", refused: window_.refused };
  useDocumentTitle(shareTitle(t, state));
  return (
    <>
      <SharePage
        state={state}
        instance={instance}
        serverName={config.instanceName}
        onHome={() => {
          void router.navigate({ href: "/" });
        }}
        onClose={window_.close}
        onBack={
          first === undefined
            ? undefined
            : () => {
                // Its target without what it was handed: the text the reader left opens again.
                openHanded({ kind: "handed", target: first.target });
              }
        }
      />
      <ComposeLayer
        target={target}
        onOpen={open}
        onClose={close}
        note={missed === undefined ? undefined : t("app.share_not_found", { kind: missed })}
        phone="screen"
        pickerSheet={narrow}
      />
    </>
  );
}
