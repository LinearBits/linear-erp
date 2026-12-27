/**
 * One row of `getLowStockItems`: an item at or below its reorder level, or
 * with `by_product` a product shown by its lowest item.
 */
export interface LowStockItem {
  readonly product_id: string;
  readonly variant_id?: string | undefined;
  readonly name: string;
  readonly variant_name?: string | undefined;
  readonly sku: string;
  readonly on_hand: number;
  readonly threshold: number;
  /** The warehouse that is low by its own level; none when all of them together are. */
  readonly warehouse_id?: string | undefined;
  readonly warehouse_name?: string | undefined;
  /** What the company's own reorder rule says to order, and how pressing that is. */
  readonly suggested_quantity?: number | undefined;
  readonly priority?: string | undefined;
  /** On a product row: how many of its items are low. */
  readonly low_items?: number | undefined;
}

export interface LowStockResponse {
  /** The rows the request lists: products with `by_product`, else items. */
  readonly count?: number | undefined;
  /** Products with at least one low item: the low-stock figure every screen shows. */
  readonly product_count?: number | undefined;
  /** Low items: variants, and products without variants. */
  readonly item_count?: number | undefined;
  readonly items?: readonly LowStockItem[] | undefined;
}

export function lowStockKey(item: LowStockItem): string {
  return `${item.product_id}:${item.variant_id ?? ''}`;
}

/** "Product · Variant", or the product alone. */
export function lowStockName(item: LowStockItem): string {
  return item.variant_name ? `${item.name} · ${item.variant_name}` : item.name;
}

export function isOutOfStock(item: LowStockItem): boolean {
  return item.on_hand <= 0;
}

/** Units missing to reach the reorder level (never negative). */
export function shortBy(item: LowStockItem): number {
  return Math.max(0, item.threshold - item.on_hand);
}
