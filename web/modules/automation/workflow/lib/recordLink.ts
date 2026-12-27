import { useCallback, useContext } from 'react';
import { areBackendCodesEnabled, moduleBackendCodes } from '@linearbits/sdk';
import { ErpRegistryContext, type ErpRegistryValue } from '@erp/components/registryContext';
import { sameRecordType } from '@erp/components/automationIndex';
import { erpModulePath } from '@erp/erpPaths';

/**
 * Where a record opens: its own page, or the list of its app with the record
 * beside it. Empty when its app is off or the viewer may not see it.
 */
export function recordPath(
  { modules, enabledModules, can }: ErpRegistryValue,
  entityType: string,
  id: string,
): string {
  if (!entityType || !id) return '';
  for (const mod of modules) {
    if (!areBackendCodesEnabled(moduleBackendCodes(mod), enabledModules)) continue;
    for (const surface of mod.entities ?? []) {
      if (!sameRecordType(surface.entity, entityType)) continue;
      if (!areBackendCodesEnabled(surface.backendModules, enabledModules)) continue;
      if (!can(`${surface.resource}:view`)) continue;
      const { recordPage } = surface;
      const key = encodeURIComponent(id);
      if (recordPage?.includes(':id')) return erpModulePath(mod.id, recordPage.replace(':id', key));
      return recordPage
        ? `${erpModulePath(mod.id, recordPage)}?id=${key}`
        : `${erpModulePath(mod.id, surface.id)}?record=${key}`;
    }
  }
  return '';
}

export function useRecordPath(): (entityType: string, id: string) => string {
  const registry = useContext(ErpRegistryContext);
  return useCallback((entityType, id) => recordPath(registry, entityType, id), [registry]);
}
