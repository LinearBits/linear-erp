/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { ToastContext, type ToastAction } from '@linearbits/shared/ui/toast';
import { resetTemplateLibrariesForTests } from '@/lib/templates';
import type { WidgetInstanceRecord } from '../lib/dashboardDesigner';

const push = vi.hoisted(() => vi.fn<(message: string, tone?: string, action?: unknown) => void>());
const save = vi.hoisted(() => vi.fn());
const query = vi.hoisted(() => vi.fn(async () => ({})));
const perms = vi.hoisted(() => ({ configure: true, company: 'c-1' }));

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
  useErpCompanyId: () => perms.company,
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
  queryRemoteWidgetData: query,
}));

import WidgetBuilderPage from './WidgetBuilderPage';

afterEach(() => {
  cleanup();
  save.mockReset();
  query.mockClear();
  push.mockReset();
  window.localStorage.clear();
  resetTemplateLibrariesForTests();
  perms.configure = true;
  perms.company = 'c-1';
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Location() {
  const { pathname, search } = useLocation();
  return <output aria-label="Location">{`${pathname}${search}`}</output>;
}

function renderPage(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/dashboard/widget-builder${search}`]}>
      <ToastContext.Provider value={{ push }}>
        <WidgetBuilderPage />
      </ToastContext.Provider>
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
    expect(screen.getByRole('region', { name: 'Widget settings' })).toBeTruthy();
    expect(screen.getByLabelText<HTMLSelectElement>('Dashboard').value).toBe('sales');
    expect(titleField().getAttribute('aria-required')).toBe('true');
    expect(back().getAttribute('href')).toBe('/erp/dashboard/designer?dashboard=sales');
  });

  it('starts a catalog-only copy without saving over the original', async () => {
    renderPage('?dashboard=sales&copy=w-1');
    expect(titleField().value).toBe('Copy of Open invoices');
    expect(
      screen.getByRole('switch', { name: 'Show by default' }).getAttribute('aria-checked'),
    ).toBe('false');
    fireEvent.click(screen.getByRole('button', { name: 'Save widget' }));
    await waitFor(() => expect(save).toHaveBeenCalledOnce());
    expect(save.mock.calls[0]?.[0]).not.toHaveProperty('id');
    expect(save.mock.calls[0]?.[0]).toMatchObject({
      dashboard_key: 'sales',
      config: { entity: 'Invoice', agg: 'count', period: '7d' },
      is_visible_default: false,
    });
  });

  it('does not expose another company’s widget when the company changes', () => {
    const page = renderPage('?dashboard=sales&copy=w-1');
    expect(titleField().value).toBe('Copy of Open invoices');
    perms.company = 'c-2';
    page.rerender(
      <MemoryRouter initialEntries={['/erp/dashboard/widget-builder?dashboard=sales&copy=w-1']}>
        <ToastContext.Provider value={{ push }}>
          <WidgetBuilderPage />
        </ToastContext.Provider>
      </MemoryRouter>,
    );
    expect(screen.getByText('Widget not found')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Save widget' })).toBeNull();
  });

  it('offers a generated title and restores the original draft only after confirmation', async () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Use suggested title' }));
    expect(titleField().value).toContain('Single KPI metric');
    fireEvent.click(screen.getByRole('button', { name: 'Reset changes' }));
    const dialog = await screen.findByRole('alertdialog');
    fireEvent.click(within(dialog).getByRole('button', { name: 'Discard changes' }));
    expect(titleField().value).toBe('');
    expect(save).not.toHaveBeenCalled();
  });

  it('ignores an old preview that arrives after the query changed', async () => {
    let finish: (data: object) => void = () => undefined;
    query.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    fireEvent.change(screen.getByLabelText('Period'), { target: { value: '7d' } });
    await act(async () => finish({ prior: 'Older result' }));
    expect(screen.queryByText(/Older result/)).toBeNull();
    query.mockResolvedValueOnce({ newValue: 'Current result' });
    fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    expect(await screen.findByText(/Current result/)).toBeTruthy();
    fireEvent.change(titleField(), { target: { value: 'Renamed' } });
    expect(screen.getByText(/Current result/)).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Period'), { target: { value: '30d' } });
    expect(screen.queryByText(/Current result/)).toBeNull();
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
    expect(screen.getByLabelText<HTMLSelectElement>('Opens this page').value).toBe('Invoices');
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
    const note = screen.getByText(/ask an administrator/i).closest('p');
    expect(note?.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('button', { name: 'Save widget' })).toHaveProperty('disabled', true);
  });

  it('fills the form from a ready widget, keeps the dashboard, and gives back what was typed', async () => {
    renderPage('?dashboard=sales');
    fireEvent.change(titleField(), { target: { value: 'My own title' } });
    fireEvent.click(screen.getByRole('button', { name: 'Ready widgets' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Ready widgets' }));
    fireEvent.click(dialog.getByRole('button', { name: 'Sales by cashier, 7 days' }));
    expect(titleField().value).toBe('Sales by cashier, 7 days');
    expect(screen.getByLabelText<HTMLSelectElement>('Dashboard').value).toBe('sales');
    expect(screen.getByLabelText<HTMLSelectElement>('Widget type').value).toBe('pivot-chart');
    expect(screen.getByLabelText<HTMLSelectElement>('Break down by').value).toBe('cashier_name');
    expect(save).not.toHaveBeenCalled();

    const undo = push.mock.calls[0]?.[2] as ToastAction;
    expect(undo.label).toBe('Undo');
    act(() => undo.onClick());
    expect(titleField().value).toBe('My own title');
    expect(screen.getByLabelText<HTMLSelectElement>('Widget type').value).toBe('kpi-metric');
  });

  it('opens on the ready widget a link names, and saves its filter', async () => {
    save.mockResolvedValue(undefined);
    renderPage('?dashboard=main&preset=bills-to-pay');
    expect(titleField().value).toBe('Supplier bills to pay');
    fireEvent.click(screen.getByRole('button', { name: 'Save widget' }));
    await waitFor(() => expect(save).toHaveBeenCalled());
    expect(save.mock.calls[0]?.[0]).toMatchObject({
      widget_type_key: 'alert-list',
      config: { entity: 'Invoice', filters: { invoice_type: 'purchase' } },
    });
  });

  it('does not save or preview a limit that does not say which one', async () => {
    save.mockResolvedValue(undefined);
    renderPage('?dashboard=main&preset=bills-to-pay');
    const which = () => screen.getByLabelText<HTMLInputElement>(/^Which one/);
    fireEvent.change(which(), { target: { value: '' } });
    fireEvent.click(screen.getByRole('button', { name: 'Preview' }));
    fireEvent.click(screen.getByRole('button', { name: 'Save widget' }));
    expect(query).not.toHaveBeenCalled();
    expect(save).not.toHaveBeenCalled();
    expect(screen.getByRole('alert').textContent).toBe(
      'Choose which one, or set the limit back to every record.',
    );
    expect(document.activeElement).toBe(which());

    fireEvent.change(which(), { target: { value: 'purchase' } });
    expect(screen.queryByRole('alert')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Save widget' }));
    await waitFor(() => expect(save).toHaveBeenCalled());
  });

  it('keeps the form as a template of your own', async () => {
    renderPage('?preset=units-sold');
    fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Save as template' }));
    fireEvent.change(dialog.getByRole('textbox', { name: /Name/ }), {
      target: { value: 'Items out this week' },
    });
    fireEvent.click(dialog.getByRole('button', { name: /^Save/ }));
    expect(push).toHaveBeenCalledWith('Saved “Items out this week” to your templates', 'success');
    fireEvent.click(screen.getByRole('button', { name: 'Ready widgets' }));
    const gallery = within(await screen.findByRole('dialog', { name: 'Ready widgets' }));
    fireEvent.click(gallery.getByRole('button', { name: 'Items out this week' }));
    expect(titleField().value).toBe('Units sold, 7 days');
  });
});
