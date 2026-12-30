/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { WidgetInstanceRecord } from '../lib/dashboardDesigner';

const remove = vi.hoisted(() => vi.fn());
const saveTemplate = vi.hoisted(() => vi.fn());
const query = vi.hoisted(() => vi.fn());
const readKeys = vi.hoisted(() => [] as string[]);
const failures = vi.hoisted(() => ({ roles: null as string | null, rolesRetrying: false }));
const state = vi.hoisted(() => ({ extra: [] as WidgetInstanceRecord[] }));

const POOL: readonly WidgetInstanceRecord[] = [
  {
    id: 'w-1',
    company_id: 'c-1',
    dashboard_key: 'main',
    widget_type_key: 'kpi-metric',
    title: 'Open invoices',
    config: { entity: 'Invoice', agg: 'count' },
    sort_order: 0,
    is_visible_default: true,
    source: 'custom',
  },
];

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    if (key) readKeys.push(key);
    const data = key?.startsWith('dashboard:designer:pool:')
      ? [...POOL, ...state.extra]
      : key?.startsWith('dashboard:designer:templates:') ||
          key?.startsWith('dashboard:designer:types:')
        ? []
        : undefined;
    const lastError = key?.startsWith('entity:Role:') ? failures.roles : null;
    const error = failures.rolesRetrying ? null : lastError;
    return {
      data: lastError ? undefined : data,
      loading: lastError !== null && failures.rolesRetrying,
      error,
      errorStatus: null,
      updatedAt: null,
      lastError,
      reload: vi.fn(),
    };
  },
  invalidateErpResources: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'ready', selection: { tenantId: 't-1', companyId: 'c-1' } }),
  useErpCompanyId: () => 'c-1',
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      {actions}
      {children}
    </section>
  ),
}));
vi.mock('../lib/dashboardDesigner', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/dashboardDesigner')>()),
  deleteRemoteWidgetInstance: remove,
  saveRemoteDashboardTemplate: saveTemplate,
  queryRemoteWidgetData: query,
}));

import DashboardDesignerPage from './DashboardDesignerPage';

afterEach(() => {
  cleanup();
  remove.mockReset();
  saveTemplate.mockReset();
  query.mockReset();
  readKeys.length = 0;
  failures.roles = null;
  failures.rolesRetrying = false;
  state.extra = [];
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output aria-label="Query">{useLocation().search}</output>;
}

function renderPage(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/dashboard/designer${search}`]}>
      <DashboardDesignerPage />
      <Search />
    </MemoryRouter>,
  );
}

describe('DashboardDesignerPage', () => {
  it('shows the surface’s widget pool and a new-widget action with its shortcut', () => {
    renderPage();
    const pool = screen.getByRole('region', { name: /Custom widget pool/ });
    expect(within(pool).getByText('Open invoices')).toBeTruthy();
    const create = screen.getByRole('link', { name: 'New widget' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(create.getAttribute('href')).toBe('/erp/dashboard/widget-builder?dashboard=main');
  });

  it('filters pool rows by title, visibility and scope without exposing actions on workspace widgets', () => {
    state.extra = [
      {
        ...POOL[0]!,
        id: 'w-2',
        company_id: undefined,
        title: 'Sales today',
        is_visible_default: false,
      },
    ];
    renderPage();
    const pool = within(screen.getByRole('region', { name: /Custom widget pool/ }));
    const search = pool.getByRole('searchbox', { name: 'Search widgets' });
    const visibility = pool.getByRole('combobox', { name: 'Default visibility' });
    const scope = pool.getByRole('combobox', { name: 'Widget scope' });
    fireEvent.change(search, { target: { value: 'ínvoices' } });
    expect(pool.queryByText('Sales today')).toBeNull();
    expect(pool.getByRole('link', { name: 'Duplicate' }).getAttribute('href')).toBe(
      '/erp/dashboard/widget-builder?dashboard=main&copy=w-1',
    );
    fireEvent.change(search, { target: { value: '' } });
    fireEvent.change(visibility, { target: { value: 'catalog' } });
    expect(pool.getByText('Sales today')).toBeTruthy();
    expect(pool.queryByRole('link', { name: 'Duplicate' })).toBeNull();
    fireEvent.change(scope, { target: { value: 'company' } });
    expect(pool.getByText('0 of 2 widgets')).toBeTruthy();
    fireEvent.click(pool.getByRole('button', { name: 'Clear filters' }));
    expect(pool.getByText('2 of 2 widgets')).toBeTruthy();
  });

  it('keeps the surface in the address and reads that surface', () => {
    renderPage('?dashboard=sales');
    expect(screen.getByLabelText<HTMLSelectElement>('Dashboard surface').value).toBe('sales');
    expect(readKeys).toContain('dashboard:designer:pool:t-1:c-1:sales');
    fireEvent.change(screen.getByLabelText('Dashboard surface'), { target: { value: 'main' } });
    expect(screen.getByLabelText('Query').textContent).toBe('');
  });

  it('opens a widget’s preview from its row', async () => {
    query.mockResolvedValue({ value: 3 });
    renderPage();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    await waitFor(() => expect(query).toHaveBeenCalled());
    expect(await screen.findByRole('dialog', { name: /Open invoices/ })).toBeTruthy();
  });

  it('lands on the pool heading once a widget is removed', async () => {
    remove.mockResolvedValue(undefined);
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Remove' }));
    const dialog = await screen.findByRole('alertdialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Remove widget' }));
    await waitFor(() =>
      expect(remove).toHaveBeenCalledWith({ tenant_id: 't-1', company_id: 'c-1', id: 'w-1' }),
    );
    await waitFor(() => expect(document.activeElement?.textContent).toMatch(/^Custom widget pool/));
  });

  it('saves a template on Enter and leaves the cursor in the emptied name', async () => {
    saveTemplate.mockResolvedValue(undefined);
    renderPage();
    const name = screen.getByRole('textbox', { name: 'New template label' });
    fireEvent.change(name, { target: { value: 'Managers' } });
    fireEvent.submit(name);
    await waitFor(() =>
      expect(saveTemplate).toHaveBeenCalledWith(
        expect.objectContaining({
          dashboard_key: 'main',
          label: 'Managers',
          scope: 'company',
          layout: expect.objectContaining({
            version: 1,
            surface: 'main',
            widgets: expect.arrayContaining([
              expect.objectContaining({ id: 'w-1', title: 'Open invoices' }),
            ]),
          }),
        }),
      ),
    );
    await waitFor(() => expect(document.activeElement).toBe(name));
    expect(name).toHaveProperty('value', '');
  });

  it('reports a roles read that failed beside the role picker without taking focus', async () => {
    failures.roles = 'Forbidden';
    renderPage();
    const failure = screen.getByText('Could not load the roles. Forbidden').closest('p');
    expect(failure?.getAttribute('role')).toBe('status');
    expect(within(failure!).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(screen.queryByLabelText('Target role')).toBeNull();
    expect(document.activeElement).toBe(document.body);
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toContain(
        'Could not load the roles. Forbidden',
      ),
    );
  });

  it('keeps the roles failure in place of the role picker while its retry runs', () => {
    failures.roles = 'Forbidden';
    failures.rolesRetrying = true;
    renderPage();
    expect(screen.getByText('Could not load the roles. Forbidden')).toBeTruthy();
    expect(screen.queryByLabelText('Target role')).toBeNull();
  });
});
