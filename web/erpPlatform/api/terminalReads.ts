import { ErpApiError } from './http';
import { currentSelection, currentSessionOwner, isTerminalSession } from './session';

/**
 * What a paired till last read of its own setup (who may do what, the open
 * till, tax, accepted payments), kept on the device so it can start again and
 * go on selling with no connection. Only a till session keeps anything, per
 * company and cashier. Nothing kept here is money, a sign-in, or a customer.
 */

const DB_NAME = 'linearbits-pos-reads';
const STORE = 'reads';

/** Setup calls a till cannot open without. */
const KEPT_FUNCTIONS: ReadonlySet<string> = new Set([
  'getPosFeatureSwitches',
  'getPosTerminalConfig',
  'getPosInitData',
  'getSaleTaxRates',
  'listSalespeople',
  'resolvePosRegisterContext',
]);

export const keptFunction = (name: string): boolean => KEPT_FUNCTIONS.has(name);

const unreachable = (err: unknown): boolean =>
  err instanceof ErpApiError && [0, 408, 502, 503, 504].includes(err.status);

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => req.result.createObjectStore(STORE);
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error ?? new Error('Could not open the saved till setup.'));
  });
}

async function withStore<T>(
  mode: IDBTransactionMode,
  use: (store: IDBObjectStore) => IDBRequest<T> | null,
): Promise<T | undefined> {
  if (typeof indexedDB === 'undefined') return undefined;
  const db = await open();
  try {
    return await new Promise<T | undefined>((resolve, reject) => {
      const tx = db.transaction(STORE, mode);
      const req = use(tx.objectStore(STORE));
      tx.oncomplete = () => resolve(req?.result);
      tx.onerror = () => reject(tx.error ?? new Error('The saved till setup failed.'));
      tx.onabort = () => reject(tx.error ?? new Error('The saved till setup was interrupted.'));
    });
  } finally {
    db.close();
  }
}

/** Runs a read and keeps its answer; with the server out of reach, answers with the one kept last. */
export async function keptRead<T>(name: string, load: () => Promise<T>): Promise<T> {
  const selection = currentSelection();
  if (!isTerminalSession() || !selection) return load();
  const key = [selection.tenantId, selection.companyId ?? '', currentSessionOwner(), name].join(
    '|',
  );
  try {
    const value = await load();
    await withStore('readwrite', (store) => store.put({ value }, key)).catch(() => undefined);
    return value;
  } catch (err) {
    if (!unreachable(err)) throw err;
    const kept = (await withStore('readonly', (store) => store.get(key)).catch(() => undefined)) as
      | { readonly value: T }
      | undefined;
    if (!kept) throw err;
    return kept.value;
  }
}

/** Forgets everything kept for a workspace: the till was unpaired. */
export async function forgetKeptReads(tenantId: string): Promise<void> {
  await withStore('readwrite', (store) => {
    store.delete(IDBKeyRange.bound(`${tenantId}|`, `${tenantId}|\uffff`));
    return null;
  }).catch(() => undefined);
}
