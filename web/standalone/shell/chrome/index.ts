import { useCallback, useSyncExternalStore } from 'react';
import {
  DEFAULT_SIDEBAR_BEHAVIOR,
  isSidebarBehavior,
  type SidebarBehavior,
} from '@linearbits/design/ui/SidebarControl';
import { safeLocalStorage } from '../../lib/persistence/safeStorage';
import { createRuntimeToken, type AppRuntime } from '../../lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '../../lib/runtime/currentAppRuntime';

export { useAppHeader } from '../AppHeaderContext';

const SIDEBAR_STORAGE_KEY = 'linear-erp:sidebar-prefs';

interface SidebarBehaviorState {
  behavior: SidebarBehavior;
  explicit: boolean;
  listeners: Set<() => void>;
}

const SIDEBAR_TOKEN = createRuntimeToken<SidebarBehaviorState>('standalone/shell/chrome/sidebar');

function readInitialBehavior(): { behavior: SidebarBehavior; explicit: boolean } {
  try {
    const raw = safeLocalStorage()?.getItem(SIDEBAR_STORAGE_KEY);
    if (!raw) return { behavior: DEFAULT_SIDEBAR_BEHAVIOR, explicit: false };
    const parsed = JSON.parse(raw) as { behavior?: unknown } | null;
    if (isSidebarBehavior(parsed?.behavior)) {
      return { behavior: parsed.behavior, explicit: true };
    }
  } catch {
    // Ignore storage read errors.
  }
  return { behavior: DEFAULT_SIDEBAR_BEHAVIOR, explicit: false };
}

function sidebarState(runtime: AppRuntime = currentAppRuntime()): SidebarBehaviorState {
  return runtime.get(SIDEBAR_TOKEN, () => ({
    ...readInitialBehavior(),
    listeners: new Set(),
  }));
}

export function readAppSidebarBehavior(): SidebarBehavior {
  return sidebarState().behavior;
}

export function hasExplicitAppSidebarBehavior(): boolean {
  return sidebarState().explicit;
}

export function setAppSidebarBehavior(behavior: SidebarBehavior): void {
  const state = sidebarState();
  state.behavior = behavior;
  state.explicit = true;
  try {
    safeLocalStorage()?.setItem(SIDEBAR_STORAGE_KEY, JSON.stringify({ behavior }));
  } catch {
    // Ignore storage write errors.
  }
  for (const listener of [...state.listeners]) listener();
}

export function resetAppSidebarPrefsForTests(): void {
  const state = sidebarState();
  state.behavior = DEFAULT_SIDEBAR_BEHAVIOR;
  state.explicit = false;
  try {
    safeLocalStorage()?.removeItem(SIDEBAR_STORAGE_KEY);
  } catch {
    // Ignore storage errors.
  }
  for (const listener of [...state.listeners]) listener();
}

export function useAppSidebarBehavior(): readonly [
  SidebarBehavior,
  (behavior: SidebarBehavior) => void,
] {
  const subscribe = useCallback((listener: () => void) => {
    const state = sidebarState();
    state.listeners.add(listener);
    return () => {
      state.listeners.delete(listener);
    };
  }, []);
  const behavior = useSyncExternalStore(
    subscribe,
    readAppSidebarBehavior,
    () => DEFAULT_SIDEBAR_BEHAVIOR,
  );
  return [behavior, setAppSidebarBehavior] as const;
}
