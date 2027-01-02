import { createContext, useCallback, useContext, useMemo } from 'react';
import { areBackendCodesEnabled, moduleBackendCodes, type PlatformModule } from '@linearbits/sdk';
import { humanize } from '@erp/kit/entity';
import type { ErpEntityField, ErpEntitySurface } from '@erp/kit/entity';

export interface ErpRegistryValue {
  readonly modules: readonly PlatformModule[];
  readonly enabledModules: ReadonlySet<string> | undefined;
  readonly can: (permission: string | undefined) => boolean;
}

const DEFAULT_REGISTRY: ErpRegistryValue = {
  modules: [],
  enabledModules: undefined,
  can: () => false,
};

/**
 * Pure React context for module manifests & permission lookup without pulling
 * `@erp-platform/api/client` into low-level inputs like `RefPicker`.
 */
export const ErpRegistryContext = createContext<ErpRegistryValue>(DEFAULT_REGISTRY);

export function useRegisteredModules(): readonly PlatformModule[] {
  return useContext(ErpRegistryContext).modules;
}

/** Where people find the parts of the ERP that have no app of their own. */
const PARTS: Readonly<Record<string, string>> = {
  apikeys: 'People and access',
  attachments: 'Files on records',
  auth: 'People and access',
  invitations: 'People and access',
  system: 'Settings',
};

/** The title of the app that owns a backend module code (`hr`, `edge_functions`). */
export function useModuleTitle(): (code: string) => string {
  const { modules } = useContext(ErpRegistryContext);
  return useCallback(
    (code) => {
      const id = code.replaceAll('_', '-');
      const owner =
        modules.find((mod) => mod.id === id) ??
        modules.find((mod) => moduleBackendCodes(mod).includes(code));
      return owner?.title ?? PARTS[code] ?? humanize(code);
    },
    [modules],
  );
}

/**
 * The fields the lists of `entity` are searched by, together (invoices and
 * supplier bills are one entity); undefined when no app lists it.
 */
export function useEntitySearchFields(entity: string): readonly string[] | undefined {
  const { modules } = useContext(ErpRegistryContext);
  return useMemo(() => {
    const fields = new Set(
      modules.flatMap((mod) =>
        (mod.entities ?? []).flatMap((s) => (s.entity === entity ? (s.searchFields ?? []) : [])),
      ),
    );
    return fields.size > 0 ? [...fields] : undefined;
  }, [entity, modules]);
}

/** Every field the lists of `entity` show, each once; none when no app lists it. */
export function entityFieldsIn(
  modules: readonly PlatformModule[],
  entity: string,
): readonly ErpEntityField[] {
  const fields = new Map<string, ErpEntityField>();
  for (const mod of modules)
    for (const surface of mod.entities ?? [])
      if (surface.entity === entity)
        for (const field of surface.fields)
          if (!fields.has(field.key)) fields.set(field.key, field);
  return [...fields.values()];
}

export function useEntityFields(entity: string): readonly ErpEntityField[] {
  const { modules } = useContext(ErpRegistryContext);
  return useMemo(() => entityFieldsIn(modules, entity), [entity, modules]);
}

/**
 * Finds the creatable entity surface for `entity` when the owning module is
 * enabled and the viewer holds `<resource>:create` permission.
 */
export function useCreatableEntitySurface(
  entity: string | undefined,
): { readonly module: PlatformModule; readonly surface: ErpEntitySurface } | null {
  const { modules, enabledModules, can } = useContext(ErpRegistryContext);
  return useMemo(() => {
    if (!entity) return null;
    for (const mod of modules) {
      if (!areBackendCodesEnabled(moduleBackendCodes(mod), enabledModules)) continue;
      for (const surface of mod.entities ?? []) {
        if (
          surface.entity === entity &&
          surface.allowCreate === true &&
          areBackendCodesEnabled(surface.backendModules, enabledModules) &&
          can(`${surface.resource}:create`)
        ) {
          return { module: mod, surface };
        }
      }
    }
    return null;
  }, [entity, modules, enabledModules, can]);
}

/**
 * Finds the editable entity surface for `entity` when the owning module is
 * enabled and the viewer holds `<resource>:edit` permission.
 */
export function useEditableEntitySurface(
  entity: string | undefined,
): { readonly module: PlatformModule; readonly surface: ErpEntitySurface } | null {
  const { modules, enabledModules, can } = useContext(ErpRegistryContext);
  return useMemo(() => {
    if (!entity) return null;
    for (const mod of modules) {
      if (!areBackendCodesEnabled(moduleBackendCodes(mod), enabledModules)) continue;
      for (const surface of mod.entities ?? []) {
        if (
          surface.entity === entity &&
          surface.allowEdit === true &&
          areBackendCodesEnabled(surface.backendModules, enabledModules) &&
          can(`${surface.resource}:edit`)
        ) {
          return { module: mod, surface };
        }
      }
    }
    return null;
  }, [entity, modules, enabledModules, can]);
}
