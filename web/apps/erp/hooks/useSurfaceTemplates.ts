import { useMemo } from 'react';
import { useErpResource } from '@erp-platform/api/useErpResource';
import type { ErpEntitySurface, ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

export interface SurfaceTemplates<T> {
  readonly items: readonly T[];
  /** The rest are on their way. */
  readonly loading: boolean;
}

const NONE: readonly never[] = [];

/** A surface's short list at once, with the list from its own chunk once that arrives. */
function useLazyList<T>(
  key: string,
  now: readonly T[] | undefined,
  load: (() => Promise<readonly T[]>) | undefined,
): SurfaceTemplates<T> {
  const later = useErpResource(load ? key : null, () => load?.() ?? Promise.resolve(NONE), {
    unscoped: true,
  });
  return useMemo(
    () => ({
      items: now && later.data ? [...now, ...later.data] : (later.data ?? now ?? NONE),
      loading: later.loading && !later.data,
    }),
    [later.data, later.loading, now],
  );
}

export function useSurfacePresets(surface: ErpEntitySurface): SurfaceTemplates<ErpFormPreset> {
  return useLazyList(
    `form-presets:${surface.entity}:${surface.id}`,
    surface.presets,
    surface.loadPresets,
  );
}

export function useSurfaceStarters(
  surface: ErpEntitySurface,
): SurfaceTemplates<ErpStarterTemplate> {
  return useLazyList(
    `starter-records:${surface.entity}:${surface.id}`,
    surface.starterTemplates,
    surface.loadStarterTemplates,
  );
}

export function hasStarters(surface: ErpEntitySurface): boolean {
  return Boolean(surface.starterTemplates?.length || surface.loadStarterTemplates);
}
