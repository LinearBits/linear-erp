import type { SiteConfig } from '@linearbits/shared/api/usersApi';

export type FeatureFlagGroup = 'core' | 'interviews' | 'jobs' | 'learning' | 'erp' | 'platform';

export const FEATURE_FLAG_GROUP_LABELS: Readonly<Record<FeatureFlagGroup, string>> = {
  core: 'Core',
  interviews: 'Interviews',
  jobs: 'Jobs',
  learning: 'Learning',
  erp: 'ERP',
  platform: 'Platform',
};

interface FlagDef {
  readonly defaultOn: boolean;
  readonly dependencies: readonly string[];
  readonly failureMode: 'open' | 'closed';
  readonly group: FeatureFlagGroup;
}

const FLAG_DEFS = {
  learn: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'core' },
  interview: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'interviews' },
  interview_canvas: {
    defaultOn: true,
    dependencies: ['interview'],
    failureMode: 'open',
    group: 'interviews',
  },
  resume_studio: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'interviews' },
  jobs: { defaultOn: true, dependencies: [], failureMode: 'closed', group: 'jobs' },
  jobs_customers: { defaultOn: true, dependencies: ['jobs'], failureMode: 'closed', group: 'jobs' },
  jobs_resumes: { defaultOn: true, dependencies: ['jobs'], failureMode: 'open', group: 'jobs' },
  jobs_ai_apply: { defaultOn: true, dependencies: ['jobs'], failureMode: 'open', group: 'jobs' },
  jobs_writing_kit: { defaultOn: true, dependencies: ['jobs'], failureMode: 'open', group: 'jobs' },
  jobs_inbox: { defaultOn: true, dependencies: ['jobs'], failureMode: 'open', group: 'jobs' },
  jobs_market: { defaultOn: true, dependencies: ['jobs'], failureMode: 'open', group: 'jobs' },
  jobs_hiring: { defaultOn: true, dependencies: ['jobs'], failureMode: 'open', group: 'jobs' },
  erp: { defaultOn: true, dependencies: [], failureMode: 'closed', group: 'erp' },
  erp_self_serve_workspaces: {
    defaultOn: true,
    dependencies: ['erp'],
    failureMode: 'closed',
    group: 'erp',
  },
  erp_event: { defaultOn: true, dependencies: ['erp'], failureMode: 'open', group: 'erp' },
  admin: { defaultOn: true, dependencies: [], failureMode: 'closed', group: 'platform' },
  youtube_studio: { defaultOn: true, dependencies: [], failureMode: 'closed', group: 'platform' },
  billing: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'platform' },
  experiments: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'platform' },
  articles: { defaultOn: true, dependencies: ['learn'], failureMode: 'open', group: 'learning' },
  rooms_studio: {
    defaultOn: true,
    dependencies: ['learn'],
    failureMode: 'open',
    group: 'learning',
  },
  memory_language: {
    defaultOn: true,
    dependencies: ['learn'],
    failureMode: 'open',
    group: 'learning',
  },
  memory_rooms: {
    defaultOn: true,
    dependencies: ['learn'],
    failureMode: 'open',
    group: 'learning',
  },
  mind_maps: { defaultOn: true, dependencies: ['learn'], failureMode: 'open', group: 'learning' },
  animation_hub: {
    defaultOn: true,
    dependencies: ['learn'],
    failureMode: 'open',
    group: 'learning',
  },
  learning_analytics: {
    defaultOn: true,
    dependencies: ['learn'],
    failureMode: 'open',
    group: 'learning',
  },
  certifications: {
    defaultOn: true,
    dependencies: ['learn'],
    failureMode: 'open',
    group: 'learning',
  },
  scratch: { defaultOn: true, dependencies: ['learn'], failureMode: 'open', group: 'learning' },
  plans: { defaultOn: true, dependencies: ['learn'], failureMode: 'open', group: 'learning' },
  dojo: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'learning' },
  mobile: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'learning' },
  tech: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'learning' },
  games: { defaultOn: true, dependencies: [], failureMode: 'open', group: 'learning' },
  ext_starter_enabled: {
    defaultOn: false,
    dependencies: [],
    failureMode: 'open',
    group: 'platform',
  },
} as const satisfies Record<string, FlagDef>;

export const FEATURE_FLAGS = FLAG_DEFS;
export type FeatureFlagKey = keyof typeof FLAG_DEFS;
export const FEATURE_FLAG_KEYS = Object.keys(FLAG_DEFS) as FeatureFlagKey[];

export const DEFAULT_FEATURE_FLAGS = Object.fromEntries(
  FEATURE_FLAG_KEYS.map((key) => [key, FLAG_DEFS[key].defaultOn]),
) as Record<FeatureFlagKey, boolean>;

export interface FeatureFlagDecision {
  readonly key: FeatureFlagKey;
  readonly enabled: boolean;
  readonly state: 'enabled' | 'disabled' | 'blocked' | 'unavailable';
  readonly source: 'stored' | 'default' | 'dependency' | 'failsafe';
  readonly configuredValue: boolean;
  readonly blockedBy: readonly FeatureFlagKey[];
  readonly reason: string;
}

export interface FeatureFlagEvaluationOptions {
  readonly development?: boolean;
  readonly configTrusted?: boolean;
}

export function featureFlagDecision(
  config: Pick<SiteConfig, 'featureFlags'>,
  key: FeatureFlagKey,
  options?: FeatureFlagEvaluationOptions,
): FeatureFlagDecision {
  const def = FLAG_DEFS[key];
  const stored = config.featureFlags?.[key];
  const configuredValue = typeof stored === 'boolean' ? stored : def.defaultOn;
  const trusted = options?.configTrusted !== false;
  if (!trusted && def.failureMode === 'closed') {
    return {
      key,
      enabled: false,
      state: 'unavailable',
      source: 'failsafe',
      configuredValue,
      blockedBy: [],
      reason: 'Site configuration is unavailable for fail-closed surface',
    };
  }
  const blockedBy: FeatureFlagKey[] = [];
  for (const dep of def.dependencies as readonly FeatureFlagKey[]) {
    if (!featureFlagDecision(config, dep, options).enabled) {
      blockedBy.push(dep);
    }
  }
  if (blockedBy.length > 0) {
    return {
      key,
      enabled: false,
      state: 'blocked',
      source: 'dependency',
      configuredValue,
      blockedBy,
      reason: `Blocked by ${blockedBy.join(', ')}`,
    };
  }
  return {
    key,
    enabled: configuredValue,
    state: configuredValue ? 'enabled' : 'disabled',
    source: typeof stored === 'boolean' ? 'stored' : 'default',
    configuredValue,
    blockedBy: [],
    reason: configuredValue ? 'Enabled' : 'Disabled',
  };
}

export function isFeatureFlagEnabled(
  config: Pick<SiteConfig, 'featureFlags'>,
  key: FeatureFlagKey,
  options?: FeatureFlagEvaluationOptions,
): boolean {
  return featureFlagDecision(config, key, options).enabled;
}

const EXTENDED_DEFAULTS: Readonly<Record<string, boolean>> = {
  ext_course_workbench_enabled: true,
  ext_study_journal_enabled: true,
};

export function isExtendedFeatureFlagEnabled(
  config: Pick<SiteConfig, 'featureFlags'>,
  key: string,
  options?: FeatureFlagEvaluationOptions,
): boolean {
  if (Object.hasOwn(FLAG_DEFS, key)) {
    return isFeatureFlagEnabled(config, key as FeatureFlagKey, options);
  }
  const stored = (config.featureFlags as Record<string, boolean | undefined> | undefined)?.[key];
  if (typeof stored === 'boolean') return stored;
  return EXTENDED_DEFAULTS[key] ?? false;
}
