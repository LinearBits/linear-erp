/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';

const mocks = vi.hoisted(() => ({ fixtures: {} as Record<string, unknown> }));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@erp/hooks/useErpSession')>();
  return {
    ...actual,
    useErpBootstrap: () => ({
      data: { enabledModules: new Set<string>(), companies: [], permissions: null },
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
  }),
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpWorkspaces: () => ({ open: vi.fn() }),
}));

import ApiKeysPage from './ApiKeysPage';
import CompanyDirectoryPage from './CompanyDirectoryPage';
import RoleTemplatesPage from './RoleTemplatesPage';
import WebhooksPage from './WebhooksPage';

function renderPage(element: ReactNode) {
  return render(<MemoryRouter>{element}</MemoryRouter>);
}

const key = (id: string, name: string, expiresAt: string) => ({
  id,
  name,
  prefix: `lb_${id}`,
  scopes: ['read:sales'],
  createdAt: '',
  lastUsedAt: '',
  expiresAt,
  perMinute: 0,
});

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
  mocks.fixtures = {
    'access:api-keys': [
      key('k1', 'Website orders', ''),
      key('k2', 'Old importer', '2020-01-01T00:00:00Z'),
    ],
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
    'access:webhooks:0': {
      items: [
        {
          id: 'w-1',
          url: 'https://hooks.example.com/in',
          events: ['sale.created', 'sale.voided', 'order.created', 'invoice.paid'],
          status: 'active',
        },
      ],
      total: 1,
    },
    'access:webhook-dead-letters': {
      items: [
        {
          id: 'd-1',
          event: 'sale.created',
          url: 'https://hooks.example.com/in',
          created_at: '2026-11-18T09:00:00Z',
        },
        {
          id: 'd-2',
          event: 'sale.created',
          url: 'https://hooks.example.com/in',
          created_at: '2026-11-19T09:00:00Z',
        },
      ],
      total: 2,
    },
    'entity:Company:directory': {
      items: [
        { id: 'c-1', name: 'Acme', legal_name: 'Acme Ltd', city: 'Lisbon', currency: 'EUR' },
        { id: 'c-2', name: 'Bolt', currency: 'GBP', is_active: false },
      ],
      total: 2,
      truncated: false,
    },
  };
});

afterEach(() => {
  cleanup();
  resetErpSessionForTests();
});

describe('API keys', () => {
  it('distinguishes unused, expiring and permanent keys and closes a stale rotation', () => {
    mocks.fixtures['access:api-keys'] = [
      key('k1', 'Website orders', ''),
      {
        ...key('k2', 'Connector', new Date(Date.now() + 86_400_000).toISOString()),
        lastUsedAt: '2026-01-01',
      },
    ];
    const view = renderPage(<ApiKeysPage />);
    const filter = screen.getByLabelText('Filter API keys');
    fireEvent.change(filter, { target: { value: 'expiring' } });
    expect(screen.getByText('Expiring soon')).toBeTruthy();
    expect(screen.queryByText('Website orders')).toBeNull();
    fireEvent.change(filter, { target: { value: 'unused' } });
    expect(screen.queryByText('Connector')).toBeNull();
    fireEvent.change(filter, { target: { value: 'permanent' } });
    fireEvent.click(screen.getByRole('button', { name: 'Rotate Website orders' }));
    expect(screen.getByRole('alertdialog', { name: 'Rotate this key?' })).toBeTruthy();
    mocks.fixtures['access:api-keys'] = [];
    view.rerender(
      <MemoryRouter>
        <ApiKeysPage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('finds keys across names, prefixes and permissions without echoing the search in empty results', () => {
    renderPage(<ApiKeysPage />);
    const input = screen.getByRole('searchbox', { name: 'Search API keys' }) as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'sales LB_K2 importer' } });
    expect(screen.getByText('Old importer')).toBeTruthy();
    expect(screen.queryByText('Website orders')).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'Show expired keys' }));
    expect(screen.getByText('No matching API keys')).toBeTruthy();
    expect(screen.queryByText('Old importer')).toBeNull();
    fireEvent.change(input, { target: { value: 'private-pasted-value' } });
    expect(document.body.textContent).not.toContain('private-pasted-value');
    fireEvent.click(screen.getByRole('button', { name: 'Clear key search' }));
    expect(input.value).toBe('');
    expect(screen.getByText('Website orders')).toBeTruthy();
    expect(screen.queryByText('Old importer')).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'Show expired keys' }));
    expect(screen.getByText('Old importer')).toBeTruthy();
  });

  it('hides expired keys behind a remembered switch', () => {
    renderPage(<ApiKeysPage />);
    expect(screen.getByText('Old importer')).toBeTruthy();
    const toggle = screen.getByRole('switch', { name: 'Show expired keys' });
    fireEvent.click(toggle);
    expect(screen.queryByText('Old importer')).toBeNull();
    expect(screen.getByText('Website orders')).toBeTruthy();
    fireEvent.click(toggle);
    expect(screen.getByText('Old importer')).toBeTruthy();
  });
});

describe('Company directory', () => {
  it('shows the same companies as cards or as a table', () => {
    renderPage(<CompanyDirectoryPage />);
    expect(screen.getByRole('list', { name: 'Companies' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(screen.queryByRole('list', { name: 'Companies' })).toBeNull();
    expect(screen.getByRole('columnheader', { name: 'Legal name' })).toBeTruthy();
    expect(screen.getByText('Acme Ltd')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
    expect(screen.getByRole('list', { name: 'Companies' })).toBeTruthy();
  });
});

describe('Role templates', () => {
  it('shows the same templates as cards or as a table', () => {
    renderPage(<RoleTemplatesPage />);
    expect(screen.getByRole('list', { name: 'Role templates' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(screen.queryByRole('list', { name: 'Role templates' })).toBeNull();
    expect(screen.getByRole('columnheader', { name: 'Roles made' })).toBeTruthy();
    expect(screen.getByText('Store lead')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
    expect(screen.getByRole('list', { name: 'Role templates' })).toBeTruthy();
  });
});

function HistoryButtons() {
  const navigate = useNavigate();
  return (
    <>
      <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
        History back
      </button>
      <button tabIndex={0} type="button" onClick={() => void navigate(1)}>
        History forward
      </button>
    </>
  );
}

describe('Role templates draft', () => {
  it('does not ask about a draft that Back already closed', () => {
    render(
      <MemoryRouter initialEntries={['/templates', '/templates?template=t-1']} initialIndex={1}>
        <RoleTemplatesPage />
        <HistoryButtons />
      </MemoryRouter>,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Create a role from this template' }));
    fireEvent.change(screen.getByLabelText(/Role name/), { target: { value: 'Night lead' } });
    fireEvent.click(screen.getByRole('button', { name: 'History back' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'History forward' }));
    fireEvent.click(screen.getByRole('button', { name: 'Close panel' }));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(screen.queryByRole('dialog')).toBeNull();
  });
});

describe('Webhooks', () => {
  it('narrows endpoints by name, status and event and cancels a stale pause', () => {
    const view = renderPage(<WebhooksPage />);
    fireEvent.change(screen.getByLabelText('Search webhooks on this page'), {
      target: { value: 'example' },
    });
    fireEvent.change(screen.getByLabelText('Webhook event'), { target: { value: 'invoice.paid' } });
    fireEvent.change(screen.getByLabelText('Webhook status'), { target: { value: 'disabled' } });
    expect(screen.getByText('No matching webhooks')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.click(screen.getByRole('button', { name: /Pause the webhook/ }));
    expect(screen.getByRole('alertdialog', { name: 'Pause this webhook?' })).toBeTruthy();
    mocks.fixtures['access:webhooks:0'] = { items: [], total: 0 };
    view.rerender(
      <MemoryRouter>
        <WebhooksPage />
      </MemoryRouter>,
    );
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('shows every event behind a switch and names each row action', () => {
    renderPage(<WebhooksPage />);
    expect(screen.getByRole('link', { name: 'Deliveries to hooks.example.com' })).toBeTruthy();
    const table = within(screen.getByRole('table', { name: 'Webhooks' }));
    expect(table.queryByText('Invoice paid')).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'Show every event' }));
    expect(table.getByText('Invoice paid')).toBeTruthy();
    const retries = screen.getAllByRole('button', {
      name: /^Retry Sale made to hooks\.example\.com, /,
    });
    expect(retries).toHaveLength(2);
    expect(retries[0]!.getAttribute('aria-label')).not.toBe(retries[1]!.getAttribute('aria-label'));
  });
});
