import type { ErpRecord } from '@erp/kit/entity';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { loadPageVariants, loadPosCategories } from '../lib/posCatalogReads';

export const INLINE_CATEGORIES = 60;
const PAGE_VARIANTS = 200;

export interface PickedItem {
  readonly product: ErpRecord;
  readonly variant: ErpRecord | null;
  readonly quantity?: number | undefined;
}

export type StockLookup = ReadonlyMap<string, number> | Readonly<Record<string, number>>;

export function lookupStock(source: StockLookup | undefined, id: string): number | undefined {
  if (!source || !id) return undefined;
  if (typeof (source as ReadonlyMap<string, number>).get === 'function') {
    return (source as ReadonlyMap<string, number>).get(id);
  }
  const value = (source as Readonly<Record<string, number>>)[id];
  return typeof value === 'number' ? value : undefined;
}

export function usePosCategories() {
  return useErpResource('entity:Category:pos-filter', (signal) =>
    loadPosCategories(INLINE_CATEGORIES + 1, signal),
  );
}

export function usePageVariants(products: readonly ErpRecord[]) {
  const ids = products.map((p) => String(p.id ?? '')).filter(Boolean);
  const page = useErpResource(
    ids.length > 0 ? `entity:ProductVariant:pos-page:${ids.join(',')}` : null,
    (signal) => loadPageVariants(ids, PAGE_VARIANTS, signal),
  );
  const items = page.data?.items;
  const complete = !!items && !page.loading && (page.data?.total ?? items.length) <= items.length;
  const seenIds = new Set(
    (items ?? [])
      .filter((v) => v['is_active'] !== false)
      .map((v) => String(v['product_id'] ?? '')),
  );
  return {
    exact: (productId: string): readonly ErpRecord[] | undefined =>
      complete
        ? items.filter((v) => v['product_id'] === productId && v['is_active'] !== false)
        : undefined,
    hasAny: (productId: string): boolean => seenIds.has(productId),
  };
}

