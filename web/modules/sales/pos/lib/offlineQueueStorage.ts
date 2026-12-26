import { currentSelection, currentSessionOwner } from '@erp-platform/api/session';
import type { KitchenSettlement } from './posHospitalityApi';

type OfflineEntryKind = 'sale' | 'return';
type OfflineEntryStatus = 'pending' | 'syncing' | 'conflict' | 'synced' | 'discarded';

export interface OfflineQueueScope {
  readonly accountId: string;
  readonly tenantId: string;
  readonly companyId: string;
}

export interface OfflineQueueEntry {
  readonly id: string;
  readonly kind: OfflineEntryKind;
  readonly idempotencyKey: string;
  readonly registerId: string;
  readonly sessionId: string;
  readonly saleId?: string | undefined;
  readonly amount: number;
  readonly currency: string;
  readonly summary: string;
  readonly payload: Readonly<Record<string, unknown>>;
  readonly createdAt: string;
  readonly status: OfflineEntryStatus;
  readonly attempts: number;
  readonly lastError?: string | undefined;
  readonly syncedRecordId?: string | undefined;
  readonly syncedNumber?: string | undefined;
  readonly scope?: OfflineQueueScope | undefined;
  readonly storageRevision?: number | undefined;
  /**
   * A hospitality sale's fired tickets and table, settled against the sale once
   * it is booked. `closed` once that is done, or the server refused it for good.
   */
  readonly kitchen?: (KitchenSettlement & { readonly closed?: boolean | undefined }) | undefined;
}

const DB_NAME = 'linearbits-pos-offline';
const DB_VERSION = 1;
const STORE_NAME = 'queue';
const FALLBACK_STORAGE_KEY = 'linearbits:pos:offline-queue';

export function captureOfflineQueueScope(): OfflineQueueScope {
  const accountId = currentSessionOwner();
  const selection = currentSelection();
  if (!accountId || !selection)
    throw new Error('Open a company workspace before saving an offline transaction.');
  return { accountId, tenantId: selection.tenantId, companyId: selection.companyId ?? '' };
}

/** Whether an entry was saved in the current workspace, by any sign-in on this till. */
function inWorkspace(scope: OfflineQueueScope | undefined, current: OfflineQueueScope): boolean {
  return !!scope && scope.tenantId === current.tenantId && scope.companyId === current.companyId;
}

function matchesScope(scope: OfflineQueueScope | undefined, current: OfflineQueueScope): boolean {
  return (
    !!scope &&
    scope.accountId === current.accountId &&
    scope.tenantId === current.tenantId &&
    scope.companyId === current.companyId
  );
}

export function scopeIsCurrent(scope: OfflineQueueScope): boolean {
  try {
    return matchesScope(scope, captureOfflineQueueScope());
  } catch {
    return false;
  }
}

function hasIndexedDb(): boolean {
  return typeof indexedDB !== 'undefined' && typeof indexedDB.open === 'function';
}

function openDb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, DB_VERSION);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        const store = db.createObjectStore(STORE_NAME, { keyPath: 'id' });
        store.createIndex('registerId', 'registerId', { unique: false });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('Could not open offline queue database.'));
  });
}

function readFallbackAll(): OfflineQueueEntry[] {
  try {
    const raw = globalThis.localStorage.getItem(FALLBACK_STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (Array.isArray(parsed)) return parsed as OfflineQueueEntry[];
    throw new Error('Invalid offline queue data');
  } catch (cause) {
    throw new Error('Could not read the saved offline queue.', { cause });
  }
}

function writeFallbackAll(entries: readonly OfflineQueueEntry[]): void {
  try {
    globalThis.localStorage.setItem(FALLBACK_STORAGE_KEY, JSON.stringify(entries));
  } catch (cause) {
    throw new Error(
      'Could not save the offline queue. Keep this sale open and retry when storage is available.',
      { cause },
    );
  }
}

export async function readAllOfflineEntries(): Promise<OfflineQueueEntry[]> {
  let rows: OfflineQueueEntry[];
  if (hasIndexedDb()) {
    let opened: IDBDatabase | undefined;
    try {
      const db = await openDb();
      opened = db;
      rows = await new Promise<OfflineQueueEntry[]>((resolve, reject) => {
        const tx = db.transaction(STORE_NAME, 'readonly');
        const req = tx.objectStore(STORE_NAME).getAll();
        req.onsuccess = () => resolve((req.result as OfflineQueueEntry[]) ?? []);
        req.onerror = () => reject(req.error ?? new Error('Failed to read offline queue.'));
        tx.onabort = () => reject(tx.error ?? new Error('Offline queue read was interrupted.'));
      });
      let fallback: OfflineQueueEntry[] = [];
      try {
        fallback = readFallbackAll();
      } catch {
        /* IndexedDB remains available. */
      }
      if (fallback.length > 0) {
        const merged = new Map(rows.map((entry) => [entry.id, entry]));
        for (const entry of fallback) {
          const primary = merged.get(entry.id);
          if (!primary || (entry.storageRevision ?? 0) > (primary.storageRevision ?? 0))
            merged.set(entry.id, entry);
        }
        rows = [...merged.values()];
      }
    } catch {
      rows = readFallbackAll();
    } finally {
      opened?.close();
    }
  } else {
    rows = readFallbackAll();
  }
  return rows;
}

export async function listOfflineEntries(registerId?: string): Promise<OfflineQueueEntry[]> {
  let scope: OfflineQueueScope;
  try {
    scope = captureOfflineQueueScope();
  } catch {
    return [];
  }
  const rows = await readAllOfflineEntries();
  if (!scopeIsCurrent(scope)) return [];
  return rows
    .filter(
      (entry) =>
        inWorkspace(entry.scope, scope) && (!registerId || entry.registerId === registerId),
    )
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt));
}

export async function putOfflineEntry(entry: OfflineQueueEntry): Promise<OfflineQueueEntry> {
  entry = { ...entry, scope: entry.scope ?? captureOfflineQueueScope() };
  let lastRevision = entry.storageRevision ?? 0;
  try {
    const fallback = readFallbackAll().find((row) => row.id === entry.id);
    lastRevision = Math.max(lastRevision, fallback?.storageRevision ?? 0);
  } catch {
    /* IndexedDB can persist the entry even when localStorage is blocked. */
  }
  if (hasIndexedDb()) {
    let opened: IDBDatabase | undefined;
    try {
      const db = await openDb();
      opened = db;
      await new Promise<void>((resolve, reject) => {
        const tx = db.transaction(STORE_NAME, 'readwrite');
        const store = tx.objectStore(STORE_NAME);
        const previous = store.get(entry.id);
        previous.onsuccess = () => {
          lastRevision = Math.max(
            lastRevision,
            (previous.result as OfflineQueueEntry | undefined)?.storageRevision ?? 0,
          );
          entry = { ...entry, storageRevision: lastRevision + 1 };
          store.put(entry);
        };
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error ?? new Error('Failed to write offline entry.'));
        tx.onabort = () => reject(tx.error ?? new Error('Offline queue write was interrupted.'));
      });
      try {
        const fallback = readFallbackAll();
        if (fallback.some((row) => row.id === entry.id))
          writeFallbackAll(fallback.filter((row) => row.id !== entry.id));
      } catch {
        /* The entry is durably saved in IndexedDB. */
      }
      return entry;
    } catch {
      /* fall through to fallback */
    } finally {
      opened?.close();
    }
  }
  const saved = readFallbackAll();
  const previous = saved.find((row) => row.id === entry.id);
  const all = saved.filter((e) => e.id !== entry.id);
  entry = {
    ...entry,
    storageRevision: Math.max(lastRevision, previous?.storageRevision ?? 0) + 1,
  };
  all.push(entry);
  writeFallbackAll(all);
  return entry;
}

export async function removeOfflineEntry(id: string): Promise<void> {
  let scope: OfflineQueueScope;
  try {
    scope = captureOfflineQueueScope();
  } catch {
    return;
  }
  if (hasIndexedDb()) {
    let opened: IDBDatabase | undefined;
    try {
      const db = await openDb();
      opened = db;
      let blocked = false;
      await new Promise<void>((resolve, reject) => {
        const tx = db.transaction(STORE_NAME, 'readwrite');
        const store = tx.objectStore(STORE_NAME);
        const existing = store.get(id);
        existing.onsuccess = () => {
          const row = existing.result as OfflineQueueEntry | undefined;
          if (row && !inWorkspace(row.scope, scope)) blocked = true;
          else store.delete(id);
        };
        tx.oncomplete = () => resolve();
        tx.onerror = () => reject(tx.error ?? new Error('Failed to remove offline entry.'));
        tx.onabort = () => reject(tx.error ?? new Error('Offline queue deletion was interrupted.'));
      });
      if (blocked) return;
      const fallback = readFallbackAll();
      if (fallback.some((row) => row.id === id && inWorkspace(row.scope, scope)))
        writeFallbackAll(fallback.filter((row) => row.id !== id));
      return;
    } catch {
      /* fall through */
    } finally {
      opened?.close();
    }
  }
  const fallback = readFallbackAll();
  const match = fallback.find((e) => e.id === id);
  if (match && !inWorkspace(match.scope, scope)) return;
  writeFallbackAll(fallback.filter((e) => e.id !== id));
}
