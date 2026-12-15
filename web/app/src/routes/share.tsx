// SPDX-License-Identifier: AGPL-3.0-only

// The share page, at /share: another site's share button, a bookmarklet or an app hands a post to the reader, and the
// composer opens filled from the query (@my/app-features' parseShare reads its names), over a bare page of its own. The
// query is read as the address wrote it, never as the router parses it: an ID of 19 digits would lose its last ones,
// and `text=2026` would come as a number. A reader without a session signs in first and comes back to it.
//
// The post it answers (a reply or a quote) is looked up first; one not found opens the composer as a new post, with a
// line over its text that says so. Posted, or saved as a draft or scheduled, the page offers to close the window or go
// home; closed without posting, the text stays in the tab, and Back to your post opens it again.
//
// Files another app shared to the installed app wait for the page in the Service Worker's keeping, named by the
// internal query name `files` (@my/platform's takeSharedFiles): the page takes them before the composer opens, and
// they attach as dropped files do. Files gone meanwhile (abandoned, or taken by another tab) open it without them.

import { useInstance } from "@my/app-data";
import { ComposeLayer, parseShare, useSharedOpening, type ComposeHanded, type ComposeLeft } from "@my/app-features";
import { takeSharedFiles } from "@my/platform";
import { sharedFilesQuery } from "@my/platform/sw-protocol";
import { createFileRoute, getRouteApi, redirect, useRouter } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { useStrings } from "../locale";
import { useCompose } from "../shell/compose";
import { homePath } from "../shell/places";
import { queryOf, SharePage, sharePath, shareTitle, useCloseWindow, type ShareState } from "../shell/share";
import { useDocumentTitle } from "../shell/title";
import { useNarrowViewport } from "../shell/viewport";
import { signInReturningTo } from "../sign-in";

export const Route = createFileRoute("/share")({
  beforeLoad: ({ context }) => {
    if (context.data !== null) return;
    // eslint-disable-next-line typescript/only-throw-error -- a redirect is thrown, as the router asks
    throw redirect({ href: signInReturningTo(`${sharePath}${context.query()}`), replace: true });
  },
  component: Share,
  staticData: { scroll: "top" },
});

const route = getRouteApi("/share");

/**
 * The takes of shared files in flight, by their key: taking deletes them where they waited, so a screen drawn twice
 * as it mounts takes them once.
 */
const taking = new Map<string, Promise<File[]>>();

/** The files shared under `key`, taken once; none at once without a key, undefined while they are read. */
function useSharedFiles(key: string | undefined): readonly File[] | undefined {
  const [files, setFiles] = useState<readonly File[] | undefined>(key === undefined ? [] : undefined);
  useEffect(() => {
    if (key === undefined) return;
    let take = taking.get(key);
    if (take === undefined) {
      take = takeSharedFiles(key).finally(() => {
        taking.delete(key);
      });
      taking.set(key, take);
    }
    void take.then(setFiles);
  }, [key]);
  return files;
}

function Share() {
  const t = useStrings();
  const router = useRouter();
  const { config, query } = route.useRouteContext();
  const instance = useInstance();
  const narrow = useNarrowViewport();
  const [{ shared, filesKey }] = useState(() => {
    const search = queryOf(query());
    return { shared: parseShare(search), filesKey: search[sharedFilesQuery] };
  });
  const found = useSharedOpening(shared);
  const files = useSharedFiles(filesKey);
  const { target, open, close } = useCompose();
  // The opening the page made once the post to answer was settled, and how its composer was last left.
  const [first, setFirst] = useState<ComposeHanded | undefined>(undefined);
  const [left, setLeft] = useState<ComposeLeft | undefined>(undefined);
  const window_ = useCloseWindow();
  const openHanded = (opening: ComposeHanded) => {
    setLeft(undefined);
    open({ ...opening, onLeft: setLeft });
  };
  if (found !== undefined && files !== undefined && first === undefined) {
    const opening = files.length === 0 ? found : { ...found, fill: { text: "", ...found.fill, files } };
    setFirst(opening);
    openHanded(opening);
  }
  // The post to answer was asked for, and the composer opened as a new post.
  const missed = shared.to !== undefined && first?.target.kind === "new" ? shared.to.kind : undefined;
  // While only the shared files are read (a moment), the page is the new post's already.
  const state: ShareState =
    first === undefined
      ? shared.to === undefined
        ? { kind: "composing", as: "new" }
        : { kind: "looking-up", answer: shared.to.kind }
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
          void router.navigate({ href: homePath });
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
