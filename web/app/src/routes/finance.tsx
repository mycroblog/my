// SPDX-License-Identifier: AGPL-3.0-only

// The server's finance for a holder of `view_finance`, at /finance, a place of the menu for them (ADR-0070 §1, §5):
// the totals of its costs and income, `?month=2026-11` naming the month it opens (ADR-0067 §25). Without a session it
// asks the reader to sign in.

import { FinanceScreen, monthParam } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";

export const Route = createFileRoute("/finance")({
  validateSearch: (search: Record<string, unknown>): { month?: string } => {
    const month = monthParam(search["month"]);
    return month === undefined ? {} : { month };
  },
  component: FinancePage,
  // A place of the menu opens at its top, where the latest periods come first.
  staticData: { scroll: "top" },
});

const route = getRouteApi("/finance");

function FinancePage() {
  const { data } = route.useRouteContext();
  const { month } = route.useSearch();
  const navigate = route.useNavigate();
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.finance")}</ScreenHeading>
      {data === null ? (
        <SignedOut returnTo="/finance" />
      ) : (
        <FinanceScreen
          title={t("app.finance")}
          place={{
            month,
            hrefOf: (m) => `/finance?month=${m}`,
            onMonth: (m) => void navigate({ search: { month: m } }),
          }}
        />
      )}
    </>
  );
}
