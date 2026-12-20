import { useCallback, useMemo } from 'react';
import { canOpenAdminConsole, canOpenJobs, canOpenYouTubeStudio } from '@/lib/adminAccess';
import {
  FEATURE_FLAG_KEYS,
  isExtendedFeatureFlagEnabled,
  type FeatureFlagKey,
} from '@/lib/featureFlags';
import { isFeatureEnabled } from '@/lib/siteConfig';
import { useAuthOptional } from '@/platform/session/authContext';
import { canSpeculateSignedInSession } from '@/store/auth/signedInHint';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import { isPersonalReady, type ModuleAccess, type ModulePage } from '@linearbits/sdk';
import type { ErpModuleInfo } from '@erp/kit/moduleMenu';
import { useErpSession } from './useErpSession';

const KNOWN_FLAGS: ReadonlySet<string> = new Set(FEATURE_FLAG_KEYS);

function checkAccess(
  access: ModuleAccess | undefined,
  auth: ReturnType<typeof useAuthOptional>,
  jobsCustomersEnabled: boolean,
): boolean {
  if (!access) return true;
  if (access === 'signed-in') {
    return Boolean(auth && !auth.isAnonymous);
  }
  if (access === 'jobs') {
    const signedIn = auth && !auth.isAnonymous && !auth.impersonating;
    return canOpenJobs(signedIn ? (auth.profile ?? null) : null, jobsCustomersEnabled);
  }
  if (!auth || auth.isAnonymous) return false;
  const profile = auth.impersonating ? null : (auth.profile ?? null);
  switch (access) {
    case 'admin':
      return canOpenAdminConsole(profile);
    case 'adminTier':
      return canOpenYouTubeStudio(profile);
    default:
      return false;
  }
}

export function useErpViewerAccess() {
  const auth = useAuthOptional();
  const session = useErpSession();
  const { config, configTrusted } = useSiteConfig();

  const isPersonalMode = session.status !== 'ready';
  // A returning member's `/api/auth/me` is still in flight: keep their rail, not a guest's.
  const isGuest = !auth || (auth.isAnonymous && !canSpeculateSignedInSession(auth));
  const canOpenAdmin = Boolean(
    auth && !auth.isAnonymous && !auth.impersonating && canOpenAdminConsole(auth.profile ?? null),
  );
  const jobsCustomersEnabled = isFeatureEnabled(config, 'jobs_customers', { configTrusted });

  const isFlagOn = useCallback(
    (flag: string | undefined): boolean => {
      if (!flag) return true;
      // Pack switches (`ext_*`) live outside FEATURE_FLAGS; an unknown key hides the
      // screen instead of throwing inside the rail that every signed-in route renders.
      if (!KNOWN_FLAGS.has(flag))
        return isExtendedFeatureFlagEnabled(config, flag, { configTrusted });
      return isFeatureEnabled(config, flag as FeatureFlagKey, { configTrusted });
    },
    [config, configTrusted],
  );

  const canViewModule = useCallback(
    (module: ErpModuleInfo): boolean => {
      if (!checkAccess(module.access, auth, jobsCustomersEnabled)) return false;
      if (!isFlagOn(module.featureFlag)) return false;
      if (isPersonalMode && !isPersonalReady(module)) return false;
      return true;
    },
    [auth, jobsCustomersEnabled, isFlagOn, isPersonalMode],
  );

  // Hidden only because the viewer is in Personal Mode: a company workspace would show it.
  const needsCompanyWorkspace = useCallback(
    (module: ErpModuleInfo): boolean =>
      isPersonalMode &&
      !isPersonalReady(module) &&
      checkAccess(module.access, auth, jobsCustomersEnabled) &&
      isFlagOn(module.featureFlag),
    [auth, jobsCustomersEnabled, isFlagOn, isPersonalMode],
  );

  const canViewPage = useCallback(
    (module: ErpModuleInfo, page: ModulePage): boolean => {
      if (!canViewModule(module)) return false;
      if (!checkAccess(page.access, auth, jobsCustomersEnabled)) return false;
      return isFlagOn(page.featureFlag);
    },
    [auth, canViewModule, isFlagOn, jobsCustomersEnabled],
  );

  return useMemo(
    () => ({
      isPersonalMode,
      isGuest,
      canOpenAdmin,
      canViewModule,
      canViewPage,
      needsCompanyWorkspace,
    }),
    [isPersonalMode, isGuest, canOpenAdmin, canViewModule, canViewPage, needsCompanyWorkspace],
  );
}
