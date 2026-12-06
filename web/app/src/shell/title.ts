// SPDX-License-Identifier: AGPL-3.0-only

// The document's title: the page's, then the server's name, so that a reader with tabs of several servers tells
// them apart.

import { useInstance } from "@my/app-data";
import { useRouteContext } from "@tanstack/react-router";
import { useEffect } from "react";
import { useStrings } from "../locale";

/**
 * Titles the document `{page} | {server}`, the server being its display name or, without one, its host; a page title
 * that names the server already is the title as it is.
 */
export function useDocumentTitle(page: string) {
  const t = useStrings();
  const { config } = useRouteContext({ from: "__root__" });
  const server = useInstance()?.name ?? config.instanceName;
  const title = server === "" || page.includes(server) ? page : t("app.document_title", { page, server });
  useEffect(() => {
    document.title = title;
  }, [title]);
}
