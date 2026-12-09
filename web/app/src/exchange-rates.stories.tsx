// SPDX-License-Identifier: AGPL-3.0-only

// The exchange rates of the finance screens (ADR-0067 §24; #4000, #4001), as the decider picked them, in grays until
// the screens are built: the page everyone reads at /about/costs/rates (`rates-page` rows), and the rates under
// /admin/finance (`rates-admin` screen). The page: a row a currency, "1 USD = ¥152.30" over the date it is in effect
// from and its source (the operator, or the plugin's provider linked to its address), no history; entered by the
// operator, from a plugin, with a currency of the totals that has no rate (the page says nothing of it: the totals
// show its amounts unconverted), none yet, loading and failing. The administration: a door of its own among Finance's,
// with how many warnings wait there, and each warning said once over the totals of the first page, its door to the
// rates; the rates' screen, its warnings over the rates in use (a currency with no rate; from a plugin, rates older
// than 3 days), each rate opening its pair's history, and in `native` mode the form of a new rate from a date (today
// by default), in `plugin` mode the rates read only with their provider; a pair's history, the latest first. The
// converted totals are the design system's (FinanceTable, `converted`). The page around is the app's frame drawn from
// the design system's parts; the words, en alone, are placeholders of the copy role's.

import {
  BackButton,
  Button,
  DateTimeField,
  FeedNotice,
  FieldLabel,
  FinanceRow,
  FinanceTable,
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  LinkButton,
  NavItem,
  NavList,
  Placeholder,
  Row,
  RowItem,
  RowList,
  ScreenStack,
  ScreenTitle,
  SectionLine,
  SectionList,
  Select,
  SettingsGroup,
  SettingsItem,
  SettingsMenu,
  Stack,
  StatusSummary,
  TextField,
  TextLink,
  type FinanceConverted,
} from "@my/design-system";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, useState, type ReactNode } from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";

const host = "my.example";
const noop = () => undefined;

// --- The cases ------------------------------------------------------------------------------------------------------

/**
 * Where the rates come from and what is wrong with them: entered by the operator; from a plugin; from a plugin whose
 * latest rates are older than 3 days; entered, with a currency of the costs (GBP) that has no rate; none entered yet;
 * the rates loading; their read failed.
 */
type Case = "native" | "plugin" | "stale" | "missing" | "none" | "loading" | "failed";

/** A rate as the screens show it: the currency converted to yen, the rate, its date, its source. */
type Rate = { from: string; shown: string; on: string; source: "native" | "plugin" };

const provider = { name: "Example FX", url: "https://fx.example" };

const nativeRates: readonly Rate[] = [
  { from: "EUR", shown: "¥163.10", on: "Nov 15, 2026", source: "native" },
  { from: "USD", shown: "¥152.30", on: "Dec 1, 2026", source: "native" },
];

const pluginRates = (on: string): readonly Rate[] => [
  { from: "EUR", shown: "¥162.95", on, source: "plugin" },
  { from: "GBP", shown: "¥191.42", on, source: "plugin" },
  { from: "USD", shown: "¥151.84", on, source: "plugin" },
];

function ratesOf(c: Case): readonly Rate[] {
  switch (c) {
    case "plugin":
      return pluginRates("Dec 9, 2026");
    case "stale":
      return pluginRates("Dec 4, 2026");
    case "none":
    case "loading":
    case "failed":
      return [];
    case "native":
    case "missing":
      return nativeRates;
  }
}

const pluginOf = (c: Case) => c === "plugin" || c === "stale";

/** The history of a pair, the latest first: the rates entered for USD → JPY. */
const usdHistory = [
  { on: "Dec 1, 2026", shown: "¥152.30", recorded: "Dec 1, 2026, 9:12 AM" },
  { on: "Nov 1, 2026", shown: "¥149.80", recorded: "Nov 2, 2026, 8:40 PM" },
  { on: "Oct 1, 2026", shown: "¥147.10", recorded: "Oct 1, 2026, 10:05 AM" },
  { on: "Sep 1, 2026", shown: "¥146.55", recorded: "Sep 1, 2026, 7:58 AM" },
];

const oneUnit = (r: Rate) => `1 ${r.from} = ${r.shown}`;

// --- The parts the options share ------------------------------------------------------------------------------------

/** Where a rate comes from, in words: the operator, or the provider linked to its address. */
function SourceWords({ source }: { source: Rate["source"] }) {
  return source === "native" ? <>Entered by the operator</> : <TextLink href={provider.url}>{provider.name}</TextLink>;
}

/**
 * The warnings of the rates, each a summary on its own surface, said once: a pair with no rate; old rates from a
 * plugin. On the first page of Finance, its door to the rates.
 */
function Warnings({ c, door = false }: { c: Case; door?: boolean }) {
  if (c !== "missing" && c !== "stale") return null;
  const missing = c === "missing";
  return (
    <StatusSummary
      icon="caution"
      title={missing ? "No rate for GBP → JPY" : "The rates are older than 3 days"}
      about={
        missing
          ? "The costs hold amounts in GBP, which stay unconverted until a rate is added."
          : `The latest rates from ${provider.name} are of Dec 4, 2026. The totals keep using them while the plugin cannot fetch new ones.`
      }
      action={door ? <LinkButton href="/admin/finance/rates">Exchange rates</LinkButton> : undefined}
    />
  );
}

/** The form of a new rate: its currency, the rate, the date it is in effect from (today by default). */
function NewRate({ pair }: { pair?: string | undefined }) {
  const [date, setDate] = useState("2026-12-09");
  return (
    <Stack
      gap="screen-field-gap"
      as={
        <form
          noValidate
          onSubmit={(e) => {
            e.preventDefault();
          }}
        />
      }
    >
      {pair === undefined && (
        <Stack gap="entry-line">
          <FieldLabel htmlFor="rate-currency">Currency</FieldLabel>
          <Row>
            <Select
              id="rate-currency"
              options={["EUR", "GBP", "USD"].map((code) => ({ value: code, label: code }))}
              defaultValue="GBP"
            />
          </Row>
        </Stack>
      )}
      <Row wrap align="start" gap="screen-tab-gap">
        <TextField
          id="rate-value"
          name="rate"
          label={pair === undefined ? "Rate in JPY" : `1 ${pair} in JPY`}
          inputMode="decimal"
          figures
        />
        <Stack gap="entry-line">
          <FieldLabel htmlFor="rate-date">In effect from</FieldLabel>
          <DateTimeField id="rate-date" date label="In effect from" value={date} onChange={setDate} />
        </Stack>
      </Row>
      <Row>
        <Button type="submit">Add the rate</Button>
      </Row>
    </Stack>
  );
}

/** The rates from a plugin, which no one enters: whose they are. */
function PluginLine() {
  return (
    <FeedNotice start>
      <>
        The rates come from <TextLink href={provider.url}>{provider.name}</TextLink> each day, by the server's plugin.
        They cannot be entered here.
      </>
    </FeedNotice>
  );
}

/** The history of a pair, the latest first: each rate from its date, and when it was recorded. */
function History({ rows, current = true }: { rows: typeof usdHistory; current?: boolean }) {
  return (
    <FinanceTable
      label="History"
      head="In effect from"
      columns={[{ label: "Recorded" }, { label: "Rate", figures: true }]}
    >
      {rows.map((r, i) => (
        <FinanceRow
          key={r.on}
          head={r.on}
          caption={current && i === 0 ? "In use" : undefined}
          cells={[r.recorded, { figures: [r.shown] }]}
        />
      ))}
    </FinanceTable>
  );
}

/** The rates in use, a line each, close together, each opening its pair's history; no glyph of their own. */
function PairRows({ c }: { c: Case }) {
  return (
    <nav aria-label="Rates in use">
      <SectionList>
        {ratesOf(c).map((r) => (
          <SectionLine
            key={r.from}
            href={`/admin/finance/rates/${r.from}-JPY`}
            title={oneUnit(r)}
            caption={`From ${r.on}`}
          />
        ))}
      </SectionList>
    </nav>
  );
}

/** What stands for the rates while they load, fail, or are none. */
function RatesState({ c }: { c: Case }) {
  if (c === "loading") return <Placeholder place="section" state="loading" shape="row" label="Loading the rates…" />;
  if (c === "failed")
    return <Placeholder place="section" state="failed" text="The rates could not be loaded." onRetry={noop} />;
  return <Placeholder place="section" state="empty" icon="exchangeRates" text="No exchange rates yet." />;
}

const hasRates = (c: Case) => ratesOf(c).length > 0;

const toYen: FinanceConverted = {
  about: "About",
  from: "From",
  note: (
    <>
      Converted to JPY at the rates in use, an estimate. <TextLink href="/about/costs/rates">Exchange rates</TextLink>
    </>
  ),
};

/** The first page's totals, short: converted to yen, GBP added as it is where it has no rate. */
function Totals({ c }: { c: Case }) {
  const gbp = c === "missing";
  return (
    <FinanceTable
      label="Totals by month"
      head="Month"
      columns={[
        { label: "Costs", figures: true },
        { label: "Income", figures: true },
        { label: "Balance", figures: true },
      ]}
      converted={toYen}
    >
      <FinanceRow
        head="December 2026"
        caption="So far"
        cells={[
          {
            converted: gbp ? { shown: "¥8,680", unconverted: ["£4.00"] } : { shown: "¥9,445" },
            figures: ["¥3,743", "US$32.40", "£4.00"],
          },
          { figures: ["¥5,739"] },
          {
            converted: gbp ? { shown: "−¥2,941", unconverted: ["−£4.00"] } : { shown: "−¥3,706" },
            figures: ["¥1,996", "−US$32.40", "−£4.00"],
          },
        ]}
      />
      <FinanceRow
        head="November 2026"
        cells={[
          {
            converted: gbp ? { shown: "¥9,140", unconverted: ["£4.00"] } : { shown: "¥9,905" },
            figures: ["¥3,729", "US$36.45", "£4.00"],
          },
          { figures: ["¥5,699"] },
          {
            converted: gbp ? { shown: "−¥3,441", unconverted: ["−£4.00"] } : { shown: "−¥4,206" },
            figures: ["¥1,970", "−US$36.45", "−£4.00"],
          },
        ]}
      />
    </FinanceTable>
  );
}

/** The doors of Finance, the rates' with how many warnings wait there. */
function Doors({ warnings }: { warnings: number }) {
  return (
    <SettingsMenu label="Finance screens">
      <SettingsGroup heading="Finance screens">
        <SettingsItem icon="finance" label="Costs" count={undefined} href="/admin/finance/costs" />
        <SettingsItem icon="funding" label="Income" count={undefined} href="/admin/finance/income" />
        <SettingsItem icon="update" label="Billing imports" count={undefined} href="/admin/finance/imports" />
        <SettingsItem
          icon="exchangeRates"
          label="Exchange rates"
          count={warnings === 0 ? undefined : warnings}
          countLabel="warnings"
          href="/admin/finance/rates"
        />
        <SettingsItem icon="public" label="What to publish" count={undefined} href="/admin/finance/publication" />
      </SettingsGroup>
    </SettingsMenu>
  );
}

const warningCount = (c: Case) => (c === "missing" || c === "stale" ? 1 : 0);

// --- /about/costs/rates ---------------------------------------------------------------------------------------------

/** The head of the page everyone reads: back to the costs, its title, and what the rates do. */
function PageHead() {
  return (
    <Stack gap="entry-line">
      <ScreenTitle back={<BackButton onPress={noop}>Costs and income</BackButton>}>Exchange rates</ScreenTitle>
      <FeedNotice start>The costs and the income are converted to JPY at these rates, an estimate.</FeedNotice>
    </Stack>
  );
}

function PageRows({ c }: { c: Case }) {
  return (
    <RowList label="Exchange rates in use">
      {ratesOf(c).map((r) => (
        <RowItem key={r.from}>
          <Stack gap="hair">
            <span className="text-body tabular-nums">{oneUnit(r)}</span>
            <span className="text-caption text-muted-text">
              From {r.on} · <SourceWords source={r.source} />
            </span>
          </Stack>
        </RowItem>
      ))}
    </RowList>
  );
}

function RatesPage({ c }: { c: Case }) {
  return (
    <ScreenStack>
      <PageHead />
      {hasRates(c) ? <PageRows c={c} /> : <RatesState c={c} />}
    </ScreenStack>
  );
}

// --- /admin/finance ------------------------------------------------------------------------------------------------

/** The screen under Finance, which of the three: the first page, the rates, a pair's history. */
type Place = "first" | "rates" | "pair";

/**
 * The rates' screen: its warnings over the rates in use, then, apart from them, the form of a new rate, or whose they
 * are where a plugin gives them.
 */
function RatesScreen({ c }: { c: Case }) {
  return (
    <ScreenStack>
      <ScreenTitle back={<BackButton onPress={noop}>Costs and income</BackButton>}>Exchange rates</ScreenTitle>
      <Warnings c={c} />
      {hasRates(c) ? <PairRows c={c} /> : <RatesState c={c} />}
      {pluginOf(c) ? <PluginLine /> : c !== "loading" && c !== "failed" && <NewRate />}
    </ScreenStack>
  );
}

function FirstPage({ c }: { c: Case }) {
  return (
    <ScreenStack>
      <ScreenTitle>Costs and income</ScreenTitle>
      <Doors warnings={warningCount(c)} />
      <Warnings c={c} door />
      <Totals c={c} />
    </ScreenStack>
  );
}

function PairPage({ c }: { c: Case }) {
  const plugin = pluginOf(c);
  return (
    <ScreenStack>
      <ScreenTitle back={<BackButton onPress={noop}>Exchange rates</BackButton>}>USD → JPY</ScreenTitle>
      <History rows={plugin ? usdHistory.map((r) => ({ ...r, shown: "¥151.84" })) : usdHistory} />
      {plugin ? <PluginLine /> : <NewRate pair="USD" />}
    </ScreenStack>
  );
}

function AdminScreen({ c, place }: { c: Case; place: Place }) {
  if (place === "first") return <FirstPage c={c} />;
  if (place === "pair") return <PairPage c={c} />;
  return <RatesScreen c={c} />;
}

// --- The app's frame, as the shell draws it, with sample places ----------------------------------------------------

function PlaceItems() {
  const places = [
    { href: "/", icon: "home", label: "Home" },
    { href: "/local", icon: "local", label: "Local" },
    { href: "/notifications", icon: "notifications", label: "Notifications" },
    { href: "/search", icon: "search", label: "Search" },
  ] as const;
  return (
    <NavList>
      {places.map((p) => (
        <NavItem key={p.href} href={p.href} icon={p.icon} label={p.label} current={false} />
      ))}
    </NavList>
  );
}

function AppFrame({ children }: { children: ReactNode }) {
  return (
    <Frame>
      <FrameSide label="Navigation">
        <FrameMark href="/" label={host} light={wordmarkLight} dark={wordmarkDark} />
        <FrameAction icon="compose" label="New post" onPress={noop} />
        <PlaceItems />
      </FrameSide>
      <FrameMain>{children}</FrameMain>
      <FrameAside label="Server activity">
        <FrameSection id="around-announcements" icon="announcements" href="/announcements" heading="Announcements">
          <SectionList>
            <SectionLine href="/announcements/1" title="Scheduled maintenance on Sunday" caption="1d ago" />
          </SectionList>
        </FrameSection>
      </FrameAside>
      <FrameDock label="Navigation" tabs={<PlaceItems />} />
    </Frame>
  );
}

// --- The stories ----------------------------------------------------------------------------------------------------

/** Grays only while the arrangement is settled: the whole page. */
function useGrays() {
  useEffect(() => {
    const root = document.documentElement;
    const before = root.style.filter;
    root.style.filter = "grayscale(1)";
    return () => {
      root.style.filter = before;
    };
  }, []);
}

type Params = { rates?: { at: "page" | Place; c: Case } };

function Drawn({ at, c }: { at: "page" | Place; c: Case }) {
  useGrays();
  return <AppFrame>{at === "page" ? <RatesPage c={c} /> : <AdminScreen c={c} place={at} />}</AppFrame>;
}

const meta = {
  title: "Exchange rates",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  render: (_, { parameters }: StoryContext) => {
    const { at = "page", c = "native" } = (parameters as Params).rates ?? {};
    return <Drawn at={at} c={c} />;
  },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

const at = (where: "page" | Place, c: Case): Story => ({ parameters: { rates: { at: where, c } } });

/** /about/costs/rates: the rates the operator entered, each its date. */
export const Page: Story = at("page", "native");
/** /about/costs/rates: the rates from a plugin, its provider linked. */
export const PagePlugin: Story = at("page", "plugin");
/** /about/costs/rates: the costs hold GBP, which has no rate. */
export const PageMissingPair: Story = at("page", "missing");
/** /about/costs/rates: a base currency, and no rate yet. */
export const PageEmpty: Story = at("page", "none");
export const PageLoading: Story = at("page", "loading");
export const PageFailed: Story = at("page", "failed");

/** /admin/finance, the operator entering the rates. */
export const Admin: Story = at("first", "native");
/** /admin/finance, a currency of the costs with no rate. */
export const AdminMissingPair: Story = at("first", "missing");
/** /admin/finance, the rates from a plugin, the latest older than 3 days. */
export const AdminStale: Story = at("first", "stale");
/** The rates' own screen (the first page where they have none): entered by the operator. */
export const AdminRates: Story = at("rates", "native");
/** The rates' own screen: a currency with no rate. */
export const AdminRatesMissingPair: Story = at("rates", "missing");
/** The rates' own screen: from a plugin, read only. */
export const AdminRatesPlugin: Story = at("rates", "plugin");
/** The rates' own screen: from a plugin, older than 3 days. */
export const AdminRatesStale: Story = at("rates", "stale");
/** The rates' own screen: no rate yet, the form alone. */
export const AdminRatesEmpty: Story = at("rates", "none");
export const AdminRatesLoading: Story = at("rates", "loading");
export const AdminRatesFailed: Story = at("rates", "failed");
/** A pair's history, the latest first, with the form of a new rate of the pair (the rates' screen where none). */
export const AdminPair: Story = at("pair", "native");
