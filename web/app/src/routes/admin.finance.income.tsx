// SPDX-License-Identifier: AGPL-3.0-only

// The income, at /admin/finance/income, a screen under Finance (ADR-0067): the money movements, of the kind and the
// period the address's query names. Without a session it asks the reader to sign in.

import { IncomeAdminScreen } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { StaffUnderPage } from "../shell/staff-under";

export const Route = createFileRoute("/admin/finance/income")({
  component: Income,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/admin/finance/income");

function Income() {
  const { data } = route.useRouteContext();
  return (
    <StaffUnderPage
      area="admin"
      entry="finance"
      signedIn={data !== null}
      screen={(address) => <IncomeAdminScreen {...address} />}
    />
  );
}
