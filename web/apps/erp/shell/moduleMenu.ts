import {
  areBackendCodesEnabled,
  moduleBackendCodes,
  moduleSuite,
  parseErpSuitesProfile,
  PLATFORM_CATEGORIES,
  type ErpSuiteId,
  type PlatformCategory,
} from '@linearbits/sdk';
import { NATIVE_PLATFORM_MODULES } from '@/lib/navigation/platformModules';
import {
  installedErpModules,
  type InstalledPlatformModule,
} from '@/lib/extensions/erpContributions';
import type { ErpModuleInfo, ErpModuleMenu } from '@erp/kit/moduleMenu';

function byOrder(a: ErpModuleInfo, b: ErpModuleInfo): number {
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
export function mergeErpModules<T extends ErpModuleInfo>(
  builtIn: readonly T[],
  installed: readonly (Omit<InstalledPlatformModule, 'module'> & { readonly module: T })[],
): readonly T[] {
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

const suiteMenus = import.meta.glob<{ default: readonly ErpModuleMenu[] }>(
  './menu/*.generated.ts',
  { eager: true },
);

/** The ERP's own modules' menus (`make menu`); a `VITE_ERP_SUITES` build keeps its suites'. */
export const ERP_MODULE_MENUS: readonly ErpModuleMenu[] = Object.values(suiteMenus).flatMap(
  (file) => file.default,
);

export const ACTIVE_ERP_SUITES: ReadonlySet<ErpSuiteId> = parseErpSuitesProfile(
  (import.meta as { env?: Record<string, string | undefined> }).env?.VITE_ERP_SUITES,
);

export function filterErpModulesBySuites<T extends ErpModuleInfo>(
  modules: readonly T[],
  suites: ReadonlySet<ErpSuiteId>,
): readonly T[] {
  return modules.filter((m) => suites.has(moduleSuite(m)));
}

/**
 * Every module's menu, in the order and with the ids of `ERP_MODULES`. Code on
 * Learn and Jobs pages (sidebar, app launcher, `⌘K`) reads this and never
 * `moduleRegistry.ts`, which brings every entity definition with it.
 */
export const ERP_MENU: readonly ErpModuleMenu[] = filterErpModulesBySuites(
  mergeErpModules([...NATIVE_PLATFORM_MODULES, ...ERP_MODULE_MENUS], installedErpModules),
  ACTIVE_ERP_SUITES,
);

/**
 * Whether the tenant has the module's backend codes enabled. An empty set
 * means the bootstrap listed no modules (older tenants): nothing is hidden,
 * the server still refuses what it does not serve.
 */
export function isErpModuleEnabled(
  module: ErpModuleInfo,
  enabled: ReadonlySet<string> | undefined,
): boolean {
  return areBackendCodesEnabled(moduleBackendCodes(module), enabled);
}

export function groupErpModules<T extends ErpModuleInfo>(
  modules: readonly T[],
): { category: PlatformCategory; modules: T[] }[] {
  return PLATFORM_CATEGORIES.map((category) => ({
    category,
    modules: modules.filter((m) => m.category === category),
  })).filter((group) => group.modules.length > 0);
}
