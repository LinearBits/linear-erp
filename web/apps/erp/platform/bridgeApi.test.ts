import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  acceptErpInvitationToken,
  erpEmailGate,
  erpInvitationErrorStatus,
  fetchErpInvitationByToken,
  fetchErpWorkspaces,
  openableSelection,
  type ErpWorkspaceSummary,
} from './bridgeApi';
import { ErpApiError } from '@erp-platform/api/http';

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('openableSelection', () => {
  const workspace = (
    companies: readonly string[],
    defaultCompanyId?: string,
  ): ErpWorkspaceSummary => ({
    tenantId: 'acme',
    tenantName: 'Acme',
    erpUserId: 'u1',
    email: 'ada@example.com',
    role: 'manager',
    defaultCompanyId,
    companies: companies.map((id) => ({ id, name: id })),
    enabledModules: [],
  });

  it('opens only a company the account is listed in', () => {
    const member = workspace(['uk', 'fr'], 'us');
    expect(openableSelection(member, 'fr')).toEqual({ tenantId: 'acme', companyId: 'fr' });
    // The tenant default is not theirs either: the first company they can open.
    expect(openableSelection(member, 'closed')).toEqual({ tenantId: 'acme', companyId: 'uk' });
    expect(openableSelection(member, 'us')).toEqual({ tenantId: 'acme', companyId: 'uk' });
    expect(openableSelection(workspace(['us', 'uk'], 'uk'), 'closed')).toEqual({
      tenantId: 'acme',
      companyId: 'uk',
    });
  });

  it('names no company when none was asked for, and trusts the name when none are listed', () => {
    expect(openableSelection(workspace(['us'], 'us'))).toEqual({ tenantId: 'acme' });
    expect(openableSelection(workspace(['us'], 'us'), null)).toEqual({ tenantId: 'acme' });
    expect(openableSelection(workspace([]), 'any')).toEqual({ tenantId: 'acme', companyId: 'any' });
  });
});

describe('erpEmailGate', () => {
  it('reads the server code first, then the message older servers send', () => {
    expect(erpEmailGate(new ErpApiError('nope', 403, 'email_required'))).toBe('email_required');
    expect(
      erpEmailGate(new ErpApiError('verify your email address before opening ERP workspaces', 403)),
    ).toBe('email_unverified');
    expect(erpEmailGate('an email address is required to open ERP workspaces')).toBe(
      'email_required',
    );
    expect(erpEmailGate('account suspended')).toBeNull();
    expect(erpEmailGate(new ErpApiError('account not activated', 403, 'forbidden'))).toBe(
      'email_unverified',
    );
    expect(erpEmailGate(null)).toBeNull();
  });
});

describe('fetchErpWorkspaces', () => {
  it('passes canManagePlatformAdmin through, so view-only grantees are not shown manage UI', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      json({ workspaces: [], canLaunchPlatformAdmin: true, canManagePlatformAdmin: true }),
    );
    const managed = await fetchErpWorkspaces();
    expect(managed.canLaunchPlatformAdmin).toBe(true);
    expect(managed.canManagePlatformAdmin).toBe(true);

    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(json({ canLaunchPlatformAdmin: true }));
    expect((await fetchErpWorkspaces()).canManagePlatformAdmin).toBe(false);
  });

  it('gives a coded email refusal the canonical message a cached error string can name', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      json({ error: { code: 'email_unverified', message: 'Confirm first' } }, 403),
    );
    const err = await fetchErpWorkspaces().catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ErpApiError);
    expect((err as ErpApiError).code).toBe('email_unverified');
    expect(erpEmailGate((err as Error).message)).toBe('email_unverified');
  });
});

describe('fetchErpInvitationByToken', () => {
  it('reads the invitation the link names for the signed-in account', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      json({
        tenantName: 'Acme Corp',
        companyName: 'Acme US',
        invitedEmail: 'ada@acme.io',
        emailMatches: true,
        status: 'PENDING',
      }),
    );
    await expect(fetchErpInvitationByToken('tok 1')).resolves.toEqual({
      tenantName: 'Acme Corp',
      companyName: 'Acme US',
      invitedEmail: 'ada@acme.io',
      emailMatches: true,
      status: 'pending',
    });
    expect(String(fetchSpy.mock.calls[0]?.[0])).toContain(
      '/api/erp/invitations/by-token?token=tok+1',
    );
  });

  it('resolves null on a server without the route, and not_found for an unknown token', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      new Response('404 page not found\n', { status: 404 }),
    );
    await expect(fetchErpInvitationByToken('tok')).resolves.toBeNull();

    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(
      json({ error: 'invitation not found' }, 404),
    );
    await expect(fetchErpInvitationByToken('tok')).resolves.toMatchObject({ status: 'not_found' });
  });
});

describe('emailed-invitation error codes', () => {
  it('reads the server codes as invitation states', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(json({ error: 'expired' }, 410));
    await expect(fetchErpInvitationByToken('tok')).resolves.toMatchObject({ status: 'expired' });

    vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(json({ error: 'already_accepted' }, 409));
    const err = await acceptErpInvitationToken('tok').catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ErpApiError);
    expect((err as Error).message).toBe('This invitation was already accepted.');
    expect(erpInvitationErrorStatus(err)).toBe('accepted');
    expect(erpInvitationErrorStatus(new ErpApiError('email_mismatch', 403))).toBe('email_mismatch');
    expect(erpInvitationErrorStatus(new ErpApiError('account suspended', 403))).toBeNull();
  });
});

describe('acceptErpInvitationToken', () => {
  it('posts the token and returns the joined workspace', async () => {
    const fetchSpy = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValueOnce(json({ tenantId: 't-9', companyId: 'c-9' }));
    await expect(acceptErpInvitationToken('tok')).resolves.toEqual({
      tenantId: 't-9',
      companyId: 'c-9',
    });
    const [url, init] = fetchSpy.mock.calls[0] ?? [];
    expect(String(url)).toContain('/api/erp/invitations/accept-token');
    expect(init?.method).toBe('POST');
    expect(init?.body).toBe(JSON.stringify({ token: 'tok' }));
  });
});
