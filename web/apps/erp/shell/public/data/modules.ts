import { findBySlug } from './slugUtils';
import { PUBLIC_CATEGORIES, type PublicCategoryKey } from './categories';
import { COMMERCE_PUBLIC_MODULES } from './modulesCommerce';
import { ORG_PLATFORM_PUBLIC_MODULES } from './modulesOrg';
import type { PublicModuleCategoryGroup, PublicModuleDefinition } from './moduleTypes';

export type { PublicModuleCategoryGroup, PublicModuleDefinition };

export const PUBLIC_MODULES: PublicModuleDefinition[] = [
  ...COMMERCE_PUBLIC_MODULES,
  ...ORG_PLATFORM_PUBLIC_MODULES,
];

export function getModuleBySlug(slug: string): PublicModuleDefinition | undefined {
  return findBySlug(PUBLIC_MODULES, slug);
}

export function getModuleById(id: string): PublicModuleDefinition | undefined {
  return PUBLIC_MODULES.find((m) => m.id === id);
}

export function getRelatedModules(moduleId: string): PublicModuleDefinition[] {
  const mod = getModuleById(moduleId);
  if (!mod) return [];
  return mod.relatedModuleIds
    .map((id) => getModuleById(id))
    .filter((m): m is PublicModuleDefinition => m != null);
}

function getModulesByCategory(category: PublicCategoryKey): PublicModuleDefinition[] {
  return PUBLIC_MODULES.filter((m) => m.category === category);
}

export function getModulesGroupedByCategory(): PublicModuleCategoryGroup[] {
  return PUBLIC_CATEGORIES.map((c) => ({
    key: c.key,
    label: c.label,
    blurb: c.blurb,
    modules: getModulesByCategory(c.key),
  })).filter((g) => g.modules.length > 0);
}
