import type { ModuleFeatureFlag } from '@linearbits/sdk';
import type { SiteConfig } from '@linearbits/shared/api/usersApi';

const EXTENDED_FLAGS: readonly ModuleFeatureFlag[] = Object.freeze([
  {
    key: 'ext_course_workbench_enabled',
    label: 'Course Workbench',
    description: 'Course workbench authoring extension.',
    defaultOn: true,
  },
  {
    key: 'ext_study_journal_enabled',
    label: 'Study Journal',
    description: 'Study journal companion extension.',
    defaultOn: true,
  },
]);

export function getExtendedFeatureFlags(): readonly ModuleFeatureFlag[] {
  return EXTENDED_FLAGS;
}

export function isPackFeatureFlagEnabled(
  config: Pick<SiteConfig, 'featureFlags'>,
  key: string,
): boolean {
  const flag = EXTENDED_FLAGS.find((item) => item.key === key);
  if (!flag) return false;
  const stored = (config.featureFlags as Record<string, boolean | undefined> | undefined)?.[key];
  return typeof stored === 'boolean' ? stored : flag.defaultOn;
}
