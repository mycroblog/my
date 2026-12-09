// SPDX-License-Identifier: AGPL-3.0-only

// The fake's exchange rates (ADR-0067 §24): one base currency, the instance setting `finance_base_currency` that the
// settings' fake keeps, and one record of rates, each from a date, which every endpoint of the fake reads: the
// administrators' rates and each pair's history (finance-admin.ts), and the rates in use, the converted totals, the
// pairs with no rate and the funding meter (finance.ts). A day's amount converts at the rate of its pair in effect that
// day, in either direction (the other's inverse), the first rate of the pair before its first date; a currency with no
// rate to the base currency stays unconverted, never through a third one.

import { day, idAt } from "./common";
import type { Schema } from "./spec";

type ExchangeRate = Schema<"ExchangeRate">;

/** A base currency of the fake's finance, its rates, and where they come from. */
export type FakeExchange = {
  /** The base currency: JPY by default. */
  base?: string;
  /**
   * One unit of each currency in the base currency, by its code, as a decimal string, from a week ago (from today where
   * a plugin gives them): USD at 152.3 by default, none where the administrators' rates are a preset
   * (`financeAdmin.rates`), whose rates these join. A currency left out has no rate, and its amounts stay unconverted.
   */
  rates?: Readonly<Record<string, string>>;
  /** Where the rates come from: entered by the administrators (`native`, by default), or given by a plugin. */
  source?: Schema<"ExchangeRateSource">;
  /** The provider a plugin names: Example FX at https://fx.example by default; `url` left out where it gives none. */
  provider?: { name: string; url?: string };
};

/**
 * The rates the administrators of the fake have recorded, with JPY as the base currency: entered by them (`native`,
 * EUR and USD, USD with its history), a plugin's (`plugin`, of Example FX, EUR, GBP and USD of the last five days),
 * the plugin's whose latest are 5 days old (`stale`), entered with no rate of USD, which the costs hold (`missing`),
 * or none yet (`none`).
 */
export type FakeRatesPreset = "native" | "plugin" | "stale" | "missing" | "none";

/** The fake's exchange rates, which every endpoint of its finance reads. */
export type FakeExchangeRates = {
  /** The base currency the fake starts with, which the settings' fake holds; undefined for none. */
  readonly initialBase: string | undefined;
  /** The base currency now, as the settings hold it; undefined while it is empty. */
  readonly base: () => string | undefined;
  /** Reads the base currency from the settings from now on (before they are made, it is the initial one). */
  readonly follow: (setting: () => string) => void;
  /** Where the rates come from, which the server's configuration chooses. */
  readonly source: Schema<"ExchangeRateSource">;
  /** Every rate recorded, in the order recorded. */
  readonly recorded: () => readonly ExchangeRate[];
  /** Of each pair, the rate in effect today: of the latest date not after today, the last recorded of one date. */
  readonly inEffect: () => ExchangeRate[];
  /** One unit of `currency` in `base` on the date `on`; undefined where no rate of the two is recorded. */
  readonly rateOn: (currency: string, base: string, on: string) => number | undefined;
  /** Whether a rate of `currency` and `base` is recorded, in either direction. */
  readonly rated: (currency: string, base: string) => boolean;
  /** Records `rate`. */
  readonly add: (rate: ExchangeRate) => void;
};

/** The base currency of the fake's presets. */
const presetBase = "JPY";

/** The fake's exchange rates of `exchange` (the finance's option) and `preset` (the administrators'), from `started`. */
export function fakeExchangeRates(
  exchange: FakeExchange | undefined,
  preset: FakeRatesPreset | undefined,
  started: number,
): FakeExchangeRates {
  const iso = (ms: number) => new Date(ms).toISOString();
  const startedDay = Math.floor(started / day);
  const today = iso(started).slice(0, 10);
  const daysAgo = (n: number) => iso(startedDay * day - n * day).slice(0, 10);
  const initialBase = exchange === undefined && preset === undefined ? undefined : (exchange?.base ?? presetBase);
  const plugin = preset === "plugin" || preset === "stale" || exchange?.source === "plugin";
  const provider = exchange?.provider ?? { name: "Example FX", url: "https://fx.example" };
  const providerFields = plugin
    ? { provider_name: provider.name, ...(provider.url === undefined ? {} : { provider_url: provider.url }) }
    : {};

  /** The preset's rates: one unit of `from` is worth `rate` of the preset's base from `days` ago. */
  const presetRates: readonly { from: string; to: string; rate: string; days: number }[] = (
    preset === "native"
      ? [
          { from: "USD", rate: "146.55", days: 99 },
          { from: "USD", rate: "147.1", days: 69 },
          { from: "USD", rate: "149.8", days: 38 },
          { from: "EUR", rate: "163.1", days: 24 },
          { from: "USD", rate: "152.3", days: 8 },
        ]
      : preset === "missing"
        ? [{ from: "EUR", rate: "163.1", days: 24 }]
        : preset === "plugin" || preset === "stale"
          ? [4, 3, 2, 1, 0].flatMap((n) => {
              const days = n + (preset === "stale" ? 5 : 0);
              return [
                { from: "EUR", rate: (162.95 - n * 0.4).toFixed(2), days },
                { from: "GBP", rate: (191.42 - n * 0.3).toFixed(2), days },
                { from: "USD", rate: (151.84 - n * 0.25).toFixed(2), days },
              ];
            })
          : []
  ).map((r) => ({ ...r, to: presetBase }));
  // The finance's own rates, of its base currency: USD by default where no preset gives the rates.
  const given = exchange?.rates ?? (exchange !== undefined && preset === undefined ? { USD: "152.3" } : {});
  const exchangeRates = Object.entries(given)
    .toSorted(([a], [b]) => a.localeCompare(b))
    .map(([from, rate]) => ({ from, to: initialBase ?? presetBase, rate, days: plugin ? 0 : 7 }));

  const rates: ExchangeRate[] = [...presetRates, ...exchangeRates].map(({ from, to, rate, days }, i) => ({
    id: idAt(startedDay * day - days * day + 9 * 3_600_000, 79_500 + i),
    from,
    to,
    rate,
    effective_on: daysAgo(days),
    source: plugin ? "plugin" : "native",
    ...providerFields,
    recorded_at: iso(startedDay * day - days * day + 9 * 3_600_000),
  }));

  let setting: (() => string) | undefined;
  const base = () => {
    const now = setting === undefined ? (initialBase ?? "") : setting();
    return now === "" ? undefined : now;
  };

  /** The rates of `currency` and `base`, in either direction. */
  const ofPair = (currency: string, b: string) =>
    rates.filter((r) => (r.from === currency && r.to === b) || (r.from === b && r.to === currency));

  /** Of `list`, the one in effect on `on`: of the latest date not after it, the last recorded of one date. */
  const latestOn = (list: readonly ExchangeRate[], on: string) =>
    list.reduce<ExchangeRate | undefined>(
      (was, r) => (r.effective_on <= on && (was === undefined || r.effective_on >= was.effective_on) ? r : was),
      undefined,
    );

  return {
    initialBase,
    base,
    follow: (read) => {
      setting = read;
    },
    source: plugin ? "plugin" : "native",
    recorded: () => rates,
    inEffect: () => {
      const current = new Map<string, ExchangeRate>();
      for (const r of rates) {
        const key = `${r.from}:${r.to}`;
        const was = current.get(key);
        if (r.effective_on <= today && (was === undefined || r.effective_on >= was.effective_on)) current.set(key, r);
      }
      return [...current.values()].toSorted((a, b) => a.from.localeCompare(b.from) || a.to.localeCompare(b.to));
    },
    rateOn: (currency, b, on) => {
      const list = ofPair(currency, b);
      // Before the pair's first date, its first rate.
      const first = list.reduce<ExchangeRate | undefined>(
        (was, r) => (was === undefined || r.effective_on < was.effective_on ? r : was),
        undefined,
      );
      const r = latestOn(list, on) ?? first;
      if (r === undefined) return undefined;
      return r.from === currency ? Number(r.rate) : 1 / Number(r.rate);
    },
    rated: (currency, b) => ofPair(currency, b).length > 0,
    add: (rate) => {
      rates.push(rate);
    },
  };
}
