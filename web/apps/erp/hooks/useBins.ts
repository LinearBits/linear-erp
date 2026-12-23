import { str } from '@erp/kit/supplyStock';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

export type BinOf = (productId: string, variantId?: string) => string;

const CHUNK = 100;
const NO_BIN: BinOf = () => '';

/**
 * The shelf or bin a warehouse keeps each of the products in: a variant's own,
 * else its product's (set on the product's Stock tab).
 */
export async function loadBins(
  warehouseId: string,
  productIds: readonly string[],
  signal: AbortSignal,
): Promise<BinOf> {
  const ids = [...new Set(productIds.filter(Boolean))];
  const bins = new Map<string, string>();
  for (let start = 0; start < ids.length; start += CHUNK) {
    for (let page = 1; ; page += 1) {
      const res = await listEntities('ProductWarehouseSetting', {
        page,
        size: 200,
        sort: 'id',
        filter: { warehouse_id: warehouseId, product_id: { $in: ids.slice(start, start + CHUNK) } },
        fields: ['id', 'product_id', 'product_variant_id', 'bin_location'],
        signal,
      });
      for (const row of res.items)
        bins.set(
          `${str(row['product_id'])}|${str(row['product_variant_id'])}`,
          str(row['bin_location']),
        );
      if (!res.hasMore || res.items.length === 0) break;
    }
  }
  return (productId, variantId = '') =>
    bins.get(`${productId}|${variantId}`) || bins.get(`${productId}|`) || '';
}

/** `loadBins` for a screen; it says nothing while it loads, fails or may not be read. */
export function useBins(warehouseId: string, productIds: readonly string[]): BinOf {
  const ids = [...new Set(productIds.filter(Boolean))].sort();
  const bins = useErpResource(
    warehouseId && ids.length > 0
      ? `entity:ProductWarehouseSetting:bins:${warehouseId}:${ids.join(',')}`
      : null,
    (signal) => loadBins(warehouseId, ids, signal),
  );
  return bins.data ?? NO_BIN;
}
