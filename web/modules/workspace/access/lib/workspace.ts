import { callErpFunction, erpRequest, listEntities } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import type { PlanLimits } from '@erp/kit/planLimits';
import { collectPages } from '@erp/kit/collectPages';
import { readMfa, readPairingMode, type MfaEnforcement, type PairingMode } from './workspaceAdmin';

/**
 * Workspace administration endpoints: sign-in security (IP allow-list, POS
 * device security, two-step policy, single sign-on), platform delivery
 * status, billing, and usage counts.
 */

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function strings(value: unknown): string[] {
  return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : [];
}

function record(payload: unknown): Record<string, unknown> {
  const data = unwrapData<unknown>(payload);
  return data && typeof data === 'object' && !Array.isArray(data)
    ? (data as Record<string, unknown>)
    : {};
}

/* ── IP allow-list (`/tenants/{tenantId}/security/ip-allowlist`) ────────── */

export interface IpAllowlist {
  readonly allowedCidrs: readonly string[];
  readonly enforceOnWeb: boolean;
  readonly enforceOnApi: boolean;
}

const allowlistPath = (tenantId: string) =>
  `/api/v1/tenants/${encodeURIComponent(tenantId)}/security/ip-allowlist`;

function readAllowlist(row: Record<string, unknown>): IpAllowlist {
  return {
    allowedCidrs: strings(row['allowed_cidrs']),
    enforceOnWeb: row['enforce_on_web'] === true,
    enforceOnApi: row['enforce_on_api'] === true,
  };
}

export async function getIpAllowlist(tenantId: string, signal: AbortSignal): Promise<IpAllowlist> {
  return readAllowlist(record(await erpRequest(allowlistPath(tenantId), { signal })));
}

export async function saveIpAllowlist(tenantId: string, value: IpAllowlist): Promise<IpAllowlist> {
  return readAllowlist(
    record(
      await erpRequest(allowlistPath(tenantId), {
        method: 'PUT',
        body: {
          allowed_cidrs: value.allowedCidrs,
          enforce_on_web: value.enforceOnWeb,
          enforce_on_api: value.enforceOnApi,
        },
      }),
    ),
  );
}

/* ── POS device security (`/pos/tenant-security`) ───────────────────────── */

export interface PosSecurity {
  readonly pairingMode: PairingMode;
  readonly deviceTtlDays: number;
  readonly allowedCidrs: readonly string[];
  readonly fingerprintRequired: boolean;
  /** Unix seconds; 0 before the first save. */
  readonly updatedAt: number;
}

function readPosSecurity(row: Record<string, unknown>): PosSecurity {
  const ttl = Number(row['device_ttl_days']);
  const updated = Number(row['updated_at']);
  return {
    pairingMode: readPairingMode(row['pairing_mode']),
    deviceTtlDays: Number.isFinite(ttl) ? ttl : 0,
    allowedCidrs: strings(row['allowed_cidrs']),
    fingerprintRequired: row['fingerprint_required'] === true,
    updatedAt: Number.isFinite(updated) ? updated : 0,
  };
}

export async function getPosSecurity(signal: AbortSignal): Promise<PosSecurity> {
  return readPosSecurity(record(await erpRequest('/api/v1/pos/tenant-security', { signal })));
}

export async function savePosSecurity(value: Omit<PosSecurity, 'updatedAt'>): Promise<PosSecurity> {
  return readPosSecurity(
    record(
      await erpRequest('/api/v1/pos/tenant-security', {
        method: 'PUT',
        body: {
          pairing_mode: value.pairingMode,
          device_ttl_days: value.deviceTtlDays,
          allowed_cidrs: value.allowedCidrs,
          fingerprint_required: value.fingerprintRequired,
        },
      }),
    ),
  );
}

/* ── Two-step sign-in policy ─────────────────────────────────────────────── */

export async function getMfaPolicy(signal: AbortSignal): Promise<MfaEnforcement> {
  const row = await callErpFunction<Record<string, unknown> | null>(
    'getTenantWorkspacePolicies',
    {},
    signal,
  );
  return readMfa(row?.['mfa_enforcement']);
}

export async function saveMfaPolicy(value: MfaEnforcement): Promise<MfaEnforcement> {
  const row = await callErpFunction<Record<string, unknown> | null>(
    'updateTenantWorkspacePolicies',
    { mfa_enforcement: value },
  );
  return readMfa(row?.['mfa_enforcement']);
}

/* ── Single sign-on (OIDC) ───────────────────────────────────────────────── */

export interface SsoConfig {
  readonly enabled: boolean;
  readonly providerLabel: string;
  readonly issuer: string;
  readonly clientId: string;
  readonly hasClientSecret: boolean;
  readonly domainAllowlist: readonly string[];
  /** The redirect URI to register with the identity provider (absolute once completed). */
  readonly signInRedirectUri: string;
  readonly trustProviderEmail: boolean;
}

function readSso(row: Record<string, unknown> | null): SsoConfig {
  const r = row ?? {};
  const redirect = text(r['sign_in_redirect_uri']);
  return {
    enabled: r['enabled'] === true,
    providerLabel: text(r['provider_label']),
    issuer: text(r['issuer']),
    clientId: text(r['client_id']),
    hasClientSecret: r['has_client_secret'] === true,
    domainAllowlist: strings(r['domain_allowlist']),
    signInRedirectUri:
      redirect.startsWith('/') && typeof window !== 'undefined'
        ? `${window.location.origin}${redirect}`
        : redirect,
    trustProviderEmail: r['trust_provider_email'] === true,
  };
}

export async function getSsoConfig(signal: AbortSignal): Promise<SsoConfig> {
  return readSso(
    await callErpFunction<Record<string, unknown> | null>('getTenantSsoConfig', {}, signal),
  );
}

export interface SsoPatch {
  readonly enabled?: boolean;
  readonly provider_label?: string;
  readonly issuer?: string;
  readonly client_id?: string;
  readonly client_secret?: string;
  readonly domain_allowlist?: readonly string[];
  readonly trust_provider_email?: boolean;
}

export async function updateSsoConfig(patch: SsoPatch): Promise<SsoConfig> {
  return readSso(
    await callErpFunction<Record<string, unknown> | null>('updateTenantSsoConfig', { ...patch }),
  );
}

export async function removeSsoConfig(): Promise<SsoConfig> {
  return readSso(
    await callErpFunction<Record<string, unknown> | null>('deleteTenantSsoConfig', {}),
  );
}

/* ── Platform delivery services ──────────────────────────────────────────── */

export interface DeliveryStatus {
  readonly email: boolean;
  readonly sms: boolean;
  readonly oidc: boolean;
  readonly ai: boolean;
  readonly emailMessage: string;
  readonly oidcMessage: string;
  readonly aiMessage: string;
}

export async function getDeliveryStatus(signal: AbortSignal): Promise<DeliveryStatus> {
  const r =
    (await callErpFunction<Record<string, unknown> | null>(
      'getPlatformIntegrationStatus',
      {},
      signal,
    )) ?? {};
  return {
    email: r['email_configured'] === true,
    sms: r['sms_configured'] === true,
    oidc: r['oidc_configured'] === true,
    ai: r['ai_configured'] === true,
    emailMessage: text(r['email_message']),
    oidcMessage: text(r['oidc_message']),
    aiMessage: text(r['ai_message']),
  };
}

/* ── Billing (`/billing/*`) ──────────────────────────────────────────────── */

export interface Subscription {
  readonly planCode: string;
  readonly status: string;
  readonly quantity: number;
  readonly cancelAtPeriodEnd: boolean;
  readonly currentPeriodStart: string;
  readonly currentPeriodEnd: string;
  readonly trialEnd: string;
  readonly canceledAt: string;
  readonly endedAt?: string | undefined;
}

export interface BillingCustomer {
  readonly name: string;
  readonly email: string;
  readonly currency: string;
  /** Minor units; negative is credit the workspace holds. */
  readonly balance: number;
  readonly delinquent: boolean;
}

export interface PaymentMethod {
  readonly id: string;
  readonly type: string;
  readonly brand: string;
  readonly last4: string;
  readonly expMonth: number;
  readonly expYear: number;
  readonly isDefault: boolean;
}

export interface Invoice {
  readonly id: string;
  readonly status: string;
  readonly currency: string;
  readonly total: number;
  readonly amountRemaining: number | null;
  readonly periodStart: string;
  readonly periodEnd: string;
  readonly dueDate: string;
  readonly paidAt: string;
  readonly hostedUrl: string;
  readonly pdfUrl: string;
}

export interface Plan {
  readonly code: string;
  readonly name: string;
  readonly description: string;
  readonly currency: string;
  readonly monthlyCents: number;
  readonly yearlyCents: number;
  readonly modules: readonly string[];
  readonly order: number;
  readonly limits: PlanLimits;
}

const limitOf = (value: unknown) => (typeof value === 'number' ? value : null);
const num = (value: unknown) => (Number.isFinite(Number(value)) ? Number(value) : 0);

function rows(payload: unknown): Record<string, unknown>[] {
  const data = unwrapData<unknown>(payload);
  const list = Array.isArray(data)
    ? data
    : data && typeof data === 'object'
      ? (data as Record<string, unknown>)['items']
      : null;
  return Array.isArray(list)
    ? list.filter((r): r is Record<string, unknown> => !!r && typeof r === 'object')
    : [];
}

function safeUrl(value: unknown): string {
  const url = text(value);
  return /^https:\/\//i.test(url) ? url : '';
}

export async function getSubscription(signal: AbortSignal): Promise<Subscription | null> {
  const data = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/billing/subscription', { signal }),
  );
  if (!data || typeof data !== 'object' || !text(data['status'])) return null;
  return {
    planCode: text(data['plan_code']),
    status: text(data['status']),
    quantity: num(data['quantity']),
    cancelAtPeriodEnd: data['cancel_at_period_end'] === true,
    currentPeriodStart: text(data['current_period_start']),
    currentPeriodEnd: text(data['current_period_end']),
    trialEnd: text(data['trial_end']),
    canceledAt: text(data['canceled_at']),
    endedAt: text(data['ended_at']),
  };
}

export async function getBillingCustomer(signal: AbortSignal): Promise<BillingCustomer | null> {
  const data = unwrapData<Record<string, unknown> | null>(
    await erpRequest('/api/v1/billing/customer', { signal }),
  );
  if (!data || typeof data !== 'object' || !text(data['stripe_customer_id'])) return null;
  return {
    name: text(data['name']),
    email: text(data['stripe_email']),
    currency: text(data['currency']),
    balance: num(data['balance']),
    delinquent: data['delinquent'] === true,
  };
}

export async function listPaymentMethods(signal: AbortSignal): Promise<PaymentMethod[]> {
  return rows(await erpRequest('/api/v1/billing/payment-methods', { signal })).map((r) => ({
    id: text(r['stripe_payment_method_id']) || text(r['id']),
    type: text(r['type']),
    brand: text(r['card_brand']),
    last4: text(r['card_last4']),
    expMonth: num(r['card_exp_month']),
    expYear: num(r['card_exp_year']),
    isDefault: r['is_default'] === true,
  }));
}

function invoiceBalance(row: Record<string, unknown>): number | null {
  const remaining = row['amount_remaining'];
  if (typeof remaining === 'number' && Number.isSafeInteger(remaining))
    return Math.max(0, remaining);
  const due = row['amount_due'];
  const paid = row['amount_paid'];
  if (
    typeof due !== 'number' ||
    !Number.isSafeInteger(due) ||
    typeof paid !== 'number' ||
    !Number.isSafeInteger(paid)
  )
    return null;
  return Math.max(0, due - paid);
}

export async function listInvoices(signal: AbortSignal) {
  const result = await collectPages(
    async (page, size) => {
      const payload = await erpRequest<{ meta?: { total?: number } }>('/api/v1/billing/invoices', {
        signal,
        query: { page: String(page), size: String(size) },
      });
      const items = rows(payload);
      const total = payload.meta?.total;
      if (typeof total !== 'number' || !Number.isSafeInteger(total) || total < 0)
        throw new Error('The billing service did not return an invoice count.');
      return { items, total };
    },
    { size: 100, maxPages: 5 },
  );
  const items = result.items.map((r) => ({
    id: text(r['stripe_invoice_id']) || text(r['id']),
    status: text(r['status']),
    currency: text(r['currency']).toUpperCase(),
    total: num(r['total']),
    amountRemaining: invoiceBalance(r),
    periodStart: text(r['period_start']),
    periodEnd: text(r['period_end']),
    dueDate: text(r['due_date']),
    paidAt: text(r['paid_at']),
    hostedUrl: safeUrl(r['hosted_invoice_url']),
    pdfUrl: safeUrl(r['invoice_pdf']),
  }));
  const unique = new Map(items.map((row) => [row.id, row]));
  return {
    items: [...unique.values()],
    total: result.total,
    truncated: result.truncated || unique.size !== items.length,
  };
}

export async function listPlans(signal: AbortSignal): Promise<Plan[]> {
  return rows(await erpRequest('/api/v1/billing/plans', { signal }))
    .filter((r) => r['is_active'] !== false)
    .map((r) => ({
      code: text(r['code']),
      name: text(r['name']) || text(r['code']),
      description: text(r['description']),
      currency: text(r['currency']),
      monthlyCents: num(r['price_monthly_cents']),
      yearlyCents: num(r['price_yearly_cents']),
      modules: strings(r['included_modules']),
      order: num(r['display_order']),
      limits: {
        people: limitOf(r['people_limit']),
        companies: limitOf(r['company_limit']),
        tills: limitOf(r['till_limit']),
      },
    }))
    .sort((a, b) => a.order - b.order || a.name.localeCompare(b.name));
}

/** A Stripe customer-portal session for this page; resolves to the portal URL. */
export async function openBillingPortal(returnUrl: string): Promise<string> {
  const data = record(
    await erpRequest('/api/v1/billing/portal', { method: 'POST', body: { return_url: returnUrl } }),
  );
  const url = safeUrl(data['url']);
  if (!url) throw new Error('The billing portal did not return a link.');
  return url;
}

/* ── Usage ───────────────────────────────────────────────────────────────── */

export interface PlanUse {
  readonly used: number;
  readonly limit: number | null;
}

/** What the whole workspace uses of its plan; no tills without the point of sale. */
export interface WorkspaceUsage {
  readonly plan: string;
  readonly people: PlanUse;
  readonly companies: PlanUse;
  readonly tills?: PlanUse;
}

export function getWorkspaceUsage(signal: AbortSignal): Promise<WorkspaceUsage> {
  return callErpFunction<WorkspaceUsage>('getWorkspaceUsage', {}, signal);
}

/** How many records of `entity` the workspace holds (an exact count, one row read). */
export async function countRecords(entity: string, signal: AbortSignal): Promise<number> {
  const page = await listEntities(entity, { size: 1, fields: ['id'], signal });
  return page.total;
}

/** Members of the workspace (every company when `companyId` is empty). */
export async function countMembers(companyId: string, signal: AbortSignal): Promise<number> {
  const result = await callErpFunction<{
    readonly total?: number;
    readonly items?: unknown[];
  } | null>('getUsers', { company_id: companyId, page: 1, size: 1 }, signal);
  return typeof result?.total === 'number' ? result.total : (result?.items?.length ?? 0);
}
