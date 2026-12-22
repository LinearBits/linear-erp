import { useCallback, useMemo } from 'react';
import type { ErpEntitySurface } from '@erp/kit/entity';
import { isFieldHidden, surfaceForRole } from '@erp/kit/roleFields';
import { useErpBootstrap } from './useErpSession';

/**
 * The locations the signed-in person is held to. Empty when one of their roles
 * covers the whole company.
 */
export function useOwnBranches(): readonly string[] {
  const roles = useErpBootstrap().data?.roles;
  const limited = roles?.length && roles.every((r) => r.warehouseIds.length > 0);
  const key = limited ? [...new Set(roles.flatMap((r) => r.warehouseIds))].join(' ') : '';
  // By value: a reload of the session must not clear a half-filled form.
  return useMemo(() => (key ? key.split(' ') : []), [key]);
}

/** Whether the viewer's roles show `field` of `entity`; the server leaves out the ones they hide. */
export function useFieldShown(): (entity: string, field: string) => boolean {
  const hidden = useErpBootstrap().data?.hiddenFields;
  return useCallback((entity, field) => !isFieldHidden(hidden, entity, field), [hidden]);
}

/** `surface` without the fields the viewer's roles hide; locked ones stay out of its form. */
export function useRoleSurface(surface: ErpEntitySurface): ErpEntitySurface {
  const { data } = useErpBootstrap();
  return useMemo(
    () => surfaceForRole(surface, data?.hiddenFields, data?.readOnlyFields),
    [surface, data?.hiddenFields, data?.readOnlyFields],
  );
}
