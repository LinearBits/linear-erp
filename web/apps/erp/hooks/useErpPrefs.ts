import { useCallback, useSyncExternalStore } from 'react';
import { createModuleStateStore } from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import {
  DEFAULT_ERP_PREFS,
  mergeErpPrefs,
  parseErpPrefs,
  type ErpPrefs,
} from './erpPrefsTypes';

export {
  DEFAULT_ERP_PREFS,
  ERP_DENSITIES,
  ERP_DENSITY_LABEL,
  ERP_PERSONAL_SCOPE,
  erpPrefsScopeKey,
  mergeErpPrefs,
  nextDensity,
  parseErpPrefs,
  withAppPinToggled,
  withColumnOrder,
  withColumnsReset,
  withFoldToggled,
  withHiddenColumns,
  withPinToggled,
  withPinnedColumn,
  withRailWidth,
  withRecent,
  withRecentApp,
  withScreenPref,
  withScreenPrefsPatch,
  withScreenPrefsReset,
  withSidebarBehavior,
  type ErpContentWidth,
  type ErpDensity,
  type ErpPrefs,
  type ErpScreenRef,
  type ScreenPrefValue,
} from './erpPrefsTypes';

const ERP_PREFS_CLOUD_EXTENSION = 'erp-prefs';
const ERP_PREFS_CLOUD_KEY = 'preferences.v1';
const STORAGE_KEY = 'erp.prefs.v1';
const stateStore = createModuleStateStore(ERP_PREFS_CLOUD_EXTENSION);

function prefsStorageKey(accountId: string | null = currentAccountSession().accountId): string {
  return accountId ? `${STORAGE_KEY}:account:${accountId}` : STORAGE_KEY;
}

interface ErpPrefsStore {
  accountId: string | null;
  current: ErpPrefs | null;
  readonly listeners: Set<() => void>;
  stopSources: (() => void) | null;
}

const ERP_PREFS_TOKEN = createRuntimeToken<ErpPrefsStore>('erp:prefs');

function notify(store: ErpPrefsStore): void {
  for (const listener of [...store.listeners]) listener();
}

function getPrefsStore(runtime: AppRuntime): ErpPrefsStore {
  return runtime.get(ERP_PREFS_TOKEN, (rt) => {
    const store: ErpPrefsStore = {
      accountId: currentAccountSession().accountId,
      current: null,
      listeners: new Set(),
      stopSources: null,
    };
    rt.onAccountReset(() => {
      store.accountId = currentAccountSession().accountId;
      store.current = null;
      notify(store);
    });
    return store;
  });
}

function syncAccountScope(store: ErpPrefsStore): boolean {
  const accountId = currentAccountSession().accountId;
  if (accountId === store.accountId) return false;
  store.accountId = accountId;
  store.current = null;
  return true;
}

function readStored(accountId: string | null): string | null {
  try {
    return window.localStorage.getItem(prefsStorageKey(accountId));
  } catch {
    return null;
  }
}

function writeStored(accountId: string | null, serialized: string): void {
  try {
    window.localStorage.setItem(prefsStorageKey(accountId), serialized);
  } catch {
    // Private mode or a full quota: the change still holds for this tab.
  }
}

/** The current preferences; the same object until a change. */
export function readErpPrefs(runtime: AppRuntime = currentAppRuntime()): ErpPrefs {
  const store = getPrefsStore(runtime);
  syncAccountScope(store);
  store.current ??= parseErpPrefs(readStored(store.accountId));
  return store.current;
}

export function updateErpPrefs(
  change: (prefs: ErpPrefs) => ErpPrefs,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const store = getPrefsStore(runtime);
  const before = readErpPrefs(runtime);
  let changed = change(before);
  if (changed === before) return;
  // Keep legacy `railCollapsed` writes and `sidebarBehavior` writes mutually coherent.
  if (changed.sidebarBehavior !== before.sidebarBehavior) {
    changed = { ...changed, railCollapsed: changed.sidebarBehavior === 'closed' };
  } else if (changed.railCollapsed !== before.railCollapsed) {
    changed = {
      ...changed,
      sidebarBehavior: changed.railCollapsed ? 'closed' : 'open',
    };
  }
  const onlyRecents = (Object.keys(changed) as (keyof ErpPrefs)[]).every(
    (key) =>
      key === 'recents' ||
      key === 'recentApps' ||
      key === 'updatedAt' ||
      changed[key] === before[key],
  );
  const next: ErpPrefs = onlyRecents
    ? changed
    : { ...changed, updatedAt: Math.max(Date.now(), before.updatedAt + 1) };
  store.current = next;
  writeStored(store.accountId, JSON.stringify(next));
  stateStore.scheduleWrite(ERP_PREFS_CLOUD_KEY, next);
  notify(store);
}

function applyRemoteErpPrefs(store: ErpPrefsStore, remote: unknown, accountId: string): void {
  if (currentAccountSession().accountId !== accountId) return;
  syncAccountScope(store);
  const parsed = parseErpPrefs(typeof remote === 'string' ? remote : JSON.stringify(remote));
  const localRaw = readStored(accountId);
  const merged: ErpPrefs = localRaw ? mergeErpPrefs(parseErpPrefs(localRaw), parsed) : parsed;
  const serialized = JSON.stringify(merged);
  if (serialized === localRaw) return;
  store.current = merged;
  writeStored(accountId, serialized);
  notify(store);
}

function listenToSources(store: ErpPrefsStore): () => void {
  const stopAccount = subscribeAccountSession(() => {
    if (syncAccountScope(store)) notify(store);
  });
  const stopCloud = stateStore.hydrate(ERP_PREFS_CLOUD_KEY, (remote, accountId) =>
    applyRemoteErpPrefs(store, remote, accountId),
  );
  const onStorage = (event: StorageEvent) => {
    syncAccountScope(store);
    if (event.key !== prefsStorageKey(store.accountId)) return;
    store.current = parseErpPrefs(event.newValue);
    notify(store);
  };
  if (typeof window !== 'undefined') window.addEventListener('storage', onStorage);
  return () => {
    stopAccount();
    stopCloud();
    if (typeof window !== 'undefined') window.removeEventListener('storage', onStorage);
  };
}

/** Listens for preference changes (this tab, other tabs, account switches, cloud sync). */
export function subscribeErpPrefs(
  listener: () => void,
  runtime: AppRuntime = currentAppRuntime(),
): () => void {
  const store = getPrefsStore(runtime);
  store.listeners.add(listener);
  store.stopSources ??= listenToSources(store);
  return () => {
    store.listeners.delete(listener);
    if (store.listeners.size > 0) return;
    store.stopSources?.();
    store.stopSources = null;
  };
}

export function useErpPrefs(): ErpPrefs {
  return useErpPrefsSlice(allPrefs);
}

const allPrefs = (prefs: ErpPrefs): ErpPrefs => prefs;

/**
 * One slice of the prefs; the component re-renders only when that slice
 * changes. `select` must return a primitive or a reference the store keeps.
 */
export function useErpPrefsSlice<T>(select: (prefs: ErpPrefs) => T): T {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => subscribeErpPrefs(listener, runtime),
    [runtime],
  );
  return useSyncExternalStore(
    subscribe,
    () => select(readErpPrefs(runtime)),
    () => select(DEFAULT_ERP_PREFS),
  );
}
