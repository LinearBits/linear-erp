import { ErpApiError, sendJson, unwrapData } from './http';
import { erpPlatformRequest, erpRequest } from './client';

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

/** `fallback` for what this role or server has no billing for; anything else is still a failure. */
function unlessRefused<T>(fallback: T): (err: unknown) => T {
  return (err) => {
    if (err instanceof ErpApiError && [403, 404, 501].includes(err.status)) return fallback;
    throw err;
  };
}

export async function fetchTenantBillingOverview(signal?: AbortSignal): Promise<{
  readonly subscription: unknown;
  readonly plans: readonly unknown[];
  readonly invoices: readonly unknown[];
}> {
  const [subscription, plans, invoices] = await Promise.all([
    unwrapped<unknown>('/api/v1/billing/subscription', { signal }).catch(unlessRefused(null)),
    unwrapped<readonly unknown[]>('/api/v1/billing/plans', { signal }).catch(unlessRefused([])),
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
