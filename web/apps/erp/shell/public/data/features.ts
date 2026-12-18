import { findBySlug } from './slugUtils';
import { PUBLIC_MODULES } from './modules';
import type { PublicScreenKey } from './screens';
import type { PublicFeatureDefinition } from './features/types';
import { SELL_OPERATE_FEATURES } from './features/sellOperate';
import { FINANCE_PEOPLE_FEATURES } from './features/financePeople';
import { SERVICE_PLATFORM_FEATURES } from './features/servicePlatform';

export type { PublicFeatureDefinition } from './features/types';

export const PUBLIC_FEATURES: PublicFeatureDefinition[] = [
  ...SELL_OPERATE_FEATURES,
  ...FINANCE_PEOPLE_FEATURES,
  ...SERVICE_PLATFORM_FEATURES,
];

const MODULE_SCREENS: Record<string, PublicScreenKey> = Object.fromEntries(
  PUBLIC_MODULES.map((m) => [m.id, m.screen]),
);

for (const feature of PUBLIC_FEATURES) {
  feature.screen ??= MODULE_SCREENS[feature.modules[0] ?? ''] ?? 'dashboard';
}

export function getFeatureBySlug(slug: string): PublicFeatureDefinition | undefined {
  return findBySlug(PUBLIC_FEATURES, slug);
}

export function getFeaturesForModule(moduleId: string): PublicFeatureDefinition[] {
  return PUBLIC_FEATURES.filter((feature) => feature.modules.includes(moduleId));
}
