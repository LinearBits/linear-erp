import type { ErpRecord } from '@erp/kit/entity';
import { num, str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';

const PAGE = 200;
const MAX_PAGES = 5;

export interface StockRead {
  readonly items: readonly ErpRecord[];
  readonly complete: boolean;
  /** Products whose every stock row was read; all of them when `complete`. */
  readonly covered: ReadonlySet<string>;
}

/**
 * Stock levels of these products (every variant and warehouse), a few pages
 * at most, in product order: when the pages run out first, every product
 * before the last one read is whole and the rest are not known.
 */
export async function stockLevelsOf(
  productIds: readonly string[],
  signal: AbortSignal,
): Promise<StockRead> {
  if (productIds.length === 0) return { items: [], complete: true, covered: new Set() };
  const items: ErpRecord[] = [];
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    const result = await listEntities('StockLevel', {
      page,
      size: PAGE,
      sort: 'product_id',
      filter: { product_id: { $in: [...productIds] } },
      fields: ['id', 'product_id', 'product_variant_id', 'warehouse_id', 'quantity_on_hand'],
      signal,
    });
    items.push(...result.items);
    if (!result.hasMore || result.items.length === 0) {
      return { items, complete: true, covered: new Set(productIds) };
    }
  }
  const seen = [...new Set(items.map((row) => str(row['product_id'])).filter(Boolean))];
  return { items, complete: false, covered: new Set(seen.slice(0, -1)) };
}

/**
 * On-hand of each product asked for: `null` for one the read did not wholly
 * cover, so it reads as not known rather than out of stock.
 */
export function onHandOfRead(
  productIds: readonly string[],
  read: StockRead,
): Map<string, number | null> {
  const totals = new Map<string, number>();
  for (const row of read.items) {
    const product = str(row['product_id']);
    if (product) totals.set(product, (totals.get(product) ?? 0) + num(row['quantity_on_hand']));
  }
  return new Map(productIds.map((id) => [id, read.covered.has(id) ? (totals.get(id) ?? 0) : null]));
}
