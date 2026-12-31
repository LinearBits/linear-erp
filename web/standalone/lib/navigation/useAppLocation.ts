import { useCallback, useSyncExternalStore } from 'react';
import { createRuntimeToken, type AppRuntime } from '../runtime/appRuntimeTypes';
import { useAppRuntime } from '../runtime/RuntimeContext';
import { subscribeAppUrl } from './appRoute';

export function subscribeAppLocation(listener: () => void): () => void {
  if (typeof window === 'undefined') return () => {};
  window.addEventListener('popstate', listener);
  window.addEventListener('hashchange', listener);
  const unsubscribe = subscribeAppUrl(listener);
  return () => {
    window.removeEventListener('popstate', listener);
    window.removeEventListener('hashchange', listener);
    unsubscribe();
  };
}

interface SharedLocationBus {
  subscribe(listener: () => void): () => void;
}

const SHARED_APP_LOCATION_TOKEN = createRuntimeToken<SharedLocationBus>(
  'navigation/shared-app-location',
);

function getSharedAppLocation(runtime: AppRuntime): SharedLocationBus {
  return runtime.get(SHARED_APP_LOCATION_TOKEN, () => {
    const listeners = new Set<() => void>();
    let detach: (() => void) | null = null;
    const notify = () => {
      for (const listener of [...listeners]) listener();
    };
    return {
      subscribe(listener: () => void): () => void {
        if (listeners.size === 0) detach = subscribeAppLocation(notify);
        listeners.add(listener);
        return () => {
          listeners.delete(listener);
          if (listeners.size === 0) {
            detach?.();
            detach = null;
          }
        };
      },
    };
  });
}

export function subscribeSharedAppLocation(listener: () => void): () => void {
  return subscribeAppLocation(listener);
}

const readPathname = () => (typeof location === 'undefined' ? '' : location.pathname);
const readSearch = () => (typeof location === 'undefined' ? '' : location.search);
const serverValue = () => '';

export function useAppPathname(): string {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => getSharedAppLocation(runtime).subscribe(listener),
    [runtime],
  );
  return useSyncExternalStore(subscribe, readPathname, serverValue);
}

export function useAppSearch(): string {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => getSharedAppLocation(runtime).subscribe(listener),
    [runtime],
  );
  return useSyncExternalStore(subscribe, readSearch, serverValue);
}
