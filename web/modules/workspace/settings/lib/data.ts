import { useCallback } from 'react';
import { callErpFunction, erpRequest, getEntity } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { fetchTenantBillingOverview } from '@erp-platform/api/platformApi';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpBootstrap } from '@erp/hooks/useErpSession';
import { readAppCatalogue } from './apps';
import { modulesOn } from './common';
import { readPostingAccounts } from './financeSettings';

/**
 * The settings screens' shared reads. Keys are shared, so the hub's summaries
 * and the pages they open read one cache entry.
 */

export interface ModuleSettingsResponse {
  readonly rows?: readonly Readonly<Record<string, unknown>>[] | null;
  readonly can_write?: boolean;
}

/** `getModuleSettings` for one category (`settings:rules:<category>`). */
export function useModuleSettingsRows(category: string | null) {
  return useReviewResource(category ? `settings:rules:${category}` : null, (signal) =>
    callErpFunction<ModuleSettingsResponse | null>(
      'getModuleSettings',
      { category: category ?? '' },
      signal,
    ),
  );
}

/** The open company's full row (the bootstrap's company lacks most columns). */
export function useCompanyRecord(companyId: string | undefined) {
  return useReviewResource(companyId ? `settings:company:${companyId}` : null, (signal) =>
    getEntity('Company', companyId ?? '', signal),
  );
}

/** The posting profile, one row per posting symbol (`getPostingAccounts`, account:view). */
export function usePostingAccounts(enabled: boolean) {
  return useReviewResource(enabled ? 'settings:posting' : null, async (signal) =>
    readPostingAccounts(await callErpFunction<unknown>('getPostingAccounts', {}, signal)),
  );
}

/** The tenant's app catalogue, as the Apps page reads it. */
export function useAppCatalogue(enabled: boolean) {
  return useErpResource(enabled ? 'settings:apps' : null, async (signal) =>
    readAppCatalogue(
      unwrapData(await erpRequest('/api/v1/plugins', { query: { surface: 'tenant' }, signal })),
    ),
  );
}

/** The signed-in person's ERP account, with their stored preferences (`GET /auth/me`). */
export function useMe() {
  return useErpResource('settings:me', async (signal) =>
    unwrapData<Record<string, unknown> | null>(await erpRequest('/api/v1/auth/me', { signal })),
  );
}

/** Whether the workspace runs any of the given backend modules (stable per bootstrap). */
export function useModulesOn(): (codes: readonly string[]) => boolean {
  const enabled = useErpBootstrap().data?.enabledModules;
  return useCallback((codes: readonly string[]) => modulesOn(enabled, codes), [enabled]);
}

/** The subscription and the plans on offer; an account with no subscription reads as none. */
export async function loadBillingOverview(signal?: AbortSignal): Promise<{
  readonly subscription: unknown;
  readonly plans: readonly unknown[];
}> {
  const { subscription, plans } = await fetchTenantBillingOverview(signal);
  const hasSubscription =
    !!subscription && typeof subscription === 'object' && Object.keys(subscription).length > 0;
  return { subscription: hasSubscription ? subscription : null, plans };
}
