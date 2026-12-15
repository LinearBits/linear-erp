// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpPlatformConsole } from './ErpPlatformConsole';

const { reads, reload } = vi.hoisted(() => ({
  reads: new Map<
    string,
    { data?: unknown; loading?: boolean; error?: string; errorStatus?: number }
  >(),
  reload: vi.fn(),
}));

vi.mock('./api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: undefined,
    error: null,
    loading: false,
    reload,
    ...(key ? reads.get(key) : {}),
  }),
}));
vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));

const tenants = [
  { id: 'a', name: 'Alpine', host: 'alpine.example', user_count: 2 },
  { id: 'b', name: 'Beach', host: 'beach.example', user_count: 1 },
];
const users = [
  {
    id: 'u1',
    tenant_id: 'a',
    tenant_name: 'Alpine',
    full_name: 'Maya Chen',
    email: 'maya@example.test',
  },
  {
    id: 'u2',
    tenant_id: 'b',
    tenant_name: 'Beach',
    full_name: 'Kai Reed',
    email: 'kai@example.test',
  },
];

const tab = (name: string) =>
  fireEvent.click(
    within(screen.getByRole('group', { name: 'Platform admin sections' })).getByRole('button', {
      name,
    }),
  );

afterEach(() => {
  cleanup();
  reads.clear();
  reload.mockClear();
});

describe('ERP platform administration', () => {
  it('follows a tenant from its details into Users, Logs and Modules without switching workspace', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:users', { data: users });
    reads.set('platform:logs-console:24h', {
      data: [
        { id: 'log1', tenant_id: 'a', action: 'invoice.sent' },
        { id: 'log2', tenant_id: 'b', action: 'invoice.paid' },
      ],
    });
    reads.set('platform:enablement', {
      data: [
        { tenant_id: 'a', module_code: 'accounting', enabled: true },
        { tenant_id: 'b', module_code: 'inventory', enabled: false },
      ],
    });
    render(<ErpPlatformConsole />);
    fireEvent.click(screen.getByText('Alpine'));
    fireEvent.click(screen.getByRole('button', { name: 'View users' }));
    expect(screen.getByText('Maya Chen')).toBeTruthy();
    expect(screen.queryByText('Kai Reed')).toBeNull();
    tab('Logs Console');
    expect(screen.getByText('invoice.sent')).toBeTruthy();
    expect(screen.queryByText('invoice.paid')).toBeNull();
    tab('Tenant Modules');
    expect(screen.getByText('accounting')).toBeTruthy();
    expect(screen.queryByText('inventory')).toBeNull();
    expect(screen.getByRole<HTMLButtonElement>('button', { name: 'On' }).disabled).toBe(true);
    fireEvent.click(screen.getByRole('button', { name: 'Clear tenant filter' }));
    expect(screen.getByText('inventory')).toBeTruthy();
  });

  it('searches by domain, clears an empty match and selects a different tenant', () => {
    reads.set('platform:tenants', { data: tenants });
    reads.set('platform:users', { data: users });
    render(<ErpPlatformConsole tab="users" />);
    fireEvent.click(screen.getByRole('button', { name: /Filter by tenant/ }));
    const search = screen.getByRole('searchbox', { name: 'Search tenants' });
    fireEvent.change(search, { target: { value: 'missing' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(document.activeElement).toBe(search);
    fireEvent.change(search, { target: { value: 'beach.example' } });
    const dialog = screen.getByRole('dialog', { name: 'Filter by tenant' });
    expect(within(dialog).queryByText('Alpine')).toBeNull();
    fireEvent.click(within(dialog).getByText('Beach'));
    expect(screen.queryByText('Maya Chen')).toBeNull();
    expect(screen.getByText('Kai Reed')).toBeTruthy();
  });
});
