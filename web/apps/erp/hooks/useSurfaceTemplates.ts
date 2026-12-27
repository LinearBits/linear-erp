import { useEffect, useMemo, useState } from 'react';
import type { ErpEntitySurface, ErpFormPreset, ErpStarterTemplate } from '@erp/kit/entity';

type Loader<T> = () => Promise<readonly T[]>;

const loaded = new WeakMap<Loader<never>, readonly unknown[]>();

export interface SurfaceTemplates<T> {
  readonly items: readonly T[];
  /** The rest are on their way. */
  readonly loading: boolean;
}

const NONE: readonly never[] = [];

/** A surface's short list at once, with the list from its own chunk once that arrives. */
function useLazyList<T>(
  now: readonly T[] | undefined,
  load: Loader<T> | undefined,
): SurfaceTemplates<T> {
  const [settled, setSettled] = useState<Loader<T> | null>(null);
  const later = load && (loaded.get(load as Loader<never>) as readonly T[] | undefined);
  useEffect(() => {
    if (!load || loaded.has(load as Loader<never>)) return;
    let live = true;
    load()
      .then((list) => loaded.set(load as Loader<never>, list))
      // A form works without its templates; the next one to open asks again.
      .catch(() => undefined)
      .finally(() => {
        if (live) setSettled(() => load);
      });
    return () => {
      live = false;
    };
  }, [load]);
  return useMemo(
    () => ({
      items: now && later ? [...now, ...later] : (later ?? now ?? NONE),
      loading: Boolean(load && !later && settled !== load),
    }),
    [later, load, now, settled],
  );
}

export function useSurfacePresets(surface: ErpEntitySurface): SurfaceTemplates<ErpFormPreset> {
  return useLazyList(surface.presets, surface.loadPresets);
}

export function useSurfaceStarters(
  surface: ErpEntitySurface,
): SurfaceTemplates<ErpStarterTemplate> {
  return useLazyList(surface.starterTemplates, surface.loadStarterTemplates);
}

export function hasStarters(surface: ErpEntitySurface): boolean {
  return Boolean(surface.starterTemplates?.length || surface.loadStarterTemplates);
}
