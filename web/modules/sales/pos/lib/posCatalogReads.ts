import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { currentSelection } from '@erp-platform/api/session';
import { isLikelyOfflineError } from './offlineQueue';
import {
  mergePosSnapshotCatalog,
  readPosSnapshot,
  searchSnapshotProducts,
  type PosSnapshotKey,
} from './posSnapshot';

export const POS_PRODUCT_FIELDS = [
  'id',
  'name',
  'sku',
  'barcode',
  'price',
  'tax_rate',
  'tax_category',
  'category_id',
  'available_in_pos',
  'image_url',
  'unit_of_measure',
];

export const POS_VARIANT_FIELDS = [
  'id',
  'product_id',
  'name',
  'sku',
  'price',
  'tax_rate',
  'tax_category',
  'is_active',
];

export function sharedSnapshotScope(): PosSnapshotKey | null {
  const sel = currentSelection();
  if (!sel?.tenantId) return null;
  return { tenantId: sel.tenantId, companyId: sel.companyId ?? '', registerId: 'shared' };
}

export async function loadPosCategories(maxSize: number, signal?: AbortSignal) {
  const scope = sharedSnapshotScope();
  try {
    const res = await listEntities('Category', {
      filter: { is_active: true },
      sort: 'name',
      size: maxSize,
      fields: ['id', 'name', 'parent_id'],
      signal,
    });
    if (scope && res.items.length > 0) {
      void mergePosSnapshotCatalog(scope, { categories: res.items });
    }
    return res;
  } catch (err) {
    if (scope && isLikelyOfflineError(err)) {
      const snap = await readPosSnapshot(scope);
      if (snap?.catalog?.categories.length) {
        return {
          items: [...snap.catalog.categories],
          total: snap.catalog.categories.length,
          hasMore: false,
        };
      }
    }
    throw err;
  }
}

export async function loadProductVariants(productId: string): Promise<readonly ErpRecord[]> {
  const scope = sharedSnapshotScope();
  try {
    const page = await listEntities('ProductVariant', {
      filter: { product_id: productId, is_active: true },
      size: 50,
      fields: POS_VARIANT_FIELDS,
      countMode: 'pending',
    });
    const active = page.items.filter((v) => v['is_active'] !== false);
    if (scope && active.length > 0) void mergePosSnapshotCatalog(scope, { variants: active });
    return active;
  } catch (err) {
    if (scope && isLikelyOfflineError(err)) {
      const snap = await readPosSnapshot(scope);
      if (snap?.catalog) {
        return snap.catalog.variants.filter(
          (v) => v['product_id'] === productId && v['is_active'] !== false,
        );
      }
    }
    throw err;
  }
}

export async function loadPageVariants(
  ids: readonly string[],
  maxSize: number,
  signal?: AbortSignal,
) {
  const scope = sharedSnapshotScope();
  try {
    const res = await listEntities('ProductVariant', {
      filter: { product_id: { $in: ids }, is_active: true },
      size: maxSize,
      fields: POS_VARIANT_FIELDS,
      signal,
    });
    if (scope && res.items.length > 0) {
      void mergePosSnapshotCatalog(scope, { variants: res.items });
    }
    return res;
  } catch (err) {
    if (scope && isLikelyOfflineError(err)) {
      const snap = await readPosSnapshot(scope);
      if (snap?.catalog) {
        const idSet = new Set(ids);
        const items = snap.catalog.variants.filter(
          (v) => idSet.has(String(v['product_id'] ?? '')) && v['is_active'] !== false,
        );
        return { items, total: items.length, hasMore: false };
      }
    }
    throw err;
  }
}

export async function loadPosProducts(input: {
  readonly query: string;
  readonly category: string;
  readonly often: boolean;
  readonly oftenSold: readonly string[];
  readonly page: number;
  readonly pageSize: number;
  readonly signal?: AbortSignal | undefined;
}) {
  const scope = sharedSnapshotScope();
  const { query, category, often, oftenSold, page, pageSize, signal } = input;
  try {
    const res = await listEntities('Product', {
      ...(query ? { q: query, searchFields: ['name', 'sku', 'barcode'] } : {}),
      filter: {
        is_active: true,
        available_in_pos: true,
        ...(query || !category
          ? {}
          : often
            ? { id: { $in: oftenSold } }
            : { category_id: category }),
      },
      sort: 'name',
      page: page + 1,
      size: pageSize,
      fields: POS_PRODUCT_FIELDS,
      signal,
    });
    if (scope && res.items.length > 0) {
      void mergePosSnapshotCatalog(scope, { products: res.items });
    }
    return res;
  } catch (err) {
    if (scope && isLikelyOfflineError(err)) {
      const snap = await readPosSnapshot(scope);
      if (snap?.catalog?.products.length) {
        const matched = searchSnapshotProducts(
          snap.catalog,
          query,
          often || query ? undefined : category,
        );
        const filtered =
          often && !query
            ? matched.filter((p) => oftenSold.includes(String(p.id ?? '')))
            : matched;
        const start = page * pageSize;
        return {
          items: filtered.slice(start, start + pageSize),
          total: filtered.length,
          hasMore: start + pageSize < filtered.length,
        };
      }
    }
    throw err;
  }
}
