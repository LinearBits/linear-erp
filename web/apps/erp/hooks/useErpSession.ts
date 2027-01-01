import { useCallback, useSyncExternalStore } from 'react';
import { canAccessPermission, type PermissionMap } from '@linearbits/sdk';
import { setCompanyTimeZone } from '@erp/kit/days';
import '@erp/platform/rbacAliases';
import { fetchErpBootstrap } from '@erp-platform/api/client';
import type { ErpBootstrap, ErpBootstrapCompany } from '@erp-platform/api/bootstrap';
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
 * What a permission check reads: the loaded permission map, `all` when there
 * is nothing to gate by, or `none` while the workspace's permissions are
 * unknown. A loaded bootstrap without a permission payload (an older tenant)
 * hides nothing; neither does no open company workspace (personal mode, where
 * module access decides). An open workspace whose bootstrap is still loading
 * or failed grants nothing until it loads.
 */
export type ErpPermissionGate = PermissionMap | 'all' | 'none';

export function erpPermissionGate(
  session: ErpSessionState,
  bootstrap: ErpBootstrap | undefined,
): ErpPermissionGate {
  if (session.status !== 'ready') return 'all';
  if (!bootstrap) return 'none';
  return bootstrap.permissions ?? 'all';
}

/** Whether `gate` allows `permission`; a screen that names none is always allowed. */
export function gateAllows(gate: ErpPermissionGate, permission: string | undefined): boolean {
  if (!permission || gate === 'all') return true;
  if (gate === 'none') return false;
  return canAccessPermission(gate, permission);
}

/**
 * Permission check for UI affordances. The server authorizes every call; this
 * only hides what would be refused (see `erpPermissionGate`).
 */
export function useErpCan(): (permission: string | undefined) => boolean {
  const session = useErpSession();
  const { data } = useErpBootstrap();
  const gate = erpPermissionGate(session, data);
  return useCallback((permission: string | undefined) => gateAllows(gate, permission), [gate]);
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

/** True when the signed-in LinearBits Platform Owner opened this workspace. */
export function useErpIsPlatformOwner(): boolean {
  const data = useErpBootstrap().data;
  return data?.isPlatformOwner === true || data?.role === 'platform_admin';
}

/** True when the open workspace is the internal LinearBits Platform system workspace. */
export function useErpIsSystemWorkspace(): boolean {
  return useErpBootstrap().data?.isSystemWorkspace === true;
}

/**
 * The open company's id: the one the session chose, else the one the server
 * opened (a session that named none lands there). Undefined until either is known.
 */
export function useErpCompanyId(): string | undefined {
  const session = useErpSession();
  const { data } = useErpBootstrap();
  const opened = session.status === 'ready' ? session.selection.companyId : undefined;
  return opened || data?.companyId || undefined;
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
