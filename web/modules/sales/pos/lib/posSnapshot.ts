import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type { ErpRecord } from '@erp/kit/entity';
import { catalogPacks } from '@erp/kit/itemUnits';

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
  /** When the whole catalog was last read, rather than the pages the till happened to show. */
  readonly completeAt?: string | undefined;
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

const POS_SNAPSHOT_MEMORY_TOKEN =
  createRuntimeToken<Map<string, StoredSnapshot>>('erp:pos-snapshot-memory');

function memoryFor(
  runtime: AppRuntime = currentAppRuntime(),
): Map<string, StoredSnapshot> | undefined {
  return runtime.get(POS_SNAPSHOT_MEMORY_TOKEN, () => new Map());
}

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

async function readRecord(
  key: string,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<StoredSnapshot | null> {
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
  return memoryFor(runtime)?.get(key) ?? null;
}

/** Reads, changes and writes one record in a single transaction, so two updates never lose each other. */
async function updateRecord(
  key: string,
  change: (existing: StoredSnapshot) => StoredSnapshot,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<void> {
  const memory = memoryFor(runtime);
  if (memory) memory.set(key, change(memory.get(key) ?? { key }));
  if (!hasIdb()) return;
  let db: IDBDatabase | undefined;
  try {
    const opened = await openSnapshotDb();
    db = opened;
    await new Promise<void>((resolve, reject) => {
      const tx = opened.transaction(STORE, 'readwrite');
      const store = tx.objectStore(STORE);
      const read = store.get(key);
      read.onsuccess = () => {
        const next = change((read.result as StoredSnapshot | undefined) ?? { key });
        store.put(next);
        memory?.set(key, next);
      };
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error ?? new Error('Failed to write POS snapshot.'));
      tx.onabort = () => reject(tx.error ?? new Error('POS snapshot write was interrupted.'));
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
  runtime: AppRuntime = currentAppRuntime(),
): Promise<void> {
  await updateRecord(scopeKey(scope), (existing) => ({ ...existing, meta }), runtime);
}

const EMPTY_CATALOG: PosSnapshotCatalog = {
  products: [],
  variants: [],
  categories: [],
  customers: [],
  syncedAt: '',
};

function mergeById(
  base: readonly ErpRecord[],
  incoming: readonly ErpRecord[] | undefined,
): readonly ErpRecord[] {
  if (!incoming || incoming.length === 0) return base;
  const map = new Map<string, ErpRecord>();
  for (const row of [...base, ...incoming]) {
    const id = String(row.id ?? '');
    if (id) map.set(id, row);
  }
  return [...map.values()];
}

/** Adds what a screen just read to what is kept. */
export async function mergePosSnapshotCatalog(
  scope: PosSnapshotKey,
  partial: Partial<Omit<PosSnapshotCatalog, 'syncedAt' | 'completeAt'>>,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<void> {
  await updateRecord(
    scopeKey(scope),
    (existing) => {
      const prev = existing.catalog ?? EMPTY_CATALOG;
      return {
        ...existing,
        catalog: {
          ...prev,
          products: mergeById(prev.products, partial.products),
          variants: mergeById(prev.variants, partial.variants),
          categories:
            partial.categories && partial.categories.length > 0
              ? partial.categories
              : prev.categories,
          customers: mergeById(prev.customers, partial.customers),
          syncedAt: new Date().toISOString(),
        },
      };
    },
    runtime,
  );
}

/** Swaps in a catalog read whole, so what the shop stopped selling goes too. */
export async function replacePosSnapshotCatalog(
  scope: PosSnapshotKey,
  whole: Pick<PosSnapshotCatalog, 'products' | 'variants' | 'categories'>,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<void> {
  const now = new Date().toISOString();
  await updateRecord(
    scopeKey(scope),
    (existing) => ({
      ...existing,
      catalog: { ...(existing.catalog ?? EMPTY_CATALOG), ...whole, syncedAt: now, completeAt: now },
    }),
    runtime,
  );
}

export async function readPosSnapshot(
  scope: PosSnapshotKey,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<StoredSnapshot | null> {
  return readRecord(scopeKey(scope), runtime);
}

export async function clearPosSnapshot(
  scope: PosSnapshotKey,
  runtime: AppRuntime = currentAppRuntime(),
): Promise<void> {
  const key = scopeKey(scope);
  memoryFor(runtime)?.delete(key);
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

/** Every code printed on a product or variant that a scan may read. */
function barcodesOf(row: ErpRecord): string[] {
  const more = row['barcodes'];
  return [row['barcode'], row['ean'], row['upc'], ...(Array.isArray(more) ? more : [])]
    .map((code) =>
      String(code ?? '')
        .trim()
        .toLowerCase(),
    )
    .filter(Boolean);
}

const lower = (value: unknown): string =>
  String(value ?? '')
    .trim()
    .toLowerCase();

export function searchSnapshotProducts(
  catalog: PosSnapshotCatalog | undefined,
  query: string,
  categoryId?: string,
): ErpRecord[] {
  if (!catalog) return [];
  const q = lower(query);
  const cat = categoryId?.trim() ?? '';
  return catalog.products
    .filter((product) => {
      if (product['available_in_pos'] === false) return false;
      if (cat && String(product['category_id'] ?? '') !== cat) return false;
      if (!q) return true;
      return (
        lower(product['name']).includes(q) ||
        lower(product['sku']).includes(q) ||
        barcodesOf(product).some((code) => code.includes(q))
      );
    })
    .sort((a, b) => String(a['name'] ?? '').localeCompare(String(b['name'] ?? '')));
}

/** What a code names, in the server's order: a barcode, then a SKU or scale number. */
export function lookupSnapshotBarcode(
  catalog: PosSnapshotCatalog | undefined,
  code: string,
): {
  readonly product: ErpRecord;
  readonly variant: ErpRecord | null;
  /** The pack whose barcode it is. */
  readonly pack?: { readonly name: string; readonly units: number } | undefined;
} | null {
  const clean = lower(code);
  if (!catalog || !clean) return null;
  const parentOf = (variant: ErpRecord) =>
    catalog.products.find((p) => String(p.id ?? '') === String(variant['product_id'] ?? ''));
  const named = (row: ErpRecord) =>
    lower(row['sku']) === clean ||
    (row['scale_number'] != null && lower(row['scale_number']) === clean);
  const packCoded = (row: ErpRecord) =>
    catalogPacks(row).find((pack) => lower(pack.barcode) === clean);
  const coded = (row: ErpRecord) => barcodesOf(row).includes(clean) || packCoded(row) !== undefined;
  for (const matches of [coded, named]) {
    for (const variant of catalog.variants) {
      const product = matches(variant) ? parentOf(variant) : undefined;
      if (product) return { product, variant, pack: packCoded(variant) };
    }
    const product = catalog.products.find(matches);
    if (product) return { product, variant: null, pack: packCoded(product) };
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

export function resetPosSnapshotFallbackForTests(runtime: AppRuntime = currentAppRuntime()): void {
  memoryFor(runtime)?.clear();
}
