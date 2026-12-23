import { callErpPlatformFunction, erpPlatformRequest, listPlatformEntities } from './client';

/* ── Platform Users & Super-Admin Governance ─────────────────────────────── */

export interface PlatformUserRow {
  readonly id: string;
  readonly email?: string;
  readonly full_name?: string;
  readonly role?: string;
  readonly role_type?: string;
  readonly tenant_id?: string | null;
  readonly tenant_name?: string | null;
  readonly is_active?: boolean;
  readonly mfa_enabled?: boolean;
  readonly last_login_at?: string | null;
  readonly created_at?: string | null;
}

export async function fetchPlatformUsers(
  signal?: AbortSignal,
): Promise<readonly PlatformUserRow[]> {
  const res = await callErpPlatformFunction<unknown>(
    'getPlatformUsers',
    {},
    { read: true, signal },
  );
  const rec = res && typeof res === 'object' ? (res as Record<string, unknown>) : null;
  const rows = [res, rec?.['users'], rec?.['items']].find(Array.isArray) ?? [];
  return (rows as (PlatformUserRow & { readonly status?: string })[]).map((row) => ({
    ...row,
    is_active: row.is_active !== false && ['', 'active'].includes(row.status ?? ''),
  }));
}

export async function resetPlatformUserMfa(
  userId: string,
  tenantId?: string,
): Promise<{ readonly reset?: boolean; readonly user_id?: string }> {
  return callErpPlatformFunction('resetUserMFA', { user_id: userId }, tenantId ? { tenantId } : {});
}

export async function updatePlatformUser(
  payload: {
    readonly user_id: string;
    readonly full_name?: string;
    readonly status?: 'active' | 'suspended';
    readonly role?: string;
    readonly role_type?: string;
  },
  tenantId?: string,
): Promise<unknown> {
  return callErpPlatformFunction('updateUser', payload, tenantId ? { tenantId } : {});
}

export async function deletePlatformUser(userId: string, tenantId?: string): Promise<unknown> {
  return callErpPlatformFunction('deleteUser', { user_id: userId }, tenantId ? { tenantId } : {});
}

/* ── Tenant Provisioning & Host Availability ─────────────────────────────── */

export interface HostAvailabilityResult {
  readonly available: boolean;
  readonly host?: string;
  readonly reason?: string;
}

export async function checkTenantHostAvailability(
  host: string,
  signal?: AbortSignal,
): Promise<HostAvailabilityResult> {
  return callErpPlatformFunction<HostAvailabilityResult>(
    'checkTenantHostAvailability',
    { host },
    { read: true, signal },
  );
}

export interface ProvisionTenantPayload {
  readonly store_name: string;
  readonly host: string;
  /** Who owns the workspace; an operator never does. */
  readonly owner_email: string;
  readonly industry?: string | undefined;
  readonly country?: string | undefined;
  readonly currency?: string | undefined;
  readonly timezone?: string | undefined;
  readonly phone?: string | undefined;
  readonly sales_tax_rate?: number | undefined;
  readonly prices_include_tax?: boolean | undefined;
}

export async function provisionNewTenant(
  payload: ProvisionTenantPayload,
): Promise<Record<string, unknown>> {
  return callErpPlatformFunction<Record<string, unknown>>('provisionNewTenant', { ...payload });
}

/* ── Platform Feature Flags (Revision Governance) ────────────────────────── */

export interface PlatformFeatureFlagRevision {
  readonly id: string;
  readonly status?: string;
  readonly version?: number;
  readonly change_summary?: string;
  readonly flags?: Readonly<Record<string, boolean>>;
  readonly payload?: Readonly<{ flags?: Readonly<Record<string, boolean>> }>;
  readonly created_by?: string;
  readonly created_at?: string;
  readonly approved_at?: string;
  readonly rejection_reason?: string;
}

type FeatureFlagRevisionWire = PlatformFeatureFlagRevision & {
  readonly revisionNumber?: number;
  readonly changeSummary?: string;
  readonly content?: Readonly<Record<string, boolean>>;
};

function featureFlagBasePath(tenantId?: string): string {
  return tenantId
    ? `/api/v1/workflow/tenants/${encodeURIComponent(tenantId)}/feature-flags`
    : '/api/v1/workflow/platform/feature-flags';
}

export async function fetchPlatformFeatureFlagRevisions(
  tenantId?: string,
  signal?: AbortSignal,
): Promise<readonly PlatformFeatureFlagRevision[]> {
  const res = await erpPlatformRequest<unknown>(`${featureFlagBasePath(tenantId)}/revisions`, {
    signal,
    ...(tenantId ? { tenantId } : {}),
  });
  const envelope = res as { revisions?: unknown; items?: unknown } | null;
  const rows = [res, envelope?.revisions, envelope?.items].find(Array.isArray) ?? [];
  return (rows as FeatureFlagRevisionWire[])
    .filter((row) => typeof row?.id === 'string')
    .map(({ revisionNumber, changeSummary, content, ...revision }) => ({
      ...revision,
      ...(revisionNumber !== undefined ? { version: revisionNumber } : {}),
      ...(changeSummary !== undefined ? { change_summary: changeSummary } : {}),
      ...(content ? { flags: content } : {}),
    }));
}

export async function submitPlatformFeatureFlags(
  flags: Readonly<Record<string, boolean>>,
  changeSummary: string,
  tenantId?: string,
): Promise<unknown> {
  return erpPlatformRequest(`${featureFlagBasePath(tenantId)}/submit`, {
    method: 'POST',
    body: { flags, changeSummary },
    ...(tenantId ? { tenantId } : {}),
  });
}

export async function decidePlatformFeatureFlagRevision(
  revisionId: string,
  action: 'approve' | 'reject' | 'request-live-restore',
  tenantId?: string,
  reason?: string,
): Promise<unknown> {
  return erpPlatformRequest(
    `${featureFlagBasePath(tenantId)}/revisions/${encodeURIComponent(revisionId)}/${action}`,
    {
      method: 'POST',
      body: reason ? { reason } : {},
      ...(tenantId ? { tenantId } : {}),
    },
  );
}

/* ── Unscoped Entity Explorer ───────────────────────────────────────────── */

export async function browsePlatformEntity(
  entity: string,
  page = 1,
  size = 25,
  signal?: AbortSignal,
  tenantId?: string,
): Promise<{ readonly items: readonly Record<string, unknown>[]; readonly total: number }> {
  return listPlatformEntities(entity, { page, size, signal }, tenantId);
}
