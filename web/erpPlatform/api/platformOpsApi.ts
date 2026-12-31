import {
  callErpPlatformFunction,
  deletePlatformEntity,
  erpPlatformRequest,
  erpRequest,
  savePlatformEntity,
} from './client';
import { fetchRegistry } from './platformRegistry';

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
  /** How much of a workspace the plan covers; null is no limit. */
  readonly people_limit?: number | null;
  readonly company_limit?: number | null;
  readonly till_limit?: number | null;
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
  /** How the last recorded run ended: running, ok, failed or interrupted. */
  readonly lastResult?: string;
  readonly lastSuccess?: string;
  readonly nextRun?: string;
  readonly attempts?: number;
  readonly canRun?: boolean;
  /** Waits for an operator to start it (JOBS_ON_HOLD). */
  readonly onHold?: boolean;
}

export interface PlatformOperationsBacklog {
  readonly count: number;
  readonly items?: readonly {
    readonly id: string;
    readonly label: string;
    readonly since: string;
  }[];
}

/** How old the newest good database backup is, and how the last try ended. */
export interface PlatformBackup {
  /** Missing when no good backup has ever reported to this server. */
  readonly lastGoodAt?: string;
  /** The copy was restored once to check it. */
  readonly readBack: boolean;
  readonly sizeBytes: number;
  readonly location?: string;
  readonly lastError?: string;
  readonly limitHours: number;
  readonly late: boolean;
}

/** What has stopped in some workspace and waits for a person. */
export interface PlatformOperations {
  readonly deadLetters: PlatformOperationsBacklog;
  readonly journalRequests: PlatformOperationsBacklog;
  readonly failedJobs: PlatformOperationsBacklog;
  readonly oldestEventSeconds: number;
  readonly auditRowsLost: number;
  readonly backup?: PlatformBackup;
  readonly unavailable?: readonly string[];
}

interface PlatformSystemHealth {
  readonly operations?: PlatformOperations;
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
  readonly member_id?: string;
  readonly is_active?: boolean;
  readonly created_at?: string;
  readonly [key: string]: unknown;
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

export interface RouteLatencySummary {
  readonly method: string;
  readonly path: string;
  readonly count: number;
  readonly avg_ms: number;
  readonly p95_ms: number;
  readonly errors_5xx: number;
}

export interface PlatformMetricsSummary {
  readonly collected_at?: string;
  readonly http_requests_total: number;
  readonly http_5xx_total: number;
  readonly http_4xx_total: number;
  readonly http_in_flight: number;
  readonly http_p95_ms: number;
  readonly http_p99_ms: number;
  readonly top_slow_routes?: readonly RouteLatencySummary[];
  readonly db_queries_total: number;
  readonly db_query_errors_total: number;
  readonly db_p95_ms: number;
  readonly audit_submitted: number;
  readonly audit_dropped: number;
  readonly audit_written: number;
  readonly audit_failed: number;
  readonly audit_queue_depth: number;
  readonly audit_queue_capacity: number;
  readonly job_failures_total: number;
  readonly workflow_failures_total: number;
  readonly webhook_failures_total: number;
  readonly domain_events_total: number;
  readonly ws_clients: number;
  readonly event_bus_backpressure: number;
  readonly redis_ready: boolean;
  readonly business_sales_total: number;
  readonly business_returns_total: number;
  readonly business_payments_received_total: number;
  readonly goroutines: number;
  readonly resident_memory_bytes: number;
}

export async function fetchPlatformMetricsSummary(
  signal?: AbortSignal,
): Promise<PlatformMetricsSummary | null> {
  const res = await callErpPlatformFunction<PlatformMetricsSummary>(
    'getPlatformMetricsSummary',
    {},
    { read: true, signal },
  );
  return res ?? null;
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

/** Starts a scheduled background job now. It answers before the job has finished. */
export async function runPlatformJob(job: string): Promise<void> {
  await callErpPlatformFunction('platformRunJob', { job });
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
    readonly tenantId?: string | undefined;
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
    { read: true, signal, tenantId: params.tenantId },
  );
  return Array.isArray(res) ? (res as PlatformAuditLogRow[]) : [];
}

export async function fetchPlatformWorkflowTemplates(
  signal?: AbortSignal,
): Promise<readonly Record<string, unknown>[]> {
  return fetchRegistry('PlatformWorkflowTemplate', signal);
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
  return fetchRegistry('PlatformLogicTemplate', signal);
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
  return fetchRegistry('SystemSetting', signal);
}

export async function savePlatformSystemSetting(
  values: Readonly<Record<string, unknown>>,
  id?: string,
): Promise<Record<string, unknown>> {
  return savePlatformEntity('SystemSetting', values, id);
}
