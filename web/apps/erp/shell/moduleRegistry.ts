import type { ComponentType } from 'react';
import {
  areBackendCodesEnabled,
  moduleBackendCodes,
  moduleNeedsWorkspace,
  moduleSuite,
  parseErpSuitesProfile,
  PLATFORM_CATEGORIES,
  type ErpSuiteId,
  type PlatformCategory,
  type PlatformModule,
} from '@linearbits/sdk';
import { NATIVE_PLATFORM_MODULES } from '@/lib/navigation/platformModules';
import {
  installedErpModules,
  type InstalledPlatformModule,
} from '@/lib/extensions/erpContributions';

/**
 * Every platform module is a folder with a `module.ts` manifest exporting
 * `defineModule(...)`. Manifests are tiny and eager; their pages stay lazy
 * behind `load()`.
 */
const manifests = import.meta.glob<{ default: PlatformModule }>(
  ['../../../modules/*/*/module.ts', '!../../../modules/*/_*/module.ts'],
  {
    eager: true,
  },
);

export { areBackendCodesEnabled };

function byOrder(a: PlatformModule, b: PlatformModule): number {
  const category =
    PLATFORM_CATEGORIES.indexOf(a.category) - PLATFORM_CATEGORIES.indexOf(b.category);
  if (category !== 0) return category;
  return (a.order ?? 100) - (b.order ?? 100) || a.title.localeCompare(b.title);
}

/**
 * Built-in modules plus any installed extension packs contributing
 * `PlatformModule` definitions. Duplicate IDs are rejected so one module
 * cannot silently shadow another.
 */
export function mergeErpModules(
  builtIn: readonly PlatformModule[],
  installed: readonly InstalledPlatformModule[],
): readonly PlatformModule[] {
  const owners = new Map<string, string>(builtIn.map((m) => [m.id, 'built-in']));
  for (const { source, module } of installed) {
    const owner = owners.get(module.id);
    if (owner) {
      throw new Error(`${source}: ERP module id "${module.id}" is already used by ${owner}`);
    }
    owners.set(module.id, source);
  }
  return [...builtIn, ...installed.map((entry) => entry.module)].sort(byOrder);
}

export const ERP_ALL_MODULES: readonly PlatformModule[] = mergeErpModules(
  [...NATIVE_PLATFORM_MODULES, ...Object.values(manifests).map((m) => m.default)],
  installedErpModules,
);

function resolveActiveErpSuites(
  raw = (import.meta as { env?: Record<string, string | undefined> }).env?.VITE_ERP_SUITES,
): ReadonlySet<ErpSuiteId> {
  return parseErpSuitesProfile(raw);
}

export function filterErpModulesBySuites(
  modules: readonly PlatformModule[],
  suites: ReadonlySet<ErpSuiteId>,
): readonly PlatformModule[] {
  return modules.filter((m) => suites.has(moduleSuite(m)));
}

export const ERP_MODULES: readonly PlatformModule[] = filterErpModulesBySuites(
  ERP_ALL_MODULES,
  resolveActiveErpSuites(),
);

/**
 * Whether the tenant has the module's backend codes enabled. An empty set
 * means the bootstrap listed no modules (older tenants): nothing is hidden,
 * the server still refuses what it does not serve.
 */
export function isErpModuleEnabled(
  module: PlatformModule,
  enabled: ReadonlySet<string> | undefined,
): boolean {
  return areBackendCodesEnabled(moduleBackendCodes(module), enabled);
}

/**
 * True when the module talks to the embedded ERP runtime (`/api/v1`): a
 * workspace-only module, or one that names backend modules or entity tables.
 */
export function moduleNeedsErpRuntime(module: PlatformModule): boolean {
  return moduleNeedsWorkspace(module);
}

const guestWorkflowLoaders = import.meta.glob<{ default: ComponentType }>(
  '../../../modules/*/*/pages/SharedWorkflowPage.tsx',
);
const posTerminalLoaders = import.meta.glob<{ default: ComponentType }>(
  '../../../modules/sales/pos/pages/PosTerminalPage.tsx',
);

/**
 * Resolves the guest shared-workflow page registered by the active workflow
 * module through glob discovery so shell routing avoids direct module imports.
 */
export async function loadSharedWorkflowPage(): Promise<{ default: ComponentType }> {
  const loader = Object.values(guestWorkflowLoaders)[0];
  if (!loader || !ERP_MODULES.some((m) => m.id === 'workflow')) {
    return { default: () => null };
  }
  return loader();
}

/**
 * Resolves the standalone shop POS terminal page registered by the active POS
 * module through glob discovery so shell routing avoids direct module imports.
 */
export async function loadPosTerminalPage(): Promise<{ default: ComponentType }> {
  const loader = Object.values(posTerminalLoaders)[0];
  if (!loader || !ERP_MODULES.some((m) => m.id === 'pos')) {
    return { default: () => null };
  }
  return loader();
}

export function groupErpModules(
  modules: readonly PlatformModule[],
): { category: PlatformCategory; modules: PlatformModule[] }[] {
  return PLATFORM_CATEGORIES.map((category) => ({
    category,
    modules: modules.filter((m) => m.category === category),
  })).filter((group) => group.modules.length > 0);
}
