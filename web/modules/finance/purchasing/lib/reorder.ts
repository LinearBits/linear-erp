import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';
import type { SupplierPrice } from './supplierPrices';

/**
 * Reorder suggestions: low-stock items (`getLowStockItems`) with how much to
 * order, less what open purchase orders already bring, grouped by each
 * product's usual supplier so every group can become one draft order.
 */

export function orderDay(now: Date, timezone: string | undefined): string {
  try {
    return new Intl.DateTimeFormat('sv-SE', {
      timeZone: timezone || 'UTC',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
    }).format(now);
  } catch {
    return now.toISOString().slice(0, 10);
  }
}

export interface LowStockItem {
  readonly product_id: string;
  readonly variant_id?: string | undefined;
  readonly name: string;
  readonly variant_name?: string | undefined;
  readonly sku: string;
  readonly on_hand: number;
  readonly threshold: number;
}

export interface Suggestion {
  /** `product|variant`. */
  readonly key: string;
  readonly productId: string;
  readonly variantId: string;
  readonly name: string;
  readonly variantName: string;
  readonly sku: string;
  readonly onHand: number;
  readonly threshold: number;
  readonly onOrder: number;
  /** What to order now; 0 when open orders already cover it. */
  readonly quantity: number;
  readonly unitCost: number;
  /** `unitCost` is the supplier's own price, not the product's cost. */
  readonly listed: boolean;
  readonly supplierId: string;
  readonly leadTimeDays: number;
}

const suggestionKey = (productId: string, variantId: string) => `${productId}|${variantId}`;

/** Statuses of a purchase order whose goods are still to come. */
export const INCOMING_STATUSES = ['draft', 'submitted', 'approved', 'sent', 'partially_received'];

/**
 * Units each product and variant still expects from open orders: ordered
 * less received, on lines of orders in `openOrderIds`.
 */
export function incomingByItem(
  lines: readonly ErpRecord[],
  openOrderIds: ReadonlySet<string>,
): Map<string, number> {
  const out = new Map<string, number>();
  for (const line of lines) {
    if (!openOrderIds.has(str(line['purchase_order_id']))) continue;
    const productId = str(line['product_id']);
    if (!productId) continue;
    const key = suggestionKey(productId, str(line['product_variant_id']));
    const pending = Math.max(0, num(line['quantity']) - num(line['received_quantity']));
    out.set(key, (out.get(key) ?? 0) + pending);
  }
  return out;
}

/**
 * How much to order to get back over the reorder level: the item's reorder
 * quantity (at least what brings it back to the level), else up to its
 * maximum stock, else twice the level; less what is on order. Whole units,
 * rounded up.
 */
export function orderQuantity({
  onHand,
  threshold,
  onOrder,
  reorderQuantity,
  maxStock,
}: {
  readonly onHand: number;
  readonly threshold: number;
  readonly onOrder: number;
  readonly reorderQuantity: number;
  readonly maxStock: number;
}): number {
  const shortfall = Math.max(0, threshold - onHand);
  let need: number;
  if (reorderQuantity > 0) need = Math.max(reorderQuantity, shortfall);
  else if (maxStock > threshold) need = maxStock - onHand;
  else need = Math.max(threshold * 2 - onHand, 1);
  return Math.max(0, Math.ceil(need - onOrder));
}

/** Suggestions from low-stock items and their product/variant records. */
export function buildSuggestions(
  items: readonly LowStockItem[],
  products: ReadonlyMap<string, ErpRecord>,
  variants: ReadonlyMap<string, ErpRecord>,
  incoming: ReadonlyMap<string, number>,
): Suggestion[] {
  return items.map((item) => {
    const productId = str(item.product_id);
    const variantId = str(item.variant_id);
    const key = suggestionKey(productId, variantId);
    const product = products.get(productId);
    const variant = variantId ? variants.get(variantId) : undefined;
    const onOrder = incoming.get(key) ?? 0;
    const onHand = num(item.on_hand);
    const threshold = num(item.threshold);
    return {
      key,
      productId,
      variantId,
      name: str(item.name) || str(product?.['name']) || 'Unnamed item',
      variantName: str(item.variant_name),
      sku: str(item.sku),
      onHand,
      threshold,
      onOrder,
      quantity: orderQuantity({
        onHand,
        threshold,
        onOrder,
        reorderQuantity: num(variant?.['reorder_quantity']) || num(product?.['reorder_quantity']),
        maxStock: num(product?.['max_stock_level']),
      }),
      unitCost: num(variant?.['cost_price']) || num(product?.['cost_price']),
      listed: false,
      supplierId: str(product?.['supplier_id']),
      leadTimeDays: num(product?.['lead_time_days']),
    };
  });
}

/** The suggestions at their supplier's price and delivery time where the supplier lists them. */
export function withSupplierPrices(
  suggestions: readonly Suggestion[],
  prices: ReadonlyMap<string, SupplierPrice | null | undefined>,
): Suggestion[] {
  return suggestions.map((s) => {
    const price = prices.get(s.key);
    return price
      ? {
          ...s,
          unitCost: price.unit_price,
          listed: true,
          leadTimeDays: price.lead_time_days || s.leadTimeDays,
        }
      : s;
  });
}

/** Open orders already bring enough of it: nothing to order now. */
export function isCovered(suggestion: Suggestion): boolean {
  return suggestion.onOrder > 0 && suggestion.quantity === 0;
}

export interface SupplierGroup {
  /** `''` for items without a usual supplier. */
  readonly supplierId: string;
  readonly suggestions: readonly Suggestion[];
}

/** Groups by usual supplier, those without one last; within a group, most short first. */
export function groupBySupplier(suggestions: readonly Suggestion[]): SupplierGroup[] {
  const map = new Map<string, Suggestion[]>();
  for (const s of suggestions) {
    const list = map.get(s.supplierId) ?? [];
    list.push(s);
    map.set(s.supplierId, list);
  }
  return [...map.entries()]
    .map(([supplierId, list]) => ({
      supplierId,
      suggestions: [...list].sort(
        (a, b) => b.threshold - b.onHand - (a.threshold - a.onHand) || a.name.localeCompare(b.name),
      ),
    }))
    .sort((a, b) => {
      if (!a.supplierId !== !b.supplierId) return a.supplierId ? -1 : 1;
      return b.suggestions.length - a.suggestions.length;
    });
}

/**
 * The groups to show and the rows of each: every row, or only those still to
 * order when covered items are hidden. A group left with no rows is dropped.
 */
export function visibleGroups(
  groups: readonly SupplierGroup[],
  showCovered: boolean,
): { readonly group: SupplierGroup; readonly rows: readonly Suggestion[] }[] {
  return groups
    .map((group) => ({
      group,
      rows: showCovered ? group.suggestions : group.suggestions.filter((s) => !isCovered(s)),
    }))
    .filter(({ rows }) => rows.length > 0);
}

interface DraftLine {
  readonly product_id: string;
  readonly product_variant_id?: string;
  readonly description: string;
  readonly quantity: number;
  readonly unit_price: number;
}

/** Purchase order lines for the picked suggestions with a quantity above zero. */
export function draftLines(
  suggestions: readonly Suggestion[],
  picked: ReadonlySet<string>,
  quantities: Readonly<Record<string, string>>,
  costs: Readonly<Record<string, string>>,
): { lines: DraftLine[]; leadTimeDays: number; error?: string } {
  let leadTimeDays = 0;
  const out: DraftLine[] = [];
  for (const s of suggestions) {
    if (!picked.has(s.key)) continue;
    const quantity = quantities[s.key] !== undefined ? Number(quantities[s.key]) : s.quantity;
    if (quantities[s.key]?.trim() === '' || !Number.isFinite(quantity) || quantity < 0) {
      return {
        lines: [],
        leadTimeDays: 0,
        error: `Enter a quantity of zero or more for ${s.name}.`,
      };
    }
    if (quantity === 0) continue;
    const cost = costs[s.key] !== undefined ? Number(costs[s.key]) : s.unitCost;
    if (costs[s.key]?.trim() === '' || !Number.isFinite(cost) || cost < 0) {
      return {
        lines: [],
        leadTimeDays: 0,
        error: `Enter a unit cost of zero or more for ${s.name}.`,
      };
    }
    leadTimeDays = Math.max(leadTimeDays, s.leadTimeDays);
    out.push({
      product_id: s.productId,
      ...(s.variantId ? { product_variant_id: s.variantId } : {}),
      description: s.variantName ? `${s.name} · ${s.variantName}` : s.name,
      quantity,
      unit_price: cost,
    });
  }
  return { lines: out, leadTimeDays };
}

/** What the lines cost: quantity × unit price, summed. */
export function linesTotal(lines: readonly DraftLine[]): number {
  return lines.reduce((sum, line) => sum + line.quantity * line.unit_price, 0);
}

/**
 * Whether the viewer has changed a line still to be drafted: its quantity or
 * unit cost edited away from the suggestion, or a suggested line unticked.
 * Lines of the suppliers in `drafted` (`''` for no usual supplier) are done.
 */
export function hasEdits(
  suggestions: readonly Suggestion[],
  unpicked: ReadonlySet<string>,
  quantities: Readonly<Record<string, string>>,
  costs: Readonly<Record<string, string>>,
  drafted: ReadonlySet<string>,
): boolean {
  return suggestions.some((s) => {
    if (drafted.has(s.supplierId)) return false;
    const quantity = quantities[s.key];
    const cost = costs[s.key];
    return (
      (s.quantity > 0 && unpicked.has(s.key)) ||
      (quantity !== undefined && quantity !== String(s.quantity)) ||
      (cost !== undefined && cost !== String(s.unitCost))
    );
  });
}
