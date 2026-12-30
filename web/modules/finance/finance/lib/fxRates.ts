/**
 * Exchange rates by currency pair: each pair's history, its latest rate and
 * how it moved, and the rate in force on a day (the latest dated on or before
 * it, as documents convert).
 */

import { isIsoDay } from '@erp/kit/days';

export interface RateRow {
  readonly id: string;
  readonly from: string;
  readonly to: string;
  readonly rate: number;
  /** `YYYY-MM-DD`. */
  readonly date: string;
  readonly source: string;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

export function readRates(
  items: readonly Readonly<Record<string, unknown>>[] | undefined,
): RateRow[] {
  return (items ?? [])
    .filter((r) => typeof r['id'] === 'string')
    .map((r) => {
      const n = Number(r['rate']);
      return {
        id: String(r['id']),
        from: text(r['from_currency']).toUpperCase(),
        to: text(r['to_currency']).toUpperCase(),
        rate: Number.isFinite(n) ? n : 0,
        date: text(r['effective_date']).slice(0, 10),
        source: text(r['source']),
      };
    })
    .filter((r) => r.from && r.to && r.rate > 0 && isIsoDay(r.date));
}

const pairKey = (from: string, to: string) => `${from}-${to}`;

export interface RatePair {
  readonly key: string;
  readonly from: string;
  readonly to: string;
  /** Oldest first. */
  readonly history: readonly RateRow[];
  readonly latest: RateRow;
  /** Percent change from the rate before the latest; null with one rate. */
  readonly change: number | null;
}

/** Every pair with its history, the most recently updated first. */
export function ratePairs(rates: readonly RateRow[]): RatePair[] {
  const byPair = new Map<string, RateRow[]>();
  for (const rate of rates) {
    const key = pairKey(rate.from, rate.to);
    byPair.set(key, [...(byPair.get(key) ?? []), rate]);
  }
  return [...byPair.entries()]
    .map(([key, list]) => {
      const history = [...list].sort(
        (a, b) => a.date.localeCompare(b.date) || a.id.localeCompare(b.id),
      );
      const latest = history[history.length - 1] as RateRow;
      const before = history[history.length - 2];
      return {
        key,
        from: latest.from,
        to: latest.to,
        history,
        latest,
        change:
          before && before.rate > 0 ? ((latest.rate - before.rate) / before.rate) * 100 : null,
      };
    })
    .sort((a, b) => b.latest.date.localeCompare(a.latest.date) || a.key.localeCompare(b.key));
}

/**
 * The rate converting `from` into `to` on `day`: the latest dated on or before
 * it, or the inverse of the reverse pair's. Null when neither exists.
 */
export function rateOn(
  rates: readonly RateRow[],
  from: string,
  to: string,
  day: string,
): { readonly rate: number; readonly date: string; readonly inverse: boolean } | null {
  if (from === to) return { rate: 1, date: day, inverse: false };
  const pick = (a: string, b: string) =>
    rates
      .filter((r) => r.from === a && r.to === b && r.date <= day)
      .sort((x, y) => y.date.localeCompare(x.date) || y.id.localeCompare(x.id))[0];
  const direct = pick(from, to);
  if (direct) return { rate: direct.rate, date: direct.date, inverse: false };
  const reverse = pick(to, from);
  return reverse ? { rate: 1 / reverse.rate, date: reverse.date, inverse: true } : null;
}

/** Whole days from a rate's date to `today`. */
export function rateAgeDays(date: string, today: string): number {
  const ms = Date.parse(`${today}T00:00:00Z`) - Date.parse(`${date}T00:00:00Z`);
  return Number.isFinite(ms) ? Math.max(0, Math.round(ms / 86_400_000)) : 0;
}

/** Currencies that appear in the rates, plus the company's, sorted. */
export function currenciesOf(rates: readonly RateRow[], base: string | undefined): string[] {
  const set = new Set<string>();
  for (const r of rates) {
    set.add(r.from);
    set.add(r.to);
  }
  if (base) set.add(base.toUpperCase());
  return [...set].sort();
}

/**
 * A currency's decimal places as typed: a whole number from 0 to 6, or 2 when
 * the field is empty or not a number (0 stays 0, for currencies like JPY).
 */
export function decimalPlacesOf(input: string): number {
  const places = Number(input.trim());
  if (input.trim() === '' || !Number.isFinite(places)) return 2;
  return Math.max(0, Math.min(6, Math.trunc(places)));
}
