import type { ErpRecord } from '@erp/kit/entity';
import { isoDayOf } from '@erp/kit/days';
import { monthLabel } from '@erp/kit/format';

/**
 * B2B hub figures (linear-erp `registerB2bDashboard`): active contracts by how
 * soon they end, the months ahead with what ends in each, and each trade
 * tier's discount, minimum order, and the contracts priced on it.
 */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

const day = (value: unknown): string => isoDayOf(value) ?? '';

const DAY_MS = 86_400_000;
const daysUntil = (from: string, to: string) =>
  Math.round((Date.parse(`${to}T00:00:00Z`) - Date.parse(`${from}T00:00:00Z`)) / DAY_MS);

const isActive = (row: ErpRecord) => String(row['status'] ?? '').toLowerCase() === 'active';

const currencyOf = (row: ErpRecord) =>
  String(row['currency'] ?? '')
    .trim()
    .toUpperCase();

/**
 * A contract's value when it is in `currency` (a contract with none is in the
 * company currency), else 0: amounts in different currencies are not added.
 * With no `currency` every value counts.
 */
const valueIn = (row: ErpRecord, currency: string | undefined): number => {
  const own = currencyOf(row);
  const want = (currency ?? '').trim().toUpperCase();
  return !want || !own || own === want ? num(row['contract_value']) : 0;
};

/** Active contracts in a currency other than `currency`, left out of every value. */
export function otherCurrencyContracts(
  contracts: readonly ErpRecord[],
  currency: string | undefined,
): number {
  const want = (currency ?? '').trim().toUpperCase();
  if (!want) return 0;
  return contracts.filter((row) => isActive(row) && currencyOf(row) && currencyOf(row) !== want)
    .length;
}

export interface ExpiryBucket {
  readonly key: 'past' | '30' | '90' | '180' | 'later' | 'open';
  readonly label: string;
  readonly count: number;
  readonly value: number;
}

const BUCKETS: readonly { key: ExpiryBucket['key']; label: string }[] = [
  { key: 'past', label: 'Past their end date' },
  { key: '30', label: 'Within 30 days' },
  { key: '90', label: 'In 31–90 days' },
  { key: '180', label: 'In 91–180 days' },
  { key: 'later', label: 'Later' },
  { key: 'open', label: 'No end date' },
];

/** Active contracts by how soon their term ends on `today`. */
export function expiryBuckets(
  contracts: readonly ErpRecord[],
  today: string,
  currency?: string,
): readonly ExpiryBucket[] {
  const out = new Map(BUCKETS.map((b) => [b.key, { ...b, count: 0, value: 0 }]));
  for (const row of contracts) {
    if (!isActive(row)) continue;
    const end = day(row['end_date']);
    const left = end ? daysUntil(today, end) : null;
    const key: ExpiryBucket['key'] =
      left === null
        ? 'open'
        : left < 0
          ? 'past'
          : left <= 30
            ? '30'
            : left <= 90
              ? '90'
              : left <= 180
                ? '180'
                : 'later';
    const bucket = out.get(key)!;
    bucket.count += 1;
    bucket.value += valueIn(row, currency);
  }
  return BUCKETS.map((b) => out.get(b.key)!);
}

/** Active contracts whose term ends by `horizon`, ones already past their end first. */
export function endingContracts(
  contracts: readonly ErpRecord[],
  horizon: string,
): readonly ErpRecord[] {
  return contracts
    .filter((row) => {
      const end = day(row['end_date']);
      return isActive(row) && end !== '' && end <= horizon;
    })
    .sort((a, b) => day(a['end_date']).localeCompare(day(b['end_date'])));
}

export interface MonthEnding {
  /** YYYY-MM */
  readonly month: string;
  readonly label: string;
  readonly count: number;
  readonly value: number;
}

/** The next `months` calendar months from `today`'s, with the active contracts ending in each. */
export function endingByMonth(
  contracts: readonly ErpRecord[],
  today: string,
  months = 12,
  currency?: string,
): readonly MonthEnding[] {
  const validToday = day(today);
  if (!validToday) return [];
  const out: { -readonly [K in keyof MonthEnding]: MonthEnding[K] }[] = [];
  let year = Number(validToday.slice(0, 4));
  let month = Number(validToday.slice(5, 7));
  for (let i = 0; i < months; i += 1) {
    const key = `${year}-${String(month).padStart(2, '0')}`;
    out.push({
      month: key,
      label: monthLabel(key, 'axis'),
      count: 0,
      value: 0,
    });
    month += 1;
    if (month > 12) {
      month = 1;
      year += 1;
    }
  }
  for (const row of contracts) {
    if (!isActive(row)) continue;
    const end = day(row['end_date']);
    const bucket = out.find((m) => m.month === end.slice(0, 7));
    if (!bucket) continue;
    bucket.count += 1;
    bucket.value += valueIn(row, currency);
  }
  return out;
}

/** What the active contracts in `currency` are worth together. */
export function activeValue(contracts: readonly ErpRecord[], currency?: string): number {
  return contracts.reduce((sum, row) => sum + (isActive(row) ? valueIn(row, currency) : 0), 0);
}

export interface TierSummary {
  readonly id: string;
  readonly code: string;
  readonly name: string;
  readonly discount: number;
  readonly minOrder: number;
  /** Currency of the minimum order; empty for the company currency. */
  readonly currency: string;
  readonly active: boolean;
  readonly contracts: number;
  readonly value: number;
}

/** Each tier with the active contracts priced on it, deepest discount first. */
export function tierSummary(
  tiers: readonly ErpRecord[],
  contracts: readonly ErpRecord[],
  currency?: string,
): readonly TierSummary[] {
  return tiers
    .map((tier) => {
      const id = String(tier.id ?? '');
      const on = contracts.filter((c) => isActive(c) && String(c['tier_id'] ?? '') === id);
      return {
        id,
        code: String(tier['tier_code'] ?? ''),
        name: String(tier['name'] ?? '').trim() || 'Tier',
        discount: num(tier['discount_percent']),
        minOrder: num(tier['min_order_amount']),
        currency: currencyOf(tier),
        active: String(tier['status'] ?? 'active').toLowerCase() === 'active',
        contracts: on.length,
        value: on.reduce((sum, c) => sum + valueIn(c, currency), 0),
      };
    })
    .sort((a, b) => b.discount - a.discount || a.name.localeCompare(b.name));
}
