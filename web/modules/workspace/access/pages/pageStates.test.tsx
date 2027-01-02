/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { connectErpWorkspace, resetErpSessionForTests } from '@erp-platform/api/session';
import { monthLabel } from '@erp/kit/format';
import { indexGrants } from '../lib/permissionMatrix';
import type { DeliveryRow } from '../lib/webhookLogs';

const mocks = vi.hoisted(() => ({
  fixtures: {} as Record<string, unknown>,
  errors: {} as Record<string, string>,
  role: 'tenant_admin',
  denied: new Set<string>(),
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
    useErpCan: () => (permission: string) => !mocks.denied.has(permission),
    useErpRole: () => mocks.role,
  };
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => ({
    data: key === null ? undefined : mocks.fixtures[key],
    loading: false,
    error: key === null ? null : (mocks.errors[key] ?? null),
    errorStatus: null,
    reload: vi.fn(),
    updatedAt: key === null ? null : Date.now() - 120_000,
  }),
}));

vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpWorkspaces: () => ({ open: vi.fn() }),
  useErpCurrentWorkspace: () => undefined,
}));

import BillingPage from './BillingPage';
import { CompanyDetail } from './CompanyDetail';
import CompanyDirectoryPage from './CompanyDirectoryPage';
import { DeliveryDetail } from './DeliveryDetail';
import IntegrationsPage from './IntegrationsPage';
import PeoplePage from './PeoplePage';
import PermissionMatrixPage from './PermissionMatrixPage';
import RoleAssignmentsPage from './RoleAssignmentsPage';
import RolesPage from './RolesPage';
import SecurityPage from './SecurityPage';
import SessionsPage from './SessionsPage';
import UsagePage from './UsagePage';
import WebhookDeliveriesPage from './WebhookDeliveriesPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Where">{`${location.pathname}${location.search}`}</output>;
}

function Back() {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
      Back
    </button>
  );
}

function tree(element: ReactNode, path: string, route: string) {
  return (
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path={route} element={element} />
      </Routes>
      <Where />
    </MemoryRouter>
  );
}

function renderAt(element: ReactNode, path = '/', route = '*') {
  return render(tree(element, path, route));
}

const where = () => screen.getByLabelText('Where').textContent;
const queryOf = () => new URLSearchParams(where()?.split('?')[1] ?? '');
const press = (key: string) => fireEvent.keyDown(document.body, { key });

const assignment = {
  key: 'a-1',
  ids: ['a-1'],
  userId: 'u-1',
  name: 'Grace',
  email: 'grace@acme.io',
  roleType: 'manager',
  roleId: '',
  roleName: '',
  companyId: 'c-1',
  companyName: 'Acme',
  status: 'active',
  isActive: true,
  effective: true,
  validFrom: '',
  expiresAt: '',
  note: '',
  warehouseIds: [],
};

const RECORD_KEY =
  'access:usage:records:Customer,Product,SalesOrder,Invoice,Vendor,PurchaseOrder,Employee,JobApplication,Task';

beforeEach(() => {
  resetErpSessionForTests();
  connectErpWorkspace({ tenantId: 't-1', companyId: 'c-1' }, 'pad-1');
  mocks.errors = {};
  mocks.denied.clear();
  mocks.fixtures = {
    'entity:Role:access::0::': {
      items: [
        { id: 'r-1', name: 'Manager', base_role_type: 'manager', is_system_role: true },
        { id: 'r-2', name: 'Night shift', base_role_type: 'cashier', is_system_role: false },
      ],
      total: 2,
    },
    'entity:Role:access:zz:0::': { items: [], total: 0 },
    'access:assignments:all::1': {
      rows: [assignment],
      total: 1,
      matched: 1,
      active: 1,
      pending: 0,
    },
    'access:assignments:pending::1': { rows: [], total: 1, matched: 0, active: 1, pending: 0 },
    'access:matrix:roles': [
      {
        id: 'r-1',
        name: 'Manager',
        code: 'manager',
        system: true,
        active: true,
        unreadable: false,
        index: indexGrants([{ resource: 'invoices', actions: ['view', 'create'] }]),
      },
      {
        id: 'r-2',
        name: 'Cashier',
        code: 'cashier',
        system: true,
        active: true,
        unreadable: false,
        index: indexGrants([{ resource: 'invoices', actions: ['view'] }]),
      },
    ],
    'access:usage:members': 4,
    'access:invitations': [],
    [RECORD_KEY]: [
      { entity: 'Customer', label: 'Customers', count: 12 },
      { entity: 'Product', label: 'Products', count: 0 },
    ],
    'access:delivery-status': {
      email: true,
      sms: false,
      oidc: false,
      ai: false,
      emailMessage: '',
      oidcMessage: '',
      aiMessage: '',
    },
    'access:api-keys': [],
    'access:webhooks:count': { total: 2 },
    'access:sso': {
      enabled: false,
      providerLabel: '',
      issuer: '',
      clientId: '',
      hasClientSecret: false,
      domainAllowlist: [],
      signInRedirectUri: '',
      trustProviderEmail: false,
    },
    'access:billing:subscription': {
      planCode: 'pro',
      status: 'active',
      quantity: 1,
      cancelAtPeriodEnd: false,
      currentPeriodStart: '2026-11-01',
      currentPeriodEnd: '2026-12-31',
      trialEnd: '',
      canceledAt: '',
    },
    'access:billing:customer': {
      name: 'Acme',
      email: 'billing@acme.io',
      currency: 'eur',
      balance: 0,
      delinquent: false,
    },
    'access:billing:methods': [],
    'access:billing:invoices': {
      total: 1,
      truncated: false,
      items: [
        {
          id: 'in-1',
          status: 'paid',
          currency: 'eur',
          total: 1200,
          amountRemaining: 0,
          periodStart: '2026-10-01',
          periodEnd: '2026-10-31',
          dueDate: '',
          paidAt: '2026-11-01T10:00:00Z',
          hostedUrl: 'https://billing.test/in-1',
          pdfUrl: '',
        },
      ],
    },
    'access:billing:plans': [
      {
        code: 'pro',
        name: 'Pro',
        description: '',
        currency: 'eur',
        monthlyCents: 4900,
        yearlyCents: 0,
        modules: ['sales'],
        order: 1,
      },
    ],
    'entity:Company:directory': {
      items: [
        { id: 'c-1', name: 'Acme', city: 'Lisbon', currency: 'EUR', timezone: 'Europe/Lisbon' },
        { id: 'c-2', name: 'Bolt', currency: 'GBP', timezone: 'Europe/London', is_active: false },
      ],
      total: 2,
      truncated: false,
    },
    'access:people::0': {
      items: [
        { id: 'u-1', email: 'ana@acme.io', full_name: 'Ana Lima' },
        { id: 'u-2', email: 'bo@acme.io', full_name: 'Bo Chen' },
      ],
      total: 2,
    },
    'access:sessions:active::0': {
      items: [
        {
          id: 's-1',
          owner_id: 'u-1',
          owner_name: 'Ana Lima',
          active: true,
          browser: 'Firefox',
          last_activity: new Date(Date.now() - 300_000).toISOString(),
        },
      ],
      matched: 1,
    },
  };
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  resetErpSessionForTests();
});

describe('Roles', () => {
  it('lists the roles with a count and when they were read', () => {
    renderAt(<RolesPage />);
    const table = screen.getByRole('table', { name: 'Roles' });
    expect(within(table).getByText('Night shift')).toBeTruthy();
    expect(screen.getByText('2 roles')).toBeTruthy();
    expect(screen.getAllByText(/^Updated/).length).toBeGreaterThan(0);
  });

  it('tells a search that found nothing from an empty list, and clears it', () => {
    renderAt(<RolesPage />, '/?q=zz');
    expect(screen.getByText('No role matches that search')).toBeTruthy();
    expect(screen.getByText('Try another role name or clear the filters.')).toBeTruthy();
    expect(screen.queryByText('Try fewer filters or a different search.')).toBeNull();
    expect(screen.queryByText('No roles yet')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(where()).toBe('/');
  });

  it('moves a row cursor with j and opens the role with Enter', () => {
    renderAt(<RolesPage />);
    press('j');
    press('j');
    const active = document.querySelector('tr[data-active="true"]');
    expect(active?.textContent).toContain('Night shift');
    press('Enter');
    expect(screen.getByRole('dialog', { name: 'Night shift' })).toBeTruthy();
  });
});

describe('Role assignments', () => {
  it('filters by role, scope and real upcoming expiries in both views', () => {
    const expiresAt = new Date(Date.now() + 86_400_000).toISOString();
    mocks.fixtures['access:assignments:all::1'] = {
      rows: [
        { ...assignment, expiresAt, warehouseIds: ['w1'] },
        {
          ...assignment,
          key: 'a2',
          userId: 'u2',
          name: 'Mona',
          companyId: 'c-2',
          expiresAt,
          status: 'pending',
          effective: false,
        },
        {
          ...assignment,
          key: 'a3',
          userId: 'u3',
          name: 'Sam',
          roleType: 'cashier',
          companyId: '',
          companyName: '',
        },
      ],
      total: 3,
      matched: 3,
      active: 2,
      pending: 1,
    };
    renderAt(<RoleAssignmentsPage />);
    const list = within(screen.getByRole('table', { name: 'Role assignments' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Role on this page' }), {
      target: { value: 'type:manager' },
    });
    expect(list.queryByText('Sam')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Timing on this page' }), {
      target: { value: 'soon' },
    });
    expect(list.queryByText('Mona')).toBeNull();
    expect(list.getByText('Grace')).toBeTruthy();
    fireEvent.change(screen.getByRole('combobox', { name: 'Access scope on this page' }), {
      target: { value: 'workspace' },
    });
    expect(screen.getByText('No assignments match these filters on this page')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'People × roles' }));
    fireEvent.click(screen.getByRole('button', { name: /Clear filters/ }));
    expect(screen.getByRole('table', { name: 'People down, roles across' }).textContent).toContain(
      'Sam',
    );
  });

  it('exposes every company assignment in a grid cell without linking to protected people pages', () => {
    mocks.denied.add('users:view');
    mocks.fixtures['access:assignments:all::1'] = {
      rows: [
        assignment,
        { ...assignment, key: 'a2', ids: ['a2'], companyId: 'c-2', companyName: 'Bolt' },
      ],
      total: 2,
      matched: 2,
      active: 2,
      pending: 0,
    };
    renderAt(<RoleAssignmentsPage />, '/?view=grid');
    const grid = within(screen.getByRole('table', { name: 'People down, roles across' }));
    expect(grid.queryByRole('link', { name: /Grace/ })).toBeNull();
    expect(grid.getByRole('button', { name: /Manager: Active · Acme/ })).toBeTruthy();
    fireEvent.click(grid.getByRole('button', { name: /Manager: Active · Bolt/ }));
    expect(screen.getByRole('dialog', { name: 'Grace' }).textContent).toContain('Manager · Bolt');
  });

  it('shows the assignments with their summary', () => {
    renderAt(<RoleAssignmentsPage />);
    expect(screen.getByLabelText('Assignments at a glance')).toBeTruthy();
    expect(
      within(screen.getByRole('table', { name: 'Role assignments' })).getByText('Grace'),
    ).toBeTruthy();
    expect(
      screen.getByRole('button', { name: 'Give a role' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
  });

  it('opens “Give someone a role” with n', () => {
    renderAt(<RoleAssignmentsPage />);
    press('n');
    expect(screen.getByRole('dialog', { name: 'Give someone a role' })).toBeTruthy();
  });

  it('offers to clear a status filter that hides every assignment', () => {
    renderAt(<RoleAssignmentsPage />, '/?status=pending');
    expect(screen.getByText('No assignments in this state')).toBeTruthy();
    expect(screen.queryByText('No assignments here')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/');
  });
});

describe('Permission matrix', () => {
  it('filters by action and deduplicates shared role selections', () => {
    renderAt(<PermissionMatrixPage />, '/?roles=r-2,r-2&grant=create');
    expect(screen.getByText('No areas match this action')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Granted action'), { target: { value: 'view' } });
    expect(queryOf().get('grant')).toBe('view');
    expect(screen.getAllByRole('columnheader', { name: /Cashier/ })).toHaveLength(1);
    expect(screen.getByRole('img', { name: /Cashier on Invoices: view/ })).toBeTruthy();
  });

  it('compares the usual roles side by side', () => {
    renderAt(<PermissionMatrixPage />);
    expect(screen.getByLabelText('Matrix at a glance')).toBeTruthy();
    expect(screen.getByRole('columnheader', { name: /Cashier/ })).toBeTruthy();
  });

  it('shows no matches for an area search and clears it', () => {
    renderAt(<PermissionMatrixPage />, '/?q=zzz&only=diff');
    expect(screen.getByText('No area matches “zzz”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/');
  });

  it('treats a blank area search as no search', () => {
    renderAt(<PermissionMatrixPage />, '/?roles=r-1&only=diff&q=%20');
    expect(screen.getByText('The roles shown agree everywhere')).toBeTruthy();
    expect(screen.queryByText(/^No area matches/)).toBeNull();
  });
});

describe('Usage', () => {
  it('names unreadable types and never reports a zero total for failed counts', () => {
    mocks.fixtures[RECORD_KEY] = [{ entity: 'Customer', label: 'Customers', count: null }];
    mocks.errors['access:usage:members'] = 'Access denied';
    delete mocks.fixtures['access:usage:members'];
    renderAt(<UsagePage />);
    expect(screen.getByText('Customers could not be counted.')).toBeTruthy();
    expect(screen.getByLabelText('Usage at a glance').textContent).toContain('Counted records—');
    expect(screen.getByText('Counts could not load')).toBeTruthy();
  });

  it('sorts by name and reports shares of the counted total', () => {
    mocks.fixtures[RECORD_KEY] = [
      { entity: 'Customer', label: 'Customers', count: 2 },
      { entity: 'Product', label: 'Products', count: 6 },
    ];
    renderAt(<UsagePage />);
    const rows = screen.getByRole('list', { name: 'Records per type' });
    expect(rows.firstElementChild?.textContent).toContain('Products');
    fireEvent.change(screen.getByLabelText('Sort record types'), { target: { value: 'name' } });
    expect(rows.firstElementChild?.textContent).toContain('Customers');
    expect(rows.firstElementChild?.textContent).toContain('25%');
  });

  it('counts members and records, and says how many empty types it hides', () => {
    renderAt(<UsagePage />);
    expect(screen.getByLabelText('Usage at a glance').textContent).toContain('Team members');
    expect(screen.getByRole('list', { name: 'Records per type' }).textContent).toContain(
      'Customers',
    );
    fireEvent.click(screen.getByRole('switch', { name: 'Show empty types' }));
    expect(screen.getByText('1 empty type is hidden.')).toBeTruthy();
  });
});

describe('Integrations', () => {
  it('filters and sorts visible integration tools and offers the resulting directory for copy', () => {
    renderAt(<IntegrationsPage />, '/?category=automation&sort=name');
    const tools = within(screen.getByRole('list', { name: 'Tools' })).getAllByRole('link');
    expect(tools.map((link) => link.getAttribute('href'))).toEqual([
      '/erp/access/webhooks',
      '/erp/workflow',
    ]);
    expect(screen.getByLabelText('Copy visible integration links')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Integration category'), { target: { value: 'data' } });
    expect(
      within(screen.getByRole('list', { name: 'Tools' })).getAllByRole('link')[0]?.textContent,
    ).toContain('Apps');
  });

  it('matches descriptions and names in either view and keeps the same destination', () => {
    renderAt(<IntegrationsPage />, '/?q=stock%20webhooks');
    const links = () => within(screen.getByRole('list', { name: 'Tools' })).getAllByRole('link');
    expect(links()).toHaveLength(1);
    const destination = links()[0]?.getAttribute('href');
    expect(destination).toMatch(/webhooks/);
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    expect(links()).toHaveLength(1);
    expect(links()[0]?.getAttribute('href')).toBe(destination);
    expect(screen.getByRole('button', { name: 'List' }).getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(links()).toHaveLength(6);
    expect(where()).toBe('/');
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
    expect(links()).toHaveLength(6);
  });

  it('omits restricted configuration details from the tools and the overview', () => {
    mocks.denied.add('settings:configure');
    renderAt(<IntegrationsPage />);
    for (const heading of ['Integrations at a glance', 'Tools']) {
      const area = screen.getByLabelText(heading);
      expect(area.textContent).not.toMatch(/Single sign-on|Webhooks/);
      expect(area.textContent).toContain('API keys');
    }
  });

  it('says the truth about text messages: the company’s own account, or none', () => {
    const row = () =>
      within(screen.getByRole('list', { name: 'Platform services' }))
        .getByText('Text messages')
        .closest('li')!;
    mocks.fixtures['access:delivery-status'] = {
      ...(mocks.fixtures['access:delivery-status'] as object),
      sms: true,
    };
    mocks.fixtures['access:company-text'] = { account: null };
    renderAt(<IntegrationsPage />);
    expect(row().textContent).toContain('No customer is texted yet');
    expect(row().textContent).toContain('Not set up');
    expect(within(row()).getByRole('link').getAttribute('href')).toBe('/erp/settings/texts');
    cleanup();

    mocks.fixtures['access:company-text'] = { account: { sender: '+15550100', problem: '' } };
    renderAt(<IntegrationsPage />);
    expect(row().textContent).toContain('Customers are texted from +15550100');
    expect(row().textContent).toContain('Ready');
    cleanup();

    mocks.fixtures['access:company-text'] = {
      account: { sender: '+15550100', problem: 'Twilio refused the sign-in.' },
    };
    renderAt(<IntegrationsPage />);
    expect(row().textContent).toContain('the last text was not sent: Twilio refused the sign-in.');
    expect(row().textContent).toContain('Not set up');
    cleanup();

    mocks.denied.add('settings:configure');
    renderAt(<IntegrationsPage />);
    expect(screen.getByRole('list', { name: 'Platform services' }).textContent).not.toContain(
      'Text messages',
    );
  });

  it('does not report the size of a sample as the number of webhooks', () => {
    mocks.fixtures['access:webhooks:count'] = { items: [{ id: 'sample' }] };
    renderAt(<IntegrationsPage />);
    expect(screen.getByLabelText('Integrations at a glance').textContent).toContain(
      'Count unavailable',
    );
  });

  it('shows the platform services and finds no tool for a stray search', () => {
    renderAt(<IntegrationsPage />, '/?q=zzz');
    expect(screen.getByRole('list', { name: 'Platform services' }).textContent).toContain('Email');
    expect(screen.getByText('No tool matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(where()).toBe('/');
    expect(screen.getByRole('list', { name: 'Tools' })).toBeTruthy();
  });
});

describe('Billing', () => {
  it('shows outstanding balances per currency and filters and orders the invoice list', () => {
    const items = [
      {
        id: 'sales-1',
        status: 'open',
        currency: 'EUR',
        amountRemaining: 2500,
        dueDate: '2026-12-02',
      },
      {
        id: 'sales-2',
        status: 'open',
        currency: 'USD',
        amountRemaining: 900,
        dueDate: '2026-11-01',
      },
      { id: 'sales-3', status: 'paid', currency: 'EUR', amountRemaining: 0, dueDate: '' },
    ];
    mocks.fixtures['access:billing:invoices'] = { items, total: 3, truncated: false };
    renderAt(<BillingPage />);
    const summary = screen.getByLabelText('Billing at a glance');
    expect(summary.textContent).toContain('25.00');
    expect(summary.textContent).toContain('9.00');
    fireEvent.change(screen.getByRole('combobox', { name: 'Invoice order' }), {
      target: { value: 'due' },
    });
    const table = within(screen.getByRole('table', { name: 'Invoices' }));
    expect(table.getAllByRole('row')[1]?.textContent).toContain('9.00');
    fireEvent.change(screen.getByRole('combobox', { name: 'Invoice status' }), {
      target: { value: 'open' },
    });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find invoices' }), {
      target: { value: 'sales-1' },
    });
    expect(table.getAllByRole('row')).toHaveLength(2);
    expect(table.getByText(/25.00/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reset invoices' }));
    expect(table.getAllByRole('row')).toHaveLength(4);
  });

  it('does not present a partial invoice balance as the total owed', () => {
    mocks.fixtures['access:billing:invoices'] = { items: [], total: 600, truncated: true };
    renderAt(<BillingPage />);
    expect(screen.getByLabelText('Billing at a glance').textContent).toContain(
      'Incomplete invoice data',
    );
    expect(screen.getByText(/Showing 0 of 600 invoices/)).toBeTruthy();
  });

  it('shows the plan, the invoices with their paid day, and keeps document links off paper', () => {
    renderAt(<BillingPage />);
    expect(screen.getByLabelText('Billing at a glance').textContent).toContain('Pro');
    const table = screen.getByRole('table', { name: 'Invoices' });
    expect(table.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-01T10:00:00.000Z');
    const link = within(table).getByRole('link', { name: /^View the invoice/ });
    expect(link.closest('[data-print="hide"]')).not.toBeNull();
  });

  it('offers the billing portal to the workspace owner only', () => {
    renderAt(<BillingPage />);
    expect(screen.getByRole('button', { name: 'Manage billing' })).toBeTruthy();
    cleanup();
    mocks.role = 'company_admin';
    try {
      renderAt(<BillingPage />);
      expect(screen.queryByRole('button', { name: 'Manage billing' })).toBeNull();
    } finally {
      mocks.role = 'tenant_admin';
    }
  });
});

describe('Company directory', () => {
  it('filters by currency, time zone and opening rights across cards and table', () => {
    renderAt(<CompanyDirectoryPage />);
    const filter = (name: string, value: string) =>
      fireEvent.change(screen.getByRole('combobox', { name }), { target: { value } });
    filter('Company currency', 'GBP');
    expect(screen.getByText('Bolt')).toBeTruthy();
    expect(screen.queryByText('Acme')).toBeNull();
    filter('Company time zone', 'Europe/Lisbon');
    expect(screen.getByText('No company matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Reset filters' }));
    expect(where()).toBe('/');
    filter('Company access', 'openable');
    fireEvent.click(screen.getByRole('button', { name: 'Table' }));
    expect(screen.getByText('Acme')).toBeTruthy();
    expect(screen.queryByText('Bolt')).toBeNull();
    expect(queryOf().get('access')).toBe('openable');
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
  });

  it('labels partial company counts and shows the reported workspace total', () => {
    mocks.fixtures['entity:Company:directory'] = {
      items: [{ id: 'c-1', name: 'Acme' }],
      total: 1200,
      truncated: true,
    };
    renderAt(<CompanyDirectoryPage />);
    expect(screen.getByText(/Counts and filters cover only/)).toBeTruthy();
    expect(screen.getByLabelText('Companies at a glance').textContent).toContain('1,200');
  });

  it('keeps the search and status in the URL and clears both from the no-matches state', () => {
    renderAt(<CompanyDirectoryPage />, '/?q=zzz&status=inactive');
    expect(screen.getByText('No company matches')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every company' }));
    expect(where()).toBe('/');
    expect(screen.getByRole('list', { name: 'Companies' })).toBeTruthy();
  });
});

describe('People', () => {
  it('sorts this page by name and filters by account type and held role', () => {
    mocks.fixtures['access:people::0'] = {
      items: [
        { id: 'u-1', email: 'frank@acme.io', full_name: 'Frank' },
        { id: 'u-2', email: 'cashier@POS.LOCAL', full_name: 'Alice' },
      ],
      total: 2,
    };
    mocks.fixtures['access:people:roles:u-1,u-2'] = {
      items: [
        { user_id: 'u-1', roles: [{ type: 'manager' }] },
        { user_id: 'u-2', roles: [{ type: 'cashier' }] },
      ],
    };
    renderAt(<PeoplePage />);
    const table = within(screen.getByRole('table', { name: 'People' }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Sort people on this page' }), {
      target: { value: 'name' },
    });
    expect(table.getAllByRole('row')[1]?.textContent).toContain('Alice');
    expect(table.queryByText('cashier@POS.LOCAL')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Role on this page' }), {
      target: { value: 'Manager' },
    });
    expect(table.queryByText('Alice')).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Account type on this page' }), {
      target: { value: 'till' },
    });
    expect(screen.getByText('No people match these filters on this page')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Clear filters/ }));
    expect(table.getByText('Frank')).toBeTruthy();
    expect(table.getByText('Alice')).toBeTruthy();
  });

  it('omits role data and shortcuts when the corresponding permissions are absent', () => {
    mocks.denied = new Set([
      'user_roles:view',
      'roles:view',
      'access_control:manage',
      'user_sessions:view',
      'apikey:view',
      'settings:configure',
      'pos:manage',
    ]);
    mocks.fixtures['access:people:roles:u-1,u-2'] = {
      items: [{ user_id: 'u-1', roles: [{ type: 'manager' }] }],
    };
    renderAt(<PeoplePage />);
    expect(screen.queryByRole('columnheader', { name: 'Roles' })).toBeNull();
    expect(screen.queryByRole('combobox', { name: 'Role on this page' })).toBeNull();
    expect(screen.queryByRole('link', { name: 'Sessions' })).toBeNull();
    expect(screen.queryByText('Manager')).toBeNull();
  });

  it('opens a person with j and Enter', () => {
    renderAt(<PeoplePage />);
    press('j');
    press('Enter');
    expect(where()).toBe('/erp/access/person/u-1');
  });

  it('asks before an invitation with typed details is dropped', () => {
    renderAt(<PeoplePage />);
    press('n');
    const sheet = screen.getByRole('dialog', { name: 'Add person & employee' });
    const email = within(sheet).getByRole('textbox', { name: 'Email' });
    fireEvent.change(email, { target: { value: 'not-an-email' } });
    fireEvent.submit(email.closest('form')!);
    expect(email.getAttribute('aria-invalid')).toBe('true');
    expect(within(sheet).getByText('Enter a valid email address.')).toBeTruthy();
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('dialog', { name: 'Add person & employee' })).toBeNull();
  });
});

describe('Sessions', () => {
  it('narrows a page by device, sorts by activity and displays exact times', () => {
    mocks.fixtures['access:sessions:active::0'] = {
      items: [
        {
          id: 's1',
          owner_name: 'Ana',
          active: true,
          browser: 'Firefox',
          last_activity: new Date().toISOString(),
        },
        {
          id: 's2',
          owner_name: 'Zoe',
          active: true,
          browser: 'Chrome',
          last_activity: '2026-02-11T10:00:02Z',
        },
      ],
      matched: 2,
    };
    renderAt(<SessionsPage />);
    const table = screen.getByRole('table', { name: 'Sessions' });
    const sort = screen.getByRole('combobox', { name: 'Sort sessions on this page' });
    fireEvent.change(sort, { target: { value: 'oldest' } });
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Zoe');
    fireEvent.change(sort, { target: { value: 'person' } });
    expect(within(table).getAllByRole('row')[1]?.textContent).toContain('Ana');
    const device = screen.getByRole('combobox', { name: 'Device on this page' });
    fireEvent.change(device, { target: { value: 'Firefox' } });
    expect(within(table).queryByText('Zoe')).toBeNull();
    expect(screen.getByText('1 of 2 on this page')).toBeTruthy();
    const before = table.querySelector('time')?.textContent;
    fireEvent.click(screen.getByRole('switch', { name: 'Exact times' }));
    expect(table.querySelector('time')?.textContent).not.toEqual(before);
  });

  it('returns to the last page when a session disappears from the end of the list', () => {
    mocks.fixtures['access:sessions:active::2'] = { items: [], matched: 31 };
    renderAt(<SessionsPage />, '/?page=3');
    fireEvent.click(screen.getByRole('button', { name: 'Go to last page' }));
    expect(where()).toBe('/?page=2');
  });

  it('shows when each session was last active and keeps the state in the URL', () => {
    renderAt(<SessionsPage />);
    const table = screen.getByRole('table', { name: 'Sessions' });
    expect(table.querySelector('time')).not.toBeNull();
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Sessions' })).getByRole('button', { name: /^All/ }),
    );
    expect(where()).toBe('/?status=all');
  });
});

describe('Search and paging in the URL', () => {
  const pickSessions = (name: RegExp) =>
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Sessions' })).getByRole('button', { name }),
    );

  it('starts the list over once a search lands, keeping a state picked meanwhile', () => {
    vi.useFakeTimers();
    mocks.fixtures['access:sessions:all:ana:0'] = {
      items: [{ id: 's-2', owner_id: 'u-2', owner_name: 'Ana Ramos', active: true }],
      matched: 1,
    };
    renderAt(<SessionsPage />, '/?page=3');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search sessions' }), {
      target: { value: ' ana ' },
    });
    expect(where()).toBe('/?page=3');
    act(() => vi.advanceTimersByTime(100));
    pickSessions(/^All/);
    expect(where()).toBe('/?status=all');
    act(() => vi.advanceTimersByTime(300));
    expect(queryOf().get('status')).toBe('all');
    expect(queryOf().get('q')).toBe(' ana ');
    expect(queryOf().has('page')).toBe(false);
    expect(
      within(screen.getByRole('table', { name: 'Sessions' })).getByText('Ana Ramos'),
    ).toBeTruthy();
  });

  it('follows the URL when back changes the search', () => {
    vi.useFakeTimers();
    renderAt(
      <>
        <SessionsPage />
        <Back />
      </>,
    );
    const search = screen.getByRole('searchbox', { name: 'Search sessions' });
    fireEvent.change(search, { target: { value: 'ana' } });
    act(() => vi.advanceTimersByTime(300));
    expect(where()).toBe('/?q=ana');
    pickSessions(/^Ended/);
    fireEvent.change(search, { target: { value: '' } });
    expect(where()).toBe('/?status=expired');
    fireEvent.click(screen.getByRole('button', { name: 'Back' }));
    expect(where()).toBe('/?q=ana');
    expect(search).toHaveProperty('value', 'ana');
    act(() => vi.advanceTimersByTime(300));
    expect(where()).toBe('/?q=ana');
  });

  it('clears a people search at once, back on the first page', () => {
    mocks.fixtures['access:people:zz:1'] = { items: [], total: 0 };
    renderAt(<PeoplePage />, '/?q=zz&page=2');
    expect(screen.getByText('No one matches that search')).toBeTruthy();
    expect(screen.getByText('Try another name or email.')).toBeTruthy();
    expect(screen.queryByText('Try fewer filters or a different search.')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(where()).toBe('/');
  });

  it('keeps the assignments view and drops the page when the state changes', () => {
    mocks.fixtures['access:assignments:all::2'] = mocks.fixtures['access:assignments:all::1'];
    renderAt(<RoleAssignmentsPage />, '/?page=2');
    fireEvent.click(screen.getByRole('button', { name: 'People × roles' }));
    expect(where()).toBe('/?page=2&view=grid');
    fireEvent.click(
      within(screen.getByRole('group', { name: 'State' })).getByRole('button', {
        name: /^Waiting/,
      }),
    );
    expect(where()).toBe('/?view=grid&status=pending');
  });
});

const gaveUp: DeliveryRow = {
  id: 'd-1',
  event: 'sale.created',
  url: 'https://hooks.example.com/in',
  statusCode: 500,
  success: false,
  attempt: 3,
  error: '',
  durationMs: 120,
  deadLetter: true,
  isTest: false,
  createdAt: '2026-11-30T10:00:00Z',
  payload: null,
};

describe('Webhook deliveries', () => {
  it('opens a delivery in place and picks an outcome from the first page', () => {
    mocks.fixtures['access:webhook:w-1'] = {
      id: 'w-1',
      url: 'https://hooks.example.com/in',
      events: ['sale.created'],
      status: 'active',
    };
    mocks.fixtures['access:webhook-deliveries:w-1:list:::2'] = { rows: [gaveUp], total: 51 };
    renderAt(<WebhookDeliveriesPage />, '/webhooks/w-1?page=2', '/webhooks/:webhookId');
    const table = screen.getByRole('table', { name: 'Deliveries' });
    fireEvent.click(within(table).getAllByRole('row')[1]!);
    expect(where()).toBe('/webhooks/w-1?page=2&delivery=d-1');
    expect(screen.getByRole('dialog', { name: 'Sale made' })).toBeTruthy();
    fireEvent.keyDown(screen.getByRole('dialog', { name: 'Sale made' }), { key: 'Escape' });
    expect(where()).toBe('/webhooks/w-1?page=2');
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Outcome' })).getByRole('button', {
        name: /^Gave up/,
      }),
    );
    expect(where()).toBe('/webhooks/w-1?outcome=dead_letter');
  });

  it('keeps focus on Send again when the body of a delivery fails to load late', () => {
    const onRetried = vi.fn();
    const detail = () => <DeliveryDetail webhookId="w-1" row={gaveUp} onRetried={onRetried} />;
    const view = renderAt(detail());
    const send = screen.getByRole('button', { name: 'Send again' });
    send.focus();
    mocks.errors['access:webhook-log:d-1'] = 'Network down';
    view.rerender(tree(detail(), '/', '*'));
    const failure = screen.getByText('Could not load what was sent. Network down');
    expect(failure.closest('p')?.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(send);
  });
});

describe('Security', () => {
  it('reports who needs a second step, where ranges apply and whether the owner can edit', () => {
    mocks.denied.add('settings:configure');
    mocks.fixtures['access:security:mfa'] = 'admins';
    mocks.fixtures['access:security:allowlist:t-1'] = {
      allowedCidrs: ['192.0.2.0/24'],
      enforceOnWeb: false,
      enforceOnApi: true,
    };
    renderAt(<SecurityPage />);
    const figures = screen.getByLabelText('Security at a glance');
    expect(within(figures).getByText('Required for workspace and company admins.')).toBeTruthy();
    expect(within(figures).getByText('Enforced for API')).toBeTruthy();
    expect(within(figures).getByText('Settings permission required')).toBeTruthy();
  });

  it('says when its sign-in settings were read', () => {
    mocks.fixtures['access:security:mfa'] = 'optional';
    mocks.fixtures['access:security:allowlist:t-1'] = {
      allowedCidrs: [],
      enforceOnWeb: false,
      enforceOnApi: false,
    };
    renderAt(<SecurityPage />);
    expect(screen.getAllByText(/^Updated/).length).toBeGreaterThan(0);
  });
});

describe('Company detail', () => {
  it('names the month the fiscal year starts, and nothing for an unreadable one', () => {
    const props = { current: false, isDefault: false, canSwitch: false, onSwitch: vi.fn() };
    const fiscalStart = () =>
      screen.getByText('Fiscal year starts').nextElementSibling?.textContent;
    renderAt(
      <CompanyDetail company={{ id: 'c-1', name: 'Acme', fiscal_year_start: 4 }} {...props} />,
    );
    expect(fiscalStart()).toBe(monthLabel('2026-04', 'name'));
    expect(fiscalStart()).not.toMatch(/2026/);
    cleanup();
    renderAt(
      <CompanyDetail company={{ id: 'c-1', name: 'Acme', fiscal_year_start: 13 }} {...props} />,
    );
    expect(fiscalStart()).toBe('—');
  });
});

describe('Permission matrix print', () => {
  it('prints the area search as a parameter', () => {
    renderAt(<PermissionMatrixPage />, '/?q=inv');
    const box = screen
      .getByRole('searchbox', { name: 'Search areas' })
      .closest('[data-print-text]');
    expect(box?.getAttribute('data-print-text')).toBe('Areas: “inv”');
  });
});
