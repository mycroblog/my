// SPDX-License-Identifier: AGPL-3.0-only

// The exchange rates as a holder of `manage_finance` keeps them (ADR-0067 §24): the warnings of the rates (a currency
// of the totals with no rate to the base currency; from a plugin, rates more than 3 days old), said once over the
// totals of the first page of Finance with the way to the rates, and at the head of the rates' own screen at
// /admin/finance/rates; there, the rates in effect today, each leading to its pair's history, then the form of a new
// rate from a date (today in UTC by default) while the administrators enter the rates, or whose they are while a
// plugin gives them; a pair's history at /admin/finance/rates/{FROM}-{TO}, the last recorded first, a page at a time,
// with the form of a new rate of the pair. Without a base currency nothing is converted: the screen says so and leads
// to the setting. What a refused field is stands under it; what a press did, in the screen's status.

import {
  currencies,
  loadExchangeRateHistory,
  loadExchangeRates,
  rateFits,
  rateInUse,
  useAddExchangeRate,
  useAdminCostTotals,
  useAdminIncomeTotals,
  useExchangeRateHistory,
  useAdminExchangeRates,
  type AppData,
  type ExchangeRate,
  type ExchangeRateList,
  type ExchangeRatePair,
  type ExchangeRateSource,
} from "@my/app-data";
import {
  Button,
  CodeText,
  DateTimeField,
  FeedNotice,
  FinanceRow,
  FinanceTable,
  focusRefusedField,
  FormAlert,
  LinkButton,
  OpenRow,
  Pager,
  Placeholder,
  Row,
  RowItem,
  RowList,
  ScreenStack,
  ScreenTitle,
  Select,
  Stack,
  StatusSummary,
  TextField,
  TextLink,
} from "@my/design-system";
import { useId, useState, type ReactNode } from "react";
import { placeRefusal } from "../../field-errors";
import { formatParts } from "../../slots";
import { rateText } from "../../finance/rates";
import { todayIn, useFinanceView } from "../../finance-totals";
import { ReadPlaceholder } from "../../read-placeholder";
import type { StaffSearch, StaffUnderProps } from "../entries";
import {
  cursorOf,
  errorOf,
  Field,
  Section,
  useAddressPages,
  useMoment,
  useSaid,
  useStaffStrings,
  type T,
} from "../parts";
import { FinanceBack, financePaths, useDay } from "./parts";

type Say = (words: string, alert?: boolean) => void;

/** How many days old the latest rate of a plugin may be before the screens warn of it. */
const staleDays = 3;

/** The address of the server's settings that hold the base currency. */
const baseCurrencySettingsPath = "/admin/settings/general";

/** Today in UTC, the day the server's rates are in effect on, as a date of the calendar. */
const todayUtc = (): string => todayIn("UTC");

/** The days from the calendar date `from` to `to`. */
const daysBetween = (from: string, to: string): number =>
  Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / 86_400_000);

/** A rate in the currency it is worth (`1 USD = ¥152.30`), as every screen of the rates writes it. */
const adminRateText = (locale: string, rate: string, currency: string): string =>
  rateText(locale, currency, { rate, exact: true });

/** The two codes of a pair's address (`USD-JPY`), as it writes them, in capitals. */
const codesOf = (segment: string): ExchangeRatePair => {
  const [from = "", to = ""] = segment.toUpperCase().split("-");
  return { from, to };
};

/** The pair of a pair's address (`USD-JPY`); undefined for an address that is not two codes of three letters. */
export function ratePairOf(segment: string): ExchangeRatePair | undefined {
  return /^[A-Za-z]{3}-[A-Za-z]{3}$/.test(segment) ? codesOf(segment) : undefined;
}

// ---- The warnings -----------------------------------------------------------------------------------------------------

/** A warning of the rates: currencies of the totals with no rate to the base currency; a plugin's latest rate is old. */
export type RateWarning =
  | {
      readonly kind: "missing";
      readonly currencies: readonly string[];
      readonly base: string;
      readonly source: ExchangeRateSource;
      /** The plugin's provider, by the name it gave with its rates; undefined while it gave none. */
      readonly provider: string | undefined;
    }
  | { readonly kind: "stale"; readonly on: string; readonly provider: string | undefined };

/** The newest rate a plugin gave among `rates`; undefined for none. */
const newestPluginRate = (rates: readonly ExchangeRate[]): ExchangeRate | undefined =>
  rates
    .filter((r) => r.source === "plugin")
    .reduce<ExchangeRate | undefined>(
      (newest, r) => (newest === undefined || r.effective_on > newest.effective_on ? r : newest),
      undefined,
    );

/**
 * The warnings of the rates `list` (none before it is read) with the pairs of the totals that have no rate
 * (`missing`, the totals' `missing_rates`), on `today` (UTC): the missing pairs as one warning, their currencies in
 * order; and, while a plugin gives the rates, its newest rate when it is more than 3 days old.
 */
export function rateWarningsOf(
  list: ExchangeRateList | undefined,
  missing: readonly ExchangeRatePair[],
  today: string,
): readonly RateWarning[] {
  if (list === undefined) return [];
  const warnings: RateWarning[] = [];
  const newest = newestPluginRate(list.rates);
  const provider = newest?.provider_name;
  const base = list.base_currency ?? missing[0]?.to;
  const currencies = [...new Set(missing.map((p) => p.from))].toSorted();
  if (base !== undefined && currencies.length > 0)
    warnings.push({ kind: "missing", currencies, base, source: list.source, provider });
  if (list.source === "plugin" && newest !== undefined && daysBetween(newest.effective_on, today) > staleDays)
    warnings.push({ kind: "stale", on: newest.effective_on, provider });
  return warnings;
}

/** The warnings of the rates with the pairs of the totals that have no rate, for a screen. */
export function useRateWarnings(missing: readonly ExchangeRatePair[]): readonly RateWarning[] {
  return rateWarningsOf(useAdminExchangeRates().value, missing, todayUtc());
}

/** The currencies of `codes` as the reader's language lists them ("GBP and CHF"). */
const listOf = (locale: string, codes: readonly string[]) =>
  new Intl.ListFormat(locale, { type: "conjunction" }).format(codes);

/** The provider's name for the sentences; the rates' name where the plugin named none. */
const providerIn = (t: T, provider: string | undefined) => provider ?? t("staff_finance.rates");

/** The setting of the server's configuration that has the administrators enter the rates, in the code's face. */
const nativeSetting = <CodeText>exchange_rates = native</CodeText>;

/** The provider's page of a rate from a plugin, where it is an https address; the server never fetches it. */
const providerPage = (rate: ExchangeRate): string | undefined => {
  if (rate.provider_url === undefined) return undefined;
  try {
    return new URL(rate.provider_url).protocol === "https:" ? rate.provider_url : undefined;
  } catch {
    return undefined;
  }
};

/** Who gave a rate: the administrators, or the provider by its name, linked to its page where it has one. */
function RateSource({ rate }: { rate: ExchangeRate }): ReactNode {
  const { t } = useStaffStrings();
  if (rate.source === "native") return t("finance.rates.by_administrators");
  const name = <bdi>{providerIn(t, rate.provider_name)}</bdi>;
  const page = providerPage(rate);
  return page === undefined ? (
    name
  ) : (
    <TextLink href={page} external>
      {name}
    </TextLink>
  );
}

/**
 * Each warning of the rates said once, a status summary each; `door`, on the first page of Finance, gives each the
 * way to the rates' screen.
 */
export function RateWarnings({ warnings, door }: { warnings: readonly RateWarning[]; door: boolean }): ReactNode {
  const { t, locale } = useStaffStrings();
  const day = useDay();
  const action = door ? <LinkButton href={financePaths.rates}>{t("staff_finance.rates.open")}</LinkButton> : undefined;
  return warnings.map((w) =>
    w.kind === "missing" ? (
      <StatusSummary
        key="missing"
        icon="caution"
        title={t("staff_finance.rates.missing", {
          count: w.currencies.length,
          currencies: listOf(locale, w.currencies),
          base: w.base,
        })}
        about={formatParts(
          t,
          "staff_finance.rates.missing.about",
          {
            mode: w.source === "plugin" && w.provider === undefined ? "unnamed" : w.source,
            currencies: listOf(locale, w.currencies),
            provider: providerIn(t, w.provider),
          },
          { setting: nativeSetting },
        )}
        action={action}
      />
    ) : (
      <StatusSummary
        key="stale"
        icon="caution"
        title={t("staff_finance.rates.stale")}
        about={t("staff_finance.rates.stale.about", { provider: providerIn(t, w.provider), date: day(w.on) })}
        action={action}
      />
    ),
  );
}

// ---- What the screens share -------------------------------------------------------------------------------------------

/** The title of the rates' screen. */
export function useExchangeRatesTitle(): string {
  return useStaffStrings().t("staff_finance.rates");
}

/** The title of the screen of the pair of the address's `segment` (`USD-JPY`). */
export function useExchangeRatePairTitle(segment: string): string {
  const { t } = useStaffStrings();
  const pair = codesOf(segment);
  return t("staff_finance.rates.pair", { from: pair.from, to: pair.to });
}

/** That no base currency is set, so nothing is converted, with the way to the setting. */
function NoBase() {
  const { t } = useStaffStrings();
  return (
    <FeedNotice lead action={<TextLink href={baseCurrencySettingsPath}>{t("staff.entry.settings")}</TextLink>}>
      {t("staff_finance.rates.no_base")}
    </FeedNotice>
  );
}

/**
 * While a plugin gives the rates: whose they are (the plugin's alone until it gives one), and the setting that has the administrators enter them; the rows
 * link the provider's page.
 */
function PluginLine({ rates }: { rates: readonly ExchangeRate[] }) {
  const { t } = useStaffStrings();
  const provider = newestPluginRate(rates)?.provider_name;
  return (
    <FeedNotice start>
      {provider === undefined
        ? formatParts(t, "staff_finance.rates.plugin.unnamed", {}, { setting: nativeSetting })
        : formatParts(t, "staff_finance.rates.plugin", { provider }, { setting: nativeSetting })}
    </FeedNotice>
  );
}

/**
 * The rates in effect today, as the page of the rates in use lists them, a row each: one unit of the currency in the
 * other, at the text's weight, over the date it applies from and who gave it (the administrators, or the provider by
 * its name, linked to its page); each row leads to its pair's history.
 */
function RatesInUse({ rates }: { rates: readonly ExchangeRate[] }) {
  const { t, locale } = useStaffStrings();
  const day = useDay();
  return (
    <nav aria-label={t("finance.rates.list")}>
      <RowList label={t("finance.rates.list")}>
        {rates.map((r) => (
          <RowItem key={`${r.from}-${r.to}`}>
            <OpenRow
              href={financePaths.ratePair(r.from, r.to)}
              title={t("finance.rates.rate", { currency: r.from, rate: adminRateText(locale, r.rate, r.to) })}
              figures
              hint={
                <>
                  {t("finance.rates.since", { date: day(r.effective_on) })}
                  {" · "}
                  <RateSource rate={r} />
                </>
              }
            />
          </RowItem>
        ))}
      </RowList>
    </nav>
  );
}

// ---- The form of a new rate -------------------------------------------------------------------------------------------

/** The inputs of the form of a new rate. */
type Input = "currency" | "value" | "date";

/** The members of the request each input answers to. */
const members = { from: "currency", to: "currency", rate: "value", effective_on: "date" } as const;

/** The order of the inputs on the form, which the focus of a refusal follows. */
const order: readonly Input[] = ["currency", "value", "date"];

/**
 * The currency a new rate starts with: the first of the totals with no rate, else the first with no rate in effect,
 * else the first that is not the base currency.
 */
function startCurrency(offered: readonly string[], missing: readonly string[], rates: readonly ExchangeRate[]): string {
  const rated = new Set(rates.flatMap((r) => [r.from, r.to]));
  return (
    missing.find((c) => offered.includes(c)) ??
    ["USD", "EUR"].find((c) => offered.includes(c) && !rated.has(c)) ??
    offered.find((c) => !rated.has(c)) ??
    offered[0] ??
    ""
  );
}

/**
 * The form of a new rate of a currency in the base currency, from a date (today in UTC by default, never later): of
 * any currency other than the base one, or of `fixed` alone (a pair's screen); under its heading, a group's room
 * after the rates, its fields side by side at the start and the button under them. Added, the screen's status says
 * what it does, and the rate's field empties.
 */
function NewRate({
  base,
  fixed,
  missing,
  rates,
  say,
}: {
  base: string;
  fixed?: string | undefined;
  missing: readonly string[];
  rates: readonly ExchangeRate[];
  say: Say;
}) {
  const { t, locale } = useStaffStrings();
  const day = useDay();
  const add = useAddExchangeRate();
  const today = todayUtc();
  const ids = useId();
  const idOf = (input: Input) => `${ids}-${input}`;
  const offered = currencies.filter((c) => c !== base);
  const [chosen, setChosen] = useState<string | undefined>(undefined);
  const currency = fixed ?? chosen ?? startCurrency(offered, missing, rates);
  const [value, setValue] = useState("");
  const [date, setDate] = useState(today);
  const [round, setRound] = useState(0);
  const [errors, setErrors] = useState<Partial<Record<Input, string>>>({});
  const [failed, setFailed] = useState<"not_added" | "add_failed" | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const words: Record<Input, string> = {
    currency: t("staff_finance.rates.currency.invalid", { base }),
    value: t("staff_finance.rates.value.invalid"),
    date: t("staff_finance.rates.date.invalid"),
  };
  const changed = () => {
    setErrors({});
    setFailed(undefined);
  };
  const focusFirst = (wrong: Partial<Record<Input, string>>) => {
    const first = order.find((input) => wrong[input] !== undefined);
    if (first !== undefined)
      requestAnimationFrame(() => {
        focusRefusedField(idOf(first));
      });
  };
  const send = () => {
    if (busy) return;
    const found: Partial<Record<Input, string>> = {
      ...(rateFits(value) ? {} : { value: words.value }),
      ...(date === "" || date > today ? { date: words.date } : {}),
    };
    if (Object.keys(found).length > 0) {
      setErrors(found);
      setFailed("not_added");
      focusFirst(found);
      return;
    }
    setBusy(true);
    const rate = value.trim();
    add({ from: currency, to: base, rate, effective_on: date }).then(
      () => {
        setBusy(false);
        setValue("");
        setRound((n) => n + 1);
        say(t("staff_finance.rates.added", { date: day(date), currency, rate: adminRateText(locale, rate, base) }));
      },
      (e: unknown) => {
        setBusy(false);
        const input = placeRefusal(e, members).field?.input;
        if (input === undefined) {
          setFailed("add_failed");
          return;
        }
        const refused = { [input]: words[input] };
        setErrors(refused);
        setFailed("not_added");
        focusFirst(refused);
      },
    );
  };
  return (
    <Section title={t("staff_finance.rates.new")} apart>
      <Stack
        gap="screen-field-gap"
        as={
          <form
            noValidate
            onSubmit={(e) => {
              e.preventDefault();
              send();
            }}
          />
        }
      >
        <Row wrap align="start" gap="screen-field-gap">
          {fixed === undefined && (
            <Field id={idOf("currency")} label={t("staff_finance.rates.currency")} error={errors.currency}>
              <Select
                id={idOf("currency")}
                describedBy={errorOf(idOf("currency"), errors.currency)}
                options={offered.map((code) => ({ value: code, label: code }))}
                value={currency}
                onChange={(next) => {
                  setChosen(next);
                  changed();
                }}
              />
            </Field>
          )}
          <TextField
            key={round}
            id={idOf("value")}
            name="rate"
            label={t("staff_finance.rates.value", { currency, base })}
            inputMode="decimal"
            figures
            error={errors.value}
            onChange={(next) => {
              setValue(next);
              changed();
            }}
          />
          <Field id={idOf("date")} label={t("staff_finance.rates.date")} error={errors.date}>
            <DateTimeField
              id={idOf("date")}
              date
              label={t("staff_finance.rates.date")}
              value={date}
              max={today}
              invalid={errors.date !== undefined}
              describedBy={errorOf(idOf("date"), errors.date)}
              onChange={(next) => {
                setDate(next);
                changed();
              }}
            />
          </Field>
        </Row>
        {failed !== undefined && (
          <FormAlert regular>
            {t(failed === "not_added" ? "staff_finance.rates.not_added" : "staff_finance.rates.add_failed")}
          </FormAlert>
        )}
        <Row>
          <Button type="submit" kind="primary" busy={busy}>
            {t("staff_finance.rates.add")}
          </Button>
        </Row>
      </Stack>
    </Section>
  );
}

/** The pairs of the totals of the first page's window with no rate (its `missing_rates`), for the rates' screen. */
function useMissingPairs(): readonly ExchangeRatePair[] {
  const view = useFinanceView();
  const costs = useAdminCostTotals(view.query).value?.missing_rates ?? [];
  const income = useAdminIncomeTotals(view.query).value?.missing_rates ?? [];
  return [...costs, ...income];
}

// ---- The rates' screen ------------------------------------------------------------------------------------------------

/** Reads the rates in effect, for the route's loader. */
export const loadExchangeRatesScreen = (data: AppData): Promise<void> => loadExchangeRates(data);

/**
 * The rates' screen: its warnings over the rates in effect, then the form of a new rate, or whose they are where a
 * plugin gives them; without a base currency, that nothing is converted.
 */
export function AdminExchangeRatesScreen({ go }: StaffUnderProps): ReactNode {
  const { t } = useStaffStrings();
  const { say, status } = useSaid();
  const read = useAdminExchangeRates();
  const missing = useMissingPairs();
  const warnings = rateWarningsOf(read.value, missing, todayUtc());
  const head = (
    <Stack gap="entry-line">
      <ScreenTitle back={<FinanceBack to="root" go={go} />}>{t("staff_finance.rates")}</ScreenTitle>
      {status}
    </Stack>
  );
  if (read.forbidden)
    return (
      <ScreenStack>
        {head}
        <FeedNotice lead>{t("staff_finance.forbidden")}</FeedNotice>
      </ScreenStack>
    );
  const list = read.value;
  if (list === undefined)
    return (
      <ScreenStack>
        {head}
        <ReadPlaceholder
          status={read.status === "error" ? "error" : "pending"}
          loading={t("finance.rates.loading")}
          failed={t("finance.rates.failed")}
          retry={read.refetch}
          retrying={read.retrying}
        />
      </ScreenStack>
    );
  const base = list.base_currency;
  return (
    <ScreenStack>
      {head}
      {base === undefined && <NoBase />}
      <RateWarnings warnings={warnings} door={false} />
      {list.rates.length > 0 ? (
        <RatesInUse rates={list.rates} />
      ) : (
        base !== undefined && (
          <Placeholder place="section" state="empty" icon="exchangeRates" text={t("finance.rates.empty")} />
        )
      )}
      {list.source === "plugin" ? (
        <PluginLine rates={list.rates} />
      ) : (
        base !== undefined && <NewRate base={base} missing={missing.map((p) => p.from)} rates={list.rates} say={say} />
      )}
    </ScreenStack>
  );
}

// ---- A pair's history -------------------------------------------------------------------------------------------------

/** Reads the rates in effect and the page of the pair's history the address asks for, for the route's loader. */
export async function loadExchangeRatePairScreen(data: AppData, segment: string, search: StaffSearch): Promise<void> {
  const pair = ratePairOf(segment);
  await (pair === undefined ? loadExchangeRates(data) : loadExchangeRateHistory(data, pair, cursorOf(search)));
}

/** That the address names no pair with a rate, and the way to every rate. */
function PairMissing({ pair }: { pair: ExchangeRatePair }) {
  const { t } = useStaffStrings();
  return (
    <FeedNotice
      alert
      lead
      action={<TextLink href={financePaths.rates}>{t("staff_finance.rates.pair.missing.all")}</TextLink>}
    >
      {t("staff_finance.rates.pair.missing", { from: pair.from, to: pair.to })}
    </FeedNotice>
  );
}

/** The history of the pair of the address's `segment` (`USD-JPY`), and the form of a new rate of it. */
export function ExchangeRatePairScreen({ segment, ...address }: StaffUnderProps & { segment: string }): ReactNode {
  const pair = ratePairOf(segment);
  const { t } = useStaffStrings();
  if (pair === undefined) {
    const codes = codesOf(segment);
    return (
      <ScreenStack>
        <ScreenTitle back={<FinanceBack to="rates" go={address.go} />}>
          {t("staff_finance.rates.pair", { from: codes.from, to: codes.to })}
        </ScreenTitle>
        <PairMissing pair={codes} />
      </ScreenStack>
    );
  }
  return <PairHistory key={segment} pair={pair} {...address} />;
}

function PairHistory({ pair, go, search, onSearch }: StaffUnderProps & { pair: ExchangeRatePair }) {
  const { t, locale } = useStaffStrings();
  const day = useDay();
  const moment = useMoment();
  const { say, status } = useSaid();
  const pages = useAddressPages({ search, onSearch });
  const history = useExchangeRateHistory(pair, pages.cursor);
  const read = useAdminExchangeRates();
  const list = read.value;
  const inUse = list === undefined ? undefined : rateInUse(list.rates, pair);
  const head = (
    <Stack gap="entry-line">
      <ScreenTitle back={<FinanceBack to="rates" go={go} />}>
        {t("staff_finance.rates.pair", { from: pair.from, to: pair.to })}
      </ScreenTitle>
      {status}
    </Stack>
  );
  const body = (): ReactNode => {
    if (history.forbidden) return <FeedNotice lead>{t("staff_finance.forbidden")}</FeedNotice>;
    // A code that is no currency (400), or a pair of which nothing is recorded.
    const none = history.status === "success" && history.items.length === 0 && pages.cursor === undefined;
    if (history.invalid || none) return <PairMissing pair={pair} />;
    if (history.status !== "success" && !history.stale)
      return (
        <ReadPlaceholder
          status={history.status === "error" ? "error" : "pending"}
          loading={t("staff_finance.rates.history.loading")}
          failed={t("staff_finance.rates.history.failed")}
          retry={history.refetch}
          retrying={history.retrying}
        />
      );
    const base = list?.base_currency;
    // The form adds a rate of a currency in the base currency: only on a pair of the base currency.
    const other = base === pair.to ? pair.from : base === pair.from ? pair.to : undefined;
    return (
      <>
        <FinanceTable
          label={t("staff_finance.rates.history")}
          shortHeads
          head={t("staff_finance.rates.column.date")}
          columns={[
            { label: t("staff_finance.rates.column.recorded") },
            { label: t("staff_finance.rates.column.rate"), figures: true },
          ]}
        >
          {history.items.map((r) => (
            <FinanceRow
              key={r.id}
              head={day(r.effective_on)}
              caption={r.id === inUse?.id ? t("staff_finance.rates.in_use") : undefined}
              cells={[
                { words: moment(r.recorded_at), note: <RateSource rate={r} /> },
                { figures: [adminRateText(locale, r.rate, r.to)] },
              ]}
            />
          ))}
        </FinanceTable>
        <Pager {...pages.pager(history.next)} />
        {list?.source === "plugin" ? (
          <PluginLine rates={list.rates} />
        ) : list === undefined ? null : base === undefined ? (
          <NoBase />
        ) : (
          other !== undefined && <NewRate base={base} fixed={other} missing={[]} rates={list.rates} say={say} />
        )}
      </>
    );
  };
  return (
    <ScreenStack>
      {head}
      {body()}
    </ScreenStack>
  );
}
