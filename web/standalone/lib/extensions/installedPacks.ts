import type { PlatformModule } from '@linearbits/sdk';
import { installedExtensionModules } from './erpContributions';

export const inTreePlatformModules: readonly PlatformModule[] = [];

export function inTreePlatformModuleEntries(): readonly PlatformModule[] {
  return [];
}

export function installedPlatformModule(id: string): PlatformModule | undefined {
  return installedExtensionModules.find((entry) => entry.module.id === id)?.module;
}

export function isInstalledPackActive(
  id: string,
  isFlagEnabled: (key: string) => boolean,
  visiting: Set<string> = new Set(),
): boolean {
  const mod = installedPlatformModule(id);
  if (!mod) return true;
  if (visiting.has(id)) return false;
  if (mod.featureFlag && !isFlagEnabled(mod.featureFlag)) return false;
  visiting.add(id);
  try {
    for (const req of mod.requires ?? []) {
      if (!isInstalledPackActive(req, isFlagEnabled, visiting)) return false;
    }
    return true;
  } finally {
    visiting.delete(id);
  }
}
