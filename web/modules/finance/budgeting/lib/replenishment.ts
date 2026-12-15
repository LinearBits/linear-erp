/**
 * The replenishment plan (`planReplenishment`): every published forecast's
 * product projected from its stock, open purchase orders and the forecast,
 * with what to order and by when.
 */

import { formatQuantity } from '@erp/kit/format';

export type Urgency = 'overdue' | 'order_now' | 'soon' | 'covered';

export interface ProjectionRow {
  readonly period_start: string;
  readonly period_end: string;
  readonly label: string;
  readonly opening: number;
  readonly demand: number;
  readonly receipts: number;
  /** Negative: demand the plan cannot serve. */
  readonly closing: number;
}

export interface ReplenishmentItem {
  readonly model_id: string;
  readonly model_name: string;
  readonly product_id: string;
  readonly product_name: string;
  readonly sku: string;
  /** Empty when the forecast covers every warehouse. */
  readonly warehouse_id: string;
  readonly supplier_id: string;
  readonly unit_cost: number;
  readonly lead_time_days: number;
  /** False when the product has no lead time: only the review interval is protected. */
  readonly lead_time_set: boolean;
  /** The forecast's last period has ended; the plan runs on its last rate. */
  readonly stale: boolean;
  /** Trained before forecast errors were measured: no safety stock can be sized. */
  readonly spread_unknown: boolean;
  readonly urgency: Urgency;
  readonly suggested_quantity: number;
  readonly suggested_value: number;
  /** An open order arrives after stock dips into its buffer: hurry it along. */
  readonly expedite: boolean;
  /** The product's maximum stock is below what the forecast needs. */
  readonly capped: boolean;
  readonly on_hand: number;
  readonly reserved: number;
  readonly available: number;
  readonly on_order: number;
  /** The share of the product's open orders this forecast counts (1 unless several warehouses forecast it). */
  readonly on_order_share: number;
  /** The parts of `on_order` past their expected day, and without one. */
  readonly overdue_on_order: number;
  readonly undated_on_order: number;
  readonly position: number;
  readonly daily_demand: number;
  readonly safety_stock: number;
  readonly reorder_point: number;
  readonly order_up_to: number;
  readonly cover_days: number | null;
  readonly buffer_breach: string | null;
  readonly stockout: string | null;
  readonly order_by: string | null;
  readonly projection: readonly ProjectionRow[];
}

export interface ReplenishmentPlan {
  readonly as_of: string;
  readonly service_level: number;
  readonly review_days: number;
  readonly cycle_days: number;
  readonly items: readonly ReplenishmentItem[];
  /** Trained forecasts that are not published: left out of the plan. */
  readonly unpublished: number;
  /** Published forecasts whose product or warehouse changed since training: left out until retrained. */
  readonly outdated: number;
  readonly truncated: boolean;
}

export const URGENCY: Readonly<
  Record<Urgency, { readonly label: string; readonly tone: 'bad' | 'warn' | 'accent' | 'muted' }>
> = {
  overdue: { label: 'Overdue', tone: 'bad' },
  order_now: { label: 'Order now', tone: 'warn' },
  soon: { label: 'Soon', tone: 'accent' },
  covered: { label: 'Covered', tone: 'muted' },
};

/** The item has something to order now. */
export const needsOrder = (item: ReplenishmentItem): boolean => item.suggested_quantity > 0;

/** The item needs someone's attention now: an order, or open orders hurried along. */
export const needsAction = (item: ReplenishmentItem): boolean =>
  item.urgency === 'overdue' || item.urgency === 'order_now';

interface PlanTotals {
  /** Items with a quantity to order. */
  readonly toOrder: number;
  readonly overdue: number;
  readonly value: number;
  readonly expedite: number;
  readonly covered: number;
}

export function planTotals(items: readonly ReplenishmentItem[]): PlanTotals {
  let toOrder = 0;
  let overdue = 0;
  let value = 0;
  let expedite = 0;
  let covered = 0;
  for (const item of items) {
    if (needsOrder(item)) {
      toOrder += 1;
      value += item.suggested_value;
    }
    if (item.urgency === 'overdue') overdue += 1;
    if (item.expedite) expedite += 1;
    if (item.urgency === 'covered') covered += 1;
  }
  return { toOrder, overdue, value: Math.round(value * 100) / 100, expedite, covered };
}

/** How long the stock and open orders last, in words. */
export function coverLabel(item: ReplenishmentItem): string {
  if (item.cover_days === null) return 'Beyond the plan';
  if (item.cover_days <= 0) return 'Out today';
  return item.cover_days === 1 ? '1 day' : `${item.cover_days} days`;
}

interface DraftLine {
  readonly product_id: string;
  readonly description: string;
  readonly quantity: number;
  readonly unit_price: number;
}

export interface DraftGroup {
  readonly supplierId: string;
  readonly items: readonly ReplenishmentItem[];
  readonly lines: readonly DraftLine[];
  /** The longest lead time among the lines, for the order's expected day. */
  readonly leadTimeDays: number;
  readonly value: number;
}

/**
 * What to order of one product when several forecasts plan it. Forecasts for
 * single warehouses each plan their own stock, so their quantities add up; a
 * forecast for all warehouses plans the same stock again, so the order is the
 * larger of the two views, not their sum.
 */
function productQuantity(items: readonly ReplenishmentItem[]): number {
  let everywhere = 0;
  let byWarehouse = 0;
  for (const item of items) {
    if (item.warehouse_id) byWarehouse += item.suggested_quantity;
    else everywhere = Math.max(everywhere, item.suggested_quantity);
  }
  return Math.max(everywhere, byWarehouse);
}

/**
 * One draft purchase order per supplier for the picked items that have a
 * quantity to order and a usual supplier, one line per product (see
 * `productQuantity` for a product more than one forecast plans).
 */
export function draftGroups(
  items: readonly ReplenishmentItem[],
  picked: ReadonlySet<string>,
): DraftGroup[] {
  const bySupplier = new Map<string, Map<string, ReplenishmentItem[]>>();
  for (const item of items) {
    if (!picked.has(item.model_id) || !needsOrder(item) || !item.supplier_id) continue;
    const products = bySupplier.get(item.supplier_id) ?? new Map<string, ReplenishmentItem[]>();
    products.set(item.product_id, [...(products.get(item.product_id) ?? []), item]);
    bySupplier.set(item.supplier_id, products);
  }
  return [...bySupplier.entries()]
    .map(([supplierId, products]) => {
      const planned = [...products.values()].sort((a, b) =>
        (a[0]?.product_name ?? '').localeCompare(b[0]?.product_name ?? ''),
      );
      const lines = planned.flatMap((forecasts): DraftLine[] => {
        const first = forecasts[0];
        if (!first) return [];
        return [
          {
            product_id: first.product_id,
            description: first.product_name,
            quantity: productQuantity(forecasts),
            unit_price: first.unit_cost,
          },
        ];
      });
      return {
        supplierId,
        items: planned.flat(),
        lines,
        leadTimeDays: Math.max(0, ...planned.flat().map((item) => item.lead_time_days)),
        value:
          Math.round(lines.reduce((sum, line) => sum + line.quantity * line.unit_price, 0) * 100) /
          100,
      };
    })
    .sort((a, b) => b.value - a.value || a.supplierId.localeCompare(b.supplierId));
}

/** The items to tick by default: those with something to order from a known supplier. */
export function defaultPicked(items: readonly ReplenishmentItem[]): Set<string> {
  return new Set(
    items.filter((item) => needsOrder(item) && item.supplier_id).map((item) => item.model_id),
  );
}

/** What stands in the way of a clean plan for this item, most important first. */
export function itemWarnings(item: ReplenishmentItem): string[] {
  const out: string[] = [];
  if (item.expedite)
    out.push(
      needsOrder(item)
        ? 'An order placed today arrives too late: expedite what is already on order as well.'
        : 'Enough is on order, but it arrives too late: expedite it.',
    );
  if (item.capped)
    out.push(
      'The product’s maximum stock is below what the forecast needs: less is suggested than would keep the buffer.',
    );
  if (needsOrder(item) && !item.supplier_id)
    out.push('No usual supplier on the product: it cannot be drafted from here.');
  if (item.overdue_on_order > 0)
    out.push(
      `${formatQuantity(item.overdue_on_order)} on order is past its expected day: the plan counts it as arriving today.`,
    );
  if (item.undated_on_order > 0)
    out.push(
      `${formatQuantity(item.undated_on_order)} on order has no expected day: the plan counts it after the lead time.`,
    );
  if (!item.lead_time_set)
    out.push('No lead time on the product: only the days to the next review are protected.');
  if (item.spread_unknown)
    out.push(
      'Trained before forecast ranges were measured: no safety stock is planned. Retrain the model.',
    );
  if (item.stale) out.push('The forecast has run out: retrain the model.');
  if (item.on_order > 0 && item.on_order_share < 1)
    out.push(
      `Purchase orders name no warehouse: this forecast counts ${Math.round(item.on_order_share * 100)}% of what is on order, its share of the product’s forecast demand.`,
    );
  return out;
}
