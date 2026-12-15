import { currencyDecimals } from './checkout';
import { fromMinor, toMinor } from './cart';

/**
 * Notes and coins a drawer is counted in at close. The count is saved on the
 * session as `denomination_breakdown`; the closing balance is its sum. A
 * currency not listed counts in a generic ladder.
 */

const SETS: Readonly<Record<string, readonly number[]>> = {
  USD: [100, 50, 20, 10, 5, 2, 1, 0.25, 0.1, 0.05, 0.01],
  EUR: [500, 200, 100, 50, 20, 10, 5, 2, 1, 0.5, 0.2, 0.1, 0.05, 0.02, 0.01],
  GBP: [50, 20, 10, 5, 2, 1, 0.5, 0.2, 0.1, 0.05, 0.02, 0.01],
  EGP: [200, 100, 50, 20, 10, 5, 1, 0.5, 0.25],
  SAR: [500, 200, 100, 50, 20, 10, 5, 2, 1, 0.5, 0.25, 0.1, 0.05],
  AED: [1000, 500, 200, 100, 50, 20, 10, 5, 1, 0.5, 0.25],
  KWD: [20, 10, 5, 1, 0.5, 0.25, 0.1, 0.05, 0.02, 0.01, 0.005],
  JPY: [10000, 5000, 2000, 1000, 500, 100, 50, 10, 5, 1],
  INR: [500, 200, 100, 50, 20, 10, 5, 2, 1],
  CAD: [100, 50, 20, 10, 5, 2, 1, 0.25, 0.1, 0.05],
  AUD: [100, 50, 20, 10, 5, 2, 1, 0.5, 0.2, 0.1, 0.05],
};

export function denominationsFor(currency: string | undefined): readonly number[] {
  const code = (currency ?? '').trim().toUpperCase();
  const set = SETS[code];
  if (set) return set;
  const decimals = currencyDecimals(code);
  const whole = [200, 100, 50, 20, 10, 5, 2, 1];
  return decimals === 0
    ? [10000, 5000, 1000, 500, 100, 50, 10, 5, 1]
    : [...whole, 0.5, 0.25, 0.1, 0.05, 0.01].filter((d) => d >= 10 ** -decimals);
}

/** The key a denomination is saved under ("20", "0.25"). */
export function denominationKey(value: number): string {
  return String(value);
}

export type DenominationCount = Readonly<Record<string, number>>;

/** The counted drawer: the sum of every denomination × its count, in the currency's units. */
export function countedTotal(count: DenominationCount, currency: string | undefined): number {
  const decimals = currencyDecimals(currency);
  let minor = 0;
  for (const [key, n] of Object.entries(count)) {
    const value = Number(key);
    if (!Number.isFinite(value) || !Number.isFinite(n) || n <= 0) continue;
    minor += toMinor(value, decimals) * Math.floor(n);
  }
  return fromMinor(minor, decimals);
}

/** The `denomination_breakdown` a close saves: only the denominations counted. */
export function breakdownOf(
  count: DenominationCount,
  currency: string | undefined,
): Record<string, unknown> {
  const counts: Record<string, number> = {};
  for (const value of denominationsFor(currency)) {
    const key = denominationKey(value);
    const n = Math.floor(count[key] ?? 0);
    if (n > 0) counts[key] = n;
  }
  return {
    currency: (currency ?? '').toUpperCase(),
    counts,
    total: countedTotal(counts, currency),
  };
}
