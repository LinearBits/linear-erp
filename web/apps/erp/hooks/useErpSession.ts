import { useCallback, useSyncExternalStore } from 'react';
import { canAccessPermission } from '@linearbits/sdk';
import { setCompanyTimeZone } from '@erp/kit/days';
import '@erp/platform/rbacAliases';
import {
  fetchErpBootstrap,
  type ErpBootstrap,
  type ErpBootstrapCompany,
} from '@erp-platform/api/client';
import {
  getErpSessionState,
  subscribeErpSession,
  type ErpSessionState,
} from '@erp-platform/api/session';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';

export function useErpSession(): ErpSessionState {
  return useSyncExternalStore(subscribeErpSession, getErpSessionState, getErpSessionState);
}

/** Tenant modules, companies, and effective permissions for the open workspace. */
export function useErpBootstrap(): ErpResource<ErpBootstrap> {
  const session = useErpSession();
  const key = session.status === 'ready' ? `bootstrap:${session.epoch}` : null;
  return useErpResource(key, fetchErpBootstrap);
}

/**
 * Permission check for UI affordances. The server authorizes every call; this
 * only hides what would be refused. Without a permission payload (older
 * tenants) nothing is hidden.
 */
export function useErpCan(): (permission: string | undefined) => boolean {
  const { data } = useErpBootstrap();
  const permissions = data?.permissions ?? null;
  return useCallback(
    (permission: string | undefined) =>
      permissions === null || canAccessPermission(permissions, permission),
    [permissions],
  );
}

/**
 * The role the server signs this workspace's requests in as, for the open
 * company (`tenant_admin`, `manager`, …): undefined until the bootstrap has
 * loaded. Gate owner-only affordances on it; the server still authorizes
 * every call.
 */
export function useErpRole(): string | undefined {
  return useErpBootstrap().data?.role;
}

/** The open company (its currency and time zone), once the bootstrap has loaded. */
export function useErpCompany(): ErpBootstrapCompany | undefined {
  const session = useErpSession();
  const { data } = useErpBootstrap();
  const opened = session.status === 'ready' ? session.selection.companyId : undefined;
  const companyId = opened ?? data?.companyId;
  const companies = data?.companies ?? [];
  return (
    companies.find((c) => c.id === companyId) ?? companies.find((c) => c.isDefault) ?? companies[0]
  );
}

/**
 * Keeps the calendar-day helpers (`localIsoDay` and the bounds of a day) on the
 * open company's time zone, the one the server buckets its reports by. Called
 * above the screens, so each one renders with the zone already set.
 */
export function useCompanyTimeZone(): void {
  setCompanyTimeZone(useErpCompany()?.timezone);
}

/** The open company's currency, for money values that carry none of their own. */
export function useErpCurrency(): string | undefined {
  return useErpCompany()?.currency;
}
