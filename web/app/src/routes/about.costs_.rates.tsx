// SPDX-License-Identifier: AGPL-3.0-only

// The exchange rates the finance totals are converted at, at /about/costs/rates (ADR-0067 §24), under the costs and
// income, where their converted totals lead: everyone reads them where the server has a base currency and publishes
// its costs or its income; a holder of `view_finance` or `manage_finance` reads them too where it publishes neither,
// from /finance and /admin/finance. Anyone else finds no page here.

import { costsPagePath } from "@my/app-components";
import { publicExchangeRatesQuery, useExchangeRates } from "@my/app-data";
import { ExchangeRatesScreen } from "@my/app-features";
import { BackButton } from "@my/design-system";
import { createFileRoute, getRouteApi } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { screenLoad } from "../screen-load";
import { useBack } from "../shell/back";
import { ScreenHeading } from "../shell/heading";
import { NotFound } from "../shell/not-found";

export const Route = createFileRoute("/about/costs_/rates")({
  loader: ({ context }) => {
    screenLoad(context, async (data) => {
      await data.queryClient.query(publicExchangeRatesQuery(data));
    });
  },
  component: RatesPage,
  staticData: { scroll: "top" },
});

const route = getRouteApi("/about/costs_/rates");

function RatesPage() {
  const { data } = route.useRouteContext();
  const t = useStrings();
  const back = useBack(costsPagePath);
  const read = useExchangeRates(data !== null);
  if (read.status === "unavailable") return <NotFound />;
  return (
    <>
      <ScreenHeading>{t("app.finance_rates")}</ScreenHeading>
      <ExchangeRatesScreen read={read} back={<BackButton onPress={back}>{t("app.finance_public")}</BackButton>} />
    </>
  );
}
