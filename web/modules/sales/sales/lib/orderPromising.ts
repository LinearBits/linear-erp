import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';

/**
 * Order promising (`getOrderPromising`): the open sales orders held against
 * stock and the purchase orders on their way, product by product. It shows
 * which orders cannot be filled on their delivery day and what could still be
 * promised to a new one.
 */

export interface PromiseDay {
  readonly day: string;
  readonly receipts: number;
  readonly demand: number;
  /** After the day's receipts and orders; negative when orders are waiting for stock. */
  readonly balance: number;
  /** What a new order for this day could be given without taking from one already promised. */
  readonly promisable: number;
}

export interface PromiseShortfall {
  readonly order_id: string;
  readonly number: string;
  readonly customer_name: string;
  readonly due: string;
  readonly quantity: number;
  readonly short: number;
  /** Empty when nothing on order covers the line. */
  readonly covered_on: string;
  readonly days_late: number;
}

export interface PromisedProduct {
  readonly product_id: string;
  readonly name: string;
  readonly sku: string;
  readonly available: number;
  readonly committed: number;
  readonly incoming: number;
  /** On purchase orders past their expected day, and with none: not promised against. */
  readonly overdue_incoming: number;
  readonly undated_incoming: number;
  readonly promisable_now: number;
  readonly short: number;
  readonly unfilled: number;
  readonly shortfalls: readonly PromiseShortfall[];
  readonly timeline: readonly PromiseDay[];
}

export interface OrderAtRisk {
  readonly order_id: string;
  readonly number: string;
  readonly customer_name: string;
  /** Empty when the order has no delivery day: it is wanted now. */
  readonly due: string;
  readonly lines: number;
  readonly short_lines: number;
  readonly short: number;
  readonly covered_on: string;
  readonly days_late: number;
  /** Nothing on order covers at least one line. */
  readonly unfilled: boolean;
}

export interface OrderPromising {
  readonly as_of: string;
  readonly summary: {
    readonly open_orders: number;
    readonly orders_at_risk: number;
    readonly products: number;
    readonly products_short: number;
    readonly units_short: number;
  };
  readonly orders: readonly OrderAtRisk[];
  readonly products: readonly PromisedProduct[];
  readonly truncated: boolean;
  readonly incomplete: boolean;
}

export function fetchOrderPromising(signal?: AbortSignal): Promise<OrderPromising> {
  return callErpFunction<OrderPromising>('getOrderPromising', { limit: 200 }, signal);
}

const quantities = new Intl.NumberFormat(undefined, { maximumFractionDigits: 4 });

/** Match the four decimal places of the server's stock and order quantities. */
export function formatPromiseQuantity(value: number): string {
  return quantities.format(value);
}

export function requestedQuantity(input: string): number | null {
  const value = input.trim().replace(',', '.');
  if (!/^(?:\d+(?:\.\d{0,4})?|\.\d{1,4})$/.test(value)) return null;
  const quantity = Number(value);
  return Number.isFinite(quantity) && quantity > 0 ? quantity : null;
}

type Tone = 'good' | 'accent' | 'warn' | 'bad' | 'muted';

/** Where an order at risk stands: late by so many days, or with nothing on order to fill it. */
export function riskCopy(order: Pick<OrderAtRisk, 'unfilled' | 'days_late' | 'covered_on'>): {
  readonly label: string;
  readonly tone: Tone;
} {
  if (order.unfilled || !order.covered_on) return { label: 'Nothing on order', tone: 'bad' };
  if (order.days_late <= 0) return { label: 'Covered today', tone: 'warn' };
  return {
    label: order.days_late === 1 ? '1 day late' : `${order.days_late} days late`,
    tone: 'warn',
  };
}

/** Where a product stands against its open orders. */
export function productCopy(product: Pick<PromisedProduct, 'short' | 'unfilled'>): {
  readonly label: string;
  readonly tone: Tone;
} {
  if (product.unfilled > 0) return { label: 'Short, nothing on order', tone: 'bad' };
  if (product.short > 0) return { label: 'Short until stock arrives', tone: 'warn' };
  return { label: 'Covered', tone: 'good' };
}

/** The order's name in a list. */
export function orderName(order: Pick<OrderAtRisk, 'number'>): string {
  return order.number || 'Unnumbered order';
}

/** The sales order's own page. */
export function orderPath(orderId: string): string {
  return `${erpModulePath('sales', 'order')}?id=${encodeURIComponent(orderId)}`;
}

/**
 * The first day a new order for `quantity` could be promised, or null when
 * the timeline never has that much free. A day between two rows stands as the
 * earlier row does, so the answer is the first row with enough.
 */
export function earliestPromise(timeline: readonly PromiseDay[], quantity: number): string | null {
  if (!(quantity > 0)) return timeline[0]?.day ?? null;
  for (const row of timeline) if (row.promisable >= quantity) return row.day;
  return null;
}

/** The last stock position on or before the requested day, including gaps between receipts. */
export function availableBy(timeline: readonly PromiseDay[], day: string): number | null {
  let available: number | null = null;
  for (const row of timeline) {
    if (row.day > day) break;
    available = row.promisable;
  }
  return available;
}

export function shortProductsByOrder(products: readonly PromisedProduct[]) {
  const byOrder = new Map<string, PromisedProduct[]>();
  for (const product of products) {
    for (const line of product.shortfalls) {
      const items = byOrder.get(line.order_id) ?? [];
      items.push(product);
      byOrder.set(line.order_id, items);
    }
  }
  return byOrder;
}

/** What supply the position leaves out, so nobody promises against it. */
export function supplyNotes(
  product: Pick<PromisedProduct, 'overdue_incoming' | 'undated_incoming'>,
  quantity: (value: number) => string,
): string[] {
  const out: string[] = [];
  if (product.overdue_incoming > 0)
    out.push(
      `${quantity(product.overdue_incoming)} is on purchase orders past their expected day: not counted until the supplier gives a new one.`,
    );
  if (product.undated_incoming > 0)
    out.push(
      `${quantity(product.undated_incoming)} is on purchase orders with no expected day: not counted.`,
    );
  return out;
}
