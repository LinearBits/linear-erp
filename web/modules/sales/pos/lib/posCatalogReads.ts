import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { currentSelection } from '@erp-platform/api/session';
import { isLikelyOfflineError } from './offlineQueue';
import {
  mergePosSnapshotCatalog,
  readPosSnapshot,
  replacePosSnapshotCatalog,
  searchSnapshotProducts,
  type PosSnapshotKey,
} from './posSnapshot';

export const POS_PRODUCT_FIELDS = [
  'id',
  'name',
  'sku',
  'barcode',
  'barcodes',
  'ean',
  'upc',
  'scale_number',
  'price',
  'tax_rate',
  'tax_category',
  'category_id',
  'available_in_pos',
  'image_url',
  'unit_of_measure',
  'packaging',
  'track_inventory',
  'description',
  'requires_age_verification',
  'min_age',
  'track_serial_numbers',
  'track_batches',
];

export const POS_VARIANT_FIELDS = [
  'id',
  'product_id',
  'name',
  'sku',
  'barcode',
  'barcodes',
  'scale_number',
  'price',
  'tax_rate',
  'tax_category',
  'packaging',
  'additional_packages',
  'is_active',
  'track_serial_numbers',
  'track_batches',
];

export function sharedSnapshotScope(): PosSnapshotKey | null {
  const sel = currentSelection();
  if (!sel?.tenantId) return null;
  return { tenantId: sel.tenantId, companyId: sel.companyId ?? '', registerId: 'shared' };
}

const DOWNLOAD_PAGE = 200;
/** 100,000 rows: past that a shop needs more than a browser's copy of its catalog. */
const DOWNLOAD_PAGES = 500;

async function readWhole(
  entity: string,
  filter: Readonly<Record<string, unknown>>,
  fields: readonly string[],
  signal: AbortSignal,
): Promise<readonly ErpRecord[]> {
  const rows = new Map<string, ErpRecord>();
  for (let page = 1; page <= DOWNLOAD_PAGES; page += 1) {
    const res = await listEntities(entity, {
      filter,
      sort: 'id',
      page,
      size: DOWNLOAD_PAGE,
      fields: [...fields],
      countMode: 'pending',
      signal,
    });
    for (const row of res.items) rows.set(String(row.id ?? ''), row);
    if (!res.hasMore || res.items.length === 0) break;
  }
  return [...rows.values()];
}

/** How old the kept catalog may be before a till with a connection reads it again. */
export const CATALOG_REFRESH_MS = 30 * 60_000;

/**
 * Keeps everything this till can sell on the device, so a connection lost at
 * any moment finds all of it here, not only the pages somebody opened. A read
 * that fails part-way changes nothing.
 */
export async function downloadPosCatalog(signal: AbortSignal): Promise<boolean> {
  const scope = sharedSnapshotScope();
  if (!scope) return false;
  const kept = (await readPosSnapshot(scope))?.catalog?.completeAt;
  if (kept && Math.abs(Date.now() - Date.parse(kept)) < CATALOG_REFRESH_MS) return false;
  const products = await readWhole(
    'Product',
    { is_active: true, available_in_pos: true },
    POS_PRODUCT_FIELDS,
    signal,
  );
  const variants = await readWhole(
    'ProductVariant',
    { is_active: true },
    POS_VARIANT_FIELDS,
    signal,
  );
  const categories = await readWhole(
    'Category',
    { is_active: true },
    ['id', 'name', 'parent_id'],
    signal,
  );
  if (signal.aborted) return false;
  await replacePosSnapshotCatalog(scope, {
    products,
    variants,
    categories: [...categories].sort((a, b) =>
      String(a['name'] ?? '').localeCompare(String(b['name'] ?? '')),
    ),
  });
  return true;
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
      if (snap?.catalog && (snap.catalog.categories.length > 0 || snap.catalog.completeAt)) {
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
  readonly pinned?: boolean | undefined;
  readonly pinnedIds?: readonly string[] | undefined;
  readonly page: number;
  readonly pageSize: number;
  readonly signal?: AbortSignal | undefined;
}) {
  const scope = sharedSnapshotScope();
  const {
    query,
    category,
    often,
    oftenSold,
    pinned,
    pinnedIds = [],
    page,
    pageSize,
    signal,
  } = input;
  const subsetIds = pinned ? pinnedIds : often ? oftenSold : null;
  if (subsetIds && subsetIds.length === 0 && !query) {
    return { items: [], total: 0, hasMore: false };
  }
  try {
    const res = await listEntities('Product', {
      ...(query ? { q: query, searchFields: ['name', 'sku', 'barcode'] } : {}),
      filter: {
        is_active: true,
        available_in_pos: true,
        ...(query || !category
          ? {}
          : subsetIds
            ? { id: { $in: subsetIds } }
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
          subsetIds || query ? undefined : category,
        );
        const filtered =
          subsetIds && !query
            ? matched.filter((p) => subsetIds.includes(String(p.id ?? '')))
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
