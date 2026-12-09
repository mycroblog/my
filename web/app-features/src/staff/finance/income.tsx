// SPDX-License-Identifier: AGPL-3.0-only

// The income's money movements as a holder of `manage_finance` reads them, at /admin/finance/income (ADR-0067 §15,
// §16; FR-917, FR-919): one by one, newest first, of one kind or of every kind, each with when, what, the amounts, and
// who paid it while the account exists; opened from a period's totals (`?period=2026-11`), that period's alone, the
// screen's title naming it, with the way back to them. Only this screen shows who paid what; the totals of a period are the totals screen's.

import { incomeKinds, useIncomeMovements, type IncomeKind, type IncomeMovement } from "@my/app-data";
import {
  FilterBar,
  FilterFacet,
  FinanceRow,
  FinanceTable,
  Pager,
  Placeholder,
  ScreenStack,
  Stack,
  type FilterValue,
} from "@my/design-system";
import type { ReactNode } from "react";
import { moneyText } from "../../finance-totals";
import type { StaffSearch, StaffUnderProps } from "../entries";
import { filtered, ReadPlaceholder, useAddressPages, useStaffStrings, type T } from "../parts";
import { FinanceBack, FinanceHead, periodOfSearch, useDay, usePeriodName } from "./parts";

/** The kind of movements the address asks for; every kind where it names none. */
const kindOf = (search: StaffSearch): IncomeKind | undefined => incomeKinds.find((k) => k === search["kind"]);

/** Who paid a movement, as its row's head names them. */
const payerOf = (t: T, m: IncomeMovement): string => {
  if (m.username !== undefined) return `@${m.username}`;
  return t(
    m.subscription_id !== undefined || m.tip_id !== undefined
      ? "staff_finance.income.erased"
      : "staff_finance.income.none",
  );
};

/**
 * The money movements, newest first, of the kind and the period the address names, a page at a time, the page kept in
 * the address: a movement a row, its amounts in columns. Clear filters, while a kind is chosen, shows every kind.
 */
function Movements({ search, onSearch }: { search: StaffSearch; onSearch: (search: StaffSearch) => void }) {
  const pages = useAddressPages({ search, onSearch });
  const { t, locale } = useStaffStrings();
  const day = useDay();
  const periodNamed = usePeriodName();
  const kind = kindOf(search);
  const period = periodOfSearch(search);
  const list = useIncomeMovements({ kind, from: period?.startsOn, to: period?.endsOn }, pages.cursor);
  const values: FilterValue[] = incomeKinds.map((k) => ({
    id: k,
    label: t("staff_finance.income.kind", { kind: k }),
    icon: "funding",
  }));
  let shown: ReactNode;
  if (list.status !== "success" && !list.stale)
    shown = (
      <ReadPlaceholder
        status={list.status === "error" ? "error" : "pending"}
        loading={t("staff_finance.income.movements.loading")}
        failed={t("staff_finance.income.movements.failed")}
        retry={list.refetch}
        retrying={list.retrying}
      />
    );
  else if (list.items.length === 0)
    shown =
      kind !== undefined ? (
        <Placeholder place="section" state="filtered" text={t("staff_finance.income.movements.none")} />
      ) : period !== undefined ? (
        <Placeholder
          place="section"
          state="empty"
          icon="finance"
          text={t("staff_finance.income.movements.none_in", { period: periodNamed(period) })}
        />
      ) : (
        <Placeholder place="section" state="empty" icon="finance" text={t("staff_finance.income.movements.empty")} />
      );
  else
    shown = (
      <FinanceTable
        label={t("staff_finance.income.movements")}
        head={t("staff_finance.income.column.on")}
        columns={[
          { label: t("staff_finance.income.column.payer") },
          { label: t("staff_finance.income.column.gross"), figures: true },
          { label: t("staff_finance.income.column.fee"), figures: true },
          { label: t("staff_finance.income.column.net"), figures: true },
        ]}
      >
        {list.items.map((m) => (
          <FinanceRow
            key={m.id}
            head={day(m.occurred_on)}
            caption={t("staff_finance.income.what", { kind: m.kind, source: m.source })}
            cells={[
              payerOf(t, m),
              { figures: [moneyText(locale, m.gross)] },
              { figures: [moneyText(locale, m.fee)] },
              { figures: [moneyText(locale, m.net)] },
            ]}
          />
        ))}
      </FinanceTable>
    );
  return (
    <Stack gap="screen-field-gap">
      <FilterBar
        label={t("staff_finance.income.filters")}
        applied={kind !== undefined}
        onClear={() => {
          onSearch(filtered(search, { kind: undefined }));
        }}
      >
        <FilterFacet
          label={t("staff_finance.income.kind.label")}
          any={t("staff_finance.income.kind.any")}
          values={values}
          chosen={kind}
          onChoose={(chosen) => {
            onSearch(filtered(search, { kind: chosen }));
          }}
        />
      </FilterBar>
      {shown}
      <Pager {...pages.pager(list.next)} />
    </Stack>
  );
}

/** The income's money movements, at /admin/finance/income. */
export function IncomeAdminScreen({ search, onSearch, go }: StaffUnderProps): ReactNode {
  const { t } = useStaffStrings();
  const periodNamed = usePeriodName();
  const period = periodOfSearch(search);
  return (
    <ScreenStack>
      <FinanceHead back={<FinanceBack to="root" go={go} period={period} />} purpose={t("staff_finance.purpose.income")}>
        {period === undefined
          ? t("staff_finance.income")
          : t("staff_finance.income.movements_in", { period: periodNamed(period) })}
      </FinanceHead>
      <Movements search={search} onSearch={onSearch} />
    </ScreenStack>
  );
}
