import { useCallback, useMemo } from 'react';
import type { SiteAnnouncement } from '@linearbits/shared/api/usersApi';
import {
  isFeatureEnabled,
  normalizeSiteAnnouncement,
  type FeatureFlagKey,
} from '../../lib/siteConfig';
import { useSiteConfig } from './siteConfigContext';

export type { FeatureFlagKey };

export function useFeatureFlag(key: FeatureFlagKey | ''): boolean {
  const { config, configTrusted } = useSiteConfig();
  if (!key) return true;
  return isFeatureEnabled(config, key, { configTrusted });
}

export function useFeatureFlagReader(): (key: FeatureFlagKey) => boolean {
  const { config, configTrusted } = useSiteConfig();
  return useCallback(
    (key) => isFeatureEnabled(config, key, { configTrusted }),
    [config, configTrusted],
  );
}

export function useFeatureGate(): (flags: readonly FeatureFlagKey[]) => boolean {
  const { config, settled, configTrusted } = useSiteConfig();
  return useCallback(
    (flags) => {
      if (flags.length === 0) return true;
      return settled && flags.every((key) => isFeatureEnabled(config, key, { configTrusted }));
    },
    [config, settled, configTrusted],
  );
}

export function useMaintenanceMode(): { enabled: boolean; message: string } {
  const { config } = useSiteConfig();
  return {
    enabled: Boolean(config.maintenance?.enabled),
    message: config.maintenance?.message?.trim() || 'LinearBits is temporarily unavailable.',
  };
}

export function useSiteAnnouncement(): Required<SiteAnnouncement> {
  const { config } = useSiteConfig();
  return useMemo(() => normalizeSiteAnnouncement(config.announcement), [config.announcement]);
}

export function useSiteContactEmail(): string {
  const { config } = useSiteConfig();
  return config.brand?.contactEmail?.trim() || 'support@linearbits.com';
}

export function useSiteAuthorName(): string {
  const { config } = useSiteConfig();
  return config.brand?.authorName?.trim() || 'LinearBits';
}
