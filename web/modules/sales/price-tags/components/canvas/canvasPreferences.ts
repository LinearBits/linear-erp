import { useSyncExternalStore } from 'react';
import { accountLocalKey, readAccountLocalItem } from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';

export type GridStyle = 'dots' | 'lines' | 'hidden';

export interface CanvasPreferences {
  gridStyle: GridStyle;
  snapToGrid: boolean;
  showMinimap: boolean;
  compactMode: boolean;
}

const CANVAS_PREFERENCES_KEY = 'lb.erp.price-tags.canvas-preferences:v1';
const CANVAS_PREFERENCES_EVENT = 'erp:pt-canvas-prefs-change';

const DEFAULT_CANVAS_PREFERENCES: CanvasPreferences = {
  gridStyle: 'dots',
  snapToGrid: false,
  showMinimap: true,
  compactMode: false,
};

function loadCanvasPreferences(): CanvasPreferences {
  if (typeof window === 'undefined') return DEFAULT_CANVAS_PREFERENCES;
  try {
    const parsed = JSON.parse(
      readAccountLocalItem(window.localStorage, CANVAS_PREFERENCES_KEY) ?? 'null',
    ) as Partial<CanvasPreferences> | null;
    return {
      gridStyle:
        parsed?.gridStyle === 'dots' ||
        parsed?.gridStyle === 'lines' ||
        parsed?.gridStyle === 'hidden'
          ? parsed.gridStyle
          : DEFAULT_CANVAS_PREFERENCES.gridStyle,
      snapToGrid:
        typeof parsed?.snapToGrid === 'boolean'
          ? parsed.snapToGrid
          : DEFAULT_CANVAS_PREFERENCES.snapToGrid,
      showMinimap:
        typeof parsed?.showMinimap === 'boolean'
          ? parsed.showMinimap
          : DEFAULT_CANVAS_PREFERENCES.showMinimap,
      compactMode:
        typeof parsed?.compactMode === 'boolean'
          ? parsed.compactMode
          : DEFAULT_CANVAS_PREFERENCES.compactMode,
    };
  } catch {
    return DEFAULT_CANVAS_PREFERENCES;
  }
}

export function nextGridStyle(style: GridStyle): GridStyle {
  if (style === 'dots') return 'lines';
  if (style === 'lines') return 'hidden';
  return 'dots';
}

/** The grid style as the control strip names it. */
export const GRID_STYLE_LABELS: Record<GridStyle, string> = {
  dots: 'Dots',
  lines: 'Lines',
  hidden: 'Grid off',
};

interface CanvasPreferencesStore {
  current: CanvasPreferences | null;
  readonly listeners: Set<() => void>;
}

const CANVAS_PREFERENCES_TOKEN = createRuntimeToken<CanvasPreferencesStore>(
  'erp:price-tags:canvas-preferences',
);

function getStore(runtime: AppRuntime): CanvasPreferencesStore {
  return runtime.get(CANVAS_PREFERENCES_TOKEN, (rt) => {
    const state: CanvasPreferencesStore = { current: null, listeners: new Set() };
    rt.onAccountReset(() => {
      state.current = null;
      for (const listener of state.listeners) listener();
    });
    return state;
  });
}

export function getCanvasPreferences(runtime?: AppRuntime): CanvasPreferences {
  if (!runtime) return loadCanvasPreferences();
  const state = getStore(runtime);
  state.current ??= loadCanvasPreferences();
  return state.current;
}

export function updateCanvasPreferences(
  update: (preferences: CanvasPreferences) => CanvasPreferences,
  runtime?: AppRuntime,
): void {
  const before = getCanvasPreferences(runtime);
  const next = update(before);
  if (next === before) return;
  try {
    window.localStorage.setItem(accountLocalKey(CANVAS_PREFERENCES_KEY), JSON.stringify(next));
  } catch {
    // Blocked or full storage: the preference still holds for this visit.
  }
  if (runtime) {
    getStore(runtime).current = next;
  }
  if (typeof window !== 'undefined') {
    window.dispatchEvent(
      new CustomEvent<CanvasPreferences>(CANVAS_PREFERENCES_EVENT, { detail: next }),
    );
  }
}

export function useCanvasPreferences(): CanvasPreferences {
  const runtime = useAppRuntime();
  const store = getStore(runtime);
  return useSyncExternalStore(
    (listener) => {
      store.listeners.add(listener);
      const onChange = (event: Event) => {
        store.current = (event as CustomEvent<CanvasPreferences>).detail ?? loadCanvasPreferences();
        listener();
      };
      const onStorage = (event: StorageEvent) => {
        if (event.key !== accountLocalKey(CANVAS_PREFERENCES_KEY)) return;
        store.current = null;
        listener();
      };
      if (typeof window !== 'undefined') {
        window.addEventListener(CANVAS_PREFERENCES_EVENT, onChange);
        window.addEventListener('storage', onStorage);
      }
      return () => {
        store.listeners.delete(listener);
        if (typeof window !== 'undefined') {
          window.removeEventListener(CANVAS_PREFERENCES_EVENT, onChange);
          window.removeEventListener('storage', onStorage);
        }
      };
    },
    () => getCanvasPreferences(runtime),
    () => DEFAULT_CANVAS_PREFERENCES,
  );
}
