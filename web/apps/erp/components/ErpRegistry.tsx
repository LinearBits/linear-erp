import { useCallback, useMemo, type ReactNode } from 'react';
import { areBackendCodesEnabled, moduleBackendCodes, type PlatformModule } from '@linearbits/sdk';
import { relatedSurfaces, type RelatedSurface } from '@erp/kit/entityViews';
import { surfaceForRole } from '@erp/kit/roleFields';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import {
  ErpRegistryContext,
  useCreatableEntitySurface,
  useRegisteredModules,
} from './registryContext';

export { useCreatableEntitySurface, useRegisteredModules };

/** Hands every module manifest to building blocks below the shell (related records, inline create). */
export function ErpRegistryProvider({
  modules,
  children,
}: {
  readonly modules: readonly PlatformModule[];
  readonly children: ReactNode;
}) {
  const { data } = useErpBootstrap();
  const enabledModules = data?.enabledModules;
  const hidden = data?.hiddenFields;
  const readOnly = data?.readOnlyFields;
  const can = useErpCan();
  const value = useMemo(
    () => ({
      modules: modules.map((module) =>
        module.entities
          ? {
              ...module,
              entities: module.entities.map((surface) => surfaceForRole(surface, hidden, readOnly)),
            }
          : module,
      ),
      enabledModules,
      can,
    }),
    [modules, enabledModules, can, hidden, readOnly],
  );
  return <ErpRegistryContext.Provider value={value}>{children}</ErpRegistryContext.Provider>;
}

/**
 * Screens listing records that point at `entity`, limited to the modules the
 * workspace has on and the screens the viewer may open.
 */
export function useRelatedSurfaces(entity: string): readonly RelatedSurface[] {
  const modules = useRegisteredModules();
  const enabled = useErpBootstrap().data?.enabledModules;
  const can = useErpCan();
  return useMemo(
    () =>
      relatedSurfaces(entity, modules).filter(
        ({ module, surface }) =>
          areBackendCodesEnabled(moduleBackendCodes(module), enabled) &&
          areBackendCodesEnabled(surface.backendModules, enabled) &&
          can(`${surface.resource}:view`),
      ),
    [entity, modules, enabled, can],
  );
}

/**
 * Whether the workspace runs a backend module (or any of several). Platform
 * services always count as on, and a bootstrap listing no modules (older
 * workspaces) means everything is on, as the shell reads it.
 */
export function useBackendModuleOn(): (code: string | readonly string[]) => boolean {
  const enabled = useErpBootstrap().data?.enabledModules;
  return useCallback(
    (code: string | readonly string[]) =>
      areBackendCodesEnabled(typeof code === 'string' ? [code] : code, enabled),
    [enabled],
  );
}
