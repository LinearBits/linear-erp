import { ErpApiError, sendJson, unwrapData } from './http';
import {
  callErpPlatformFunction,
  deletePlatformEntity,
  erpPlatformRequest,
  erpRequest,
  listPlatformEntities,
  savePlatformEntity,
} from './client';

/**
 * Unscoped platform-operator and specialized ERP backend APIs:
 * `/api/platform/*`, `/api/v1/platform/*`, `/api/v1/observability/*`,
 * `/api/v1/export/*`, `/api/v1/ai/chat`, `/openapi.json`, `/api/v1/templates/*`,
 * `/api/v1/billing/*`, `/api/v1/giftcards/*`, `/api/v1/loyalty/*`, and
 * `/api/v1/code-revisions/*`.
 */

/** `erpRequest`, out of the `{ data }` envelope the ERP's JSON handlers answer in. */
async function unwrapped<T>(...args: Parameters<typeof erpRequest>): Promise<T> {
  return unwrapData<T>(await erpRequest<unknown>(...args));
}

/* ── AI Assistant (`/api/v1/ai/chat`) ──────────────────────────────────── */

/** One turn of a chat. A `system` turn carries the caller's instructions. */
interface ErpAiChatMessage {
  readonly role: 'system' | 'user' | 'assistant';
  readonly content: string;
}

/** The body `POST /api/v1/ai/chat` decodes strictly: the conversation, oldest first, ending with a user turn. */
export interface ErpAiChatRequest {
  readonly messages: readonly ErpAiChatMessage[];
  readonly max_tokens?: number | undefined;
}

export interface ErpAiChatResponse {
  readonly text: string;
  /** The model and provider that answered. */
  readonly model: string;
  readonly provider: string;
}

/** A plain conversation with the platform's default AI provider. It reads nothing from the ERP. */
export async function askErpAi(
  payload: ErpAiChatRequest,
  signal?: AbortSignal,
): Promise<ErpAiChatResponse> {
  return unwrapped('/api/v1/ai/chat', { method: 'POST', body: payload, read: true, signal });
}

/* ── Bulk Data Export (`/api/v1/export/`) ───────────────────────────────── */

export interface ErpExportRequest {
  readonly entity_name: string;
  readonly format: 'csv' | 'json';
  readonly columns?: readonly string[] | undefined;
  readonly filters?: Readonly<Record<string, unknown>> | undefined;
}

export async function exportErpEntities(
  payload: ErpExportRequest,
  signal?: AbortSignal,
  options?: { readonly tenantId?: string | undefined; readonly platform?: boolean | undefined },
): Promise<{ readonly filename: string; readonly mimeType: string; readonly content: string }> {
  const path = '/api/v1/export/';
  const request = {
    method: 'POST',
    body: payload,
    read: true,
    text: payload.format !== 'json',
    signal,
  } as const;
  const result =
    options?.platform || options?.tenantId
      ? await erpPlatformRequest<unknown>(path, {
          ...request,
          ...(options.tenantId ? { tenantId: options.tenantId } : {}),
        })
      : await erpRequest<unknown>(path, request);
  const ext = payload.format === 'json' ? 'json' : 'csv';
  const safeName = payload.entity_name.toLowerCase().replace(/[^a-z0-9_-]+/g, '-');
  if (typeof result === 'string') {
    return {
      filename: `${safeName}-export.${ext}`,
      mimeType: ext === 'json' ? 'application/json' : 'text/csv;charset=utf-8',
      content: result,
    };
  }
  const obj = result && typeof result === 'object' ? (result as Record<string, unknown>) : null;
  if (obj && typeof obj['csv'] === 'string') {
    return {
      filename: `${safeName}-export.csv`,
      mimeType: 'text/csv;charset=utf-8',
      content: obj['csv'],
    };
  }
  const data = obj && 'data' in obj ? obj['data'] : result;
  return {
    filename: `${safeName}-export.${ext}`,
    mimeType: 'application/json;charset=utf-8',
    content: JSON.stringify(data ?? [], null, 2),
  };
}

/* ── OpenAPI Specification (`/openapi.json`) ─────────────────────────────── */

export async function fetchErpOpenApiSpec(
  signal?: AbortSignal,
): Promise<Readonly<Record<string, unknown>>> {
  const { data } = await sendJson<Record<string, unknown>>('/openapi.json', { signal });
  if (!data || typeof data !== 'object') {
    throw new ErpApiError('OpenAPI specification unavailable.', 502);
  }
  return data;
}

/* ── Templates Studio (`/api/v1/templates/*`) ────────────────────────────── */

export async function saveTemplatePartial(payload: {
  readonly name: string;
  readonly content: string;
  readonly description?: string;
}): Promise<unknown> {
  return erpRequest('/api/v1/templates/partials', { method: 'POST', body: payload });
}

export async function previewErpTemplate(payload: {
  readonly category: string;
  readonly content: string;
}): Promise<{ readonly html?: string; readonly rendered?: string }> {
  return unwrapped('/api/v1/templates/preview', { method: 'POST', body: payload, read: true });
}

export async function validateErpTemplate(payload: {
  readonly content: string;
}): Promise<{ readonly valid: boolean; readonly error?: string }> {
  return unwrapped('/api/v1/templates/validate', { method: 'POST', body: payload, read: true });
}

/* ── Tenant Security & Billing (`/api/v1/tenants/.../security`, `/billing`) ── */

export interface TenantIpAllowlistSettings {
  readonly tenant_id?: string;
  readonly allowed_cidrs: readonly string[];
  readonly enforce_on_web: boolean;
  readonly enforce_on_api: boolean;
}

export async function fetchTenantIpAllowlist(
  tenantId: string,
  signal?: AbortSignal,
): Promise<TenantIpAllowlistSettings> {
  return unwrapped(`/api/v1/tenants/${encodeURIComponent(tenantId)}/security/ip-allowlist`, {
    signal,
  });
}

export async function updateTenantIpAllowlist(
  tenantId: string,
  payload: {
    readonly allowed_cidrs: readonly string[];
    readonly enforce_on_web: boolean;
    readonly enforce_on_api: boolean;
  },
): Promise<TenantIpAllowlistSettings> {
  return unwrapped(`/api/v1/tenants/${encodeURIComponent(tenantId)}/security/ip-allowlist`, {
    method: 'PUT',
    body: payload,
  });
}

export async function fetchTenantBillingOverview(signal?: AbortSignal): Promise<{
  readonly subscription: unknown;
  readonly plans: readonly unknown[];
  readonly invoices: readonly unknown[];
}> {
  const [subscription, plans, invoices] = await Promise.all([
    unwrapped<unknown>('/api/v1/billing/subscription', { signal }).catch(() => null),
    unwrapped<readonly unknown[]>('/api/v1/billing/plans', { signal }).catch(() => []),
    unwrapped<readonly unknown[]>('/api/v1/billing/invoices', { signal }).catch(() => []),
  ]);
  return {
    subscription,
    plans: Array.isArray(plans) ? plans : [],
    invoices: Array.isArray(invoices) ? invoices : [],
  };
}

export interface BillingCheckoutRequest {
  readonly plan_code: string;
  readonly cycle?: 'monthly' | 'yearly';
  readonly success_url?: string;
  readonly cancel_url?: string;
}

function defaultBillingReturnUrl(): string {
  return typeof window !== 'undefined' && window.location?.href
    ? window.location.href
    : 'https://localhost/erp/settings/security-billing';
}

export async function startBillingCheckout(
  planOrPayload: string | BillingCheckoutRequest,
): Promise<{ readonly url?: string }> {
  const fallbackUrl = defaultBillingReturnUrl();
  const body: BillingCheckoutRequest =
    typeof planOrPayload === 'string'
      ? {
          plan_code: planOrPayload,
          cycle: 'monthly',
          success_url: fallbackUrl,
          cancel_url: fallbackUrl,
        }
      : {
          cycle: 'monthly',
          success_url: fallbackUrl,
          cancel_url: fallbackUrl,
          ...planOrPayload,
        };
  return unwrapped('/api/v1/billing/checkout', { method: 'POST', body });
}

export async function openBillingPortal(
  returnUrl = defaultBillingReturnUrl(),
): Promise<{ readonly url?: string }> {
  return unwrapped('/api/v1/billing/portal', {
    method: 'POST',
    body: { return_url: returnUrl },
  });
}

/* ── Platform Operator APIs (`/api/platform/*`, `/api/v1/platform/*`) ────── */

export interface PlatformTenantSummary {
  readonly id: string;
  readonly name: string;
  readonly slug?: string;
  readonly host?: string | null;
  readonly code?: string | null;
  readonly tenant_type?: 'system' | 'personal' | 'organization' | string;
  readonly owner_profile_id?: string | null;
  readonly status?: string;
  readonly is_active?: boolean;
  readonly industry?: string | null;
  readonly subscription_plan?: string | null;
  readonly subscription_status?: string | null;
  readonly company_count?: number;
  readonly user_count?: number;
  readonly employee_count?: number;
  readonly module_count?: number;
  readonly countries?: readonly string[];
  readonly currencies?: readonly string[];
  readonly owner_email?: string | null;
  readonly owner_name?: string | null;
  readonly last_login_at?: string | null;
  readonly created_at?: string | null;
}

export interface PlatformPlan {
  readonly code: string;
  readonly name: string;
  readonly description: string;
  readonly currency: string;
  readonly price_monthly_cents: number;
  readonly price_yearly_cents: number;
  readonly stripe_price_monthly?: string;
  readonly stripe_price_yearly?: string;
  readonly included_modules: readonly string[];
  readonly is_active: boolean;
  readonly display_order: number;
}

interface PlatformBackgroundJob {
  readonly name: string;
  readonly status: string;
  readonly lastRun?: string;
  readonly lastError?: string;
  readonly startedAt?: string;
  readonly critical?: boolean;
  readonly panicked?: boolean;
  readonly health?: string;
}

interface PlatformSystemHealth {
  readonly status?: string;
  readonly database?: string;
  readonly redis?: string;
  readonly jobs?: readonly PlatformBackgroundJob[];
  readonly [key: string]: unknown;
}

export interface PlatformAuditLogRow {
  readonly id: string;
  readonly tenant_id?: string | null;
  readonly user_id?: string | null;
  readonly actor_email?: string | null;
  readonly action?: string;
  readonly entity_name?: string | null;
  readonly entity_id?: string | null;
  readonly created_at?: string;
  readonly details?: unknown;
  readonly [key: string]: unknown;
}

interface PlatformAccessRow {
  readonly id: string;
  readonly tenant_id?: string | null;
  readonly name?: string;
  readonly role_type?: string;
  readonly auth_user_id?: string;
  readonly is_active?: boolean;
  readonly created_at?: string;
  readonly [key: string]: unknown;
}

interface PlatformPluginEnablementRow {
  readonly tenant_id: string;
  readonly module_code: string;
  readonly enabled: boolean;
}

interface PlatformDlqEntry {
  readonly id: string;
  readonly topic?: string;
  readonly tenant_id?: string;
  readonly error?: string;
  readonly attempts?: number;
  readonly created_at?: string;
  readonly payload?: unknown;
}

export interface PlatformAnnouncement {
  readonly id: string;
  readonly title: string;
  readonly message: string;
  readonly severity?: string;
  readonly action_url?: string | null;
  readonly tenant_ids?: readonly string[];
  readonly starts_at?: string;
  readonly ends_at?: string | null;
}

interface PlatformDemoRequest {
  readonly id: string;
  readonly name?: string;
  readonly email?: string;
  readonly company?: string;
  readonly message?: string;
  readonly handled?: boolean;
  readonly created_at?: string;
}

export async function fetchPlatformTenants(
  signal?: AbortSignal,
): Promise<readonly PlatformTenantSummary[]> {
  const res = await erpPlatformRequest<unknown>('/api/platform/tenants', { signal });
  if (Array.isArray(res)) return res as PlatformTenantSummary[];
  const rec = res && typeof res === 'object' ? (res as Record<string, unknown>) : null;
  if (Array.isArray(rec?.['tenants'])) return rec['tenants'] as PlatformTenantSummary[];
  if (Array.isArray(rec?.['data'])) return rec['data'] as PlatformTenantSummary[];
  return [];
}

export async function fetchPlatformEnablementMatrix(
  signal?: AbortSignal,
): Promise<readonly PlatformPluginEnablementRow[]> {
  const res = await erpPlatformRequest<unknown>('/api/v1/platform/plugins/enablement', { signal });
  if (Array.isArray(res)) return res as PlatformPluginEnablementRow[];
  const rec = res && typeof res === 'object' ? (res as Record<string, unknown>) : null;
  return Array.isArray(rec?.['data']) ? (rec['data'] as PlatformPluginEnablementRow[]) : [];
}

export async function fetchPlatformLogLevel(
  signal?: AbortSignal,
): Promise<{ readonly level: string }> {
  return erpPlatformRequest('/api/v1/platform/logging/level', { signal });
}

export async function updatePlatformLogLevel(level: string): Promise<{ readonly level: string }> {
  return erpPlatformRequest('/api/v1/platform/logging/level', {
    method: 'PUT',
    body: { level },
  });
}

export async function fetchPlatformDlq(signal?: AbortSignal): Promise<readonly PlatformDlqEntry[]> {
  const res = await erpPlatformRequest<unknown>('/api/v1/platform/dlq/', { signal });
  return Array.isArray(res) ? (res as PlatformDlqEntry[]) : [];
}

export async function replayPlatformDlqEntry(id: string): Promise<unknown> {
  return erpPlatformRequest(`/api/v1/platform/dlq/${encodeURIComponent(id)}/replay`, {
    method: 'POST',
    body: {},
  });
}

export async function deletePlatformDlqEntry(id: string): Promise<unknown> {
  return erpPlatformRequest(`/api/v1/platform/dlq/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

export async function fetchPlatformAnnouncements(
  signal?: AbortSignal,
): Promise<readonly PlatformAnnouncement[]> {
  const res = await erpPlatformRequest<unknown>('/api/v1/platform/announcements', { signal });
  return Array.isArray(res) ? (res as PlatformAnnouncement[]) : [];
}

export async function fetchActiveAnnouncements(
  signal?: AbortSignal,
): Promise<readonly PlatformAnnouncement[]> {
  const res = await erpRequest<unknown>('/api/v1/announcements', { signal });
  return Array.isArray(res) ? (res as PlatformAnnouncement[]) : [];
}

export async function savePlatformAnnouncement(
  payload: Partial<PlatformAnnouncement> & { readonly title: string; readonly message: string },
  id?: string,
): Promise<unknown> {
  return erpPlatformRequest(
    id
      ? `/api/v1/platform/announcements/${encodeURIComponent(id)}`
      : '/api/v1/platform/announcements',
    { method: id ? 'PUT' : 'POST', body: payload },
  );
}

export async function deletePlatformAnnouncement(id: string): Promise<unknown> {
  return erpPlatformRequest(`/api/v1/platform/announcements/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
}

export async function fetchPlatformDemoRequests(
  signal?: AbortSignal,
): Promise<readonly PlatformDemoRequest[]> {
  const res = await erpPlatformRequest<unknown>('/api/v1/platform/demo-requests', { signal });
  return Array.isArray(res) ? (res as PlatformDemoRequest[]) : [];
}

export async function setDemoRequestHandled(id: string, handled: boolean): Promise<unknown> {
  return erpPlatformRequest(`/api/v1/platform/demo-requests/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: { handled },
  });
}

export async function fetchObservabilityInsights(signal?: AbortSignal): Promise<{
  readonly performance: unknown;
  readonly queries: unknown;
  readonly suggestions: unknown;
}> {
  const [performance, queries, suggestions] = await Promise.all([
    erpPlatformRequest<unknown>('/api/v1/observability/query-performance', { signal }).catch(
      () => null,
    ),
    erpPlatformRequest<unknown>('/api/v1/observability/query-insights', { signal }).catch(
      () => null,
    ),
    erpPlatformRequest<unknown>('/api/v1/observability/index-suggestions', { signal }).catch(
      () => null,
    ),
  ]);
  return { performance, queries, suggestions };
}

export async function fetchPlatformTenantSummaries(
  signal?: AbortSignal,
): Promise<readonly PlatformTenantSummary[]> {
  try {
    const rows = await callErpPlatformFunction<unknown>(
      'getPlatformTenants',
      {},
      {
        read: true,
        signal,
      },
    );
    if (Array.isArray(rows)) return rows as PlatformTenantSummary[];
  } catch {
    // Fall back to /api/platform/tenants if getPlatformTenants is unavailable.
  }
  return fetchPlatformTenants(signal);
}

export async function setPlatformTenantActive(
  tenantId: string,
  active: boolean,
): Promise<{ readonly success?: boolean; readonly is_active?: boolean }> {
  return callErpPlatformFunction(
    'platformSetTenantActive',
    { tenant_id: tenantId, active },
    { tenantId },
  );
}

export async function deletePlatformTenant(
  tenantId: string,
  confirmationName: string,
): Promise<{ readonly success?: boolean }> {
  return callErpPlatformFunction(
    'platformDeleteTenant',
    { tenant_id: tenantId, confirmation_name: confirmationName },
    { tenantId },
  );
}

export async function assignPlatformTenantAdmin(
  tenantId: string,
  userEmail: string,
): Promise<{ readonly success?: boolean; readonly message?: string }> {
  return callErpPlatformFunction('assignTenantAdmin', { tenantId, userEmail }, { tenantId });
}

export async function fetchPlatformPlans(signal?: AbortSignal): Promise<readonly PlatformPlan[]> {
  const res = await callErpPlatformFunction<unknown>(
    'platformListPlans',
    {},
    {
      read: true,
      signal,
    },
  );
  return Array.isArray(res) ? (res as PlatformPlan[]) : [];
}

export async function savePlatformPlan(plan: PlatformPlan, create = false): Promise<PlatformPlan> {
  return callErpPlatformFunction<PlatformPlan>('platformSavePlan', { ...plan, create });
}

export async function fetchPlatformSystemHealth(
  signal?: AbortSignal,
): Promise<PlatformSystemHealth> {
  const res = await callErpPlatformFunction<PlatformSystemHealth>(
    'getSystemHealth',
    {},
    {
      read: true,
      signal,
    },
  );
  return res ?? {};
}

export async function fetchPlatformAccessRows(
  entity: 'Role' | 'UserRole',
  limit = 200,
  signal?: AbortSignal,
): Promise<readonly PlatformAccessRow[]> {
  const res = await callErpPlatformFunction<unknown>(
    'getPlatformAccessRows',
    { entity, limit },
    { read: true, signal },
  );
  return Array.isArray(res) ? (res as PlatformAccessRow[]) : [];
}

export async function fetchPlatformAuditLogs(
  params: {
    readonly limit?: number | undefined;
    readonly actions?: readonly string[] | undefined;
    readonly since?: string | undefined;
    readonly before?: string | undefined;
    readonly before_id?: string | undefined;
  } = {},
  signal?: AbortSignal,
): Promise<readonly PlatformAuditLogRow[]> {
  const res = await callErpPlatformFunction<unknown>(
    'getPlatformAuditLogs',
    {
      limit: params.limit ?? 200,
      ...(params.actions?.length ? { actions: params.actions } : {}),
      ...(params.since ? { since: params.since } : {}),
      ...(params.before && params.before_id
        ? { before: params.before, before_id: params.before_id }
        : {}),
    },
    { read: true, signal },
  );
  return Array.isArray(res) ? (res as PlatformAuditLogRow[]) : [];
}

export async function fetchPlatformWorkflowTemplates(
  signal?: AbortSignal,
): Promise<readonly Record<string, unknown>[]> {
  const page = await listPlatformEntities('PlatformWorkflowTemplate', { size: 100, signal });
  return page.items;
}

export async function savePlatformWorkflowTemplate(
  values: Readonly<Record<string, unknown>>,
  id?: string,
): Promise<Record<string, unknown>> {
  return savePlatformEntity('PlatformWorkflowTemplate', values, id);
}

export async function deletePlatformWorkflowTemplate(id: string): Promise<void> {
  return deletePlatformEntity('PlatformWorkflowTemplate', id);
}

export async function fetchPlatformLogicTemplates(
  signal?: AbortSignal,
): Promise<readonly Record<string, unknown>[]> {
  const page = await listPlatformEntities('PlatformLogicTemplate', { size: 100, signal });
  return page.items;
}

export async function savePlatformLogicTemplate(
  values: Readonly<Record<string, unknown>>,
  id?: string,
): Promise<Record<string, unknown>> {
  return savePlatformEntity('PlatformLogicTemplate', values, id);
}

export async function deletePlatformLogicTemplate(id: string): Promise<void> {
  return deletePlatformEntity('PlatformLogicTemplate', id);
}

export async function fetchPlatformSystemSettings(
  signal?: AbortSignal,
): Promise<readonly Record<string, unknown>[]> {
  const page = await listPlatformEntities('SystemSetting', { size: 100, signal });
  return page.items;
}

export async function savePlatformSystemSetting(
  values: Readonly<Record<string, unknown>>,
  id?: string,
): Promise<Record<string, unknown>> {
  return savePlatformEntity('SystemSetting', values, id);
}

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
  if (Array.isArray(res)) return res as PlatformUserRow[];
  const rec = res && typeof res === 'object' ? (res as Record<string, unknown>) : null;
  if (Array.isArray(rec?.['users'])) return rec['users'] as PlatformUserRow[];
  if (Array.isArray(rec?.['items'])) return rec['items'] as PlatformUserRow[];
  return [];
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
    readonly is_active?: boolean;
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
  if (Array.isArray(res)) return res as PlatformFeatureFlagRevision[];
  const rec = res && typeof res === 'object' ? (res as Record<string, unknown>) : null;
  if (Array.isArray(rec?.['revisions'])) return rec['revisions'] as PlatformFeatureFlagRevision[];
  if (Array.isArray(rec?.['items'])) return rec['items'] as PlatformFeatureFlagRevision[];
  return [];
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

/* ── Plugin Enablement Toggle & Unscoped Entity Explorer ─────────────────── */

export async function togglePlatformPlugin(
  pluginId: string,
  enabled: boolean,
  tenantId?: string,
): Promise<unknown> {
  return erpPlatformRequest(`/api/v1/plugins/toggle/${encodeURIComponent(pluginId)}`, {
    method: 'POST',
    body: { enabled },
    ...(tenantId ? { tenantId } : {}),
  });
}

export async function browsePlatformEntity(
  entity: string,
  page = 1,
  size = 25,
  signal?: AbortSignal,
  tenantId?: string,
): Promise<{ readonly items: readonly Record<string, unknown>[]; readonly total: number }> {
  return listPlatformEntities(entity, { page, size, signal }, tenantId);
}
