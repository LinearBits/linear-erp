import { useCallback, useEffect, useSyncExternalStore } from 'react';
import { createModuleStateStore } from '@/lib/persistence/moduleState';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { useErpSession } from '@erp/hooks/useErpSession';
import {
  parseSavedPivots,
  SAVED_PIVOTS_PREFIX,
  savedPivotsKey,
  serializeSavedPivots,
  type SavedPivot,
} from './lib/savedPivots';

const ERP_REPORTS_CLOUD_EXTENSION = 'erp-reports';
const stateStore = createModuleStateStore(ERP_REPORTS_CLOUD_EXTENSION);

function cloudPivotKey(tenantId: string, companyId: string): string {
  return `pivots.${tenantId || 'personal'}.${companyId || 'default'}`;
}

/**
 * The viewer's saved pivots for the open workspace and company, kept in this
 * browser. Tabs stay in step through the `storage` event.
 */

const NONE: readonly SavedPivot[] = [];
const cache = new Map<string, { raw: string | null; list: readonly SavedPivot[] }>();
const listeners = new Set<() => void>();

function readStored(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function snapshot(key: string): readonly SavedPivot[] {
  const raw = readStored(key);
  const hit = cache.get(key);
  if (hit && hit.raw === raw) return hit.list;
  const list = parseSavedPivots(raw);
  cache.set(key, { raw, list });
  return list;
}

let listeningStorage = false;

function handleStorageEvent(event: StorageEvent): void {
  if (!event.key?.startsWith(SAVED_PIVOTS_PREFIX)) return;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  if (!listeningStorage && typeof window !== 'undefined') {
    window.addEventListener('storage', handleStorageEvent);
    listeningStorage = true;
  }
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0 && listeningStorage && typeof window !== 'undefined') {
      window.removeEventListener('storage', handleStorageEvent);
      listeningStorage = false;
    }
  };
}

export function useSavedPivots(): readonly [
  readonly SavedPivot[],
  (change: (list: readonly SavedPivot[]) => readonly SavedPivot[]) => void,
] {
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
      const localList = snapshot(targetKey);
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
        cache.set(targetKey, { raw, list: merged });
      } catch {
        cache.set(targetKey, { raw: readStored(targetKey), list: merged });
      }
      for (const listener of listeners) listener();
    });
  }, [cloudKey, tenantId, companyId]);

  const list = useSyncExternalStore(
    subscribe,
    () => snapshot(key),
    () => NONE,
  );
  const update = useCallback(
    (change: (list: readonly SavedPivot[]) => readonly SavedPivot[]) => {
      const next = change(snapshot(key));
      const raw = serializeSavedPivots(next);
      try {
        window.localStorage.setItem(key, raw);
        cache.set(key, { raw, list: next });
      } catch {
        // Private mode or a full quota: keep the change for this tab only.
        cache.set(key, { raw: readStored(key), list: next });
      }
      stateStore.scheduleWrite(cloudKey, next);
      for (const listener of listeners) listener();
    },
    [key, cloudKey],
  );
  return [list, update] as const;
}
