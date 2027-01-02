/**
 * Lightweight browser event seam allowing components below the shell layer
 * (`ViewOptions`, `PlatformPaletteSync`, modules) to open shell-owned drawers
 * such as the My Role & Access inspector without violating the layer DAG.
 */
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';

const ROLE_ACCESS_EVENT = 'lb:erp:open-role-access';
const SHORTCUTS_EVENT = 'lb:erp:open-shortcuts';

interface ErpWsStatusStore {
  connected: boolean;
  listeners: Set<() => void>;
}

const ERP_WS_STATUS_TOKEN = createRuntimeToken<ErpWsStatusStore>('erp:ws-status');

function getWsStatusStore(runtime: AppRuntime): ErpWsStatusStore {
  return runtime.get(ERP_WS_STATUS_TOKEN, (rt) => {
    const store: ErpWsStatusStore = { connected: true, listeners: new Set() };
    rt.onAccountReset(() => {
      store.connected = true;
      for (const listener of [...store.listeners]) listener();
    });
    return store;
  });
}

export function openErpRoleAccess(): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(new CustomEvent(ROLE_ACCESS_EVENT));
}

export function subscribeErpRoleAccess(onOpen: () => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const handler = () => onOpen();
  window.addEventListener(ROLE_ACCESS_EVENT, handler);
  return () => window.removeEventListener(ROLE_ACCESS_EVENT, handler);
}

export function openErpShortcuts(): void {
  if (typeof window === 'undefined') return;
  window.dispatchEvent(new CustomEvent(SHORTCUTS_EVENT));
}

export function subscribeErpShortcuts(onOpen: () => void): () => void {
  if (typeof window === 'undefined') return () => undefined;
  const handler = () => onOpen();
  window.addEventListener(SHORTCUTS_EVENT, handler);
  return () => window.removeEventListener(SHORTCUTS_EVENT, handler);
}

export function publishErpWsStatus(
  connected: boolean,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const store = getWsStatusStore(runtime);
  if (store.connected === connected) return;
  store.connected = connected;
  for (const listener of [...store.listeners]) listener();
}

export function getErpWsConnected(runtime: AppRuntime = currentAppRuntime()): boolean {
  return getWsStatusStore(runtime).connected;
}

export function subscribeErpWsStatus(
  onChange: () => void,
  runtime: AppRuntime = currentAppRuntime(),
): () => void {
  const store = getWsStatusStore(runtime);
  store.listeners.add(onChange);
  return () => {
    store.listeners.delete(onChange);
  };
}
