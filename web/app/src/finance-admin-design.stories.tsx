// SPDX-License-Identifier: AGPL-3.0-only

// The administration of finance redesigned from what its administrators do there (#4016, #4017; ADR-0067 §25): check a
// month at its close (its costs and income, a failed or late import, a missing exchange rate, a month not final),
// check the income and how the public page shows it, and reconcile with statements and bills by the period paid; less
// often add or change a cost item. Not built yet: three arrangements, in greys, for the decider's pick
// (`finance-admin`), each on the screens of the issues: the first page, one month at its close (November 2026 as paid),
// the income of that month, the cost items, the billing imports, the exchange rates, and what is published. Today is
// 2026-12-09: December is under way, November waits to be closed, AWS's November is still an estimate, its import
// failed yesterday, and the dollar has no rate to the base currency (yen). `Calm` is the first page with nothing to
// attend to. The numbers are the fake server's (e2e/src/fake/finance.ts); the words, en or ja by the toolbar's locale,
// are placeholders of the copy role's. The page around is the app's frame drawn from the design system's parts.
//
// - month: the month is the page. The first page is this month's detail, what needs attention over it, the period's
//   tools beside it, the months under it; every other screen is reached from a line of the detail (a provider, the
//   income, an estimate) or from the doors at its foot, and keeps the period it was opened from.
// - close: the first page is the close of the month that waits for it, a list of checks in the order they are done,
//   each its state and the screen that settles it, under this month at a glance and over the months with their
//   state; a month's detail is a screen of its own, opened from its row.
// - tabs: every screen of finance is a tab of one bar, a tab's badge counting what waits there; the overview sums up
//   this month and the months by bars; the month's tab lists the month's payments item by item, dated, as a statement
//   does, beside the period's tools.
//
// Each arrangement keeps the period's detail as one part (`PeriodDetail`): its bar of the previous, chosen and next
// period, then the costs, the income and the balance, then how the numbers are counted, so that the public month's
// detail (ADR-0067 §25) and this one can share it, the administrators' tools and figures (gross, fees, the basis, the
// week and the year) added around it.

import {
  BackButton,
  dateFormat,
  Button,
  FigureTiles,
  FinanceRow,
  FinanceTable,
  Fold,
  Frame,
  FrameAction,
  FrameAside,
  FrameDock,
  FrameMain,
  FrameMark,
  FrameSection,
  FrameSide,
  GroupHeading,
  Icon,
  IconButton,
  LinkButton,
  NavItem,
  NavList,
  OpenRow,
  Row,
  ResultGroup,
  ScreenStack,
  ScreenTitle,
  SectionLine,
  SectionList,
  SegmentChoice,
  Select,
  Stack,
  TabRow,
  TextLink,
  useLocale,
  type FinanceCell,
  type IconName,
} from "@my/design-system";
import { Options } from "@my/devtools/options";
import type { Meta, StoryContext, StoryObj } from "@storybook/react-vite";
import { useEffect, useState, type ReactNode } from "react";
import wordmarkDark from "../../brand/Wordmark-DarkBg.svg";
import wordmarkLight from "../../brand/Wordmark-Primary-Color.svg";

const host = "my.example";

// --- Words ----------------------------------------------------------------------------------------------------------

const words = {
  en: {
    home: "Home",
    notifications: "Notifications",
    search: "Search",
    finance: "Finance",
    navigation: "Navigation",
    around: "Server activity",
    newPost: "New post",
    announcements: "Announcements",
    announcement: "Scheduled maintenance on Sunday",
    announcementAge: "1d ago",
    attention: "Needs attention",
    calm: "Nothing needs attention.",
    importFailed: "AWS import failed",
    importFailedHint: "Dec 8, 03:00 · The credentials may not read the billing data",
    rateMissing: "No rate for USD → JPY",
    rateMissingHint: "Dollar amounts stay unconverted. Add a rate",
    notFinal: "November is not final",
    notFinalHint: "AWS's November is an estimate until AWS closes it, about Dec 15",
    previous: "Previous",
    next: "Next",
    period: "Period",
    week: "Week",
    month: "Month",
    year: "Year",
    counting: "Counting",
    spread: "Spread",
    asPaid: "As paid",
    spreadAbout: "A payment that covers more than a month counts a share on each day it covers.",
    cashAbout: "Each payment counts on the day it was paid, as a statement shows it.",
    soFar: "So far",
    costs: "Costs",
    income: "Income",
    balance: "Balance",
    amount: "Amount",
    summary: "Summary",
    provider: "Provider",
    category: "Category",
    source: "Source",
    gross: "Gross",
    fees: "Fees",
    net: "Net",
    estimate: "Estimate",
    costsBy: "Costs by provider",
    incomeBy: "Income by source",
    subscriptions: "Subscriptions",
    tips: "Tips",
    total: "Total",
    rules:
      "Periods are calendar dates with no time zone; a week starts on Monday. AWS bills by its months in UTC. Amounts in each currency are never mixed.",
    howCounted: "How these numbers are counted",
    months: "Months",
    yearTotal: "Year",
    earlier: "Earlier years",
    manage: "Records",
    costItems: "Cost items",
    costItemsHint: "5 items · 1 ends in April",
    movements: "Money movements",
    movementsHint: "Payments, tips, refunds and fees, as the provider booked them",
    imports: "Billing imports",
    importsHint: "AWS · last import failed",
    rates: "Exchange rates",
    ratesHint: "Base currency JPY · 1 missing",
    publication: "What is published",
    publicationHint: "Costs and income as totals · meter with amounts",
    openItems: "Cost items of this period",
    openMovements: "Money movements of this period",
    back: "Finance",
    // close
    thisMonth: "December so far",
    openMonth: "Open December",
    closeOf: "Close November",
    closeAbout: "Check in this order; each check opens where it is settled.",
    checkImports: "Imports are final",
    checkRates: "Every currency has a rate",
    checkCosts: "Costs match the bills",
    checkCostsHint: "4 payments as paid · ¥3,300 + $36.45",
    checkIncome: "Income matches the statement",
    checkIncomeHint: "14 movements · net ¥6,146 · 1 refund",
    checkPublic: "The public page shows it right",
    checkPublicHint: "Costs and income as totals, the meter with amounts",
    done: "Done",
    toDo: "To check",
    waiting: "Waiting",
    failed: "Failed",
    stepOf: (n: number, of: number) => `Check ${String(n)} of ${String(of)}`,
    nextCheck: "Next check",
    final: "Final",
    open: "Under way",
    notFinalShort: "Not final",
    backClose: "Close November",
    // tabs
    overview: "Overview",
    monthTab: "Month",
    trend: "Last 6 months",
    paidOn: "Paid on",
    share: "Share of",
    item: "Item",
    imported: "Imported",
    billingMonth: "Billing month",
    // income screen
    date: "Date",
    what: "What",
    payment: "Payment",
    tip: "Tip",
    refund: "Refund",
    fee: "Fee",
    monthly: "Monthly plan",
    yearly: "Yearly plan",
    more: "8 more",
    all: "All",
    refunds: "Refunds",
    kind: "Kind",
    // items
    newCost: "New cost",
    everyMonth: "Every month",
    every3Months: "Every 3 months",
    everyYear: "Every year",
    nextOn: (d: string) => `Next ${d}`,
    endsOn: (d: string) => `Ends ${d}`,
    importedItems: "Imported from providers",
    importedHint: "Usage charges, by billing month",
    // imports
    importNow: "Import now",
    lastSuccess: "Last success",
    lastTry: "Last attempt",
    requests: "Requests",
    requestsValue: "1 of 4 today · 12 of 120 this month",
    failedWhy: "The credentials may not read the billing data. Give the role ce:GetCostAndUsage, then import again.",
    billingMonths: "Billing months",
    // rates
    base: "Base currency",
    inUse: "In use",
    addRate: "Add a rate",
    missingRate: "No rate yet",
    since: (d: string) => `Since ${d}`,
    enteredBy: "Entered by Hana",
    // publication
    shown: "On the public page",
    costsShown: "Costs",
    costsShownValue: "Totals by month",
    incomeShown: "Income",
    incomeShownValue: "Totals by month",
    meterShown: "Funding meter",
    meterShownValue: "Share and amounts",
    changeIn: "Change in the server's settings",
    preview: "How November reads there",
    publicPage: "Open the public page",
    // stories
    state: "State",
  },
  ja: {
    home: "ホーム",
    notifications: "通知",
    search: "検索",
    finance: "会計",
    navigation: "ナビゲーション",
    around: "サーバーの動き",
    newPost: "新しい投稿",
    announcements: "お知らせ",
    announcement: "日曜日に定期メンテナンスを行います",
    announcementAge: "1日前",
    attention: "確認が必要",
    calm: "確認が必要なものはありません。",
    importFailed: "AWS の取り込みに失敗",
    importFailedHint: "12月8日 3:00 · 認証情報で請求データを読めません",
    rateMissing: "USD → JPY のレートがありません",
    rateMissingHint: "ドルの額は換算されません。レートを追加",
    notFinal: "11月が確定していません",
    notFinalHint: "AWS の11月は、AWS が締めるまで見込みです（12月15日ごろ）",
    previous: "前へ",
    next: "次へ",
    period: "期間",
    week: "週",
    month: "月",
    year: "年",
    counting: "数え方",
    spread: "按分",
    asPaid: "支払日",
    spreadAbout: "1か月より長い期間の支払いは、覆う日ごとに日割りで数えます。",
    cashAbout: "各支払いを支払った日に数えます。明細と同じです。",
    soFar: "途中",
    costs: "費用",
    income: "収入",
    balance: "収支",
    amount: "金額",
    summary: "合計",
    provider: "事業者",
    category: "区分",
    source: "経路",
    gross: "総額",
    fees: "手数料",
    net: "純額",
    estimate: "見込み",
    costsBy: "事業者ごとの費用",
    incomeBy: "経路ごとの収入",
    subscriptions: "支援プラン",
    tips: "チップ",
    total: "合計",
    rules:
      "期間はタイムゾーンのない暦の日付で、週は月曜に始まります。AWS は UTC の月で請求します。通貨の違う額は混ぜません。",
    howCounted: "この数字の数え方",
    months: "月ごと",
    yearTotal: "年",
    earlier: "前の年",
    manage: "記録",
    costItems: "費用の項目",
    costItemsHint: "5 項目 · 1 つが4月に終了",
    movements: "お金の動き",
    movementsHint: "支払い・チップ・返金・手数料を、事業者の記録どおりに",
    imports: "請求の取り込み",
    importsHint: "AWS · 最後の取り込みに失敗",
    rates: "為替レート",
    ratesHint: "基軸通貨 JPY · 1 つ不足",
    publication: "公開の範囲",
    publicationHint: "費用と収入を合計で公開 · メーターは金額つき",
    openItems: "この期間の費用の項目",
    openMovements: "この期間のお金の動き",
    back: "会計",
    thisMonth: "12月（途中）",
    openMonth: "12月を開く",
    closeOf: "11月を締める",
    closeAbout: "上から順に確かめます。各項目から、直す画面を開けます。",
    checkImports: "取り込みが確定している",
    checkRates: "どの通貨にもレートがある",
    checkCosts: "費用が請求書と合う",
    checkCostsHint: "支払日で 4 件 · ¥3,300 + $36.45",
    checkIncome: "収入が明細と合う",
    checkIncomeHint: "14 件 · 純額 ¥6,146 · 返金 1 件",
    checkPublic: "公開のページの出方が正しい",
    checkPublicHint: "費用と収入を合計で、メーターは金額つき",
    done: "済み",
    toDo: "未確認",
    waiting: "待ち",
    failed: "失敗",
    stepOf: (n: number, of: number) => `確認 ${String(n)} / ${String(of)}`,
    nextCheck: "次の確認",
    final: "確定",
    open: "進行中",
    notFinalShort: "未確定",
    backClose: "11月を締める",
    overview: "概要",
    monthTab: "月",
    trend: "直近 6 か月",
    paidOn: "支払日",
    share: "按分元",
    item: "項目",
    imported: "取り込み",
    billingMonth: "請求月",
    date: "日付",
    what: "内容",
    payment: "支払い",
    tip: "チップ",
    refund: "返金",
    fee: "手数料",
    monthly: "月額プラン",
    yearly: "年額プラン",
    more: "ほか 8 件",
    all: "すべて",
    refunds: "返金",
    kind: "種類",
    newCost: "費用を追加",
    everyMonth: "毎月",
    every3Months: "3か月ごと",
    everyYear: "毎年",
    nextOn: (d: string) => `次回 ${d}`,
    endsOn: (d: string) => `${d} に終了`,
    importedItems: "事業者からの取り込み",
    importedHint: "利用料金を請求月ごとに",
    importNow: "今すぐ取り込む",
    lastSuccess: "最後の成功",
    lastTry: "最後の試行",
    requests: "要求数",
    requestsValue: "今日 1 / 4 · 今月 12 / 120",
    failedWhy:
      "認証情報で請求データを読めません。ロールに ce:GetCostAndUsage を与えてから、もう一度取り込んでください。",
    billingMonths: "請求月",
    base: "基軸通貨",
    inUse: "使用中",
    addRate: "レートを追加",
    missingRate: "レートなし",
    since: (d: string) => `${d} から`,
    enteredBy: "Hana が入力",
    shown: "公開のページに出るもの",
    costsShown: "費用",
    costsShownValue: "月ごとの合計",
    incomeShown: "収入",
    incomeShownValue: "月ごとの合計",
    meterShown: "資金のメーター",
    meterShownValue: "割合と金額",
    changeIn: "サーバーの設定で変える",
    preview: "11月の出方",
    publicPage: "公開のページを開く",
    state: "状態",
  },
};

type Words = (typeof words)["en"];

function useWords(): { w: Words; locale: string } {
  const { locale } = useLocale();
  return { w: new Intl.Locale(locale).language === "ja" ? words.ja : words.en, locale };
}

// --- The fake's finance ---------------------------------------------------------------------------------------------

type Granularity = "week" | "month" | "year";
type Basis = "spread" | "cash";
/** Amounts in the two currencies of the fake's costs: yen, and dollars with cents. */
type Pair = { jpy: number; usd: number };
type Income = { gross: number; fees: number; net: number };
type Closing = "open" | "closing" | "final";

/** A period of the totals: its key (2026-11, 2026-W48, 2026), its dates, its costs and income by basis. */
type Period = {
  key: string;
  granularity: Granularity;
  starts: string;
  ends: string;
  soFar: boolean;
  estimated: boolean;
  closing: Closing;
  costs: Record<Basis, Pair>;
  income: Record<Basis, Income>;
};

const p = (
  granularity: Granularity,
  key: string,
  starts: string,
  ends: string,
  spread: [number, number],
  cash: [number, number],
  inSpread: [number, number],
  inCash: [number, number],
  closing: Closing = "final",
): Period => ({
  key,
  granularity,
  starts,
  ends,
  soFar: closing === "open",
  estimated: closing !== "final",
  closing,
  costs: { spread: { jpy: spread[0], usd: spread[1] }, cash: { jpy: cash[0], usd: cash[1] } },
  income: {
    spread: { gross: inSpread[0], fees: inSpread[1], net: inSpread[0] - inSpread[1] },
    cash: { gross: inCash[0], fees: inCash[1], net: inCash[0] - inCash[1] },
  },
});

/** The periods of each length, the latest first. */
const periods: Record<Granularity, Period[]> = {
  month: [
    p("month", "2026-12", "2026-12-01", "2026-12-31", [3729, 24.1], [3300, 24.1], [2300, 82], [2800, 101], "open"),
    p(
      "month",
      "2026-11",
      "2026-11-01",
      "2026-11-30",
      [3729, 36.45],
      [3300, 36.45],
      [5912, 213],
      [6400, 254],
      "closing",
    ),
    p("month", "2026-10", "2026-10-01", "2026-10-31", [3744, 35.1], [4200, 35.1], [5952, 213], [5952, 213]),
    p("month", "2026-09", "2026-09-01", "2026-09-30", [3729, 33.75], [3300, 33.75], [5912, 213], [5912, 213]),
    p("month", "2026-08", "2026-08-01", "2026-08-31", [3743, 32.4], [3300, 32.4], [5430, 191], [5430, 191]),
    p("month", "2026-07", "2026-07-01", "2026-07-31", [3744, 36.45], [4200, 36.45], [5952, 213], [5952, 213]),
  ],
  week: [
    p("week", "2026-W50", "2026-12-07", "2026-12-13", [870, 5.62], [0, 0], [540, 19], [500, 18], "open"),
    p("week", "2026-W49", "2026-11-30", "2026-12-06", [870, 23.51], [0, 20], [1380, 50], [1500, 54], "closing"),
    p("week", "2026-W48", "2026-11-23", "2026-11-29", [870, 3.84], [0, 0], [1340, 48], [1000, 36], "closing"),
    p("week", "2026-W47", "2026-11-16", "2026-11-22", [870, 3.84], [3300, 0], [1380, 50], [2400, 87], "closing"),
  ],
  year: [
    p(
      "year",
      "2026",
      "2026-01-01",
      "2026-12-31",
      [44790, 410.55],
      [44890, 410.55],
      [66520, 2600],
      [66900, 2617],
      "open",
    ),
    p("year", "2025", "2025-01-01", "2025-12-31", [40912, 371.2], [41120, 371.2], [53400, 2070], [53400, 2070]),
  ],
};

const november = periods.month[1] as Period;

/** The providers of November's costs, spread: the base the other periods' lines are scaled from. */
const lines = [
  { provider: "AWS", category: "servers", jpy: 0, usd: 16.45, imported: true },
  { provider: "Backblaze", category: "storage", jpy: 293, usd: 0, imported: false },
  { provider: "Cloudflare", category: "storage", jpy: 0, usd: 5, imported: false },
  { provider: "Gandi", category: "domain", jpy: 136, usd: 0, imported: false },
  { provider: "Postmark", category: "email", jpy: 0, usd: 15, imported: false },
  { provider: "Sakura Cloud", category: "servers", jpy: 3300, usd: 0, imported: false },
] as const;

const categories = {
  en: { servers: "Servers", storage: "Storage", domain: "Domain", email: "Email" },
  ja: { servers: "サーバー", storage: "ストレージ", domain: "ドメイン", email: "メール" },
} as const;

/** The lines of a period's costs: November's, scaled to its totals; as paid, the yen on the VPS and the backups. */
function linesOf(period: Period, basis: Basis) {
  const t = period.costs[basis];
  const usd = (n: number) => Math.round((n * t.usd * 100) / november.costs.spread.usd) / 100;
  if (basis === "cash") {
    const backups = Math.max(0, t.jpy - 3300);
    return lines
      .map((l) => ({
        ...l,
        usd: usd(l.usd),
        jpy: l.provider === "Sakura Cloud" ? Math.min(3300, t.jpy) : l.provider === "Backblaze" ? backups : 0,
      }))
      .filter((l) => l.jpy > 0 || l.usd > 0);
  }
  const scale = t.jpy / november.costs.spread.jpy;
  return lines.map((l) => ({ ...l, usd: usd(l.usd), jpy: Math.round(l.jpy * scale) }));
}

/** The income of a period by source: the subscriptions and the tips. */
function sourcesOf(income: Income) {
  const sub = (n: number) => Math.round(n * 0.913);
  const subs = { gross: sub(income.gross), fees: sub(income.fees), net: 0 };
  subs.net = subs.gross - subs.fees;
  const tips = { gross: income.gross - subs.gross, fees: income.fees - subs.fees, net: 0 };
  tips.net = tips.gross - tips.fees;
  return { subs, tips };
}

/** The cost items, as the list has them. */
const items = [
  {
    key: "vps",
    name: "VPS",
    provider: "Sakura Cloud",
    category: "servers",
    every: "month",
    jpy: 3300,
    next: "2026-12-15",
  },
  {
    key: "bucket",
    name: "Media bucket",
    provider: "Cloudflare",
    category: "storage",
    every: "month",
    usd: 5,
    next: "2027-01-01",
  },
  {
    key: "mail",
    name: "Mail delivery",
    provider: "Postmark",
    category: "email",
    every: "month",
    usd: 15,
    next: "2027-01-01",
  },
  {
    key: "backups",
    name: "Backups",
    provider: "Backblaze",
    category: "storage",
    every: "3months",
    jpy: 900,
    next: "2027-01-05",
  },
  {
    key: "domain",
    name: "Domain demo.test",
    provider: "Gandi",
    category: "domain",
    every: "year",
    jpy: 1650,
    next: "2027-04-10",
    ends: "2027-04-09",
  },
] as const;

/** November's payments item by item, as paid (a date) and spread (the payment a share comes from). */
const payments = {
  cash: [
    { item: "Media bucket", provider: "Cloudflare", on: "2026-11-01", usd: 5 },
    { item: "Mail delivery", provider: "Postmark", on: "2026-11-01", usd: 15 },
    { item: "VPS", provider: "Sakura Cloud", on: "2026-11-15", jpy: 3300 },
    { item: "AWS", provider: "AWS", month: "2026-11", usd: 16.45, estimated: true },
  ],
  spread: [
    { item: "Media bucket", provider: "Cloudflare", on: "2026-11-01", usd: 5 },
    { item: "Mail delivery", provider: "Postmark", on: "2026-11-01", usd: 15 },
    { item: "VPS", provider: "Sakura Cloud", on: "2026-11-15", jpy: 3300 },
    { item: "Backups", provider: "Backblaze", from: "2026-10-05", jpy: 293 },
    { item: "Domain demo.test", provider: "Gandi", from: "2026-04-10", jpy: 136 },
    { item: "AWS", provider: "AWS", month: "2026-11", usd: 16.45, estimated: true },
  ],
} as const;

/** November's money movements, the latest first: when, what, who, gross and fee. */
const movements = [
  { on: "2026-11-28", kind: "payment", plan: "monthly", who: "@mika", gross: 500, fee: 18 },
  { on: "2026-11-24", kind: "refund", plan: "monthly", who: "@aki", gross: -500, fee: 0 },
  { on: "2026-11-20", kind: "payment", plan: "yearly", who: "@sora", gross: 5000, fee: 180 },
  { on: "2026-11-12", kind: "tip", plan: undefined, who: "@nao", gross: 300, fee: 11 },
  { on: "2026-11-08", kind: "payment", plan: "monthly", who: "@ren", gross: 500, fee: 18 },
  { on: "2026-11-03", kind: "payment", plan: "monthly", who: "@aki", gross: 500, fee: 18 },
] as const;

/** AWS's billing months, the latest first. */
const billingMonths = [
  { month: "2026-12", kind: "estimate", usd: 4.1 },
  { month: "2026-11", kind: "estimate", usd: 16.45 },
  { month: "2026-10", kind: "final", usd: 15.1 },
  { month: "2026-09", kind: "correction", usd: 13.75 },
  { month: "2026-08", kind: "final", usd: 12.4 },
] as const;

/** The scenario of a story: today's needs, or none. */
type Scenario = "attention" | "calm";

// --- Formats --------------------------------------------------------------------------------------------------------

function useFormats() {
  const { w, locale } = useWords();
  const yenF = new Intl.NumberFormat(locale, { style: "currency", currency: "JPY", currencyDisplay: "narrowSymbol" });
  const usdF = new Intl.NumberFormat(locale, { style: "currency", currency: "USD", currencyDisplay: "narrowSymbol" });
  const at = (date: string) => new Date(`${date}T00:00:00Z`);
  // Dates of the calendar, no moments: read in UTC, where they are written.
  const monthF = dateFormat(locale, "UTC", { year: "numeric", month: "long" });
  const dayF = dateFormat(locale, "UTC", { month: "short", day: "numeric" });
  const fullF = dateFormat(locale, "UTC", { dateStyle: "medium" });
  const cat = categories[new Intl.Locale(locale).language === "ja" ? "ja" : "en"];
  const yen = (n: number) => yenF.format(n);
  const usd = (n: number) => usdF.format(n);
  /** The figures of a pair, a line a currency, a zero left out. */
  const pair = (x: Pair, estimated = false): FinanceCell => ({
    figures: [
      ...(x.jpy === 0 && x.usd !== 0 ? [] : [yen(x.jpy)]),
      ...(x.usd === 0 ? [] : [{ shown: usd(x.usd), estimated }]),
    ],
  });
  /** A pair in one line: "¥3,729 + $36.45". */
  const inline = (x: Pair) =>
    [...(x.jpy === 0 ? [] : [yen(x.jpy)]), ...(x.usd === 0 ? [] : [usd(x.usd)])].join(" + ") || yen(0);
  const periodName = (period: Period) => {
    if (period.granularity === "year") return period.key;
    if (period.granularity === "month") return monthF.format(at(period.starts));
    return dayF.formatRange(at(period.starts), at(period.ends));
  };
  return {
    w,
    locale,
    yen,
    usd,
    pair,
    inline,
    periodName,
    month: (key: string) => monthF.format(at(`${key}-01`)),
    day: (date: string) => dayF.format(at(date)),
    full: (date: string) => fullF.format(at(date)),
    category: (c: keyof typeof cat) => cat[c],
  };
}

const noop = () => undefined;
const paths = {
  root: "/admin/finance",
  costs: "/admin/finance/costs",
  income: "/admin/finance/income",
  imports: "/admin/finance/imports",
  rates: "/admin/finance/rates",
  publication: "/admin/finance/publication",
  month: (key: string) => `/admin/finance/${key}`,
};

// --- The period's detail, which each arrangement shares -------------------------------------------------------------

/** What a screen shows of the periods: which length, which basis, which period, and the ways to change them. */
type View = {
  granularity: Granularity;
  basis: Basis;
  index: number;
  setGranularity: (g: Granularity) => void;
  setBasis: (b: Basis) => void;
  setIndex: (i: number) => void;
};

function useView(start: { granularity?: Granularity; basis?: Basis; key?: string } = {}): View {
  const [granularity, setG] = useState<Granularity>(start.granularity ?? "month");
  const [basis, setBasis] = useState<Basis>(start.basis ?? "spread");
  const [index, setIndex] = useState(() =>
    Math.max(
      0,
      periods[start.granularity ?? "month"].findIndex((x) => x.key === start.key),
    ),
  );
  return {
    granularity,
    basis,
    index,
    setGranularity: (g) => {
      setG(g);
      setIndex(0);
    },
    setBasis,
    setIndex,
  };
}

const periodOf = (view: View): Period => periods[view.granularity][view.index] ?? november;

/** The bar of a period: the previous one, the period chosen among them all, the next one. */
function PeriodBar({ view }: { view: View }) {
  const f = useFormats();
  const list = periods[view.granularity];
  const period = periodOf(view);
  return (
    <Row align="center" gap="screen-row-gap">
      <IconButton
        icon="previous"
        label={f.w.previous}
        isDisabled={view.index >= list.length - 1}
        onPress={() => {
          view.setIndex(view.index + 1);
        }}
      />
      <Stack grow>
        <Select
          label={f.w.period}
          value={period.key}
          options={list.map((x) => ({ value: x.key, label: `${f.periodName(x)}${x.soFar ? ` · ${f.w.soFar}` : ""}` }))}
          onChange={(key) => {
            view.setIndex(
              Math.max(
                0,
                list.findIndex((x) => x.key === key),
              ),
            );
          }}
        />
      </Stack>
      <IconButton
        icon="onward"
        label={f.w.next}
        isDisabled={view.index === 0}
        onPress={() => {
          view.setIndex(view.index - 1);
        }}
      />
    </Row>
  );
}

/** The administrators' tools: the period's length and how a payment counts. */
function Tools({ view, compact = false }: { view: View; compact?: boolean }) {
  const { w } = useWords();
  return (
    <Stack gap="screen-row-gap">
      <SegmentChoice
        label={w.period}
        shown={!compact}
        fit
        value={view.granularity}
        options={[
          { value: "week", label: w.week },
          { value: "month", label: w.month },
          { value: "year", label: w.year },
        ]}
        onChange={view.setGranularity}
      />
      <SegmentChoice
        label={w.counting}
        shown={!compact}
        fit
        value={view.basis}
        options={[
          { value: "spread", label: w.spread },
          { value: "cash", label: w.asPaid },
        ]}
        onChange={view.setBasis}
      />
    </Stack>
  );
}

/** The sum of a period: its costs, its income (net) and its balance, a line each. */
function Summary({ period, basis }: { period: Period; basis: Basis }) {
  const f = useFormats();
  const c = period.costs[basis];
  const i = period.income[basis];
  return (
    <FinanceTable
      label={f.w.summary}
      head={f.periodName(period)}
      columns={[{ label: f.w.amount, figures: true }]}
      {...(period.estimated ? { estimated: f.w.estimate } : {})}
      total={<FinanceRow head={f.w.balance} cells={[f.pair({ jpy: i.net - c.jpy, usd: -c.usd })]} />}
    >
      <FinanceRow head={f.w.costs} cells={[f.pair(c, period.estimated)]} />
      <FinanceRow head={f.w.income} cells={[{ figures: [f.yen(i.net)] }]} />
    </FinanceTable>
  );
}

/** A period's costs by provider and category. */
function CostLines({ period, basis }: { period: Period; basis: Basis }) {
  const f = useFormats();
  const l = linesOf(period, basis);
  return (
    <FinanceTable
      label={f.w.costsBy}
      head={f.w.provider}
      columns={[{ label: f.w.category }, { label: f.w.amount, figures: true }]}
      {...(period.estimated ? { estimated: f.w.estimate } : {})}
      total={<FinanceRow head={f.w.total} cells={["", f.pair(period.costs[basis], period.estimated)]} />}
    >
      {l.map((x) => (
        <FinanceRow
          key={x.provider}
          head={x.provider}
          cells={[f.category(x.category), f.pair({ jpy: x.jpy, usd: x.usd }, x.imported && period.estimated)]}
        />
      ))}
    </FinanceTable>
  );
}

/** A period's income by source: gross, fees and net. */
function IncomeLines({ period, basis }: { period: Period; basis: Basis }) {
  const f = useFormats();
  const i = period.income[basis];
  const { subs, tips } = sourcesOf(i);
  const row = (head: string, x: Income) => (
    <FinanceRow
      head={head}
      cells={[{ figures: [f.yen(x.gross)] }, { figures: [f.yen(-x.fees)] }, { figures: [f.yen(x.net)] }]}
    />
  );
  return (
    <FinanceTable
      label={f.w.incomeBy}
      head={f.w.source}
      columns={[
        { label: f.w.gross, figures: true },
        { label: f.w.fees, figures: true },
        { label: f.w.net, figures: true },
      ]}
      total={row(f.w.total, i)}
    >
      {row(f.w.subscriptions, subs)}
      {row(f.w.tips, tips)}
    </FinanceTable>
  );
}

/** A group of a screen under its muted heading, in the rhythm of the screen's groups. */
function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <ResultGroup title={title}>
      <Stack gap="entry-line">{children}</Stack>
    </ResultGroup>
  );
}

/** Rows that open what they name, close together: a list's rows, not groups of their own. */
function Rows({ label, children }: { label: string; children: ReactNode }) {
  return (
    <Stack as="ul" plain gap="placeholder-door-gap" aria-label={label}>
      {children}
    </Stack>
  );
}

/** How the numbers are counted, under the detail. */
function Counting({ basis }: { basis: Basis }) {
  const { w } = useWords();
  return (
    <Group title={w.howCounted}>
      <Box text="caption" tone="muted">
        {`${basis === "spread" ? w.spreadAbout : w.cashAbout} ${w.rules}`}
      </Box>
    </Group>
  );
}

/** A plain block of text, at a step and tone of the type. */
function Box({ text, tone, children }: { text?: "caption"; tone?: "muted"; children: ReactNode }) {
  return (
    <Stack as="p" {...(text === undefined ? {} : { text })} {...(tone === undefined ? {} : { tone })}>
      {children}
    </Stack>
  );
}

/**
 * The period's detail: its bar, what goes with it (the administrators' tools), its costs, its income, the balance,
 * and how it is counted; `after` each part, what leads on from it.
 */
function PeriodDetail({
  view,
  tools,
  afterCosts,
  afterIncome,
  register = false,
}: {
  view: View;
  tools: ReactNode;
  afterCosts?: ReactNode;
  afterIncome?: ReactNode;
  register?: boolean;
}) {
  const { w } = useWords();
  const period = periodOf(view);
  return (
    <Stack gap="screen-air">
      <PeriodBar view={view} />
      {tools}
      <Summary period={period} basis={view.basis} />
      <Group title={w.costs}>
        {register && view.granularity === "month" && period.key === november.key ? (
          <CostRegister basis={view.basis} />
        ) : (
          <CostLines period={period} basis={view.basis} />
        )}
        {afterCosts}
      </Group>
      <Group title={w.income}>
        <IncomeLines period={period} basis={view.basis} />
        {afterIncome}
      </Group>
      <Counting basis={view.basis} />
    </Stack>
  );
}

/** November's costs item by item: as paid, each on its date; spread, each share with the payment it comes from. */
function CostRegister({ basis }: { basis: Basis }) {
  const f = useFormats();
  const rows = payments[basis];
  return (
    <FinanceTable
      label={f.w.costs}
      head={f.w.item}
      columns={[{ label: basis === "cash" ? f.w.paidOn : f.w.share }, { label: f.w.amount, figures: true }]}
      estimated={f.w.estimate}
      total={<FinanceRow head={f.w.total} cells={["", f.pair(november.costs[basis], true)]} />}
    >
      {rows.map((x) => (
        <FinanceRow
          key={x.item}
          head={x.item}
          caption={x.provider === x.item ? f.w.imported : x.provider}
          cells={[
            "month" in x ? `${f.w.billingMonth} ${f.month(x.month)}` : "from" in x ? f.day(x.from) : f.day(x.on),
            f.pair(
              { jpy: "jpy" in x ? x.jpy : 0, usd: "usd" in x ? x.usd : 0 },
              "estimated" in x ? x.estimated : false,
            ),
          ]}
        />
      ))}
    </FinanceTable>
  );
}

// --- What needs attention -------------------------------------------------------------------------------------------

type Need = { key: string; icon: IconName; title: string; hint: string; href: string };

function needsOf(w: Words, scenario: Scenario): Need[] {
  if (scenario === "calm") return [];
  return [
    { key: "import", icon: "error", title: w.importFailed, hint: w.importFailedHint, href: paths.imports },
    { key: "rate", icon: "caution", title: w.rateMissing, hint: w.rateMissingHint, href: paths.rates },
    { key: "final", icon: "estimate", title: w.notFinal, hint: w.notFinalHint, href: paths.imports },
  ];
}

/** The doors to the records, each with a line on what is there now. */
function Doors({ w, scenario, raised = false }: { w: Words; scenario: Scenario; raised?: boolean }) {
  const doors = [
    { key: "costs", icon: "costs", title: w.costItems, hint: w.costItemsHint, href: paths.costs },
    { key: "income", icon: "funding", title: w.movements, hint: w.movementsHint, href: paths.income },
    {
      key: "imports",
      icon: "update",
      title: w.imports,
      hint: scenario === "calm" ? "AWS" : w.importsHint,
      href: paths.imports,
    },
    { key: "rates", icon: "exchangeRates", title: w.rates, hint: w.ratesHint, href: paths.rates },
    { key: "public", icon: "public", title: w.publication, hint: w.publicationHint, href: paths.publication },
  ] as const;
  return (
    <Rows label={w.manage}>
      {doors.map((d) => (
        <li key={d.key}>
          <OpenRow href={d.href} icon={d.icon} title={d.title} hint={d.hint} raised={raised} />
        </li>
      ))}
    </Rows>
  );
}

/** The months with their figures, under year headings with the year's totals; each opens its month. */
function MonthRows({ basis, state = false }: { basis: Basis; state?: boolean }) {
  const f = useFormats();
  const year = periods.year[0] as Period;
  const last = periods.year[1] as Period;
  const stateOf = (x: Period) =>
    x.closing === "final" ? f.w.final : x.closing === "open" ? f.w.open : f.w.notFinalShort;
  return (
    <Stack gap="screen-air">
      <Stack gap="entry-line">
        <Row wrap justify="between" gap="screen-row-gap">
          <GroupHeading>{year.key}</GroupHeading>
          <Box
            text="caption"
            tone="muted"
          >{`${f.w.costs} ${f.inline(year.costs[basis])} · ${f.w.income} ${f.yen(year.income[basis].net)}`}</Box>
        </Row>
        <Rows label={year.key}>
          {periods.month.map((x) => (
            <li key={x.key}>
              <OpenRow
                href={paths.month(x.key)}
                title={state ? `${f.periodName(x)} · ${stateOf(x)}` : f.periodName(x)}
                hint={`${f.w.costs} ${f.inline(x.costs[basis])} · ${f.w.income} ${f.yen(x.income[basis].net)}`}
              />
            </li>
          ))}
        </Rows>
      </Stack>
      <Group title={f.w.earlier}>
        <Rows label={f.w.earlier}>
          <li>
            <OpenRow
              href={paths.month(last.key)}
              title={last.key}
              hint={`${f.w.costs} ${f.inline(last.costs[basis])} · ${f.w.income} ${f.yen(last.income[basis].net)}`}
            />
          </li>
        </Rows>
      </Group>
    </Stack>
  );
}

// --- The records' screens, whose bodies the arrangements share -------------------------------------------------------

/** November's money movements: when, what and who, gross, fee and net. */
function MovementsBody() {
  const f = useFormats();
  const kind = (k: (typeof movements)[number]["kind"]) =>
    k === "payment" ? f.w.payment : k === "refund" ? f.w.refund : f.w.tip;
  const [filter, setFilter] = useState<"all" | "refund">("all");
  const shown = movements.filter((m) => filter === "all" || m.kind === filter);
  return (
    <Stack gap="screen-air">
      <SegmentChoice
        label={f.w.kind}
        fit
        value={filter}
        options={[
          { value: "all", label: f.w.all },
          { value: "refund", label: f.w.refunds },
        ]}
        onChange={setFilter}
      />
      <FinanceTable
        label={f.w.movements}
        head={f.w.date}
        shortHeads
        columns={[{ label: f.w.what }, { label: f.w.fees, figures: true }, { label: f.w.net, figures: true }]}
      >
        {shown.map((m) => (
          <FinanceRow
            key={`${m.on}${m.who}`}
            head={f.day(m.on)}
            cells={[
              {
                words:
                  m.plan === undefined
                    ? kind(m.kind)
                    : `${kind(m.kind)} · ${m.plan === "monthly" ? f.w.monthly : f.w.yearly}`,
                note: `${m.who} · ${f.w.gross} ${f.yen(m.gross)}`,
              },
              { figures: [f.yen(-m.fee)] },
              { figures: [f.yen(m.gross - m.fee)] },
            ]}
          />
        ))}
      </FinanceTable>
      <Fold>
        <TextLink href={paths.income}>{f.w.more}</TextLink>
      </Fold>
    </Stack>
  );
}

/** The cost items: each its provider, how often, its price, its next payment; then what is imported. */
function ItemsBody({ provider }: { provider?: string }) {
  const f = useFormats();
  const every = { month: f.w.everyMonth, "3months": f.w.every3Months, year: f.w.everyYear } as const;
  return (
    <Stack gap="screen-air">
      <Row>
        <LinkButton href="/admin/finance/costs/new" kind="secondary">
          {f.w.newCost}
        </LinkButton>
      </Row>
      <Rows label={f.w.costItems}>
        {items
          .filter((x) => provider === undefined || x.provider === provider)
          .map((x) => (
            <li key={x.key}>
              <OpenRow
                href={`${paths.costs}/${x.key}`}
                title={`${x.name} · ${"jpy" in x ? f.yen(x.jpy) : f.usd(x.usd)}`}
                hint={[
                  `${x.provider} · ${f.category(x.category)}`,
                  every[x.every],
                  "ends" in x ? f.w.endsOn(f.full(x.ends)) : f.w.nextOn(f.full(x.next)),
                ].join(" · ")}
              />
            </li>
          ))}
      </Rows>
      <Group title={f.w.importedItems}>
        <Rows label={f.w.importedItems}>
          <li>
            <OpenRow href={paths.imports} icon="update" title="AWS" hint={f.w.importedHint} />
          </li>
        </Rows>
      </Group>
    </Stack>
  );
}

/** AWS's imports: why the last failed, its facts, Import now, its billing months. */
function ImportsBody({ scenario }: { scenario: Scenario }) {
  const f = useFormats();
  const failed = scenario === "attention";
  const kind = { estimate: f.w.estimate, final: f.w.final, correction: "Correction" } as const;
  return (
    <Stack gap="screen-air">
      <Stack gap="entry-line">
        <Row align="center" gap="screen-row-gap">
          <Stack grow>
            <Box>AWS · Cost Explorer · UTC</Box>
          </Stack>
          <Button kind="secondary" onPress={noop}>
            {f.w.importNow}
          </Button>
        </Row>
        {failed && (
          <Row align="start" gap="entry-caption">
            <Icon name="error" place="caption" />
            <Box text="caption">{f.w.failedWhy}</Box>
          </Row>
        )}
      </Stack>
      <FinanceTable label="AWS" head="" columns={[{ label: "" }]} contained>
        <FinanceRow
          head={f.w.lastTry}
          cells={[failed ? `${f.full("2026-12-08")} 03:00 · ${f.w.failed}` : `${f.full("2026-12-09")} 03:00`]}
        />
        <FinanceRow head={f.w.lastSuccess} cells={[`${f.full(failed ? "2026-12-07" : "2026-12-09")} 03:00`]} />
        <FinanceRow head={f.w.requests} cells={[f.w.requestsValue]} />
      </FinanceTable>
      <Group title={f.w.billingMonths}>
        <FinanceTable
          label={f.w.billingMonths}
          head={f.w.month}
          columns={[{ label: f.w.state }, { label: f.w.amount, figures: true }]}
        >
          {billingMonths.map((m) => (
            <FinanceRow key={m.month} head={f.month(m.month)} cells={[kind[m.kind], { figures: [f.usd(m.usd)] }]} />
          ))}
        </FinanceTable>
      </Group>
    </Stack>
  );
}

/** The rates in use against the base currency, the missing one first with its way to add it. */
function RatesBody({ scenario }: { scenario: Scenario }) {
  const f = useFormats();
  return (
    <Stack gap="screen-air">
      <Row align="center" gap="screen-row-gap">
        <Stack grow>
          <Box>{`${f.w.base}: JPY`}</Box>
        </Stack>
        <Button kind={scenario === "attention" ? "primary" : "secondary"} onPress={noop}>
          {f.w.addRate}
        </Button>
      </Row>
      <Rows label={f.w.rates}>
        <li>
          <OpenRow
            href={`${paths.rates}/USD-JPY`}
            figures
            title={scenario === "attention" ? `USD → JPY · ${f.w.missingRate}` : `USD → JPY · ${f.yen(151.84)}`}
            hint={
              scenario === "attention" ? f.w.rateMissingHint : `${f.w.since(f.full("2026-12-01"))} · ${f.w.enteredBy}`
            }
          />
        </li>
        <li>
          <OpenRow
            href={`${paths.rates}/EUR-JPY`}
            figures
            title={`EUR → JPY · ${f.yen(162.95)}`}
            hint={`${f.w.since(f.full("2026-12-04"))} · ${f.w.enteredBy}`}
          />
        </li>
      </Rows>
    </Stack>
  );
}

/** What the public page shows, where it is changed, and how the month reads there. */
function PublicationBody() {
  const f = useFormats();
  return (
    <Stack gap="screen-air">
      <Group title={f.w.shown}>
        <FinanceTable label={f.w.shown} head="" columns={[{ label: "" }]} contained>
          <FinanceRow head={f.w.costsShown} cells={[f.w.costsShownValue]} />
          <FinanceRow head={f.w.incomeShown} cells={[f.w.incomeShownValue]} />
          <FinanceRow head={f.w.meterShown} cells={[f.w.meterShownValue]} />
        </FinanceTable>
        <Fold>
          <TextLink href="/admin/settings/finance">{f.w.changeIn}</TextLink>
        </Fold>
      </Group>
      <Group title={f.w.preview}>
        <Stack surface="raised" radius="entry" pad="embed" gap="entry-line">
          <Summary period={november} basis="spread" />
        </Stack>
        <Fold>
          <TextLink href="/about/costs">{f.w.publicPage}</TextLink>
        </Fold>
      </Group>
    </Stack>
  );
}

/** The screens of the stories. */
type Screen = "landing" | "month" | "income" | "items" | "imports" | "rates" | "publication";

// --- month: the month is the page -----------------------------------------------------------------------------------

function MonthOption({ screen, scenario }: { screen: Screen; scenario: Scenario }) {
  const { w } = useWords();
  const f = useFormats();
  const opened = screen === "month";
  const view = useView(opened ? { key: "2026-11", basis: "cash" } : {});
  const back = (label: string) => <BackButton onPress={noop}>{label}</BackButton>;
  // A record opened from the detail keeps the period it came from in its head.
  const under = (title: string, body: ReactNode) => (
    <ScreenStack>
      <ScreenTitle back={back(`${w.back} · ${f.month("2026-11")}`)}>{title}</ScreenTitle>
      {body}
    </ScreenStack>
  );
  if (screen === "income") return under(`${w.movements} · ${f.month("2026-11")}`, <MovementsBody />);
  if (screen === "items") return under(w.costItems, <ItemsBody />);
  if (screen === "imports") return under(w.imports, <ImportsBody scenario={scenario} />);
  if (screen === "rates") return under(w.rates, <RatesBody scenario={scenario} />);
  if (screen === "publication") return under(w.publication, <PublicationBody />);
  const needs = needsOf(w, scenario);
  return (
    <ScreenStack>
      <ScreenTitle>{w.finance}</ScreenTitle>
      {needs.length > 0 && (
        <Group title={w.attention}>
          <Rows label={w.attention}>
            {needs.map((n) => (
              <li key={n.key}>
                <OpenRow href={n.href} icon={n.icon} title={n.title} hint={n.hint} raised />
              </li>
            ))}
          </Rows>
        </Group>
      )}
      <PeriodDetail
        view={view}
        tools={<Tools view={view} />}
        afterCosts={
          <Fold>
            <TextLink href={paths.costs}>{w.openItems}</TextLink>
          </Fold>
        }
        afterIncome={
          <Fold>
            <TextLink href={paths.income}>{w.openMovements}</TextLink>
          </Fold>
        }
      />
      <Group title={w.months}>
        <MonthRows basis={view.basis} />
      </Group>
      <Group title={w.manage}>
        <Doors w={w} scenario={scenario} />
      </Group>
    </ScreenStack>
  );
}

// --- close: the close of the month, as checks -----------------------------------------------------------------------

type Check = { key: string; title: string; hint: string; state: "done" | "todo" | "waiting" | "failed"; href: string };

function checksOf(w: Words, scenario: Scenario): Check[] {
  const calm = scenario === "calm";
  return [
    {
      key: "imports",
      title: w.checkImports,
      hint: calm ? `AWS · ${w.final}` : `${w.importFailedHint} · ${w.notFinalHint}`,
      state: calm ? "done" : "failed",
      href: paths.imports,
    },
    {
      key: "rates",
      title: w.checkRates,
      hint: calm ? "USD · EUR" : w.rateMissingHint,
      state: calm ? "done" : "failed",
      href: paths.rates,
    },
    {
      key: "costs",
      title: w.checkCosts,
      hint: w.checkCostsHint,
      state: calm ? "done" : "todo",
      href: paths.month("2026-11"),
    },
    { key: "income", title: w.checkIncome, hint: w.checkIncomeHint, state: calm ? "done" : "todo", href: paths.income },
    {
      key: "public",
      title: w.checkPublic,
      hint: w.checkPublicHint,
      state: calm ? "done" : "todo",
      href: paths.publication,
    },
  ];
}

const checkGlyph: Record<Check["state"], IconName> = {
  done: "stateResolved",
  todo: "statePending",
  waiting: "time",
  failed: "error",
};

function CloseOption({ screen, scenario }: { screen: Screen; scenario: Scenario }) {
  const { w } = useWords();
  const f = useFormats();
  const opened = screen === "month";
  const view = useView(opened ? { key: "2026-11", basis: "cash" } : {});
  const checks = checksOf(w, scenario);
  const stateWord = { done: w.done, todo: w.toDo, waiting: w.waiting, failed: w.failed } as const;
  // A record opened from a check says which check it settles and leads to the next.
  const step = (key: string, title: string, body: ReactNode) => {
    const at = checks.findIndex((c) => c.key === key);
    const check = checks[at];
    const next = checks[at + 1];
    return (
      <ScreenStack>
        <ScreenTitle back={<BackButton onPress={noop}>{w.backClose}</BackButton>}>{title}</ScreenTitle>
        {check !== undefined && (
          <Row align="center" gap="entry-caption">
            <Icon name={checkGlyph[check.state]} place="caption" />
            <Box
              text="caption"
              tone="muted"
            >{`${w.stepOf(at + 1, checks.length)} · ${check.title} · ${stateWord[check.state]}`}</Box>
          </Row>
        )}
        {body}
        {next !== undefined && (
          <Group title={w.nextCheck}>
            <OpenRow href={next.href} icon={checkGlyph[next.state]} title={next.title} hint={next.hint} raised />
          </Group>
        )}
      </ScreenStack>
    );
  };
  if (screen === "income") return step("income", `${w.movements} · ${f.month("2026-11")}`, <MovementsBody />);
  if (screen === "imports") return step("imports", w.imports, <ImportsBody scenario={scenario} />);
  if (screen === "rates") return step("rates", w.rates, <RatesBody scenario={scenario} />);
  if (screen === "publication") return step("public", w.publication, <PublicationBody />);
  if (screen === "items")
    return (
      <ScreenStack>
        <ScreenTitle back={<BackButton onPress={noop}>{w.back}</BackButton>}>{w.costItems}</ScreenTitle>
        <ItemsBody />
      </ScreenStack>
    );
  if (opened)
    return step(
      "costs",
      f.month("2026-11"),
      <PeriodDetail
        view={view}
        tools={<Tools view={view} />}
        afterCosts={
          <Fold>
            <TextLink href={paths.costs}>{w.openItems}</TextLink>
          </Fold>
        }
        afterIncome={
          <Fold>
            <TextLink href={paths.income}>{w.openMovements}</TextLink>
          </Fold>
        }
      />,
    );
  const december = periods.month[0] as Period;
  return (
    <ScreenStack>
      <ScreenTitle>{w.finance}</ScreenTitle>
      <Group title={w.thisMonth}>
        <Summary period={december} basis="spread" />
        <Row>
          <LinkButton href={paths.month("2026-12")} kind="secondary">
            {w.openMonth}
          </LinkButton>
        </Row>
      </Group>
      <Group title={w.closeOf}>
        <Box text="caption" tone="muted">
          {w.closeAbout}
        </Box>
        <Stack as="ol" plain gap="entry-room">
          {checks.map((c) => (
            <li key={c.key}>
              <OpenRow
                href={c.href}
                icon={checkGlyph[c.state]}
                title={`${c.title} · ${stateWord[c.state]}`}
                hint={c.hint}
                raised={c.state !== "done"}
              />
            </li>
          ))}
        </Stack>
      </Group>
      <Group title={w.months}>
        <MonthRows basis="spread" state />
      </Group>
      <Group title={w.manage}>
        <Doors w={w} scenario={scenario} />
      </Group>
    </ScreenStack>
  );
}

// --- tabs: one bar of tabs over every screen of finance --------------------------------------------------------------

type Tab = "overview" | "month" | "items" | "income" | "imports" | "rates" | "publication";

const tabOf: Record<Screen, Tab> = {
  landing: "overview",
  month: "month",
  items: "items",
  income: "income",
  imports: "imports",
  rates: "rates",
  publication: "publication",
};

function TabsOption({ screen, scenario }: { screen: Screen; scenario: Scenario }) {
  const { w } = useWords();
  const f = useFormats();
  const [tab, setTab] = useState<Tab>(tabOf[screen]);
  const view = useView(screen === "month" ? { key: "2026-11", basis: "cash" } : {});
  const incomeView = useView({ key: "2026-11" });
  const busy = scenario === "attention";
  const december = periods.month[0] as Period;
  const needs = needsOf(w, scenario);
  const largest = Math.max(...periods.month.map((x) => Math.max(x.costs.spread.jpy, x.income.spread.net)));
  const body: Record<Tab, ReactNode> = {
    overview: (
      <Stack gap="screen-air">
        <FigureTiles
          label={w.thisMonth}
          items={[
            {
              figure: f.inline(december.costs.spread),
              label: `${w.costs} · ${w.thisMonth}`,
              href: paths.month("2026-12"),
            },
            { figure: f.yen(december.income.spread.net), label: `${w.income} · ${w.thisMonth}`, href: paths.income },
          ]}
        />
        {needs.length > 0 && (
          <Group title={w.attention}>
            <Rows label={w.attention}>
              {needs.map((n) => (
                <li key={n.key}>
                  <OpenRow href={n.href} icon={n.icon} title={n.title} hint={n.hint} />
                </li>
              ))}
            </Rows>
          </Group>
        )}
        <Group title={w.trend}>
          <FinanceTable
            label={w.trend}
            head={w.month}
            columns={[
              { label: w.costs, figures: true },
              { label: w.income, figures: true },
            ]}
            estimated={w.estimate}
            about={w.spreadAbout}
          >
            {periods.month.map((x) => (
              <FinanceRow
                key={x.key}
                head={f.periodName(x)}
                {...(x.soFar ? { caption: w.soFar } : {})}
                cells={[
                  {
                    ...(f.pair(x.costs.spread, x.estimated) as { figures: string[] }),
                    share: x.costs.spread.jpy / largest,
                  },
                  { figures: [f.yen(x.income.spread.net)], share: x.income.spread.net / largest },
                ]}
              />
            ))}
          </FinanceTable>
        </Group>
      </Stack>
    ),
    month: <PeriodDetail view={view} tools={<Tools view={view} compact />} register />,
    items: <ItemsBody />,
    income: (
      <Stack gap="screen-air">
        <PeriodBar view={incomeView} />
        <MovementsBody />
      </Stack>
    ),
    imports: <ImportsBody scenario={scenario} />,
    rates: <RatesBody scenario={scenario} />,
    publication: <PublicationBody />,
  };
  return (
    <ScreenStack>
      <ScreenTitle>{w.finance}</ScreenTitle>
      <TabRow
        label={w.finance}
        current={tab}
        onChange={setTab}
        tabs={[
          { id: "overview", name: w.overview },
          { id: "month", name: w.monthTab },
          { id: "items", name: w.costItems },
          { id: "income", name: w.movements },
          { id: "imports", name: w.imports, count: busy ? 2 : 0, countLabel: w.attention },
          { id: "rates", name: w.rates, count: busy ? 1 : 0, countLabel: w.attention },
          { id: "publication", name: w.publication },
        ]}
      >
        {body[tab]}
      </TabRow>
    </ScreenStack>
  );
}

// --- The app's frame, as the shell draws it, with sample places ------------------------------------------------------

function PlaceItems({ w }: { w: Words }) {
  const places = [
    { href: "/", icon: "home", label: w.home },
    { href: "/notifications", icon: "notifications", label: w.notifications },
    { href: "/search", icon: "search", label: w.search },
    { href: "/admin/finance", icon: "finance", label: w.finance },
  ] as const;
  return (
    <NavList>
      {places.map((x) => (
        <NavItem key={x.href} href={x.href} icon={x.icon} label={x.label} current={x.href === "/admin/finance"} />
      ))}
    </NavList>
  );
}

function AppFrame({ w, children }: { w: Words; children: ReactNode }) {
  return (
    <Frame>
      <FrameSide label={w.navigation}>
        <FrameMark href="/" label={host} light={wordmarkLight} dark={wordmarkDark} />
        <FrameAction icon="compose" label={w.newPost} onPress={noop} />
        <PlaceItems w={w} />
      </FrameSide>
      <FrameMain>{children}</FrameMain>
      <FrameAside label={w.around}>
        <FrameSection id="around-announcements" icon="announcements" href="/announcements" heading={w.announcements}>
          <SectionList>
            <SectionLine href="/announcements/1" title={w.announcement} caption={w.announcementAge} />
          </SectionList>
        </FrameSection>
      </FrameAside>
      <FrameDock label={w.navigation} tabs={<PlaceItems w={w} />} />
    </Frame>
  );
}

// --- The story ------------------------------------------------------------------------------------------------------

/** Greys only while the arrangement is settled: the whole page. */
function useGreys() {
  useEffect(() => {
    const root = document.documentElement;
    const before = root.style.filter;
    root.style.filter = "grayscale(1)";
    return () => {
      root.style.filter = before;
    };
  }, []);
}

function FinanceAdmin({ screen, scenario }: { screen: Screen; scenario: Scenario }) {
  useGreys();
  const { w } = useWords();
  return (
    <AppFrame w={w}>
      <Options
        id="finance-admin"
        variants={{
          month: <MonthOption screen={screen} scenario={scenario} />,
          close: <CloseOption screen={screen} scenario={scenario} />,
          tabs: <TabsOption screen={screen} scenario={scenario} />,
        }}
      />
    </AppFrame>
  );
}

type Shown = { screen?: Screen; scenario?: Scenario };
const shownOf = (parameters: StoryContext["parameters"]): Required<Shown> => {
  const s = (parameters as { financeAdmin?: Shown }).financeAdmin ?? {};
  return { screen: s.screen ?? "landing", scenario: s.scenario ?? "attention" };
};

const meta = {
  title: "Finance administration design",
  tags: ["themes"],
  parameters: { screen: true, layout: "fullscreen" },
  render: (_, { parameters }) => {
    const s = shownOf(parameters);
    return <FinanceAdmin screen={s.screen} scenario={s.scenario} />;
  },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** /admin/finance on Dec 9: AWS's import failed, the dollar has no rate, November is not final. */
export const Landing: Story = { parameters: { financeAdmin: { screen: "landing" } } };
/** /admin/finance with nothing to attend to. */
export const Calm: Story = { parameters: { financeAdmin: { screen: "landing", scenario: "calm" } } };
/** November, the month at its close, as paid, to reconcile with the bills. */
export const Month: Story = { parameters: { financeAdmin: { screen: "month" } } };
/** November's money movements, to reconcile with the provider's statement. */
export const Income: Story = { parameters: { financeAdmin: { screen: "income" } } };
/** The cost items. */
export const Items: Story = { parameters: { financeAdmin: { screen: "items" } } };
/** The billing imports, AWS's last one failed. */
export const Imports: Story = { parameters: { financeAdmin: { screen: "imports" } } };
/** The exchange rates, the dollar's missing. */
export const Rates: Story = { parameters: { financeAdmin: { screen: "rates" } } };
/** What is published, and how November reads on the public page. */
export const Publication: Story = { parameters: { financeAdmin: { screen: "publication" } } };
