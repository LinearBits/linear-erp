import { addDays, dayAxisLabel, daysBetween, isoDayOf, localDayOf } from '@erp/kit/days';
import type { ErpRecord, ErpTone } from '@erp/kit/entity';
import { formatPercent } from '@erp/kit/format';
import type { TrendPoint } from '@erp/kit/trendChart';
import { num, text } from './documents';

/**
 * Coupons (linear-erp `CouponsContent`): how far each code is through its
 * uses and its dates, redemptions over time from the server's redemption
 * records, and batch codes checked the way the sales service checks a coupon
 * (codes stored upper-case; a percentage above 0 and at most 100; an amount
 * above 0; uses a whole number; valid_to not before valid_from).
 */

export type CouponState = 'live' | 'scheduled' | 'ended' | 'used_up' | 'off';

export const COUPON_STATE: Readonly<Record<CouponState, { label: string; tone: ErpTone }>> = {
  live: { label: 'Live', tone: 'good' },
  scheduled: { label: 'Starts later', tone: 'accent' },
  ended: { label: 'Ended', tone: 'neutral' },
  used_up: { label: 'Used up', tone: 'warn' },
  off: { label: 'Switched off', tone: 'neutral' },
};

export interface CouponUsage {
  readonly expiring: boolean;
  readonly uses: number;
  /** 0 = unlimited. */
  readonly cap: number;
  readonly fill: number | null;
  readonly left: number | null;
  readonly state: CouponState;
}

export function couponUsage(coupon: ErpRecord, today: string): CouponUsage {
  const uses = num(coupon['current_uses']);
  const cap = num(coupon['max_uses']);
  const from = isoDayOf(coupon['valid_from']);
  const to = isoDayOf(coupon['valid_to']);
  const state: CouponState =
    text(coupon['status']).toLowerCase() === 'inactive'
      ? 'off'
      : cap > 0 && uses >= cap
        ? 'used_up'
        : to && to < today
          ? 'ended'
          : from && from > today
            ? 'scheduled'
            : 'live';
  return {
    uses,
    expiring: state === 'live' && Boolean(to && to <= addDays(today, 7)),
    cap,
    fill: cap > 0 ? Math.min(1, uses / cap) : null,
    left: cap > 0 ? Math.max(0, cap - uses) : null,
    state,
  };
}

/** How many coupons are in each state. */
export function countStates(states: Iterable<CouponState>): Readonly<Record<CouponState, number>> {
  const counts: Record<CouponState, number> = {
    live: 0,
    scheduled: 0,
    ended: 0,
    used_up: 0,
    off: 0,
  };
  for (const state of states) counts[state] += 1;
  return counts;
}

/** A coupon's discount as a customer reads it ("15% off", "$5.00 off"). */
export function discountRule(coupon: ErpRecord, money: (value: number) => string): string {
  const type = text(coupon['discount_type']);
  if (type === 'free_shipping') return 'Free shipping';
  return type === 'fixed_amount'
    ? `${money(num(coupon['discount_value']))} off`
    : `${formatPercent(num(coupon['discount_value']), 2)} off`;
}

/** Adds amounts to four decimals, so 10.1 + 20.2 exports as 30.3. */
const addAmount = (sum: number, amount: number): number => Math.round((sum + amount) * 1e4) / 1e4;

/** Redemptions and discount given per day from `from` to `to`; released ones left out. */
export function redemptionsPerDay(
  rows: readonly ErpRecord[],
  from: string,
  to: string,
): readonly TrendPoint[] {
  const days = daysBetween(from, to);
  const totals = new Map(days.map((day) => [day, { value: 0, count: 0 }]));
  for (const row of rows) {
    if (row['released'] === true) continue;
    const day = localDayOf(row['created_at']);
    const bucket = day ? totals.get(day) : undefined;
    if (!bucket) continue;
    bucket.count += 1;
    bucket.value = addAmount(bucket.value, num(row['discount_amount']));
  }
  return days.map((day) => ({
    date: day,
    label: dayAxisLabel(day, days.length),
    value: totals.get(day)?.value ?? 0,
    count: totals.get(day)?.count ?? 0,
  }));
}

/** Redemption count and discount per coupon id; released ones left out. */
export function redemptionsByCoupon(
  rows: readonly ErpRecord[],
  window?: { from: string; to: string },
): ReadonlyMap<string, { readonly count: number; readonly discount: number }> {
  const out = new Map<string, { count: number; discount: number }>();
  for (const row of rows) {
    if (row['released'] === true) continue;
    if (window) {
      const day = localDayOf(row['created_at']);
      if (!day || day < window.from || day > window.to) continue;
    }
    const id = text(row['coupon_id']);
    if (!id) continue;
    const entry = out.get(id) ?? { count: 0, discount: 0 };
    entry.count += 1;
    entry.discount = addAmount(entry.discount, num(row['discount_amount']));
    out.set(id, entry);
  }
  return out;
}

/** No 0/O, 1/I/L: codes are read aloud and typed at the till. */
const ALPHABET = 'ABCDEFGHJKMNPQRSTUVWXYZ23456789';

/** `count` distinct codes `PREFIX-XXXXXX`, none of them in `taken` (stored codes, upper-case). */
export function generateCodes(
  prefix: string,
  count: number,
  length = 6,
  taken: ReadonlySet<string> = new Set(),
  random: () => number = Math.random,
): readonly string[] {
  const head = prefix.trim().toUpperCase();
  const out = new Set<string>();
  let guard = 0;
  while (out.size < count && guard < count * 50) {
    guard += 1;
    let body = '';
    for (let i = 0; i < length; i += 1) {
      body += ALPHABET[Math.floor(random() * ALPHABET.length)] ?? 'X';
    }
    const code = head ? `${head}-${body}` : body;
    if (!taken.has(code)) out.add(code);
  }
  return [...out];
}

export interface BatchDraft {
  readonly prefix: string;
  readonly count: string;
  readonly name: string;
  readonly discountType: 'percentage' | 'fixed_amount';
  readonly discountValue: string;
  readonly maxUses: string;
  readonly minOrder: string;
  readonly validFrom: string;
  readonly validTo: string;
}

export const BATCH_LIMIT = 100;

type BatchResult =
  | { readonly ok: true; readonly count: number; readonly record: Record<string, unknown> }
  | { readonly ok: false; readonly error: string; readonly field: keyof BatchDraft };

/** Validates the batch form into the count and the fields every generated coupon shares. */
export function batchPayload(draft: BatchDraft): BatchResult {
  const prefix = draft.prefix.trim();
  if (prefix && !/^[A-Za-z0-9_-]{1,12}$/.test(prefix)) {
    return {
      ok: false,
      error: 'A prefix is up to 12 letters, digits, dashes, or underscores.',
      field: 'prefix',
    };
  }
  const count = Number(draft.count);
  if (!Number.isInteger(count) || count < 1 || count > BATCH_LIMIT) {
    return {
      ok: false,
      error: `Make between 1 and ${BATCH_LIMIT} codes at a time.`,
      field: 'count',
    };
  }
  const value = Number(draft.discountValue);
  if (
    !Number.isFinite(value) ||
    value <= 0 ||
    (draft.discountType === 'percentage' && value > 100)
  ) {
    return {
      ok: false,
      error:
        draft.discountType === 'percentage'
          ? 'A percent off is above 0 and at most 100.'
          : 'An amount off is above 0.',
      field: 'discountValue',
    };
  }
  const maxUses = draft.maxUses.trim() === '' ? 1 : Number(draft.maxUses);
  if (!Number.isInteger(maxUses) || maxUses < 0) {
    return {
      ok: false,
      error: 'Uses per code is a whole number; 0 means unlimited.',
      field: 'maxUses',
    };
  }
  const minOrder = draft.minOrder.trim() === '' ? null : Number(draft.minOrder);
  if (minOrder !== null && (!Number.isFinite(minOrder) || minOrder < 0)) {
    return { ok: false, error: 'The minimum purchase is 0 or more.', field: 'minOrder' };
  }
  if (draft.validFrom && draft.validTo && draft.validTo < draft.validFrom) {
    return { ok: false, error: 'The last day is before the first day.', field: 'validTo' };
  }
  return {
    ok: true,
    count,
    record: {
      ...(draft.name.trim() ? { name: draft.name.trim() } : {}),
      discount_type: draft.discountType,
      discount_value: value,
      max_uses: maxUses,
      ...(minOrder !== null ? { min_order_amount: minOrder } : {}),
      ...(draft.validFrom ? { valid_from: draft.validFrom } : {}),
      ...(draft.validTo ? { valid_to: draft.validTo } : {}),
      status: 'active',
    },
  };
}
