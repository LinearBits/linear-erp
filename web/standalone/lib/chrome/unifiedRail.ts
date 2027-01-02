import { useCallback, useSyncExternalStore } from 'react';
import { createRuntimeToken, type AppRuntime } from '../runtime/appRuntimeTypes';
import { currentAppRuntime } from '../runtime/currentAppRuntime';
import { useAppRuntime } from '../runtime/RuntimeContext';

export const UNIFIED_RAIL_EXPANDED_W = 'var(--studio-rail-w, 13.5rem)';
export const UNIFIED_RAIL_COLLAPSED_W = 'var(--studio-icon-rail-w, 3rem)';

interface UnifiedRailState {
  visible: boolean;
  railCollapsed: boolean;
  headerNavHidden: boolean;
  headerThemeHidden: boolean;
  listeners: Set<() => void>;
}

const UNIFIED_RAIL_TOKEN = createRuntimeToken<UnifiedRailState>('lib/chrome/unifiedRail');

function railState(runtime: AppRuntime): UnifiedRailState {
  return runtime.get(UNIFIED_RAIL_TOKEN, () => ({
    visible: false,
    railCollapsed: false,
    headerNavHidden: false,
    headerThemeHidden: false,
    listeners: new Set(),
  }));
}

function emit(state: UnifiedRailState): void {
  for (const listener of [...state.listeners]) listener();
}

export function setUnifiedRailVisible(
  next: boolean,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const state = railState(runtime);
  if (state.visible === next) return;
  state.visible = next;
  emit(state);
}

export function setUnifiedRailCollapsed(
  next: boolean,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const state = railState(runtime);
  if (state.railCollapsed === next) return;
  state.railCollapsed = next;
  emit(state);
}

export function isUnifiedRailVisible(runtime: AppRuntime = currentAppRuntime()): boolean {
  const state = railState(runtime);
  return state.visible && !state.railCollapsed;
}

export function setHeaderNavHidden(next: boolean, runtime: AppRuntime = currentAppRuntime()): void {
  const state = railState(runtime);
  if (state.headerNavHidden === next) return;
  state.headerNavHidden = next;
  emit(state);
}

export function isHeaderNavHidden(runtime: AppRuntime = currentAppRuntime()): boolean {
  return railState(runtime).headerNavHidden;
}

export function setHeaderThemeHidden(
  next: boolean,
  runtime: AppRuntime = currentAppRuntime(),
): void {
  const state = railState(runtime);
  if (state.headerThemeHidden === next) return;
  state.headerThemeHidden = next;
  emit(state);
}

export function isHeaderThemeHidden(runtime: AppRuntime = currentAppRuntime()): boolean {
  return railState(runtime).headerThemeHidden;
}

function useRailFlag(read: (runtime: AppRuntime) => boolean): boolean {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => {
      const state = railState(runtime);
      state.listeners.add(listener);
      return () => {
        state.listeners.delete(listener);
      };
    },
    [runtime],
  );
  const getSnapshot = useCallback(() => read(runtime), [runtime, read]);
  return useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
}

export function useUnifiedRailVisible(): boolean {
  return useRailFlag(isUnifiedRailVisible);
}

export function useHeaderNavHidden(): boolean {
  return useRailFlag(isHeaderNavHidden);
}

export function useHeaderThemeHidden(): boolean {
  return useRailFlag(isHeaderThemeHidden);
}
