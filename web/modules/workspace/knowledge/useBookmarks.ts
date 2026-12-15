import { useCallback, useEffect, useSyncExternalStore } from 'react';
import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { useErpSession } from '@erp/hooks/useErpSession';
import { BOOKMARKS_PREFIX, bookmarksKey, parseBookmarks, toggleBookmark } from './lib/bookmarks';

const ERP_KNOWLEDGE_CLOUD_EXTENSION = 'erp-knowledge';
const stateStore = createModuleStateStore(ERP_KNOWLEDGE_CLOUD_EXTENSION);

/**
 * The reader's saved articles for the open workspace and company, in this
 * browser; tabs stay in step through the `storage` event.
 */

const NONE: readonly string[] = [];
const cache = new Map<string, { raw: string | null; list: readonly string[] }>();
const listeners = new Set<() => void>();

function localStore(): Storage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

function readLocal(baseKey: string, accountId: string | null): string | null {
  return readAccountLocalItem(localStore(), baseKey, accountId);
}

function snapshot(baseKey: string, accountId: string | null): readonly string[] {
  const key = accountLocalKey(baseKey, accountId);
  const raw = readLocal(baseKey, accountId);
  const hit = cache.get(key);
  if (hit && hit.raw === raw) return hit.list;
  const list = parseBookmarks(raw);
  cache.set(key, { raw, list });
  return list;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  const onStorage = (event: StorageEvent) => {
    if (event.key?.startsWith(BOOKMARKS_PREFIX)) listener();
  };
  window.addEventListener('storage', onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', onStorage);
  };
}

export function useBookmarks(): readonly [readonly string[], (id: string) => void] {
  const session = useErpSession();
  const accountId = useSyncExternalStore(
    subscribeAccountSession,
    () => currentAccountSession().accountId,
    () => null,
  );
  const tenantId = session.status === 'idle' ? '' : session.selection.tenantId;
  const companyId = session.status === 'idle' ? '' : (session.selection.companyId ?? '');
  const baseKey = bookmarksKey(tenantId, companyId);
  const cloudKey = `bookmarks.${tenantId || 'personal'}.${companyId || 'default'}`;

  useEffect(() => {
    return stateStore.hydrate<unknown>(cloudKey, (remote, hydratedAccountId) => {
      const remoteList = parseBookmarks(
        typeof remote === 'string' ? remote : JSON.stringify(remote),
      );
      if (remoteList.length === 0) return;
      const key = accountLocalKey(baseKey, hydratedAccountId);
      const localList = snapshot(baseKey, hydratedAccountId);
      const merged = [...new Set([...localList, ...remoteList])];
      if (merged.length === localList.length) return;
      const raw = JSON.stringify(merged);
      try {
        window.localStorage.setItem(key, raw);
        cache.set(key, { raw, list: merged });
      } catch {
        cache.set(key, { raw: readLocal(baseKey, hydratedAccountId), list: merged });
      }
      for (const listener of listeners) listener();
    });
  }, [baseKey, cloudKey]);

  const list = useSyncExternalStore(
    subscribe,
    () => snapshot(baseKey, accountId),
    () => NONE,
  );
  const toggle = useCallback(
    (id: string) => {
      const key = accountLocalKey(baseKey, accountId);
      const next = toggleBookmark(snapshot(baseKey, accountId), id);
      const raw = JSON.stringify(next);
      try {
        window.localStorage.setItem(key, raw);
        cache.set(key, { raw, list: next });
      } catch {
        // Private mode or a full quota: keep the change for this tab only.
        cache.set(key, { raw: readLocal(baseKey, accountId), list: next });
      }
      stateStore.scheduleWrite(cloudKey, next);
      for (const listener of listeners) listener();
    },
    [baseKey, accountId, cloudKey],
  );
  return [list, toggle] as const;
}
