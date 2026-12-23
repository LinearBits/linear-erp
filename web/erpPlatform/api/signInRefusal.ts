import { useCallback, useSyncExternalStore } from 'react';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';

/**
 * A workspace that accepts only some ways of signing in to LinearBits, or asks
 * for a fresh sign-in, answered 403 to the open session. Signing in again is
 * the only way on, so the shell says so once instead of every read failing.
 */
export interface SignInRefusal {
  readonly tenantId: string;
  /** The server's own sentence: what the workspace asks for. */
  readonly message: string;
}

interface RefusalStore {
  current: SignInRefusal | null;
  readonly listeners: Set<() => void>;
}

const REFUSAL = createRuntimeToken<RefusalStore>('erp/sign-in-refusal');

function getStore(runtime: AppRuntime = currentAppRuntime()): RefusalStore {
  return runtime.get(REFUSAL, () => ({ current: null, listeners: new Set() }));
}

function set(next: SignInRefusal | null): void {
  const store = getStore();
  store.current = next;
  for (const listener of [...store.listeners]) listener();
}

/** Called with every refused ERP answer; keeps the ones that ask for a new sign-in. */
export function noticeSignInRefusal(
  tenantId: string | null,
  status: number,
  message: string,
  details: unknown,
): void {
  if (status !== 403 || !tenantId || !details || typeof details !== 'object') return;
  if (!('sign_in_again' in details)) return;
  const { current } = getStore();
  if (current?.tenantId === tenantId && current.message === message) return;
  set({ tenantId, message });
}

export function clearSignInRefusal(): void {
  if (getStore().current) set(null);
}

/** The refusal of the workspace `tenantId`, or null. */
export function useSignInRefusal(tenantId: string | null): SignInRefusal | null {
  const store = getStore(useAppRuntime());
  const subscribe = useCallback(
    (listener: () => void) => {
      store.listeners.add(listener);
      return () => {
        store.listeners.delete(listener);
      };
    },
    [store],
  );
  const refusal = useSyncExternalStore(subscribe, () => store.current);
  return refusal && refusal.tenantId === tenantId ? refusal : null;
}
