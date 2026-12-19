import { useSyncExternalStore } from 'react';
import { accountLocalKey, readAccountLocalItem } from '@/lib/persistence/moduleState';

export type GridStyle = 'dots' | 'lines' | 'hidden';

export interface CanvasPreferences {
  gridStyle: GridStyle;
  snapToGrid: boolean;
  showMinimap: boolean;
  compactMode: boolean;
}

const CANVAS_PREFERENCES_KEY = 'lb.erp.price-tags.canvas-preferences:v1';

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

// The control strip and Quick actions both change these, so they live here
// rather than in the canvas, and read the same values while the canvas is
// unmounted behind the print sheet.
let current: CanvasPreferences | null = null;
const listeners = new Set<() => void>();

export function getCanvasPreferences(): CanvasPreferences {
  current ??= loadCanvasPreferences();
  return current;
}

export function updateCanvasPreferences(
  update: (preferences: CanvasPreferences) => CanvasPreferences,
): void {
  const next = update(getCanvasPreferences());
  if (next === current) return;
  current = next;
  try {
    window.localStorage.setItem(accountLocalKey(CANVAS_PREFERENCES_KEY), JSON.stringify(next));
  } catch {
    // Blocked or full storage: the preference still holds for this visit.
  }
  for (const listener of listeners) listener();
}

function subscribeCanvasPreferences(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useCanvasPreferences(): CanvasPreferences {
  return useSyncExternalStore(
    subscribeCanvasPreferences,
    getCanvasPreferences,
    getCanvasPreferences,
  );
}
