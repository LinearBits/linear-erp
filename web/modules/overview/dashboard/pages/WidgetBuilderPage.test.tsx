/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { WidgetInstanceRecord } from '../lib/dashboardDesigner';

const save = vi.hoisted(() => vi.fn());
const perms = vi.hoisted(() => ({ configure: true }));

const SAVED: WidgetInstanceRecord = {
  id: 'w-1',
  company_id: 'c-1',
  dashboard_key: 'sales',
  widget_type_key: 'kpi-metric',
  title: 'Open invoices',
  config: { entity: 'Invoice', agg: 'count', field: '__count__', period: '7d' },
  sort_order: 0,
  default_size: 'sm',
  is_visible_default: false,
  source: 'custom',
  drill_down: { page: 'Invoices' },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data: key?.startsWith('dashboard:builder:pool:') ? [SAVED] : undefined,
    loading: false,
    error: null,
    errorStatus: null,
    updatedAt: null,
    reload: vi.fn(),
  }),
  invalidateErpResources: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpSession: () => ({ status: 'ready', selection: { tenantId: 't-1', companyId: 'c-1' } }),
  useErpCompanyId: () => 'c-1',
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => () => perms.configure,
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
  saveRemoteWidgetInstance: save,
}));

import WidgetBuilderPage from './WidgetBuilderPage';

afterEach(() => {
  cleanup();
  save.mockReset();
  perms.configure = true;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Location() {
  const { pathname, search } = useLocation();
  return <output aria-label="Location">{`${pathname}${search}`}</output>;
}

function renderPage(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/dashboard/widget-builder${search}`]}>
      <WidgetBuilderPage />
      <Location />
    </MemoryRouter>,
  );
}

const location = () => screen.getByLabelText('Location').textContent;
const titleField = () => screen.getByRole<HTMLInputElement>('textbox', { name: 'Widget title' });
const back = () => screen.getAllByRole('link', { name: 'Back to designer' })[0]!;

describe('WidgetBuilderPage', () => {
  it('starts a new widget on the surface it was opened from', () => {
    renderPage('?dashboard=sales&type=kpi-metric');
    expect(screen.getByRole('region', { name: 'Widget specification' })).toBeTruthy();
    expect(screen.getByLabelText<HTMLSelectElement>('Target dashboard surface').value).toBe(
      'sales',
    );
    expect(titleField().getAttribute('aria-required')).toBe('true');
    expect(back().getAttribute('href')).toBe('/erp/dashboard/designer?dashboard=sales');
  });

  it('leaves at once while nothing was typed', () => {
    renderPage();
    fireEvent.click(back());
    expect(location()).toBe('/erp/dashboard/designer');
  });

  it('asks before dropping typed edits', async () => {
    renderPage();
    fireEvent.change(titleField(), { target: { value: 'Takings' } });
    fireEvent.click(back());
    const dialog = await screen.findByRole('alertdialog', { name: 'Discard changes?' });
    expect(location()).toBe('/erp/dashboard/widget-builder');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Discard changes' }));
    expect(location()).toBe('/erp/dashboard/designer');
  });

  it('lets a modified click open the designer elsewhere without asking', () => {
    renderPage();
    fireEvent.change(titleField(), { target: { value: 'Takings' } });
    fireEvent.click(back(), { ctrlKey: true });
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(titleField().value).toBe('Takings');
  });

  it('loads a saved widget as the unedited form and saves back to its surface', async () => {
    save.mockResolvedValue(undefined);
    renderPage('?instance=w-1');
    expect(titleField().value).toBe('Open invoices');
    expect(screen.getByLabelText<HTMLSelectElement>('Drill-down target').value).toBe('Invoices');
    fireEvent.click(screen.getByRole('button', { name: 'Save widget' }));
    await waitFor(() => expect(location()).toBe('/erp/dashboard/designer?dashboard=sales'));
    expect(save).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 'w-1',
        dashboard_key: 'sales',
        title: 'Open invoices',
        default_size: 'sm',
        is_visible_default: false,
        drill_down: { page: 'Invoices' },
      }),
    );
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('notes a missing permission without pulling focus into the form', () => {
    perms.configure = false;
    renderPage();
    const note = screen.getByText(/permission to/).closest('p');
    expect(note?.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('button', { name: 'Save widget' })).toHaveProperty('disabled', true);
  });
});
