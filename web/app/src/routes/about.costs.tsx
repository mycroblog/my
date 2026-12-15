// SPDX-License-Identifier: AGPL-3.0-only

// The server's costs and income as it publishes them, at /about/costs (ADR-0067 §8, §17, §22), for everyone, signed in
// or not: the funding meter of the column beside the timeline leads here, and the about page links to it. `?month=2026-11`
// names the month it opens (ADR-0067 §25), each month a page of its own that Back returns from.

import { monthParam, PublicFinanceScreen } from "@my/app-features";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { ScreenHeading } from "../shell/heading";

export const Route = createFileRoute("/about/costs")({
  validateSearch: (search: Record<string, unknown>): { month?: string } => {
    const month = monthParam(search["month"]);
    return month === undefined ? {} : { month };
  },
  component: CostsPage,
  staticData: { scroll: "top" },
});

const route = getRouteApi("/about/costs");

function CostsPage() {
  const t = useStrings();
  const { month } = route.useSearch();
  const navigate = route.useNavigate();
  return (
    <>
      <ScreenHeading>{t("app.finance_public")}</ScreenHeading>
      <PublicFinanceScreen
        title={t("app.finance_public")}
        place={{
          month,
          hrefOf: (m) => `/about/costs?month=${m}`,
          onMonth: (m) => void navigate({ search: { month: m } }),
        }}
      />
    </>
  );
}
