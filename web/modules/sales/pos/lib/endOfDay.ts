import type { ErpRecord } from '@erp/kit/entity';
import { currencyDecimals, roundMoney } from './checkout';

/**
 * The end of day: every cashier session closed on one company calendar day,
 * summed from the figures each close saved. The server computed expected cash
 * and the difference at close; this never recomputes a drawer.
 */

const HOUR_MS = 3_600_000;
/** Every UTC offset is within ±14h, so this window holds the whole company day. */
const ZONE_SLACK_MS = 14 * HOUR_MS;

/** The calendar day (YYYY-MM-DD) `date` falls on in `timeZone` (UTC when unknown). */
export function businessDay(date: Date, timeZone: string | undefined): string {
  try {
    return new Intl.DateTimeFormat('en-CA', {
      timeZone: timeZone || 'UTC',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).format(date);
  } catch {
    return date.toISOString().slice(0, 10);
  }
}

/** A UTC window that holds all of `day` in any zone; narrow it with `businessDay`. */
export function dayQueryWindow(day: string): { readonly from: string; readonly to: string } {
  const start = Date.parse(`${day}T00:00:00Z`);
  return {
    from: new Date(start - ZONE_SLACK_MS).toISOString(),
    to: new Date(start + 24 * HOUR_MS + ZONE_SLACK_MS).toISOString(),
  };
}

export function closedOnDay(session: ErpRecord, day: string, timeZone: string | undefined) {
  const raw = session['closed_at'];
  if (typeof raw !== 'string' || !raw) return false;
  const date = new Date(raw);
  return !Number.isNaN(date.getTime()) && businessDay(date, timeZone) === day;
}

const money = (value: unknown) => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

/** A drawer counted at close has a saved count and difference; a force close may have neither. */
export function wasCounted(session: ErpRecord): boolean {
  if (session['drawer_uncounted'] === true) return false;
  return [session['closing_balance'], session['variance']].every(
    (value) =>
      (typeof value === 'number' || (typeof value === 'string' && value.trim() !== '')) &&
      Number.isFinite(Number(value)),
  );
}

/** Within half a minor unit of zero. */
export function isBalanced(variance: number, currency: string | undefined): boolean {
  return roundMoney(variance, currencyDecimals(currency)) === 0;
}

export interface EndOfDaySummary {
  readonly sessions: number;
  readonly grossSales: number;
  readonly refunds: number;
  readonly net: number;
  readonly transactions: number;
  readonly tenders: {
    readonly cash: number;
    readonly card: number;
    readonly mobile: number;
    readonly other: number;
  };
  /** Over the counted drawers only. */
  readonly expected: number;
  readonly counted: number;
  readonly variance: number;
  readonly short: number;
  readonly over: number;
  readonly uncounted: number;
}

export function summarizeDay(
  sessions: readonly ErpRecord[],
  currency: string | undefined,
): EndOfDaySummary {
  let grossSales = 0;
  let refunds = 0;
  let transactions = 0;
  let cash = 0;
  let card = 0;
  let mobile = 0;
  let other = 0;
  let expected = 0;
  let counted = 0;
  let variance = 0;
  let short = 0;
  let over = 0;
  let uncounted = 0;
  for (const session of sessions) {
    grossSales += money(session['total_sales']);
    refunds += money(session['total_refunds']);
    transactions += money(session['total_transactions']);
    cash += money(session['total_cash']);
    card += money(session['total_card']);
    mobile += money(session['total_mobile']);
    other += money(session['total_other']);
    if (!wasCounted(session)) {
      uncounted += 1;
      continue;
    }
    const difference = money(session['variance']);
    expected += money(session['expected_balance']);
    counted += money(session['closing_balance']);
    variance += difference;
    if (!isBalanced(difference, currency)) {
      if (difference < 0) short += 1;
      else over += 1;
    }
  }
  const round = (v: number) => roundMoney(v, currencyDecimals(currency));
  return {
    sessions: sessions.length,
    grossSales: round(grossSales),
    refunds: round(refunds),
    net: round(grossSales - refunds),
    transactions,
    tenders: { cash: round(cash), card: round(card), mobile: round(mobile), other: round(other) },
    expected: round(expected),
    counted: round(counted),
    variance: round(variance),
    short,
    over,
    uncounted,
  };
}

/**
 * Where a sale stands in the till summary's ledger. A completed, partly
 * refunded, or fully refunded sale counts in gross sales, tax, discounts, and
 * the number of sales: what came back is the refunds line, taken off for net.
 * A voided or cancelled sale is counted apart and never summed; a pending
 * sale or a refund row is no sale at all.
 */
export function ledgerStanding(sale: ErpRecord): 'counted' | 'voided' | 'none' {
  const status = String(sale['status'] ?? '').toLowerCase();
  if (status === 'voided' || status === 'cancelled' || sale['voided'] === true) return 'voided';
  const kind = String(sale['transaction_type'] ?? '').toLowerCase();
  return status === 'pending' ||
    sale['is_refund'] === true ||
    kind === 'refund' ||
    kind === 'return' ||
    Number(sale['total']) < 0
    ? 'none'
    : 'counted';
}

interface TopItem {
  readonly key: string;
  readonly name: string;
  readonly quantity: number;
  readonly amount: number;
}

export interface DaySalesMix {
  readonly sales: number;
  readonly voided: number;
  readonly discounts: number;
  readonly tax: number;
  readonly averageSale: number;
  /** Takings by the sale's payment method (split sales count once, as split). */
  readonly byMethod: readonly {
    readonly method: string;
    readonly count: number;
    readonly amount: number;
  }[];
  readonly topItems: readonly TopItem[];
}

function saleItems(raw: unknown): readonly Record<string, unknown>[] {
  let list = raw;
  if (typeof list === 'string') {
    try {
      list = JSON.parse(list);
    } catch {
      return [];
    }
  }
  return Array.isArray(list)
    ? list.filter((i): i is Record<string, unknown> => !!i && typeof i === 'object')
    : [];
}

/**
 * The day's sales mix for the Z report: what sold most (net of discounts,
 * before tax, less what came back), discounts given, and takings per payment
 * method. Sales count as the till summary counts them (`ledgerStanding`).
 */
export function salesMix(
  sales: readonly ErpRecord[],
  currency: string | undefined,
  limit = 8,
): DaySalesMix {
  const round = (v: number) => roundMoney(v, currencyDecimals(currency));
  const items = new Map<string, { name: string; quantity: number; amount: number }>();
  const methods = new Map<string, { count: number; amount: number }>();
  let count = 0;
  let voided = 0;
  let discounts = 0;
  let tax = 0;
  let total = 0;
  for (const sale of sales) {
    const standing = ledgerStanding(sale);
    if (standing === 'voided') voided += 1;
    if (standing !== 'counted') continue;
    count += 1;
    discounts += money(sale['discount']);
    tax += money(sale['tax']);
    total += money(sale['total']);
    const method = String(sale['payment_method'] ?? '').toLowerCase() || 'other';
    const m = methods.get(method) ?? { count: 0, amount: 0 };
    methods.set(method, { count: m.count + 1, amount: m.amount + money(sale['total']) });
    for (const item of saleItems(sale['items'])) {
      const productId = typeof item['product_id'] === 'string' ? item['product_id'] : '';
      const variant = typeof item['variant_name'] === 'string' ? item['variant_name'].trim() : '';
      const name =
        (typeof item['product_name'] === 'string' && item['product_name'].trim()) ||
        (typeof item['item_name'] === 'string' && item['item_name'].trim()) ||
        'Item';
      const key = `${productId || name}:${typeof item['variant_id'] === 'string' ? item['variant_id'] : variant}`;
      const sold = money(item['quantity']);
      const back = Math.max(0, Math.min(sold, money(item['returned_quantity'])));
      const lineTotal = money(item['line_total']);
      const kept = sold > 0 ? lineTotal * ((sold - back) / sold) : 0;
      const row = items.get(key) ?? {
        name:
          variant && !variant.toLowerCase().startsWith(name.toLowerCase())
            ? `${name} · ${variant}`
            : variant || name,
        quantity: 0,
        amount: 0,
      };
      items.set(key, { ...row, quantity: row.quantity + sold - back, amount: row.amount + kept });
    }
  }
  const topItems = [...items.entries()]
    .map(([key, v]) => ({ key, name: v.name, quantity: v.quantity, amount: round(v.amount) }))
    .filter((i) => i.quantity > 0)
    .sort((a, b) => b.amount - a.amount || b.quantity - a.quantity || a.name.localeCompare(b.name))
    .slice(0, limit);
  return {
    sales: count,
    voided,
    discounts: round(discounts),
    tax: round(tax),
    averageSale: count > 0 ? round(total / count) : 0,
    byMethod: [...methods.entries()]
      .map(([method, v]) => ({ method, count: v.count, amount: round(v.amount) }))
      .sort((a, b) => b.amount - a.amount),
    topItems,
  };
}
