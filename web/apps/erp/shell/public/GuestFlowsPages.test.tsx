/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { currentSelection, resetErpSessionForTests } from '@erp-platform/api/session';

const mocks = vi.hoisted(() => ({
  openAuthDialog: vi.fn(),
  signOut: vi.fn(),
  accountId: null as string | null,
  email: 'ada@acme.io',
}));

vi.mock('@/platform/session/authDialogStore', () => ({ openAuthDialog: mocks.openAuthDialog }));

vi.mock('@/platform/session/authContext', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/platform/session/authContext')>();
  return {
    ...actual,
    useAuthOptional: () =>
      mocks.accountId
        ? { profile: { id: mocks.accountId, email: mocks.email }, signOut: mocks.signOut }
        : null,
  };
});

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  usePadAccountId: () => ({ id: mocks.accountId, loading: false }),
  useErpWorkspaces: () => ({ data: undefined, loading: false, error: null, reload: vi.fn() }),
}));

vi.mock('./PublicSiteFrame', () => ({
  PublicSiteFrame: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));

import {
  AcceptInvitePage,
  PublicCustomerSignupPage,
  TenantOnboardingPage,
} from './GuestFlowsPages';

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

const PENDING = {
  tenantName: 'Acme Corp',
  companyName: 'Acme US',
  invitedEmail: 'ada@acme.io',
  emailMatches: true,
  status: 'pending',
};

function respond(byToken: () => Response, accept?: () => Response) {
  return vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
    const path = new URL(String(input), 'http://api.test').pathname;
    if (path === '/api/erp/invitations/by-token') return byToken();
    if (path === '/api/erp/invitations/accept-token' && accept) return accept();
    return json({ error: 'unexpected' }, 500);
  });
}

it.each([null, 'pad-1'])('does not advertise closed workspace creation to %s', (accountId) => {
  mocks.accountId = accountId;
  render(
    <MemoryRouter initialEntries={['/erp/onboarding']}>
      <TenantOnboardingPage />
    </MemoryRouter>,
  );
  expect(
    screen.getByText('Self-service workspace provisioning is currently disabled'),
  ).toBeTruthy();
  expect(screen.queryByText('Sign in to create an ERP workspace')).toBeNull();
  expect(screen.getByRole('link', { name: 'Request a demo' }).getAttribute('href')).toBe(
    '/erp#demo',
  );
});

function renderAt(url: string) {
  const full = url.startsWith('/erp') ? url : `/erp${url}`;
  return render(
    <MemoryRouter initialEntries={[full]}>
      <Routes>
        <Route path="/erp/accept-invite" element={<AcceptInvitePage />} />
        <Route path="/erp/customer-signup" element={<PublicCustomerSignupPage />} />
        <Route path="/erp/workspaces" element={<div>Workspaces list</div>} />
        <Route path="/erp/onboarding" element={<div>Onboarding wizard</div>} />
        <Route path="/erp/workspace" element={<div>ERP home</div>} />
        <Route path="/erp" element={<div>ERP overview</div>} />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  window.localStorage.clear();
  resetErpSessionForTests();
  mocks.accountId = null;
  mocks.email = 'ada@acme.io';
  mocks.signOut.mockResolvedValue({});
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  resetErpSessionForTests();
});

describe('AcceptInvitePage', () => {
  it('asks a signed-out visitor to sign in to LinearBits, never for a workspace password', () => {
    renderAt('/accept-invite?token=tok-1');
    expect(mocks.openAuthDialog).toHaveBeenCalledWith({
      tab: 'login',
      source: 'erp-accept-invite',
    });
    expect(screen.getByRole('button', { name: 'Sign in to accept' })).toBeTruthy();
    expect(document.querySelector('input[type="password"]')).toBeNull();
  });

  it('joins in one click as the signed-in LinearBits email and opens the workspace', async () => {
    mocks.accountId = 'pad-1';
    const fetchSpy = respond(
      () => json(PENDING),
      () => json({ tenantId: 't-9', companyId: 'c-9' }),
    );
    renderAt('/accept-invite?token=tok-1');
    const join = await screen.findByRole('button', { name: 'Join Acme US' });
    expect(screen.getByText('Acme US (Acme Corp)')).toBeTruthy();
    expect(screen.getByText('ada@acme.io')).toBeTruthy();
    expect(document.querySelector('input[type="password"]')).toBeNull();

    fireEvent.click(join);
    expect(await screen.findByText('ERP home')).toBeTruthy();
    expect(currentSelection()).toEqual({ tenantId: 't-9', companyId: 'c-9' });
    const accept = fetchSpy.mock.calls.find(([url]) => String(url).includes('accept-token'));
    expect(accept?.[1]?.body).toBe(JSON.stringify({ token: 'tok-1' }));
  });

  it('shows the new state when the invitation expired before the click', async () => {
    mocks.accountId = 'pad-1';
    respond(
      () => json(PENDING),
      () => json({ error: 'expired' }, 410),
    );
    renderAt('/accept-invite?token=tok-1');
    fireEvent.click(await screen.findByRole('button', { name: 'Join Acme US' }));
    expect(await screen.findByText('This invitation has expired')).toBeTruthy();
    expect(currentSelection()).toBeNull();
  });

  it('explains an invitation for another email and offers to switch account', async () => {
    mocks.accountId = 'pad-1';
    mocks.email = 'grace@other.io';
    respond(() => json({ ...PENDING, emailMatches: false }));
    renderAt('/accept-invite?token=tok-1');
    expect(await screen.findByText('This invitation is for ada@acme.io')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /^Join/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Switch account' }));
    expect(mocks.signOut).toHaveBeenCalled();
  });

  it('says plainly when the invitation has expired and links to the workspaces', async () => {
    mocks.accountId = 'pad-1';
    respond(() => json({ ...PENDING, status: 'expired' }));
    renderAt('/accept-invite?token=tok-1');
    expect(await screen.findByText('This invitation has expired')).toBeTruthy();
    fireEvent.click(screen.getByRole('link', { name: /Open your workspaces/ }));
    expect(await screen.findByText('Workspaces list')).toBeTruthy();
  });

  it('falls back to the in-app invitation list on a server without token lookups', async () => {
    mocks.accountId = 'pad-1';
    respond(() => new Response('404 page not found\n', { status: 404 }));
    renderAt('/accept-invite?token=tok-1');
    expect(await screen.findByText('Workspaces list')).toBeTruthy();
  });

  it('shows the add-an-email step when the account has no email', async () => {
    mocks.accountId = 'pad-1';
    mocks.email = '';
    respond(() => json({ error: 'an email address is required to open ERP workspaces' }, 403));
    renderAt('/accept-invite?token=tok-1');
    expect(await screen.findByText('Add an email to your LinearBits account')).toBeTruthy();
  });
});

describe('PublicCustomerSignupPage', () => {
  it('signs up with LinearBits instead of an ERP password form', () => {
    renderAt('/customer-signup');
    expect(mocks.openAuthDialog).toHaveBeenCalledWith({
      tab: 'signup',
      source: 'erp-customer-signup',
    });
    expect(screen.getByRole('button', { name: 'Create LinearBits account' })).toBeTruthy();
    expect(document.querySelector('input[type="password"]')).toBeNull();
  });

  it('takes a signed-in visitor on to workspace setup', async () => {
    mocks.accountId = 'pad-1';
    renderAt('/customer-signup');
    expect(await screen.findByText('Onboarding wizard')).toBeTruthy();
  });

  it('tells a customer of a business that they need no account', () => {
    renderAt('/customer-signup?company=c-1');
    expect(screen.getByRole('heading', { name: 'You need no account' })).toBeTruthy();
    expect(screen.getByText(/customer page/)).toBeTruthy();
    expect(mocks.openAuthDialog).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Create LinearBits account' })).toBeNull();
  });
});
