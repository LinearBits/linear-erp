import { useCallback, useEffect, useSyncExternalStore } from 'react';
import { createModuleStateStore } from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { useErpSession } from '@erp/hooks/useErpSession';
import {
  parseSavedPivots,
  SAVED_PIVOTS_PREFIX,
  savedPivotsKey,
  serializeSavedPivots,
  type SavedPivot,
} from '../lib/savedPivots';

const ERP_REPORTS_CLOUD_EXTENSION = 'erp-reports';
const stateStore = createModuleStateStore(ERP_REPORTS_CLOUD_EXTENSION);

function cloudPivotKey(tenantId: string, companyId: string): string {
  return `pivots.${tenantId || 'personal'}.${companyId || 'default'}`;
}

interface SavedPivotsStore {
  readonly cache: Map<string, { raw: string | null; list: readonly SavedPivot[] }>;
  readonly listeners: Set<() => void>;
  listeningStorage: boolean;
  readonly onStorage: (event: StorageEvent) => void;
}

const NONE: readonly SavedPivot[] = [];
const SAVED_PIVOTS_TOKEN = createRuntimeToken<SavedPivotsStore>('erp:saved-pivots');

function getStore(runtime: AppRuntime): SavedPivotsStore {
  return runtime.get(SAVED_PIVOTS_TOKEN, (rt) => {
    const store: SavedPivotsStore = {
      cache: new Map(),
      listeners: new Set(),
      listeningStorage: false,
      onStorage: (event: StorageEvent) => {
        if (!event.key?.startsWith(SAVED_PIVOTS_PREFIX)) return;
        for (const listener of store.listeners) listener();
      },
    };
    rt.onAccountReset(() => {
      store.cache.clear();
      for (const listener of store.listeners) listener();
    });
    return store;
  });
}

function readStored(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function snapshot(store: SavedPivotsStore, key: string): readonly SavedPivot[] {
  const raw = readStored(key);
  const hit = store.cache.get(key);
  if (hit && hit.raw === raw) return hit.list;
  const list = parseSavedPivots(raw);
  store.cache.set(key, { raw, list });
  return list;
}

/**
 * The viewer's saved pivots for the open workspace and company, cached in this
 * browser and synced across devices via `createModuleStateStore`. Tabs stay in
 * step through the `storage` event.
 */
export function useSavedPivots(): readonly [
  readonly SavedPivot[],
  (change: (list: readonly SavedPivot[]) => readonly SavedPivot[]) => void,
] {
  const runtime = useAppRuntime();
  const store = getStore(runtime);
  const session = useErpSession();
  const accountId = useSyncExternalStore(
    subscribeAccountSession,
    () => currentAccountSession().accountId,
    () => null,
  );
  const tenantId = session.status === 'idle' ? '' : session.selection.tenantId;
  const companyId = session.status === 'idle' ? '' : (session.selection.companyId ?? '');
  const key = savedPivotsKey(tenantId, companyId, accountId);
  const cloudKey = cloudPivotKey(tenantId, companyId);

  useEffect(() => {
    return stateStore.hydrate<unknown>(cloudKey, (remote, hydratedAccountId) => {
      const targetKey = savedPivotsKey(tenantId, companyId, hydratedAccountId);
      const remoteList = parseSavedPivots(
        typeof remote === 'string' ? remote : JSON.stringify(remote),
      );
      if (remoteList.length === 0) return;
      const localList = snapshot(store, targetKey);
      const byId = new Map<string, SavedPivot>();
      for (const item of [...remoteList, ...localList]) {
        const prev = byId.get(item.id);
        if (!prev || item.savedAt >= prev.savedAt) {
          byId.set(item.id, item);
        }
      }
      const merged = parseSavedPivots(serializeSavedPivots([...byId.values()]));
      const raw = serializeSavedPivots(merged);
      if (raw === readStored(targetKey)) return;
      try {
        window.localStorage.setItem(targetKey, raw);
        store.cache.set(targetKey, { raw, list: merged });
      } catch {
        store.cache.set(targetKey, { raw: readStored(targetKey), list: merged });
      }
      for (const listener of store.listeners) listener();
    });
  }, [store, cloudKey, tenantId, companyId]);

  const subscribe = useCallback(
    (listener: () => void) => {
      store.listeners.add(listener);
      if (!store.listeningStorage && typeof window !== 'undefined') {
        window.addEventListener('storage', store.onStorage);
        store.listeningStorage = true;
      }
      return () => {
        store.listeners.delete(listener);
        if (store.listeners.size === 0 && store.listeningStorage && typeof window !== 'undefined') {
          window.removeEventListener('storage', store.onStorage);
          store.listeningStorage = false;
        }
      };
    },
    [store],
  );

  const list = useSyncExternalStore(
    subscribe,
    () => snapshot(store, key),
    () => NONE,
  );
  const update = useCallback(
    (change: (list: readonly SavedPivot[]) => readonly SavedPivot[]) => {
      const next = change(snapshot(store, key));
      const raw = serializeSavedPivots(next);
      try {
        window.localStorage.setItem(key, raw);
        store.cache.set(key, { raw, list: next });
      } catch {
        // Private mode or a full quota: keep the change for this tab only.
        store.cache.set(key, { raw: readStored(key), list: next });
      }
      stateStore.scheduleWrite(cloudKey, next);
      for (const listener of store.listeners) listener();
    },
    [store, key, cloudKey],
  );
  return [list, update] as const;
}
