import { addDays, isIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { num } from '@erp/kit/salesAnalytics';
import { linePicksText } from '@erp/kit/trackingPicks';
import { measuredUnit } from './measured';
import { currencyDecimals, toMinor } from './checkout';

/**
 * Till sales over company calendar days (linear-erp `POSSales`). A window is
 * the UTC span of whole days in the company's time zone, so "today" means the
 * shop's today wherever the viewer is.
 */

/** Minutes `timeZone` is ahead of UTC at `instant` (negative west of Greenwich). */
function zoneOffsetMinutes(instant: number, timeZone: string): number {
  try {
    const parts = new Intl.DateTimeFormat('en-US', {
      timeZone,
      hourCycle: 'h23',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
    }).formatToParts(new Date(instant));
    const get = (type: string) => Number(parts.find((p) => p.type === type)?.value ?? 0);
    const asUtc = Date.UTC(
      get('year'),
      get('month') - 1,
      get('day'),
      get('hour'),
      get('minute'),
      get('second'),
    );
    return Math.round((asUtc - Math.floor(instant / 1000) * 1000) / 60_000);
  } catch {
    return 0;
  }
}

/** The instant `day` (YYYY-MM-DD) begins in `timeZone` (UTC when unknown). */
export function zonedDayStart(day: string, timeZone: string | undefined): Date {
  const midnightUtc = Date.parse(`${day}T00:00:00Z`);
  if (!timeZone) return new Date(midnightUtc);
  // A clock jump can skip midnight. Start at the first wall time that exists.
  let start = midnightUtc - zoneOffsetMinutes(midnightUtc, timeZone) * 60_000;
  start = midnightUtc - zoneOffsetMinutes(start, timeZone) * 60_000;
  const wall = start + zoneOffsetMinutes(start, timeZone) * 60_000;
  return new Date(start + Math.max(0, midnightUtc - wall));
}

export type SalesPeriod = 'today' | '7d' | '30d' | 'all';

export const SALES_PERIODS: readonly { readonly value: SalesPeriod; readonly label: string }[] = [
  { value: 'today', label: 'Today' },
  { value: '7d', label: '7 days' },
  { value: '30d', label: '30 days' },
  { value: 'all', label: 'All time' },
];

export function isSalesPeriod(value: unknown): value is SalesPeriod {
  return SALES_PERIODS.some((p) => p.value === value);
}

export interface PeriodWindow {
  readonly fromDay: string;
  readonly toDay: string;
  /** ISO instants: `[from, to)`. */
  readonly from: string;
  readonly to: string;
}

/** The company days a period covers, ending `today` (a company day), as a UTC window. Null for all time. */
export function periodWindow(
  period: SalesPeriod,
  today: string,
  timeZone: string | undefined,
): PeriodWindow | null {
  if (period === 'all') return null;
  const span = period === 'today' ? 1 : period === '7d' ? 7 : 30;
  const fromDay = addDays(today, -(span - 1));
  return companyDateRange(fromDay, today, timeZone);
}

/** Inclusive company days, with each UTC boundary resolved in its own offset. */
export function companyDateRange(
  fromDay: string,
  toDay: string,
  timeZone: string | undefined,
): PeriodWindow | null {
  if (!isIsoDay(fromDay) || !isIsoDay(toDay) || fromDay > toDay || toDay === '9999-12-31')
    return null;
  return {
    fromDay,
    toDay,
    from: zonedDayStart(fromDay, timeZone).toISOString(),
    to: zonedDayStart(addDays(toDay, 1), timeZone).toISOString(),
  };
}

export function ledgerScope(span: PeriodWindow | null, register: string, cashier: string) {
  return {
    ...saleDateFilter(span),
    ...(register ? { register_id: register } : {}),
    ...(cashier ? { cashier_id: cashier } : {}),
  };
}

/** The `sale_date` filter for a window: from its first instant, up to (not into) the next day. */
export function saleDateFilter(span: PeriodWindow | null): Record<string, unknown> {
  return span ? { sale_date: { $gte: span.from, $lt: span.to } } : {};
}

/** Sales that stand: completed, or refunded in part (their takings less what went back). */
const STANDING = new Set(['completed', 'partially_refunded']);

/** What a sale kept: its total less any refund its returns paid back. */
export function keptTotal(sale: ErpRecord): number {
  const payload = sale['raw_payload'];
  const refunded =
    payload && typeof payload === 'object'
      ? num((payload as Record<string, unknown>)['refund_amount'])
      : 0;
  return Math.max(0, num(sale['total']) - refunded);
}

export interface SalesSummary {
  readonly takings: number;
  readonly sales: number;
  readonly average: number;
  readonly tenders: readonly {
    readonly method: string;
    readonly amount: number;
    readonly count: number;
  }[];
}

/** Takings, count, average, and the split by payment method, over standing sales. */
export function summarizeSales(rows: readonly ErpRecord[], currency?: string): SalesSummary {
  const decimals = currencyDecimals(currency);
  const scale = 10 ** decimals;
  let takings = 0;
  let sales = 0;
  const tenders = new Map<string, { amount: number; count: number }>();
  for (const row of rows) {
    if (!STANDING.has(String(row['status'] ?? '').toLowerCase())) continue;
    const kept = toMinor(keptTotal(row), decimals);
    takings += kept;
    sales += 1;
    const method = String(row['payment_method'] ?? '').toLowerCase() || 'other';
    const tender = tenders.get(method) ?? { amount: 0, count: 0 };
    tender.amount += kept;
    tender.count += 1;
    tenders.set(method, tender);
  }
  return {
    takings: takings / scale,
    sales,
    average: sales > 0 ? takings / scale / sales : 0,
    tenders: [...tenders.entries()]
      .map(([method, t]) => ({ method, count: t.count, amount: t.amount / scale }))
      .sort((a, b) => b.amount - a.amount),
  };
}

interface ReceiptLine {
  readonly name: string;
  readonly quantity: number;
  /** What the line is measured in; unset for goods sold by the piece. */
  readonly unit?: string | undefined;
  readonly unitPrice: number;
  readonly amount: number;
  readonly discount: number;
  /** The company's service charge, which checkout books as a line. */
  readonly serviceCharge?: boolean | undefined;
}

/**
 * A sale's `items` snapshot as receipt lines. The snapshot holds each line after
 * its discounts and before tax; a receipt lists the shelf price, so the lines add
 * up to the subtotal the discount comes off (the server's own receipt does the same).
 */
export function receiptLines(items: unknown, pricesIncludeTax = false): readonly ReceiptLine[] {
  let list: unknown = items;
  if (typeof list === 'string') {
    try {
      list = JSON.parse(list);
    } catch {
      return [];
    }
  }
  if (!Array.isArray(list)) return [];
  return list
    .filter((item): item is Record<string, unknown> => !!item && typeof item === 'object')
    .map((item) => {
      const quantity = num(item['quantity']);
      const net = item['line_total'] ?? item['subtotal'];
      const discount = num(item['discount_total'] ?? item['discount']);
      const added = discount + (pricesIncludeTax ? num(item['tax_total']) : 0);
      const known = net !== undefined && net !== null;
      const amount = known ? num(net) + added : quantity * num(item['unit_price']);
      const unitPrice =
        known && added > 0 && quantity > 0 ? amount / quantity : num(item['unit_price']);
      const name =
        ['product_name', 'item_name', 'name']
          .map((key) => (typeof item[key] === 'string' ? (item[key] as string).trim() : ''))
          .find(Boolean) ?? '';
      const variant = typeof item['variant_name'] === 'string' ? item['variant_name'].trim() : '';
      // A warranty claim is checked against the serial number on the receipt.
      const serials = linePicksText({ serial_numbers: item['serial_numbers'] });
      const sold =
        variant && !variant.toLowerCase().startsWith(name.toLowerCase())
          ? `${name || 'Item'} · ${variant}`
          : variant || name || 'Item';
      return {
        name: serials ? `${sold} · ${serials}` : sold,
        quantity,
        unit: measuredUnit(item['unit_of_measure'])?.id,
        unitPrice,
        amount,
        discount,
        serviceCharge: item['is_service_charge'] === true || undefined,
      };
    });
}

/** How a sale was paid, as checkout keeps it on the sale. */
export function paymentDetailsOf(
  sale: Readonly<ErpRecord> | null | undefined,
): Readonly<Record<string, unknown>> | null {
  const payload = sale?.['raw_payload'];
  if (!payload || typeof payload !== 'object') return null;
  const details = (payload as Record<string, unknown>)['payment_details'];
  return details && typeof details === 'object' ? (details as Record<string, unknown>) : null;
}

/** What a sale keeps of its buyer's age check, or null when it needed none. */
export function saleAgeCheck(sale: ErpRecord): string | null {
  const payload = sale['raw_payload'];
  const check =
    payload && typeof payload === 'object'
      ? (payload as Record<string, unknown>)['age_check']
      : null;
  if (!check || typeof check !== 'object') return null;
  const { min_age: minAge, verified } = check as Record<string, unknown>;
  return verified === true
    ? `Checked, ${String(minAge)} or older`
    : `Not checked (sold offline, needs ${String(minAge)})`;
}

/** What the company's rules said against a sale made offline, booked all the same. */
export function saleObjections(sale: ErpRecord): readonly string[] {
  const payload = sale['raw_payload'];
  const said =
    payload && typeof payload === 'object'
      ? (payload as Record<string, unknown>)['rule_objections']
      : null;
  if (!Array.isArray(said)) return [];
  return said.map((objection: Record<string, unknown> | null) =>
    [objection?.['rule_title'], objection?.['message']].filter(Boolean).join(': '),
  );
}

/** The tip on a sale, kept in its payment details. */
export function saleTip(sale: ErpRecord): number {
  return num(paymentDetailsOf(sale)?.['tip_amount']);
}
