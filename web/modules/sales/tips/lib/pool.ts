import { isIsoDay } from '@erp/kit/days';
import { currencyMinorUnits } from '@erp/kit/format';
import type { ErpRecord } from '@erp/kit/entity';

/**
 * Tips owed and a tip pool. Checkout books each tip to the cashier who took
 * it, and `payoutTips` pays an employee the unpaid tips booked to them. A
 * pool (sharing a period's tips by hours worked or by points) is worked out
 * here so a manager can see who would get what; it books nothing.
 */

/**
 * The calendar day `now` falls on in the company's zone, the day checkout
 * writes as a tip's `tip_date`. A company with no zone, or one the browser
 * does not know, gets the UTC day, as checkout then dates its tips.
 */
export function companyDay(timeZone: string | undefined, now: Date = new Date()): string {
  const utcDay = now.toISOString().slice(0, 10);
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone: timeZone || 'UTC',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).formatToParts(now);
    const part = (type: Intl.DateTimeFormatPartTypes) =>
      parts.find((p) => p.type === type)?.value ?? '';
    const day = `${part('year')}-${part('month')}-${part('day')}`;
    return isIsoDay(day) ? day : utcDay;
  } catch {
    return utcDay;
  }
}

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

/** The mark a locale (the viewer's, when none is named) writes decimals with. */
export function decimalMark(locale?: string): string {
  const parts = new Intl.NumberFormat(locale).formatToParts(1.5);
  return parts.find((part) => part.type === 'decimal')?.value ?? '.';
}

/**
 * A typed number, read the way the viewer's locale writes one. Where decimals
 * take a comma, "7,5" is 7.5 and "1.000,5" is 1000.5; elsewhere a comma groups
 * thousands, so "1,000" is 1000. A dot with no comma is always the decimal
 * point. NaN when it is not a number.
 */
export function typedNumber(text: string, decimal: string = decimalMark()): number {
  const typed = text.replace(/\s/g, '');
  if (typed === '') return Number.NaN;
  if (decimal !== ',') return Number(typed.replace(/,/g, ''));
  return Number(typed.includes(',') ? typed.replace(/\./g, '').replace(',', '.') : typed);
}

const toMinor = (value: number, decimals: number) => Math.round(value * 10 ** decimals);
const fromMinor = (minor: number, decimals: number) =>
  Number((minor / 10 ** decimals).toFixed(decimals));

export interface Owed {
  readonly employeeId: string;
  readonly count: number;
  readonly total: number;
  /** The oldest unpaid tip (YYYY-MM-DD), or '' when undated. */
  readonly oldest: string;
}

function normalizeCurrency(value: unknown): string {
  return String(value ?? '')
    .trim()
    .toUpperCase();
}

/**
 * Unpaid, unvoided tips on or before `upTo`, summed per employee, largest first.
 * When `currency` is supplied, entries explicitly recorded in a different currency
 * are excluded so mixed currencies are never summed together.
 */
export function owedByEmployee(
  entries: readonly ErpRecord[],
  upTo: string,
  decimals: number,
  currency?: string,
): readonly Owed[] {
  const target = normalizeCurrency(currency);
  const map = new Map<string, { count: number; minor: number; oldest: string }>();
  for (const entry of entries) {
    if (String(entry['status'] ?? '') !== 'unpaid' || entry['voided'] === true) continue;
    const entryCurrency = normalizeCurrency(entry['currency']);
    if (target && entryCurrency && entryCurrency !== target) continue;
    const day = String(entry['tip_date'] ?? '').slice(0, 10);
    if (upTo && day && day > upTo) continue;
    const id = String(entry['employee_id'] ?? '');
    if (!id) continue;
    const row = map.get(id) ?? { count: 0, minor: 0, oldest: '' };
    map.set(id, {
      count: row.count + 1,
      minor: row.minor + toMinor(num(entry['amount']), decimals),
      oldest: day && (!row.oldest || day < row.oldest) ? day : row.oldest,
    });
  }
  return [...map.entries()]
    .map(([employeeId, v]) => ({
      employeeId,
      count: v.count,
      total: fromMinor(v.minor, decimals),
      oldest: v.oldest,
    }))
    .sort((a, b) => b.total - a.total || a.employeeId.localeCompare(b.employeeId));
}

/** Counts unpaid, unvoided tips on or before `upTo` whose explicit currency differs from `currency`. */
export function countExcludedCurrencies(
  entries: readonly ErpRecord[],
  upTo: string,
  currency: string | undefined,
): number {
  const target = normalizeCurrency(currency);
  if (!target) return 0;
  let excluded = 0;
  for (const entry of entries) {
    if (String(entry['status'] ?? '') !== 'unpaid' || entry['voided'] === true) continue;
    const entryCurrency = normalizeCurrency(entry['currency']);
    if (!entryCurrency || entryCurrency === target) continue;
    const day = String(entry['tip_date'] ?? '').slice(0, 10);
    if (upTo && day && day > upTo) continue;
    if (!String(entry['employee_id'] ?? '')) continue;
    excluded += 1;
  }
  return excluded;
}

/**
 * Minor-unit digits of a currency (2 for USD, 0 for JPY, 3 for IQD); 2 when
 * it is unknown. The ISO table the backend pays tips out with, not the
 * browser's display digits (which round IQD, LBP and others to whole units).
 */
export function decimalsOf(currency: string | undefined): number {
  return currencyMinorUnits(currency);
}

interface OwedSummary {
  readonly total: number;
  readonly people: number;
  readonly tips: number;
  /** The oldest unpaid tip among everyone (YYYY-MM-DD), or '' when none is dated. */
  readonly oldest: string;
}

/** What everyone is owed together, summed in minor units so it never drifts. */
export function owedSummary(owed: readonly Owed[], decimals: number): OwedSummary {
  let minor = 0;
  let tips = 0;
  let oldest = '';
  for (const row of owed) {
    minor += toMinor(row.total, decimals);
    tips += row.count;
    if (row.oldest && (!oldest || row.oldest < oldest)) oldest = row.oldest;
  }
  return { total: fromMinor(minor, decimals), people: owed.length, tips, oldest };
}

/** Splits `total` minor units by weight; the remainder goes to the largest fractions. */
export function splitMinor(total: number, weights: readonly number[]): number[] {
  const out = weights.map(() => 0);
  const clean = weights.map((w) => (Number.isFinite(w) && w > 0 ? w : 0));
  const sum = clean.reduce((a, b) => a + b, 0);
  if (total <= 0 || sum <= 0) return out;
  let left = total;
  const fractions = clean.map((w, i) => {
    const exact = (total * w) / sum;
    out[i] = Math.floor(exact);
    left -= out[i] ?? 0;
    return { i, frac: exact - Math.floor(exact) };
  });
  fractions.sort((a, b) => b.frac - a.frac || a.i - b.i);
  for (let k = 0; k < left; k += 1) {
    const at = fractions[k % fractions.length]?.i ?? 0;
    out[at] = (out[at] ?? 0) + 1;
  }
  return out;
}

export type PoolBasis = 'equal' | 'hours' | 'points';

export interface PoolMember {
  readonly id: string;
  readonly hours: number;
  readonly points: number;
  /** What their own unpaid tips come to (for the comparison). */
  readonly own: number;
}

export interface PoolShare {
  readonly id: string;
  readonly weight: number;
  readonly percent: number;
  readonly share: number;
  /** share − own: what the pool moves to (+) or from (−) them. */
  readonly difference: number;
}

/** Shares a pool across its members by hours, points, or equally, to the minor unit. */
export function poolShares(
  total: number,
  members: readonly PoolMember[],
  basis: PoolBasis,
  decimals: number,
): readonly PoolShare[] {
  const weights = members.map((m) =>
    basis === 'equal' ? 1 : Math.max(0, basis === 'hours' ? m.hours : m.points),
  );
  const sum = weights.reduce((a, b) => a + b, 0);
  const shares = splitMinor(toMinor(Math.max(0, total), decimals), weights);
  return members.map((m, i) => {
    const share = fromMinor(shares[i] ?? 0, decimals);
    return {
      id: m.id,
      weight: weights[i] ?? 0,
      percent: sum > 0 ? ((weights[i] ?? 0) / sum) * 100 : 0,
      share,
      difference: fromMinor((shares[i] ?? 0) - toMinor(m.own, decimals), decimals),
    };
  });
}

interface PoolTotals {
  readonly weight: number;
  readonly share: number;
  readonly own: number;
  readonly difference: number;
}

/** The pool's column totals, added in minor units so the shares come back to the pool exactly. */
export function poolTotals(
  shares: readonly PoolShare[],
  members: readonly PoolMember[],
  decimals: number,
): PoolTotals {
  let weight = 0;
  let share = 0;
  let own = 0;
  let difference = 0;
  shares.forEach((row, i) => {
    weight += row.weight;
    share += toMinor(row.share, decimals);
    own += toMinor(members[i]?.own ?? 0, decimals);
    difference += toMinor(row.difference, decimals);
  });
  return {
    weight,
    share: fromMinor(share, decimals),
    own: fromMinor(own, decimals),
    difference: fromMinor(difference, decimals),
  };
}

export const POOL_CSV_HEADER = [
  'Employee',
  'Hours',
  'Points',
  'Share %',
  'Pool share',
  'Own tips',
  'Moves',
] as const;

/** The pool as CSV cells, one row per member in roster order. */
export function poolCsvRows(
  shares: readonly PoolShare[],
  members: readonly PoolMember[],
  nameOf: (employeeId: string) => string,
): readonly (readonly (string | number)[])[] {
  return shares.map((share, i) => {
    const member = members[i];
    return [
      nameOf(share.id),
      member?.hours ?? 0,
      member?.points ?? 0,
      Number(share.percent.toFixed(2)),
      share.share,
      member?.own ?? 0,
      share.difference,
    ];
  });
}
