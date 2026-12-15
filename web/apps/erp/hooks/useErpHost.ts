import { useMemo } from 'react';
import {
  areBackendCodesEnabled,
  DEFAULT_PLATFORM_CONTEXT,
  type EntityApi,
  type EntityRecord,
  type NotifyTone,
  type PlatformContext,
  type PlatformEventMap,
  type PlatformEventName,
  type PlatformHost,
} from '@linearbits/sdk';
import { useToast } from '@linearbits/sdk/ui';
import { apiUrl } from '@linearbits/shared/api/request';
import { canOpenAdminConsole } from '@/lib/adminAccess';
import { reportExtensionError, subscribePlatformEvent } from '@/lib/extensions/events';
import { courseStudyApi } from '@/lib/extensions/courseStudyApi';
import { isInstalledPackActive } from '@/lib/extensions/installedPacks';
import {
  FEATURE_FLAG_KEYS,
  isExtendedFeatureFlagEnabled,
  type FeatureFlagKey,
} from '@/lib/featureFlags';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { useAppPathname, useAppSearch } from '@/lib/navigation/useAppLocation';
import { createModuleStateStore } from '@/lib/persistence/moduleState';
import { isFeatureEnabled } from '@/lib/siteConfig';
import { useAuthOptional } from '@/platform/session/authContext';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import {
  callErpFunction,
  createEntity,
  deleteEntity,
  getEntity,
  listEntities,
  updateEntity,
} from '@erp-platform/api/client';
import {
  useErpBootstrap,
  useErpCan,
  useErpCompanyId,
  useErpRole,
  useErpSession,
} from './useErpSession';

const KNOWN_FLAGS: ReadonlySet<string> = new Set(FEATURE_FLAG_KEYS);

function entityApiFor<R extends EntityRecord>(entity: string): EntityApi<R> {
  return {
    entity,
    list: async (params) => {
      const page = await listEntities(entity, params);
      return { ...page, items: page.items as readonly R[] };
    },
    get: async (id, signal) => (await getEntity(entity, id, signal)) as R,
    create: async (values) => (await createEntity(entity, { ...values })) as R,
    update: async (id, values, expectedUpdatedAt) =>
      (await updateEntity(entity, id, { ...values }, expectedUpdatedAt)) as R,
    remove: (id) => deleteEntity(entity, id),
  };
}

function safeApiPath(path: string): string | null {
  const trimmed = String(path).trim();
  if (!trimmed.startsWith('/api/')) return null;
  const pathname = trimmed.split(/[?#]/)[0] ?? '';
  if (pathname.includes('\\') || /%2e|%2f|%5c/i.test(pathname)) return null;
  if (pathname.split('/').some((segment) => segment === '.' || segment === '..')) return null;
  return trimmed;
}

function mapToastTone(tone?: NotifyTone): 'info' | 'good' | 'bad' {
  if (tone === 'good' || tone === 'success') return 'good';
  if (tone === 'bad' || tone === 'error') return 'bad';
  return 'info';
}

/**
 * Builds the ONE unified `@linearbits/sdk` `PlatformHost` for the current
 * viewer, workspace, and module. Works identically in Personal & Learning Mode
 * and inside an active company ERP workspace. `context.path` and
 * `context.search` follow the address bar, so the host is a new object after
 * each URL change (its functions and `state` stay the same) and
 * `usePlatformContext()` re-renders with it. `navigate(path, { replace: true })`
 * rewrites the current history entry instead of adding one.
 */
export function usePlatformHostValue(
  moduleId = 'platform',
  contextOverride?: PlatformContext,
): PlatformHost {
  const auth = useAuthOptional();
  const { config, configTrusted } = useSiteConfig();
  const session = useErpSession();
  const can = useErpCan();
  const role = useErpRole();
  const enabled = useErpBootstrap().data?.enabledModules;
  const toast = useToast();

  const signedIn = Boolean(auth && !auth.isAnonymous && auth.userId);
  const accountId = signedIn ? (auth?.userId ?? null) : null;
  const displayName = auth?.profile?.display_name ?? '';
  const staff = Boolean(
    signedIn && !auth?.impersonating && canOpenAdminConsole(auth?.profile ?? null),
  );
  const selection = session.status === 'ready' ? session.selection : null;
  const tenantId = selection?.tenantId ?? null;
  const openedCompanyId = useErpCompanyId();
  const companyId = selection ? openedCompanyId : undefined;

  const state = useMemo(() => createModuleStateStore(moduleId), [moduleId]);

  const path = useAppPathname();
  const search = useAppSearch();
  const context = useMemo<PlatformContext>(
    () => contextOverride ?? { ...DEFAULT_PLATFORM_CONTEXT, path: path || '/', search },
    [contextOverride, path, search],
  );

  const services = useMemo<Omit<PlatformHost, 'context'>>(() => {
    const isFlagEnabled = (key: string): boolean => {
      if (!KNOWN_FLAGS.has(key)) {
        return isExtendedFeatureFlagEnabled(config, key, { configTrusted });
      }
      return isFeatureEnabled(config, key as FeatureFlagKey, { configTrusted });
    };

    return {
      moduleId,
      viewer: { signedIn, accountId, displayName, staff },
      workspace: {
        mode: tenantId ? 'company' : 'personal',
        tenantId,
        companyId,
        role,
      },
      navigate: (to: string, how?: { readonly replace?: boolean | undefined }) => {
        const target = String(to).trim();
        if (!target.startsWith('/') || target.startsWith('//')) return;
        navigateToAppUrl(target, how?.replace === true ? { replace: true } : undefined);
      },
      notify: (message: string, tone?: NotifyTone) => toast.push(message, mapToastTone(tone)),
      can: (permission: string) => can(permission),
      isFlagEnabled,
      isModuleActive: (id: string) =>
        isInstalledPackActive(id, isFlagEnabled) && areBackendCodesEnabled([id], enabled),
      on: <K extends PlatformEventName>(
        event: K,
        handler: (payload: PlatformEventMap[K]) => void,
      ) =>
        subscribePlatformEvent(event, (payload) => {
          try {
            handler(payload);
          } catch (error) {
            reportExtensionError(moduleId, error);
          }
        }),
      fetch: (path: string, init?: RequestInit) => {
        const safe = safeApiPath(path);
        if (!safe) {
          return Promise.reject(new Error(`host.fetch only reaches /api/* paths, got "${path}"`));
        }
        return fetch(apiUrl(safe), { ...init, credentials: 'include' });
      },
      callFunction: <T = unknown>(
        name: string,
        args: Readonly<Record<string, unknown>> = {},
        signal?: AbortSignal,
      ) => callErpFunction<T>(name, { ...args }, signal),
      entityApi: <R extends EntityRecord = EntityRecord>(entity: string) => entityApiFor<R>(entity),
      state,
      courseStudy: courseStudyApi,
    };
  }, [
    moduleId,
    signedIn,
    accountId,
    displayName,
    staff,
    tenantId,
    companyId,
    role,
    config,
    configTrusted,
    can,
    enabled,
    toast,
    state,
  ]);

  return useMemo<PlatformHost>(() => ({ ...services, context }), [services, context]);
}
