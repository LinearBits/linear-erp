import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';

const PAGE = 200;
const MAX_PAGES = 5;

/** Stock levels of these products (every variant and warehouse), a few pages at most. */
export async function stockLevelsOf(
  productIds: readonly string[],
  signal: AbortSignal,
): Promise<{ readonly items: readonly ErpRecord[]; readonly complete: boolean }> {
  if (productIds.length === 0) return { items: [], complete: true };
  const items: ErpRecord[] = [];
  for (let page = 1; page <= MAX_PAGES; page += 1) {
    const result = await listEntities('StockLevel', {
      page,
      size: PAGE,
      filter: { product_id: { $in: [...productIds] } },
      fields: ['id', 'product_id', 'product_variant_id', 'warehouse_id', 'quantity_on_hand'],
      signal,
    });
    items.push(...result.items);
    if (!result.hasMore || result.items.length === 0) return { items, complete: true };
  }
  return { items, complete: false };
}
