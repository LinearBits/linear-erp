import { useCallback, useEffect, useSyncExternalStore } from 'react';
import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { useErpSession } from '@erp/hooks/useErpSession';
import {
  DASHBOARD_LAYOUT_PREFIX,
  dashboardLayoutKey,
  DEFAULT_DASHBOARD_LAYOUT,
  parseDashboardLayout,
  serializeDashboardLayout,
  type DashboardLayout,
} from './lib/dashboardLayout';

const ERP_DASHBOARD_CLOUD_EXTENSION = 'erp-dashboard';
const stateStore = createModuleStateStore(ERP_DASHBOARD_CLOUD_EXTENSION);

/**
 * The viewer's dashboard arrangement for the open workspace, kept in this
 * browser. Tabs stay in step through the `storage` event.
 */

const cache = new Map<string, { raw: string | null; layout: DashboardLayout }>();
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

function readStored(key: string): string | null {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function snapshot(baseKey: string, accountId: string | null): DashboardLayout {
  const key = accountLocalKey(baseKey, accountId);
  const raw = readLocal(baseKey, accountId);
  const hit = cache.get(key);
  if (hit && hit.raw === raw) return hit.layout;
  const layout = parseDashboardLayout(raw);
  cache.set(key, { raw, layout });
  return layout;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  const onStorage = (event: StorageEvent) => {
    if (event.key?.startsWith(DASHBOARD_LAYOUT_PREFIX)) listener();
  };
  window.addEventListener('storage', onStorage);
  return () => {
    listeners.delete(listener);
    window.removeEventListener('storage', onStorage);
  };
}

export function useDashboardLayout(): readonly [
  DashboardLayout,
  (change: (layout: DashboardLayout) => DashboardLayout) => void,
] {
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
        cache.set(key, { raw, layout: parsed });
      } catch {
        cache.set(key, { raw: readLocal(baseKey, hydratedAccountId), layout: parsed });
      }
      for (const listener of listeners) listener();
    });
  }, [baseKey, cloudKey]);

  const layout = useSyncExternalStore(
    subscribe,
    () => snapshot(baseKey, accountId),
    () => DEFAULT_DASHBOARD_LAYOUT,
  );
  const update = useCallback(
    (change: (layout: DashboardLayout) => DashboardLayout) => {
      const key = accountLocalKey(baseKey, accountId);
      const next = change(snapshot(baseKey, accountId));
      const raw = serializeDashboardLayout(next);
      try {
        window.localStorage.setItem(key, raw);
        cache.set(key, { raw, layout: next });
      } catch {
        // Private mode or a full quota: keep the change for this tab only.
        cache.set(key, { raw: readLocal(baseKey, accountId), layout: next });
      }
      stateStore.scheduleWrite(cloudKey, next);
      for (const listener of listeners) listener();
    },
    [baseKey, accountId, cloudKey],
  );
  return [layout, update] as const;
}
