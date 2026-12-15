// SPDX-License-Identifier: AGPL-3.0-only

// One period's totals, at /admin/finance/totals, a screen under Finance (ADR-0067 §25): the week, month or year the
// address's query names (`?period=2026-11`), counted as it names (`&basis=cash`), this month where it names none.
// Without a session it asks the reader to sign in.

import { FinanceTotalsScreen } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { StaffUnderPage } from "../shell/staff-under";

export const Route = createFileRoute("/admin/finance/totals")({
  component: Totals,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/admin/finance/totals");

function Totals() {
  const { data } = route.useRouteContext();
  return (
    <StaffUnderPage
      area="admin"
      entry="finance"
      signedIn={data !== null}
      screen={(address) => <FinanceTotalsScreen {...address} />}
    />
  );
}
