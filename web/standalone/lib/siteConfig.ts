import type {
  SiteAnnouncement,
  SiteAnnouncementTone,
  SiteConfig,
} from '@linearbits/shared/api/usersApi';
import {
  DEFAULT_FEATURE_FLAGS,
  featureFlagDecision,
  isFeatureFlagEnabled,
  type FeatureFlagDecision,
  type FeatureFlagEvaluationOptions,
  type FeatureFlagKey,
} from './featureFlags';

export { DEFAULT_FEATURE_FLAGS } from './featureFlags';
export type { FeatureFlagDecision, FeatureFlagKey } from './featureFlags';
export type { SiteAnnouncement, SiteAnnouncementTone };

const SITE_ANNOUNCEMENT_TONES: readonly SiteAnnouncementTone[] = ['info', 'warning', 'success'];

export const DEFAULT_SITE_ANNOUNCEMENT: Required<SiteAnnouncement> = {
  enabled: false,
  id: '',
  message: '',
  href: '',
  tone: 'info',
  dismissible: true,
};

export const DEFAULT_SITE_CONFIG: SiteConfig = {
  featureFlags: { ...DEFAULT_FEATURE_FLAGS },
  homeHeroPageSlug: '',
  maintenance: { enabled: false, message: '' },
  freeAccess: {
    enabled: true,
    guestTasteCount: 24,
    itemIds: [],
    keepStarterProblems: false,
    rules: { difficulties: ['Easy'], guestPreview: true },
  },
  announcement: { ...DEFAULT_SITE_ANNOUNCEMENT },
  freeSolutionLanguages: ['python'],
  libraryPins: [],
};

function isAnnouncementTone(value: unknown): value is SiteAnnouncementTone {
  return SITE_ANNOUNCEMENT_TONES.includes(value as SiteAnnouncementTone);
}

export function normalizeSiteAnnouncement(
  partial: SiteAnnouncement | null | undefined,
): Required<SiteAnnouncement> {
  const merged = { ...DEFAULT_SITE_ANNOUNCEMENT, ...(partial ?? {}) };
  return {
    enabled: Boolean(merged.enabled),
    id: typeof merged.id === 'string' ? merged.id : '',
    message: typeof merged.message === 'string' ? merged.message : '',
    href: typeof merged.href === 'string' ? merged.href : '',
    tone: isAnnouncementTone(merged.tone) ? merged.tone : 'info',
    dismissible: merged.dismissible !== false,
  };
}

export function isFeatureEnabled(
  config: SiteConfig,
  key: FeatureFlagKey,
  options?: FeatureFlagEvaluationOptions,
): boolean {
  return isFeatureFlagEnabled(config, key, options);
}

export function getFeatureDecision(
  config: SiteConfig,
  key: FeatureFlagKey,
  options?: FeatureFlagEvaluationOptions,
): FeatureFlagDecision {
  return featureFlagDecision(config, key, options);
}

export function mergeSiteConfig(partial: SiteConfig | null | undefined): SiteConfig {
  if (!partial) return DEFAULT_SITE_CONFIG;
  return {
    ...DEFAULT_SITE_CONFIG,
    ...partial,
    featureFlags: {
      ...DEFAULT_SITE_CONFIG.featureFlags,
      ...(partial.featureFlags ?? {}),
    },
    maintenance: {
      ...DEFAULT_SITE_CONFIG.maintenance,
      ...(partial.maintenance ?? {}),
    },
    announcement: normalizeSiteAnnouncement(partial.announcement),
    freeAccess: {
      ...DEFAULT_SITE_CONFIG.freeAccess!,
      ...(partial.freeAccess ?? {}),
      rules: { ...(partial.freeAccess?.rules ?? {}) },
    },
  };
}
