// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { callErpFunction } from '@erp-platform/api/client';

const state = vi.hoisted(() => ({
  data: {} as Record<string, unknown>,
  error: null as string | null,
  errorStatus: null as number | null,
  allowed: true,
  reload: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpBootstrap: () => ({ data: { authMode: 'standalone' } }),
  useErpRole: () => 'tenant_admin',
  useErpCan: () => () => state.allowed,
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ ...state, loading: false }),
}));
vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: vi.fn(),
}));

import SsoPage from './SsoPage';

const initial = {
  enabled: false,
  providerLabel: 'Acme',
  issuer: 'https://login.example.com',
  clientId: 'old-client',
  hasClientSecret: true,
  domainAllowlist: ['example.com'],
  signInRedirectUri: '',
  trustProviderEmail: false,
};
const page = () => (
  <MemoryRouter>
    <SsoPage />
  </MemoryRouter>
);
const field = (name: string) => screen.getByLabelText(name);
const edit = (name: string, value: string) => fireEvent.change(field(name), { target: { value } });
const submit = () => fireEvent.submit(field('Client ID').closest('form')!);
const click = (name: string) => fireEvent.click(screen.getByRole('button', { name }));

beforeEach(() => {
  state.data = initial;
  state.allowed = true;
  state.error = null;
  state.errorStatus = null;
  vi.mocked(callErpFunction).mockResolvedValue({});
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('Workspace single sign-on', () => {
  it('drops a typed secret on refresh and on a client change, then requires its replacement', async () => {
    render(page());
    edit('Client secret', 'temporary-value');
    click('Refresh');
    expect(field('Client secret')).toHaveProperty('value', '');
    edit('Client secret', 'temporary-value');
    edit('Client ID', 'new-client');
    expect(field('Client secret')).toHaveProperty('value', '');
    submit();
    expect(screen.getByText(/Enter a new secret for this issuer/)).toBeTruthy();
    expect(callErpFunction).not.toHaveBeenCalled();
    edit('Client secret', 'new-value');
    await act(async () => {
      submit();
      submit();
    });
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    expect(callErpFunction).toHaveBeenCalledWith('updateTenantSsoConfig', {
      client_id: 'new-client',
      client_secret: 'new-value',
    });
    expect(field('Client secret')).toHaveProperty('value', '');
  });

  it('previews normalized domains and confirms sign-in changes before writing', async () => {
    render(page());
    edit('Allowed email domains', '@EXAMPLE.COM, example.com, team.example.com');
    expect(screen.getByText('Allowed domains: example.com, team.example.com')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: /Allow sign-in/ }));
    submit();
    expect(callErpFunction).not.toHaveBeenCalled();
    const dialog = screen.getByRole('alertdialog', { name: 'Save sign-in changes?' });
    await act(async () =>
      fireEvent.click(within(dialog).getByRole('button', { name: 'Save changes' })),
    );
    expect(callErpFunction).toHaveBeenCalledWith('updateTenantSsoConfig', {
      enabled: true,
      domain_allowlist: ['example.com', 'team.example.com'],
    });
  });

  it('blocks writes after a config change and hides a refused snapshot', () => {
    const view = render(page());
    edit('Provider name', 'Renamed');
    edit('Client secret', 'temporary-value');
    state.data = { ...initial, clientId: 'updated-client' };
    view.rerender(page());
    expect(field('Client secret')).toHaveProperty('value', '');
    expect(field('Provider name')).toHaveProperty('value', 'Renamed');
    submit();
    expect(callErpFunction).not.toHaveBeenCalled();
    click('Load latest configuration');
    expect(field('Client ID')).toHaveProperty('value', 'updated-client');
    state.error = 'Forbidden';
    state.errorStatus = 403;
    view.rerender(page());
    expect(screen.queryByLabelText('Client ID')).toBeNull();
    expect(screen.getByText('Single sign-on could not load')).toBeTruthy();
  });

  it('rejects stale and unauthorized submits, even via the form event', () => {
    const view = render(page());
    edit('Provider name', 'Renamed');
    state.error = 'Network error';
    view.rerender(page());
    submit();
    state.error = null;
    state.allowed = false;
    view.rerender(page());
    submit();
    expect(callErpFunction).not.toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Remove configuration' })).toBeNull();
  });
});
