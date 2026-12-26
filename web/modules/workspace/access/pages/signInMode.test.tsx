/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { erpAuthModeOf } from '../lib/authMode';

const mocks = vi.hoisted(() => ({
  authMode: undefined as string | undefined,
  fixtures: {} as Record<string, unknown>,
  denied: new Set<string>(),
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({
      data: {
        enabledModules: new Set<string>(),
        companies: [],
        permissions: null,
        role: 'tenant_admin',
        ...(mocks.authMode ? { authMode: mocks.authMode } : {}),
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
  useErpResource: (key: string | null) => {
    const denied = key !== null && mocks.denied.has(key);
    return {
      data: key === null || denied ? undefined : mocks.fixtures[key],
      loading: false,
      error: denied ? 'Forbidden' : null,
      errorStatus: denied ? 403 : null,
      reload: vi.fn(),
    };
  },
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpCurrentWorkspace: () => undefined,
}));

import PeoplePage from './PeoplePage';
import PersonPage from './PersonPage';
import SecurityPage from './SecurityPage';
import SessionsPage from './SessionsPage';
import SsoPage from './SsoPage';

const MANAGED = "Sign-in and sessions are managed by each person's LinearBits account.";

function renderAt(element: ReactNode, path = '/', route = '/') {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={route} element={element} />
      </Routes>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
  mocks.authMode = undefined;
  mocks.denied = new Set();
  mocks.fixtures = {
    'access:sso': {
      enabled: true,
      providerLabel: 'Okta',
      issuer: 'https://acme.okta.test',
      clientId: 'client',
      hasClientSecret: true,
      domainAllowlist: ['acme.io'],
      signInRedirectUri: 'https://app.test/cb',
      trustProviderEmail: false,
    },
    'access:security:mfa': 'admins',
    'access:security:sign-in': {
      methods: [],
      maxHours: 0,
      longestHours: 720,
      offered: ['password', 'google'],
      paused: false,
      yourMethod: 'google',
      yourSignedInAt: new Date().toISOString(),
    },
    'access:security:allowlist:t-1': { allowedCidrs: [], enforceOnWeb: false, enforceOnApi: false },
    'access:person:u-2': { id: 'u-2', email: 'grace@acme.io', full_name: 'Grace' },
  };
});

afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

describe('erpAuthModeOf', () => {
  it('treats a missing or unknown mode as LinearBits sign-in, since this app always embeds ERP', () => {
    expect(erpAuthModeOf(undefined)).toBe('linearbits');
    expect(erpAuthModeOf({ authMode: 'linearbits' })).toBe('linearbits');
    expect(erpAuthModeOf({ authMode: 'something-new' })).toBe('linearbits');
    expect(erpAuthModeOf({ authMode: 'standalone' })).toBe('workspace');
  });
});

describe('LinearBits sign-in mode', () => {
  it('replaces single sign-on with a read-only panel and names the saved provider', () => {
    renderAt(<SsoPage />);
    expect(screen.getByText(MANAGED)).toBeTruthy();
    expect(screen.getByText(/single sign-on provider \(Okta\) is saved/)).toBeTruthy();
    expect(screen.queryByText('Identity provider')).toBeNull();
  });

  it('replaces the sessions list with the same panel', () => {
    renderAt(<SessionsPage />);
    expect(screen.getByText(MANAGED)).toBeTruthy();
    expect(screen.queryByLabelText('Search sessions')).toBeNull();
  });

  it('drops the two-step policy but keeps the address allow-list', () => {
    renderAt(<SecurityPage />);
    expect(screen.getByText(MANAGED)).toBeTruthy();
    expect(screen.getByText(/two-step sign-in policy \(Admins\) is saved/)).toBeTruthy();
    expect(screen.queryByText('Who must use two-step sign-in')).toBeNull();
    expect(screen.getByText('Address allow-list')).toBeTruthy();
    expect(
      screen.getByRole('group', { name: 'Ways to sign in that open the workspace' }),
    ).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Your LinearBits account security' })).toBeTruthy();
  });

  it('offers allow-list enforcement as on/off switches', () => {
    renderAt(<SecurityPage />);
    const people = screen.getByRole('switch', { name: 'Enforce for people' });
    expect(people.getAttribute('aria-checked')).toBe('false');
    fireEvent.click(people);
    expect(people.getAttribute('aria-checked')).toBe('true');
    expect(screen.getByRole('switch', { name: 'Enforce for API keys' })).toBeTruthy();
  });

  it('offers no password reset on a member', () => {
    renderAt(<PersonPage />, '/person/u-2', '/person/:userId');
    expect(screen.getByText(/Sign-in is managed by Grace's LinearBits account/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Send reset email' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Reset password' })).toBeNull();
  });

  it("says a member's companies are not visible to a role that may not read them", () => {
    mocks.denied.add('access:person:u-2:companies');
    renderAt(<PersonPage />, '/person/u-2', '/person/:userId');
    expect(screen.getByText('Their companies are not visible to your role')).toBeTruthy();
    expect(screen.getByText('Admins see companies')).toBeTruthy();
    expect(screen.queryByText('Their companies could not load')).toBeNull();
  });

  it('tells an inviter the workspace appears in the LinearBits account', () => {
    renderAt(<PeoplePage />);
    fireEvent.click(screen.getByRole('button', { name: 'Invite a person' }));
    expect(screen.getByText(/The address they sign in to LinearBits with/)).toBeTruthy();
    expect(screen.queryByText(/set up their sign-in/)).toBeNull();
  });
});

describe('standalone workspace sign-in', () => {
  beforeEach(() => {
    mocks.authMode = 'standalone';
  });

  it('keeps the provider form, two-step policy and password tools', () => {
    renderAt(<SsoPage />);
    expect(screen.getByText('Identity provider')).toBeTruthy();
    cleanup();

    renderAt(<SecurityPage />);
    expect(screen.queryByText(MANAGED)).toBeNull();
    expect(screen.getByText('Who must use two-step sign-in')).toBeTruthy();
    expect(screen.queryByText('Ways to sign in that open the workspace')).toBeNull();
    cleanup();

    renderAt(<PersonPage />, '/person/u-2', '/person/:userId');
    expect(screen.getByRole('button', { name: 'Send reset email' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Reset password' })).toBeTruthy();
  });
});
