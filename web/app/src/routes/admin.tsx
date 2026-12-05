// SPDX-License-Identifier: AGPL-3.0-only

// The server's administration, at /admin and under it (ADR-0058 §2): the root, which lists the screens the reader's
// permissions open (admin.index.tsx), and the screen of each entry (admin.$entry.tsx). Its loader starts reading
// who the reader is, for the root to list the screens their permissions open.

import { loadStaffFacts } from "@my/app-features";
import { createFileRoute, Outlet } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";

export const Route = createFileRoute("/admin")({
  loader: ({ context }) => {
    screenLoad(context, loadStaffFacts);
  },
  component: Outlet,
  // The screens under it say their own.
  staticData: { scroll: "top" },
});
