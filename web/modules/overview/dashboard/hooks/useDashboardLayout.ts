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
import {
  DASHBOARD_LAYOUT_PREFIX,
  dashboardLayoutKey,
  DEFAULT_DASHBOARD_LAYOUT,
  parseDashboardLayout,
  serializeDashboardLayout,
  type DashboardLayout,
} from '../lib/dashboardLayout';

const ERP_DASHBOARD_CLOUD_EXTENSION = 'erp-dashboard';
const stateStore = createModuleStateStore(ERP_DASHBOARD_CLOUD_EXTENSION);

interface DashboardLayoutStore {
  readonly cache: Map<string, { raw: string | null; layout: DashboardLayout }>;
  readonly listeners: Set<() => void>;
}

const DASHBOARD_LAYOUT_TOKEN = createRuntimeToken<DashboardLayoutStore>('erp:dashboard-layout');

function getStore(runtime: AppRuntime): DashboardLayoutStore {
  return runtime.get(DASHBOARD_LAYOUT_TOKEN, (rt) => {
    const store: DashboardLayoutStore = { cache: new Map(), listeners: new Set() };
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

function readStored(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function snapshot(
  store: DashboardLayoutStore,
  baseKey: string,
  accountId: string | null,
): DashboardLayout {
  const key = accountLocalKey(baseKey, accountId);
  const raw = readLocal(baseKey, accountId);
  const hit = store.cache.get(key);
  if (hit && hit.raw === raw) return hit.layout;
  const layout = parseDashboardLayout(raw);
  store.cache.set(key, { raw, layout });
  return layout;
}

/**
 * The viewer's dashboard arrangement for the open workspace, cached in this
 * browser and synced across devices via `createModuleStateStore`. Tabs stay in
 * step through the `storage` event.
 */
export function useDashboardLayout(): readonly [
  DashboardLayout,
  (change: (layout: DashboardLayout) => DashboardLayout) => void,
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
  const baseKey = dashboardLayoutKey(tenantId);
  const cloudKey = `layout.${tenantId || 'personal'}`;

  useEffect(() => {
    return stateStore.hydrate<unknown>(cloudKey, (remote, hydratedAccountId) => {
      const key = accountLocalKey(baseKey, hydratedAccountId);
      if (readStored(key)) return;
      const parsed = parseDashboardLayout(
        typeof remote === 'string' ? remote : JSON.stringify(remote),
      );
      const raw = serializeDashboardLayout(parsed);
      try {
        window.localStorage.setItem(key, raw);
        store.cache.set(key, { raw, layout: parsed });
      } catch {
        store.cache.set(key, { raw: readLocal(baseKey, hydratedAccountId), layout: parsed });
      }
      for (const listener of store.listeners) listener();
    });
  }, [store, baseKey, cloudKey]);

  const subscribe = useCallback(
    (listener: () => void) => {
      store.listeners.add(listener);
      const onStorage = (event: StorageEvent) => {
        if (event.key?.startsWith(DASHBOARD_LAYOUT_PREFIX)) listener();
      };
      window.addEventListener('storage', onStorage);
      return () => {
        store.listeners.delete(listener);
        window.removeEventListener('storage', onStorage);
      };
    },
    [store],
  );

  const layout = useSyncExternalStore(
    subscribe,
    () => snapshot(store, baseKey, accountId),
    () => DEFAULT_DASHBOARD_LAYOUT,
  );
  const update = useCallback(
    (change: (layout: DashboardLayout) => DashboardLayout) => {
      const key = accountLocalKey(baseKey, accountId);
      const next = change(snapshot(store, baseKey, accountId));
      const raw = serializeDashboardLayout(next);
      try {
        window.localStorage.setItem(key, raw);
        store.cache.set(key, { raw, layout: next });
      } catch {
        // Private mode or a full quota: keep the change for this tab only.
        store.cache.set(key, { raw: readLocal(baseKey, accountId), layout: next });
      }
      stateStore.scheduleWrite(cloudKey, next);
      for (const listener of store.listeners) listener();
    },
    [store, baseKey, accountId, cloudKey],
  );
  return [layout, update] as const;
}
