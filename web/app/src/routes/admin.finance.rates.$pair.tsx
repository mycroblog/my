// SPDX-License-Identifier: AGPL-3.0-only

// A pair's history of exchange rates, at /admin/finance/rates/{FROM}-{TO} (USD-JPY), a screen under Finance (ADR-0067
// §24): every rate recorded of the pair, the last first, a page at a time, and the form of a new rate of it. Its
// title is the pair. Without a session it asks the reader to sign in.

import {
  ExchangeRatePairScreen,
  loadExchangeRatePairScreen,
  loadStaffEntry,
  useExchangeRatePairTitle,
} from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { screenLoad } from "../screen-load";
import { searchOfQuery } from "../shell/staff";
import { StaffUnderPage } from "../shell/staff-under";

export const Route = createFileRoute("/admin/finance/rates/$pair")({
  loaderDeps: ({ search }) => ({ search: search as Record<string, unknown> }),
  loader: ({ context, params, location }) => {
    screenLoad(context, (data) =>
      loadStaffEntry(data, "admin", "finance", {}, (d) =>
        loadExchangeRatePairScreen(d, params.pair, searchOfQuery(location.searchStr)),
      ),
    );
  },
  component: Pair,
  // A screen of its own opens at its top.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/admin/finance/rates/$pair");

/** The screen of the pair the address names, under its name, for a signed-in reader. */
function Titled({ pair }: { pair: string }) {
  return (
    <StaffUnderPage
      area="admin"
      entry="finance"
      signedIn
      title={useExchangeRatePairTitle(pair)}
      screen={(address) => <ExchangeRatePairScreen segment={pair} {...address} />}
    />
  );
}

function Pair() {
  const { data } = route.useRouteContext();
  const { pair } = route.useParams();
  if (data !== null) return <Titled key={pair} pair={pair} />;
  return <StaffUnderPage area="admin" entry="finance" signedIn={false} screen={() => null} />;
}
