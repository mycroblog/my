// SPDX-License-Identifier: AGPL-3.0-only

// The exchange rates, at /admin/finance/rates, a screen under Finance (ADR-0067 §24): their warnings, the rates in
// effect today, and the form of a new rate or whose they are. Without a session it asks the reader to sign in.

import {
  AdminExchangeRatesScreen,
  loadExchangeRatesScreen,
  loadStaffEntry,
  useExchangeRatesTitle,
} from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { StaffUnderPage } from "../shell/staff-under";

export const Route = createFileRoute("/admin/finance/rates/")({
  loader: ({ context }) => {
    screenLoad(context, (data) => loadStaffEntry(data, "admin", "finance", {}, loadExchangeRatesScreen));
  },
  component: Rates,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/admin/finance/rates/");

/** The screen under its title, for a signed-in reader. */
function Titled() {
  return (
    <StaffUnderPage
      area="admin"
      entry="finance"
      signedIn
      title={useExchangeRatesTitle()}
      screen={(address) => <AdminExchangeRatesScreen {...address} />}
    />
  );
}

function Rates() {
  const { data } = route.useRouteContext();
  if (data !== null) return <Titled />;
  return <StaffUnderPage area="admin" entry="finance" signedIn={false} screen={() => null} />;
}
