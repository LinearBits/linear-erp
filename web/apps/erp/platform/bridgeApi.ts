import { ErpApiError, sendJson } from '@erp-platform/api/http';

/**
 * Pad-sessioned workspace discovery, provisioning, and invitation routes
 * (`backend/internal/domains/enterprise/erpbridge`): authenticated directly by the LinearBits
 * session cookie.
 */

interface ErpCompanySummary {
  readonly id: string;
  readonly name: string;
  readonly code?: string | undefined;
  readonly host?: string | undefined;
  readonly currency?: string | undefined;
  readonly role?: string | undefined;
}

export interface ErpWorkspaceSummary {
  readonly tenantId: string;
  readonly tenantName: string;
  readonly tenantCode?: string | undefined;
  readonly tenantType?: 'personal' | 'organization' | 'system' | string | undefined;
  readonly host?: string | undefined;
  readonly industry?: string | undefined;
  readonly subscriptionPlan?: string | undefined;
  readonly erpUserId: string;
  readonly email: string;
  readonly role: string;
  readonly defaultCompanyId?: string | undefined;
  readonly companies: readonly ErpCompanySummary[];
  readonly enabledModules: readonly string[];
  readonly lastLaunchedAt?: string | undefined;
}

/**
 * The workspace opened in `companyId` when the account can open that company
 * there, else in the workspace's default one when it is listed, else in the
 * first one listed: the server refuses every request that names a company
 * outside the account's list.
 */
export function openableSelection(
  workspace: ErpWorkspaceSummary,
  companyId?: string | null,
): { readonly tenantId: string; readonly companyId?: string } {
  const { tenantId, companies, defaultCompanyId } = workspace;
  if (!companyId) return { tenantId };
  const listed = (id: string) => companies.some((company) => company.id === id);
  if (!companies.length || listed(companyId)) return { tenantId, companyId };
  const fallback =
    defaultCompanyId && listed(defaultCompanyId) ? defaultCompanyId : companies[0]?.id;
  return { tenantId, ...(fallback ? { companyId: fallback } : {}) };
}

/** A pending company invitation to a workspace the account has not joined yet. */
export interface ErpWorkspaceInvitation {
  readonly invitationId: string;
  readonly tenantId: string;
  readonly tenantName: string;
  readonly companyId: string;
  readonly companyName: string;
  readonly role: string;
  readonly invitedBy?: string | undefined;
  readonly expiresAt: string;
}

/** A workspace this account owned and deleted, which it can still bring back. */
export interface ErpDeletedWorkspace {
  readonly tenantId: string;
  readonly tenantName: string;
  readonly deletedAt: string;
  readonly restoreUntil: string;
}

export interface ErpWorkspacesResponse {
  readonly workspaces: readonly ErpWorkspaceSummary[];
  readonly invitations: readonly ErpWorkspaceInvitation[];
  readonly deletedWorkspaces?: readonly ErpDeletedWorkspace[] | undefined;
  readonly canCreateWorkspace: boolean;
  readonly ownedWorkspaceCount?: number | undefined;
  readonly maxOwnedWorkspaces?: number | undefined;
  readonly baseDomain?: string | undefined;
  readonly canLaunchPlatformAdmin: boolean;
  readonly canManagePlatformAdmin?: boolean | undefined;
  readonly moduleCount: number;
}

export interface ErpHostContext {
  readonly matched: boolean;
  readonly tenantId?: string | undefined;
  readonly host?: string | undefined;
  readonly tenantName?: string | undefined;
  readonly companyId?: string | undefined;
  readonly companyName?: string | undefined;
  readonly baseDomain?: string | undefined;
}

export interface ErpProvisionRequest {
  readonly storeName: string;
  /** Workspace slug: 3–63 lowercase letters, digits, or hyphens. */
  readonly host: string;
  readonly currency?: string | undefined;
  readonly timezone?: string | undefined;
  readonly industry?: string | undefined;
  readonly country?: string | undefined;
  readonly phone?: string | undefined;
  readonly salesTaxRate?: number | undefined;
  /** The owner's till PIN, 4 to 8 digits. */
  readonly ownerPosPin?: string | undefined;
  /** Optional ERP module IDs/codes to activate at workspace creation. */
  readonly enabledModules?: readonly string[] | undefined;
}

/** Why the bridge refused a LinearBits account: it has no email, or has not confirmed it. */
export type ErpEmailGate = 'email_required' | 'email_unverified';

const EMAIL_GATE_MESSAGES: Readonly<Record<ErpEmailGate, string>> = {
  email_required: 'an email address is required to open ERP workspaces',
  email_unverified: 'verify your email address before opening ERP workspaces',
};

/**
 * The email gate behind a refused bridge call, from the server's code when it
 * sends one and otherwise from its message (older servers send only that).
 * Accepts the thrown error or the message a resource cached from it.
 */
export function erpEmailGate(error: unknown): ErpEmailGate | null {
  const code = error instanceof ErpApiError ? error.code : undefined;
  if (code === 'email_required' || code === 'email_unverified') return code;
  const message = typeof error === 'string' ? error : error instanceof Error ? error.message : '';
  if (/email address is required/i.test(message)) return 'email_required';
  if (/verify your email|^account not activated$/i.test(message)) return 'email_unverified';
  return null;
}

/** Gives an email-gate refusal its canonical message, so a cached error string still names it. */
function withGateMessage(err: unknown): unknown {
  const gate = erpEmailGate(err);
  if (!gate || !(err instanceof ErpApiError)) return err;
  return new ErpApiError(EMAIL_GATE_MESSAGES[gate], err.status, gate, err.details);
}

/** Go's plain-text 404/405 for a route this server does not register. */
function isUnroutedPath(err: unknown): boolean {
  return (
    err instanceof ErpApiError &&
    (err.status === 404 || err.status === 405) &&
    !err.code &&
    /^Request failed \(\d+\)$/.test(err.message)
  );
}

export async function fetchErpWorkspaces(signal?: AbortSignal): Promise<ErpWorkspacesResponse> {
  let data: Partial<ErpWorkspacesResponse> | null;
  try {
    ({ data } = await sendJson<Partial<ErpWorkspacesResponse> | null>('/api/erp/workspaces', {
      signal,
    }));
  } catch (err) {
    throw withGateMessage(err);
  }
  return {
    workspaces: Array.isArray(data?.workspaces) ? data.workspaces : [],
    invitations: Array.isArray(data?.invitations) ? data.invitations : [],
    deletedWorkspaces: Array.isArray(data?.deletedWorkspaces) ? data.deletedWorkspaces : [],
    canCreateWorkspace: data?.canCreateWorkspace === true,
    ownedWorkspaceCount:
      typeof data?.ownedWorkspaceCount === 'number' ? data.ownedWorkspaceCount : undefined,
    maxOwnedWorkspaces:
      typeof data?.maxOwnedWorkspaces === 'number' ? data.maxOwnedWorkspaces : undefined,
    baseDomain: typeof data?.baseDomain === 'string' ? data.baseDomain : undefined,
    canLaunchPlatformAdmin: data?.canLaunchPlatformAdmin === true,
    canManagePlatformAdmin: data?.canManagePlatformAdmin === true,
    moduleCount: typeof data?.moduleCount === 'number' ? data.moduleCount : 0,
  };
}

export async function fetchErpHostContext(
  host?: string,
  signal?: AbortSignal,
): Promise<ErpHostContext> {
  const qs = host ? `?host=${encodeURIComponent(host)}` : '';
  const { data } = await sendJson<Partial<ErpHostContext> | null>(`/api/erp/host-context${qs}`, {
    signal,
  });
  return {
    matched: data?.matched === true,
    tenantId: typeof data?.tenantId === 'string' ? data.tenantId : undefined,
    host: typeof data?.host === 'string' ? data.host : undefined,
    tenantName: typeof data?.tenantName === 'string' ? data.tenantName : undefined,
    companyId: typeof data?.companyId === 'string' ? data.companyId : undefined,
    companyName: typeof data?.companyName === 'string' ? data.companyName : undefined,
    baseDomain: typeof data?.baseDomain === 'string' ? data.baseDomain : undefined,
  };
}

export interface ErpProvisionResult {
  readonly tenantId: string;
  readonly companyId: string;
  readonly host?: string | undefined;
  readonly storeName: string;
}

export async function provisionErpWorkspace(
  request: ErpProvisionRequest,
): Promise<ErpProvisionResult | null> {
  const { data } = await sendJson<{ workspace?: ErpProvisionResult } | null>(
    '/api/erp/workspaces',
    {
      method: 'POST',
      body: request,
    },
  );
  return data?.workspace ?? null;
}

export interface ErpEmployeeCertification {
  readonly id: string;
  readonly tenantId: string;
  readonly tenantName?: string | undefined;
  readonly companyId: string;
  readonly companyName?: string | undefined;
  readonly employeeId: string;
  readonly employeeName?: string | undefined;
  readonly profileId?: string | undefined;
  readonly credentialId?: string | undefined;
  readonly certificationSlug: string;
  readonly title: string;
  readonly issuer: string;
  readonly verificationCode?: string | undefined;
  readonly issuedAt: string;
  readonly expiresAt?: string | null | undefined;
  readonly status: 'active' | 'expired' | 'revoked' | string;
}

export async function fetchErpCertifications(
  opts: { tenantId?: string; employeeId?: string } = {},
  signal?: AbortSignal,
): Promise<readonly ErpEmployeeCertification[]> {
  const params = new URLSearchParams();
  if (opts.tenantId) params.set('tenant_id', opts.tenantId);
  if (opts.employeeId) params.set('employee_id', opts.employeeId);
  const qs = params.toString();
  try {
    const { data } = await sendJson<{ certifications?: ErpEmployeeCertification[] } | null>(
      `/api/erp/certifications${qs ? `?${qs}` : ''}`,
      { signal },
    );
    return Array.isArray(data?.certifications) ? data.certifications : [];
  } catch (err) {
    if (isUnroutedPath(err)) return [];
    throw err;
  }
}

/**
 * Joins the workspace an invitation names. The LinearBits session's verified
 * email is the proof, so no ERP password is involved.
 */
export async function acceptErpInvitation(
  invitationId: string,
): Promise<{ tenantId: string; companyId: string }> {
  const { data } = await sendJson<{ tenantId?: string; companyId?: string } | null>(
    '/api/erp/invitations/accept',
    { method: 'POST', body: { invitationId } },
  );
  if (!data?.tenantId) throw new Error('The invitation could not be accepted.');
  return { tenantId: data.tenantId, companyId: data.companyId ?? '' };
}

/** Brings a deleted workspace back. `lostHost` is the web address another workspace took meanwhile. */
export async function restoreErpWorkspace(
  tenantId: string,
): Promise<{ tenantId: string; lostHost?: string | undefined }> {
  const { data } = await sendJson<{ tenantId?: string; lostHost?: string } | null>(
    '/api/erp/workspaces/restore',
    { method: 'POST', body: { tenantId } },
  );
  if (!data?.tenantId) throw new Error('The workspace could not be restored.');
  return { tenantId: data.tenantId, lostHost: data.lostHost };
}

/** An emailed invitation link, as the signed-in LinearBits account sees it. */
export interface ErpInvitationByToken {
  readonly tenantName: string;
  readonly companyName: string;
  readonly invitedEmail: string;
  /** The invitation was sent to this account's verified email. */
  readonly emailMatches: boolean;
  /** `pending` can be accepted; `accepted`, `expired` and `not_found` cannot. */
  readonly status: string;
}

/** The emailed-invitation routes' error codes, as invitation states. */
const INVITATION_ERRORS: Readonly<Record<string, { status: string; message: string }>> = {
  not_found: { status: 'not_found', message: 'We could not find this invitation.' },
  expired: { status: 'expired', message: 'This invitation has expired.' },
  already_accepted: { status: 'accepted', message: 'This invitation was already accepted.' },
  email_mismatch: {
    status: 'email_mismatch',
    message: 'This invitation was sent to another email address.',
  },
};

/**
 * The invitation state a refused token call reports (`not_found`, `expired`,
 * `accepted`, `email_mismatch`), or null for any other failure.
 */
export function erpInvitationErrorStatus(err: unknown): string | null {
  if (!(err instanceof ErpApiError)) return null;
  const key = err.code ?? err.message.trim();
  if (Object.hasOwn(INVITATION_ERRORS, key)) return INVITATION_ERRORS[key]?.status ?? null;
  return Object.values(INVITATION_ERRORS).some((e) => e.status === key) ? key : null;
}

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

/**
 * Looks up the invitation an emailed link names. Resolves null when this
 * server predates token lookups, so the caller falls back to the in-app
 * invitation list instead of a password form.
 */
export async function fetchErpInvitationByToken(
  token: string,
  signal?: AbortSignal,
): Promise<ErpInvitationByToken | null> {
  let data: Record<string, unknown> | null;
  try {
    ({ data } = await sendJson<Record<string, unknown> | null>('/api/erp/invitations/by-token', {
      query: { token },
      signal,
    }));
  } catch (err) {
    if (isUnroutedPath(err)) return null;
    const status =
      erpInvitationErrorStatus(err) ??
      (err instanceof ErpApiError && err.status === 404 ? 'not_found' : null);
    if (status && status !== 'email_mismatch') {
      return { tenantName: '', companyName: '', invitedEmail: '', emailMatches: false, status };
    }
    throw withGateMessage(err);
  }
  return {
    tenantName: text(data?.['tenantName']),
    companyName: text(data?.['companyName']),
    invitedEmail: text(data?.['invitedEmail']),
    emailMatches: data?.['emailMatches'] === true,
    status: text(data?.['status']).toLowerCase() || 'pending',
  };
}

/** Accepts an emailed invitation for the signed-in account; its verified email is the proof. */
export async function acceptErpInvitationToken(
  token: string,
): Promise<{ tenantId: string; companyId: string }> {
  let data: { tenantId?: string; companyId?: string } | null;
  try {
    ({ data } = await sendJson<{ tenantId?: string; companyId?: string } | null>(
      '/api/erp/invitations/accept-token',
      { method: 'POST', body: { token } },
    ));
  } catch (err) {
    const status = erpInvitationErrorStatus(err);
    const known = Object.values(INVITATION_ERRORS).find((e) => e.status === status);
    if (known && err instanceof ErpApiError) {
      throw new ErpApiError(known.message, err.status, known.status, err.details);
    }
    throw withGateMessage(err);
  }
  if (!data?.tenantId) throw new Error('The invitation could not be accepted.');
  return { tenantId: data.tenantId, companyId: data.companyId ?? '' };
}
