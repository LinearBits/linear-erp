import { useCallback, useEffect, useSyncExternalStore } from 'react';
import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { useErpSession } from '@erp/hooks/useErpSession';
import { BOOKMARKS_PREFIX, bookmarksKey, parseBookmarks, toggleBookmark } from '../lib/bookmarks';

const ERP_KNOWLEDGE_CLOUD_EXTENSION = 'erp-knowledge';
const stateStore = createModuleStateStore(ERP_KNOWLEDGE_CLOUD_EXTENSION);

interface BookmarksStore {
  readonly cache: Map<string, { raw: string | null; list: readonly string[] }>;
  readonly listeners: Set<() => void>;
}

const NONE: readonly string[] = [];
const BOOKMARKS_TOKEN = createRuntimeToken<BookmarksStore>('erp:knowledge-bookmarks');

function getStore(runtime: AppRuntime): BookmarksStore {
  return runtime.get(BOOKMARKS_TOKEN, (rt) => {
    const store: BookmarksStore = { cache: new Map(), listeners: new Set() };
    rt.onAccountReset(() => {
      store.cache.clear();
      for (const listener of store.listeners) listener();
    });
    return store;
  });
}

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

function snapshot(
  store: BookmarksStore,
  baseKey: string,
  accountId: string | null,
): readonly string[] {
  const key = accountLocalKey(baseKey, accountId);
  const raw = readLocal(baseKey, accountId);
  const hit = store.cache.get(key);
  if (hit && hit.raw === raw) return hit.list;
  const list = parseBookmarks(raw);
  store.cache.set(key, { raw, list });
  return list;
}

/**
 * The reader's saved articles for the open workspace and company, in this
 * browser; tabs stay in step through the `storage` event.
 */
export function useBookmarks(): readonly [readonly string[], (id: string) => void] {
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
  const baseKey = bookmarksKey(tenantId, companyId);
  const cloudKey = `bookmarks.${tenantId || 'personal'}.${companyId || 'default'}`;

  useEffect(() => {
    return stateStore.hydrate<unknown>(cloudKey, (remote, hydratedAccountId) => {
      const remoteList = parseBookmarks(
        typeof remote === 'string' ? remote : JSON.stringify(remote),
      );
      if (remoteList.length === 0) return;
      const key = accountLocalKey(baseKey, hydratedAccountId);
      const localList = snapshot(store, baseKey, hydratedAccountId);
      const merged = [...new Set([...localList, ...remoteList])];
      if (merged.length === localList.length) return;
      const raw = JSON.stringify(merged);
      try {
        window.localStorage.setItem(key, raw);
        store.cache.set(key, { raw, list: merged });
      } catch {
        store.cache.set(key, { raw: readLocal(baseKey, hydratedAccountId), list: merged });
      }
      for (const listener of store.listeners) listener();
    });
  }, [store, baseKey, cloudKey]);

  const subscribe = useCallback(
    (listener: () => void) => {
      store.listeners.add(listener);
      const onStorage = (event: StorageEvent) => {
        if (event.key?.startsWith(BOOKMARKS_PREFIX)) listener();
      };
      window.addEventListener('storage', onStorage);
      return () => {
        store.listeners.delete(listener);
        window.removeEventListener('storage', onStorage);
      };
    },
    [store],
  );

  const list = useSyncExternalStore(
    subscribe,
    () => snapshot(store, baseKey, accountId),
    () => NONE,
  );
  const toggle = useCallback(
    (id: string) => {
      const key = accountLocalKey(baseKey, accountId);
      const next = toggleBookmark(snapshot(store, baseKey, accountId), id);
      const raw = JSON.stringify(next);
      try {
        window.localStorage.setItem(key, raw);
        store.cache.set(key, { raw, list: next });
      } catch {
        // Private mode or a full quota: keep the change for this tab only.
        store.cache.set(key, { raw: readLocal(baseKey, accountId), list: next });
      }
      stateStore.scheduleWrite(cloudKey, next);
      for (const listener of store.listeners) listener();
    },
    [store, baseKey, accountId, cloudKey],
  );
  return [list, toggle] as const;
}
