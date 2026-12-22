import { erpRequest } from '@erp-platform/api/client';
import { ErpApiError, unwrapData } from '@erp-platform/api/http';

/**
 * The access REST endpoints that are not entities or functions: company
 * invitations (`invitations` module) and company API keys (`apikeys`).
 */

function text(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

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

const companyPath = (companyId: string, tail: string) =>
  `/api/v1/companies/${encodeURIComponent(companyId)}/${tail}`;

/** A role to give, as the invitation and new-account endpoints read it. */
export interface RoleToGive {
  readonly role_type: string;
  readonly role_id?: string;
  readonly warehouse_ids?: readonly string[];
}

/* ── Invitations ─────────────────────────────────────────────────────── */

/** A role an invitation gives; `roleId` and `name` are set for a custom one. */
export interface InvitedRole {
  readonly roleType: string;
  readonly roleId: string;
  readonly name: string;
  readonly branches: number;
}

export interface Invitation {
  readonly id: string;
  readonly email: string;
  readonly roles: readonly InvitedRole[];
  readonly status: string;
  readonly invitedAt: string;
  readonly expiresAt: string;
}

export interface CreatedInvitation extends Invitation {
  /**
   * Accept link: absolute, or a path on this origin. Returned when issuing or
   * renewing an invitation only if no email could be sent; empty otherwise, so
   * only the invitee's mailbox holds it.
   */
  readonly inviteUrl: string;
  readonly emailQueued: boolean;
}

function readInvitedRoles(row: Record<string, unknown>): readonly InvitedRole[] {
  const listed = Array.isArray(row['roles']) ? (row['roles'] as unknown[]) : [];
  const roles = listed.flatMap((raw): InvitedRole[] => {
    const role = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {};
    const roleType = text(role['role_type']).toLowerCase();
    if (!roleType) return [];
    const limits = role['warehouse_ids'];
    return [
      {
        roleType,
        roleId: text(role['role_id']),
        name: text(role['role_name']),
        branches: Array.isArray(limits) ? limits.length : 0,
      },
    ];
  });
  // An invitation sent before people could hold several roles names one.
  const only = text(row['role']).toLowerCase();
  return roles.length || !only ? roles : [{ roleType: only, roleId: '', name: '', branches: 0 }];
}

function readInvitation(row: Record<string, unknown>): Invitation {
  const expiresAt = text(row['expires_at']);
  const expired = expiresAt !== '' && new Date(expiresAt).getTime() < Date.now();
  const status = text(row['status']).toLowerCase() || 'pending';
  return {
    id: text(row['id']),
    email: text(row['email']),
    roles: readInvitedRoles(row),
    status: status === 'pending' && expired ? 'expired' : status,
    invitedAt: text(row['invited_at']) || text(row['created_at']),
    expiresAt,
  };
}

export async function listInvitations(
  companyId: string,
  signal?: AbortSignal,
): Promise<Invitation[]> {
  return rows(
    await erpRequest(companyPath(companyId, 'invitations?include_expired=true'), { signal }),
  )
    .map(readInvitation)
    .filter((inv) => inv.id && inv.status !== 'accepted');
}

export async function createInvitation(
  companyId: string,
  input: { readonly email: string; readonly roles: readonly RoleToGive[] },
): Promise<CreatedInvitation> {
  const row = unwrapData<Record<string, unknown>>(
    await erpRequest(companyPath(companyId, 'invitations'), { method: 'POST', body: input }),
  );
  return readCreatedInvitation(row);
}

export async function resendInvitation(companyId: string, id: string): Promise<CreatedInvitation> {
  const row = unwrapData<Record<string, unknown>>(
    await erpRequest(companyPath(companyId, `invitations/${encodeURIComponent(id)}/resend`), {
      method: 'POST',
    }),
  );
  return readCreatedInvitation(row);
}

function readCreatedInvitation(row: Record<string, unknown>): CreatedInvitation {
  const url = text(row['invite_url']);
  return {
    ...readInvitation(row),
    inviteUrl: url.startsWith('/') ? `${window.location.origin}${url}` : url,
    emailQueued: row['email_queued'] === true,
  };
}

export async function revokeInvitation(companyId: string, id: string): Promise<void> {
  await erpRequest(companyPath(companyId, `invitations/${encodeURIComponent(id)}`), {
    method: 'DELETE',
  });
}

/** The ERP refuses a new account for an email that already has one (409 "this email address is not available"). */
export function isEmailTaken(err: unknown): boolean {
  return err instanceof ErpApiError && err.status === 409 && /email/i.test(err.message);
}

/* ── API keys ────────────────────────────────────────────────────────── */

export interface ApiKey {
  readonly id: string;
  readonly name: string;
  readonly prefix: string;
  readonly scopes: readonly string[];
  readonly createdAt: string;
  readonly lastUsedAt: string;
  readonly expiresAt: string;
}

function readApiKey(row: Record<string, unknown>): ApiKey {
  return {
    id: text(row['id']),
    name: text(row['name']),
    prefix: text(row['key_prefix']) || text(row['prefix']),
    scopes: Array.isArray(row['scopes'])
      ? (row['scopes'] as unknown[]).filter((s): s is string => typeof s === 'string')
      : [],
    createdAt: text(row['created_at']),
    lastUsedAt: text(row['last_used_at']),
    expiresAt: text(row['expires_at']),
  };
}

export function isKeyExpired(key: ApiKey): boolean {
  return key.expiresAt !== '' && new Date(key.expiresAt).getTime() < Date.now();
}

export async function listApiKeys(companyId: string, signal?: AbortSignal): Promise<ApiKey[]> {
  return rows(await erpRequest(companyPath(companyId, 'api-keys'), { signal }))
    .map(readApiKey)
    .filter((key) => key.id);
}

function secretOf(row: Record<string, unknown>): string {
  const secret = text(row['key']) || text(row['raw_key']);
  if (!secret) throw new Error('The server did not return the new key.');
  return secret;
}

export async function createApiKey(
  companyId: string,
  input: { readonly name: string; readonly scopes: readonly string[]; readonly expiresAt?: string },
): Promise<{ readonly key: ApiKey; readonly secret: string }> {
  const row = unwrapData<Record<string, unknown>>(
    await erpRequest(companyPath(companyId, 'api-keys'), {
      method: 'POST',
      body: {
        name: input.name,
        scopes: input.scopes,
        ...(input.expiresAt ? { expires_at: input.expiresAt } : {}),
      },
    }),
  );
  return { key: readApiKey(row), secret: secretOf(row) };
}

export async function rollApiKey(companyId: string, id: string): Promise<string> {
  const row = unwrapData<Record<string, unknown>>(
    await erpRequest(companyPath(companyId, `api-keys/${encodeURIComponent(id)}/roll`), {
      method: 'POST',
    }),
  );
  return secretOf(row);
}

export async function revokeApiKey(companyId: string, id: string): Promise<void> {
  await erpRequest(companyPath(companyId, `api-keys/${encodeURIComponent(id)}`), {
    method: 'DELETE',
  });
}

/** API key scopes (`backend/erp/internal/modules/apikeys/types/scopes.go`). */
export const API_KEY_SCOPES: readonly { readonly value: string; readonly label: string }[] = [
  { value: 'read:sales', label: 'Read sales' },
  { value: 'write:sales', label: 'Record sales' },
  { value: 'read:inventory', label: 'Read stock' },
  { value: 'write:inventory', label: 'Change stock' },
  { value: 'read:finance', label: 'Read finance' },
  { value: 'write:finance', label: 'Post to finance' },
  { value: 'read:reports', label: 'Read reports' },
];

export function scopeLabel(scope: string): string {
  return API_KEY_SCOPES.find((s) => s.value === scope)?.label ?? scope;
}
