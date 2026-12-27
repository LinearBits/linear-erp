import { callErpFunction } from '@erp-platform/api/client';
import { formatQuantity } from '@erp/kit/format';
import { stockHealth, type StockHealth } from '@erp/kit/supplyStock';

/** A variant, or a product without variants, that the low stock list has. */
export interface LowItem {
  readonly product_id: string;
  readonly variant_id?: string | undefined;
  readonly variant_name?: string | undefined;
  /** What is on hand and the level it is measured by: in one warehouse when it is named. */
  readonly on_hand: number;
  readonly threshold: number;
  readonly warehouse_id?: string | undefined;
  readonly warehouse_name?: string | undefined;
}

export interface LowStockList {
  readonly count?: number;
  readonly items?: readonly LowItem[];
}

/**
 * The low stock list, lowest first: each product by its lowest item, or every
 * item of one product. The level of a warehouse or a variant, the company's
 * default level and its own reorder rule all count in it.
 */
export function readLowStock(productId: string | null, signal: AbortSignal) {
  return callErpFunction<LowStockList>(
    'getLowStockItems',
    productId ? { limit: 500, product_ids: [productId] } : { limit: 500, by_product: true },
    signal,
  );
}

/**
 * The first low item that `match` picks, `null` when there is none, and
 * `undefined` when that is not known: not read yet, or the list was cut short.
 */
export function lowItem(
  list: LowStockList | undefined,
  match: (item: LowItem) => boolean,
): LowItem | null | undefined {
  if (!list?.items) return undefined;
  const cut = (list.count ?? 0) > list.items.length;
  return list.items.find(match) ?? (cut ? undefined : null);
}

/** Out at zero, else what the low stock list says; the product's own level while that is not known. */
export function listedHealth(
  onHand: number,
  reorderLevel: number,
  low: LowItem | null | undefined,
): StockHealth {
  if (low === undefined || onHand <= 0) return stockHealth(onHand, reorderLevel);
  return low ? 'low' : 'ok';
}

/** "Red in Main has 3, reorder at 5" */
export function lowItemLine(item: LowItem): string {
  const where = [item.variant_name, item.warehouse_name].filter(Boolean).join(' in ');
  const left = formatQuantity(item.on_hand);
  return `${where ? `${where} has ${left}` : `${left} on hand`}, reorder at ${formatQuantity(item.threshold)}`;
}
