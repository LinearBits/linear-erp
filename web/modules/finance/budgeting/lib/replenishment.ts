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
  /** The company's own reorder rule says not to order the product. */
  readonly held_back?: boolean;
  /** That rule's level, when stock is at or below it, and how pressing it says that is. */
  readonly rule_level?: number;
  readonly priority?: string;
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
export const needsOrder = (item: ReplenishmentItem): boolean =>
  item.suggested_quantity > 0 && !item.held_back;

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

export function planTotals(items: readonly ReplenishmentItem[], decimals = 2): PlanTotals {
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
  return {
    toOrder,
    overdue,
    value: Math.round(value * 10 ** decimals) / 10 ** decimals,
    expedite,
    covered,
  };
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
  /** The warehouse the order is for; empty for none. */
  readonly warehouseId: string;
  readonly lines: readonly DraftLine[];
  /** The longest lead time among the lines, for the order's expected day. */
  readonly leadTimeDays: number;
  readonly value: number;
}

/**
 * What to order of one product when several forecasts plan it, by warehouse
 * ('' for none). Two forecasts of one warehouse plan the same stock, so the
 * larger stands; a forecast for all warehouses plans the warehouses' stock
 * again, so only what it asks past theirs is ordered, for no warehouse.
 */
function warehouseQuantities(items: readonly ReplenishmentItem[]): Map<string, number> {
  const out = new Map<string, number>();
  for (const item of items)
    out.set(item.warehouse_id, Math.max(out.get(item.warehouse_id) ?? 0, item.suggested_quantity));
  const everywhere = out.get('') ?? 0;
  out.delete('');
  const rest = everywhere - [...out.values()].reduce((sum, quantity) => sum + quantity, 0);
  if (rest > 0) out.set('', rest);
  return out;
}

/**
 * One draft purchase order per supplier and warehouse for the picked items
 * that have a quantity to order and a usual supplier, one line per product
 * (see `warehouseQuantities`). The order names its warehouse, so the next plan
 * counts it there.
 */
export function draftGroups(
  items: readonly ReplenishmentItem[],
  picked: ReadonlySet<string>,
  decimals = 2,
): DraftGroup[] {
  const scale = 10 ** decimals;
  const products = new Map<string, ReplenishmentItem[]>();
  for (const item of items) {
    if (!picked.has(item.model_id) || !needsOrder(item) || !item.supplier_id) continue;
    products.set(item.product_id, [...(products.get(item.product_id) ?? []), item]);
  }
  const planned = [...products.values()].sort((a, b) =>
    (a[0]?.product_name ?? '').localeCompare(b[0]?.product_name ?? ''),
  );
  const groups = new Map<string, Omit<DraftGroup, 'value'>>();
  for (const forecasts of planned) {
    const first = forecasts[0];
    if (!first) continue;
    for (const [warehouseId, quantity] of warehouseQuantities(forecasts)) {
      const key = `${first.supplier_id}|${warehouseId}`;
      const group = groups.get(key);
      groups.set(key, {
        supplierId: first.supplier_id,
        warehouseId,
        lines: [
          ...(group?.lines ?? []),
          {
            product_id: first.product_id,
            description: first.product_name,
            quantity,
            unit_price: first.unit_cost,
          },
        ],
        leadTimeDays: Math.max(group?.leadTimeDays ?? 0, first.lead_time_days),
      });
    }
  }
  return [...groups.values()]
    .map((group) => ({
      ...group,
      value:
        Math.round(
          group.lines.reduce((sum, line) => sum + line.quantity * line.unit_price, 0) * scale,
        ) / scale,
    }))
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
  if (item.held_back) out.push('Held back: your reorder rule says not to order it.');
  if (item.rule_level)
    out.push(
      `At or below ${formatQuantity(item.rule_level)}, the level of your reorder rule, which decides what to order${item.priority ? ` (priority: ${item.priority})` : ''}.`,
    );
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
      `Purchase orders that name no warehouse are shared: this forecast counts ${Math.round(item.on_order_share * 100)}% of them, its share of the product’s forecast demand.`,
    );
  return out;
}
