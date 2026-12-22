import type { ErpRecord } from '@erp/kit/entity';

/**
 * Durable IndexedDB snapshot for a paired POS register, scoped strictly by
 * `tenantId:companyId:registerId`. Caches non-sensitive catalog, category,
 * variant, tax, company receipt-header, and display-only cashier roster data
 * (never PIN hashes or bearer tokens) so barcode lookup, browsing, pricing
 * fallback, and offline receipt headers keep working when the server is unreachable.
 */

export interface PosSnapshotKey {
  readonly tenantId: string;
  readonly companyId: string;
  readonly registerId: string;
}

export interface PosSnapshotCashier {
  readonly id: string;
  readonly name: string;
  readonly badgeId?: string | undefined;
}

export interface PosSnapshotMeta {
  readonly deviceId: string;
  readonly registerId: string;
  readonly registerName: string;
  readonly warehouseId: string;
  readonly tenantId: string;
  readonly companyId: string;
  readonly storeName?: string | undefined;
  readonly taxId?: string | undefined;
  readonly address?: string | undefined;
  readonly phone?: string | undefined;
  readonly currency?: string | undefined;
  readonly timezone?: string | undefined;
  readonly pricesIncludeTax?: boolean | undefined;
  readonly defaultTaxRate?: number | undefined;
  readonly acceptedTenders?: readonly string[] | undefined;
  readonly cashiers?: readonly PosSnapshotCashier[] | undefined;
  readonly syncedAt: string;
}

export interface PosSnapshotCatalog {
  readonly products: readonly ErpRecord[];
  readonly variants: readonly ErpRecord[];
  readonly categories: readonly ErpRecord[];
  readonly customers: readonly ErpRecord[];
  readonly syncedAt: string;
}

interface StoredSnapshot {
  readonly key: string;
  readonly meta?: PosSnapshotMeta | undefined;
  readonly catalog?: PosSnapshotCatalog | undefined;
}

const DB_NAME = 'linearbits-pos-snapshot';
const DB_VERSION = 1;
const STORE = 'snapshots';

function scopeKey(scope: PosSnapshotKey): string {
  return `${scope.tenantId}:${scope.companyId}:${scope.registerId}`;
}

function hasIdb(): boolean {
  return typeof indexedDB !== 'undefined' && typeof indexedDB.open === 'function';
}

const memoryFallback = new Map<string, StoredSnapshot>();

function openSnapshotDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE)) {
        db.createObjectStore(STORE, { keyPath: 'key' });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('Could not open POS snapshot database.'));
  });
}

async function readRecord(key: string): Promise<StoredSnapshot | null> {
  if (hasIdb()) {
    let db: IDBDatabase | undefined;
    try {
      db = await openSnapshotDb();
      const row = await new Promise<StoredSnapshot | undefined>((resolve, reject) => {
        const tx = db!.transaction(STORE, 'readonly');
        const req = tx.objectStore(STORE).get(key);
        req.onsuccess = () => resolve(req.result as StoredSnapshot | undefined);
        req.onerror = () => reject(req.error ?? new Error('Failed to read POS snapshot.'));
      });
      if (row) return row;
    } catch {
      // Fall through to in-memory fallback.
    } finally {
      db?.close();
    }
  }
  return memoryFallback.get(key) ?? null;
}

async function writeRecord(record: StoredSnapshot): Promise<void> {
  memoryFallback.set(record.key, record);
  if (!hasIdb()) return;
  let db: IDBDatabase | undefined;
  try {
    db = await openSnapshotDb();
    await new Promise<void>((resolve, reject) => {
      const tx = db!.transaction(STORE, 'readwrite');
      tx.objectStore(STORE).put(record);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error('Failed to write POS snapshot.'));
    });
  } catch {
    // Best-effort cache; keep the in-memory copy and never block live sales.
  } finally {
    db?.close();
  }
}

export async function savePosSnapshotMeta(
  scope: PosSnapshotKey,
  meta: PosSnapshotMeta,
): Promise<void> {
  const key = scopeKey(scope);
  const existing = (await readRecord(key)) ?? { key };
  await writeRecord({ ...existing, key, meta });
}

export async function mergePosSnapshotCatalog(
  scope: PosSnapshotKey,
  partial: Partial<Omit<PosSnapshotCatalog, 'syncedAt'>>,
): Promise<void> {
  const key = scopeKey(scope);
  const existing = (await readRecord(key)) ?? { key };
  const prev = existing.catalog ?? {
    products: [],
    variants: [],
    categories: [],
    customers: [],
    syncedAt: '',
  };
  const mergeById = (base: readonly ErpRecord[], incoming?: readonly ErpRecord[]) => {
    if (!incoming || incoming.length === 0) return base;
    const map = new Map<string, ErpRecord>();
    for (const row of base) {
      const id = String(row.id ?? '');
      if (id) map.set(id, row);
    }
    for (const row of incoming) {
      const id = String(row.id ?? '');
      if (id) map.set(id, row);
    }
    return [...map.values()];
  };
  await writeRecord({
    ...existing,
    key,
    catalog: {
      products: mergeById(prev.products, partial.products),
      variants: mergeById(prev.variants, partial.variants),
      categories:
        partial.categories && partial.categories.length > 0 ? partial.categories : prev.categories,
      customers: mergeById(prev.customers, partial.customers),
      syncedAt: new Date().toISOString(),
    },
  });
}

export async function readPosSnapshot(scope: PosSnapshotKey): Promise<StoredSnapshot | null> {
  return readRecord(scopeKey(scope));
}

export async function clearPosSnapshot(scope: PosSnapshotKey): Promise<void> {
  const key = scopeKey(scope);
  memoryFallback.delete(key);
  if (!hasIdb()) return;
  let db: IDBDatabase | undefined;
  try {
    db = await openSnapshotDb();
    await new Promise<void>((resolve, reject) => {
      const tx = db!.transaction(STORE, 'readwrite');
      tx.objectStore(STORE).delete(key);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error('Failed to clear POS snapshot.'));
    });
  } catch {
    // Ignore storage cleanup failures.
  } finally {
    db?.close();
  }
}

export function searchSnapshotProducts(
  catalog: PosSnapshotCatalog | undefined,
  query: string,
  categoryId?: string,
): ErpRecord[] {
  if (!catalog) return [];
  const q = query.trim().toLowerCase();
  const cat = categoryId?.trim() ?? '';
  return catalog.products.filter((product) => {
    if (product['available_in_pos'] === false) return false;
    if (cat && String(product['category_id'] ?? '') !== cat) return false;
    if (!q) return true;
    const name = String(product['name'] ?? '').toLowerCase();
    const sku = String(product['sku'] ?? '').toLowerCase();
    const barcode = String(product['barcode'] ?? '').toLowerCase();
    return name.includes(q) || sku.includes(q) || barcode.includes(q);
  });
}

export function lookupSnapshotBarcode(
  catalog: PosSnapshotCatalog | undefined,
  code: string,
): { readonly product: ErpRecord; readonly variant: ErpRecord | null } | null {
  const clean = code.trim().toLowerCase();
  if (!catalog || !clean) return null;
  for (const variant of catalog.variants) {
    const vBarcode = String(variant['barcode'] ?? '')
      .trim()
      .toLowerCase();
    const vSku = String(variant['sku'] ?? '')
      .trim()
      .toLowerCase();
    if (vBarcode === clean || vSku === clean) {
      const product = catalog.products.find(
        (p) => String(p.id ?? '') === String(variant['product_id'] ?? ''),
      );
      if (product) return { product, variant };
    }
  }
  for (const product of catalog.products) {
    const barcode = String(product['barcode'] ?? '')
      .trim()
      .toLowerCase();
    const sku = String(product['sku'] ?? '')
      .trim()
      .toLowerCase();
    if (barcode === clean || sku === clean) return { product, variant: null };
  }
  return null;
}

const OFFLINE_RECEIPT_SEQ_PREFIX = 'linearbits:pos:offline-receipt-seq:';

/**
 * Generates a deterministic, human-readable provisional receipt number for a
 * sale queued while offline so thermal/browser receipts can print immediately
 * and remain traceable until the server assigns its canonical invoice number.
 */
export function nextOfflineReceiptNumber(registerId: string, idempotencyKey: string): string {
  const regShort =
    registerId
      .replace(/[^a-zA-Z0-9]/g, '')
      .slice(0, 4)
      .toUpperCase() || 'POS';
  const keyShort =
    idempotencyKey
      .replace(/[^a-zA-Z0-9]/g, '')
      .slice(-4)
      .toUpperCase() || '0000';
  let seq = 1;
  try {
    const storageKey = `${OFFLINE_RECEIPT_SEQ_PREFIX}${registerId}`;
    const prev = Number(globalThis.localStorage.getItem(storageKey) ?? '0');
    seq = Number.isFinite(prev) && prev >= 0 ? Math.floor(prev) + 1 : 1;
    globalThis.localStorage.setItem(storageKey, String(seq));
  } catch {
    // Private/restricted storage falls back to seq 1 + unique idempotency suffix.
  }
  return `OFF-${regShort}-${String(seq).padStart(4, '0')}-${keyShort}`;
}

export function resetPosSnapshotFallbackForTests(): void {
  memoryFallback.clear();
}
