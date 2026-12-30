/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

const mocks = vi.hoisted(() => ({
  fixtures: {} as Record<string, unknown>,
  call: vi.fn(),
  revokeInvitation: vi.fn(),
  resendInvitation: vi.fn(),
  saveIpAllowlist: vi.fn(),
  savePosSecurity: vi.fn(),
  updateSsoConfig: vi.fn(),
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({
      data: {
        enabledModules: new Set<string>(),
        companies: [{ id: 'c-1', name: 'Acme', isDefault: true }],
        permissions: null,
        role: 'tenant_admin',
        authMode: 'standalone',
      },
      loading: false,
      error: null,
      errorStatus: null,
      reload: vi.fn(),
    }),
    useErpCan: () => () => true,
    useErpRole: () => 'tenant_admin',
  };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key === null ? undefined : mocks.fixtures[key],
    loading: false,
    error: null,
    errorStatus: null,
    reload: vi.fn(),
    updatedAt: key === null ? null : Date.now() - 60_000,
  }),
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpWorkspaces: () => ({ open: vi.fn() }),
  useErpCurrentWorkspace: () => undefined,
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: mocks.call,
}));

vi.mock('../lib/api', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/api')>()),
  revokeInvitation: mocks.revokeInvitation,
  resendInvitation: mocks.resendInvitation,
}));

vi.mock('../lib/workspace', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workspace')>()),
  saveIpAllowlist: mocks.saveIpAllowlist,
  savePosSecurity: mocks.savePosSecurity,
  updateSsoConfig: mocks.updateSsoConfig,
}));

import CompanyDirectoryPage from './CompanyDirectoryPage';
import PeoplePage from './PeoplePage';
import PersonPage from './PersonPage';
import { RoleDetail } from './RoleDetail';
import RoleTemplatesPage from './RoleTemplatesPage';
import SecurityPage from './SecurityPage';
import { PosSection } from './SecurityTillSection';
import SsoPage from './SsoPage';
import WebhooksPage from './WebhooksPage';

function tree(element: ReactNode, path: string, route: string) {
  return (
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={route} element={element} />
      </Routes>
    </MemoryRouter>
  );
}

function renderAt(element: ReactNode, path = '/', route = '*') {
  const view = render(tree(element, path, route));
  return { ...view, refresh: () => view.rerender(tree(element, path, route)) };
}

const press = (key: string) => fireEvent.keyDown(document.body, { key });

const session = (id: string, browser: string) => ({
  id,
  owner_id: 'u-1',
  active: true,
  browser,
  last_activity: new Date(Date.now() - 300_000).toISOString(),
});

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
  mocks.call.mockReset().mockResolvedValue({ success: true });
  mocks.revokeInvitation.mockReset().mockResolvedValue(undefined);
  mocks.fixtures = {
    'access:people::0': {
      items: [{ id: 'u-2', email: 'bo@acme.io', full_name: 'Bo Chen' }],
      total: 1,
    },
    'access:invitations': [
      {
        id: 'i-1',
        email: 'cy@acme.io',
        roles: [{ roleType: 'cashier', roleId: '', name: '', branches: 0 }],
        status: 'pending',
        invitedAt: '2026-11-20T10:00:00Z',
        expiresAt: '2026-12-20T10:00:00Z',
      },
    ],
    'access:webhooks:0': {
      items: [{ id: 'w-1', url: 'https://hooks.example.com/in', events: [], status: 'active' }],
      total: 1,
    },
    'access:webhook-dead-letters': {
      items: [{ id: 'd-1', event: 'sale.created', url: 'https://hooks.example.com/in' }],
      total: 1,
    },
    'access:person:u-1': { id: 'u-1', email: 'ana@acme.io', full_name: 'Ana Lima' },
    'access:person:u-1:companies': { companies: [] },
    'access:person:u-1:roles': [],
    'access:person:u-1:sessions': [session('s-1', 'Firefox'), session('s-2', 'Safari')],
    'entity:Company:directory': {
      items: [
        { id: 'c-1', name: 'Acme', city: 'Lisbon', currency: 'EUR' },
        { id: 'c-2', name: 'Bolt', currency: 'GBP' },
      ],
      total: 2,
      truncated: false,
    },
    'access:role-templates': [
      {
        id: 't-1',
        name: 'Store lead',
        description: 'Runs one shop floor.',
        category: 'retail',
        baseRole: 'manager',
        system: true,
        usage: 1,
        raw: {},
        index: new Map(),
      },
    ],
    'access:security:allowlist:t-1': { allowedCidrs: [], enforceOnWeb: false, enforceOnApi: false },
    'access:security:pos': {
      pairingMode: 'open',
      deviceTtlDays: 0,
      allowedCidrs: [],
      fingerprintRequired: false,
      updatedAt: 1,
    },
    'access:sso': {
      enabled: false,
      providerLabel: 'Okta',
      issuer: 'https://acme.okta.test',
      clientId: 'client',
      hasClientSecret: true,
      domainAllowlist: ['acme.io'],
      signInRedirectUri: '',
      trustProviderEmail: false,
    },
  };
});

afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

it('recovers an expired invitation with a replacement link when email delivery is unavailable', async () => {
  mocks.fixtures['access:invitations'] = [
    {
      id: 'i-1',
      email: 'cy@acme.io',
      roles: [
        { roleType: 'cashier', roleId: '', name: '', branches: 0 },
        { roleType: 'accountant', roleId: '', name: '', branches: 0 },
      ],
      status: 'expired',
    },
  ];
  mocks.resendInvitation.mockResolvedValue({
    email: 'cy@acme.io',
    inviteUrl: 'https://example.test/accept-invite?token=renewed',
    emailQueued: false,
  });
  renderAt(<PeoplePage />);
  expect(screen.getByText('Expired')).toBeTruthy();
  await act(async () => {
    fireEvent.click(screen.getByRole('button', { name: 'Renew the invitation to cy@acme.io' }));
  });
  expect(mocks.resendInvitation).toHaveBeenCalledWith('c-1', 'i-1');
  const sheet = screen.getByRole('dialog', { name: 'Invitation renewed' });
  expect(
    (within(sheet).getByRole('textbox', { name: 'Invite link' }) as HTMLInputElement).value,
  ).toBe('https://example.test/accept-invite?token=renewed');
  expect(within(sheet).getByText(/Share the link with them/)).toBeTruthy();
});

describe('focus after the last row leaves', () => {
  it('moves to the people search when the last invitation is revoked', async () => {
    const view = renderAt(<PeoplePage />);
    const revoke = screen.getByRole('button', { name: 'Revoke the invitation to cy@acme.io' });
    revoke.focus();
    fireEvent.click(revoke);
    const ask = screen.getByRole('alertdialog', { name: 'Revoke this invitation?' });
    await act(async () => {
      fireEvent.click(within(ask).getByRole('button', { name: 'Revoke' }));
    });
    expect(mocks.revokeInvitation).toHaveBeenCalledWith('c-1', 'i-1');
    mocks.fixtures['access:invitations'] = [];
    view.refresh();
    expect(screen.queryByRole('table', { name: 'Invitations waiting' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('searchbox', { name: 'Search people' }));
  });

  it('moves to the webhooks list when the last dead letter is sent again', async () => {
    const view = renderAt(<WebhooksPage />);
    const retry = screen.getByRole('button', { name: /^Retry Sale made to hooks\.example\.com/ });
    retry.focus();
    await act(async () => {
      fireEvent.click(retry);
    });
    expect(mocks.call).toHaveBeenCalledWith('retryDeadLetter', { log_id: 'd-1' });
    mocks.fixtures['access:webhook-dead-letters'] = { items: [], total: 0 };
    view.refresh();
    expect(screen.queryByRole('list', { name: 'Failed deliveries' })).toBeNull();
    expect(document.activeElement).toBe(
      screen.getByRole('link', { name: 'Deliveries to hooks.example.com' }),
    );
  });

  it('lands on the Sessions heading once signing out everywhere removes the buttons', async () => {
    const view = renderAt(<PersonPage />, '/person/u-1', '/person/:userId');
    const everywhere = screen.getByRole('button', { name: 'Sign out everywhere' });
    everywhere.focus();
    fireEvent.click(everywhere);
    const ask = screen.getByRole('alertdialog', { name: 'Sign out everywhere?' });
    await act(async () => {
      fireEvent.click(within(ask).getByRole('button', { name: 'Sign out' }));
    });
    expect(mocks.call).toHaveBeenCalledWith('revokeUserSessions', { session_ids: ['s-1', 's-2'] });
    mocks.fixtures['access:person:u-1:sessions'] = [
      { ...session('s-1', 'Firefox'), active: false },
      { ...session('s-2', 'Safari'), active: false },
    ];
    view.refresh();
    expect(screen.queryByRole('button', { name: 'Sign out everywhere' })).toBeNull();
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement?.closest('h2, h3')?.textContent).toContain('Sessions');
  });
});

describe('the j/k cursor on card views', () => {
  it('marks a company card and opens it with Enter', () => {
    renderAt(<CompanyDirectoryPage />);
    press('j');
    press('j');
    const cards = within(screen.getByRole('list', { name: 'Companies' })).getAllByRole('button');
    expect(cards[1]!.getAttribute('data-active')).toBe('true');
    expect(cards[0]!.getAttribute('data-active')).toBeNull();
    press('Enter');
    expect(screen.getByRole('dialog', { name: 'Bolt' })).toBeTruthy();
  });

  it('marks a template card and opens it with Enter', () => {
    renderAt(<RoleTemplatesPage />);
    press('j');
    const card = within(screen.getByRole('list', { name: 'Role templates' })).getByRole('button');
    expect(card.getAttribute('data-active')).toBe('true');
    press('Enter');
    expect(screen.getByRole('dialog', { name: 'Store lead' })).toBeTruthy();
  });
});

describe('a deleted custom role', () => {
  it('drops the cached role lists that still offer it', async () => {
    mocks.fixtures['access:role:r-9'] = { lines: [], settings: null };
    mocks.call.mockResolvedValue(null);
    const onDeleted = vi.fn();
    renderAt(
      <RoleDetail
        role={{ id: 'r-9', name: 'Night shift', is_system_role: false }}
        onDeleted={onDeleted}
        onUpdated={vi.fn()}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Delete custom role' }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Delete role' }));
    });
    expect(mocks.call).toHaveBeenCalledWith('deleteCustomRole', { role_id: 'r-9' });
    expect(onDeleted).toHaveBeenCalledTimes(1);
    const dropped = vi.mocked(invalidateErpResources).mock.calls.map(([prefix]) => prefix);
    expect(dropped).toContain('access:assignments:custom-roles');
    expect(dropped).toContain('access:matrix');
  });
});

describe('a saved form before its reload', () => {
  it('drops “Unsaved changes” once the allow-list saves', async () => {
    mocks.saveIpAllowlist.mockResolvedValue({
      allowedCidrs: ['203.0.113.0/24'],
      enforceOnWeb: false,
      enforceOnApi: false,
    });
    renderAt(<SecurityPage />);
    const section = screen.getByRole('region', { name: 'Address allow-list' });
    fireEvent.change(within(section).getByRole('textbox', { name: 'Allowed addresses' }), {
      target: { value: '203.0.113.0/24' },
    });
    expect(within(section).getByText('Unsaved changes')).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(section).getByRole('button', { name: 'Save allow-list' }));
    });
    expect(mocks.saveIpAllowlist).toHaveBeenCalledTimes(1);
    expect(within(section).queryByText('Unsaved changes')).toBeNull();
    expect(
      within(section).getByRole('button', { name: 'Save allow-list' }).hasAttribute('disabled'),
    ).toBe(true);
  });

  it('drops “Unsaved changes” once till security saves', async () => {
    mocks.savePosSecurity.mockResolvedValue({});
    renderAt(<SecurityPage />);
    const section = screen.getByRole('region', { name: 'Till security' });
    fireEvent.change(within(section).getByRole('textbox', { name: /Keep a till paired/ }), {
      target: { value: '30' },
    });
    expect(within(section).getByText('Unsaved changes')).toBeTruthy();
    await act(async () => {
      fireEvent.click(within(section).getByRole('button', { name: 'Save till security' }));
    });
    expect(mocks.savePosSecurity).toHaveBeenCalledWith(
      expect.objectContaining({ deviceTtlDays: 30 }),
    );
    expect(within(section).queryByText('Unsaved changes')).toBeNull();
  });

  it('shows till security read-only to anyone but the workspace owner', () => {
    renderAt(<PosSection canEdit={false} />);
    const section = screen.getByRole('region', { name: 'Till security' });
    const ttl = within(section).getByRole('textbox', { name: /Keep a till paired/ });
    expect(ttl.hasAttribute('disabled')).toBe(true);
    expect(within(section).queryByRole('button', { name: 'Save till security' })).toBeNull();
    expect(within(section).getByText(/only the workspace owner changes it/)).toBeTruthy();
  });

  it('drops “Unsaved changes” once single sign-on saves', async () => {
    mocks.updateSsoConfig.mockResolvedValue({});
    renderAt(<SsoPage />);
    fireEvent.change(screen.getByRole('textbox', { name: /Provider name/ }), {
      target: { value: 'Okta EU' },
    });
    expect(screen.getByText('Unsaved changes')).toBeTruthy();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    });
    expect(mocks.updateSsoConfig).toHaveBeenCalledWith({ provider_label: 'Okta EU' });
    expect(screen.queryByText('Unsaved changes')).toBeNull();
    expect(screen.getByRole('button', { name: 'Save' }).hasAttribute('disabled')).toBe(true);
  });
});
