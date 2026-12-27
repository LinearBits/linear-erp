/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatDate, formatDateTime } from '@erp/kit/format';
import type { WidgetInstanceRecord } from '../lib/dashboardDesigner';
import { shapeDashboard } from '../lib/dashboardData';
import { RecordListBody } from '@erp/components/customWidgets/CustomWidgetLists';
import { LatestSalesWidget } from './SalesListWidgets';
import type { SalesContext } from './SalesWidgets';

afterEach(cleanup);

describe('LatestSalesWidget', () => {
  it('dates each sale with a time element in the viewer locale', () => {
    const at = '2026-11-18T14:05:00Z';
    const view = shapeDashboard(
      {
        data: {
          recent_sales: [
            { id: 's-1', sale_number: 'S-1', total: 12, created_at: at, status: 'completed' },
            { id: 's-2', sale_number: 'S-2', total: 4 },
          ],
        },
        sales: null,
        kpi: null,
      },
      '30d',
      '2026-11-28',
    );
    const ctx: SalesContext = {
      view,
      period: '30d',
      currency: 'USD',
      windowLabel: 'Last 30 days',
      reportLink: '/erp/reports/sales',
      posSalesLink: '/erp/pos/sales',
      charts: true,
      comparisons: true,
      setPeriod: vi.fn(),
    };
    const { container, rerender } = render(
      <MemoryRouter>
        <LatestSalesWidget ctx={ctx} span="narrow" />
      </MemoryRouter>,
    );
    const times = container.querySelectorAll('time');
    expect(times).toHaveLength(1);
    expect(times[0]?.getAttribute('dateTime')).toBe(new Date(at).toISOString());
    expect(times[0]?.textContent).toBe(formatDateTime(at));
    expect(screen.getAllByRole('link', { name: /S-2/ })).toHaveLength(1);
    rerender(
      <MemoryRouter>
        <LatestSalesWidget ctx={{ ...ctx, posSalesLink: undefined }} span="narrow" />
      </MemoryRouter>,
    );
    expect(screen.getByText(/S-2/)).toBeTruthy();
    expect(screen.queryByRole('link', { name: /S-2/ })).toBeNull();
  });
});

describe('RecordListBody', () => {
  it('shows date columns as dates rather than raw ISO text', () => {
    const widget: WidgetInstanceRecord = {
      id: 'w-1',
      dashboard_key: 'main',
      widget_type_key: 'entity-list',
      title: 'Invoices',
      config: { columns: ['invoice_number', 'due_at'] },
      sort_order: 0,
      is_visible_default: true,
      source: 'custom',
    };
    render(
      <RecordListBody
        widget={widget}
        data={[{ id: 'i-1', invoice_number: 'INV-1', due_at: '2026-11-18' }]}
        entity="Invoice"
        currency="USD"
      />,
    );
    expect(screen.getByText(`Due at: ${formatDate('2026-11-18')}`)).toBeTruthy();
    expect(screen.queryByText(/2026-11-18/)).toBeNull();
  });

  it('keeps a timestamped date column on the day the record states, in every zone', () => {
    const widget: WidgetInstanceRecord = {
      id: 'w-1',
      dashboard_key: 'main',
      widget_type_key: 'entity-list',
      title: 'Invoices',
      config: { columns: ['invoice_number', 'due_at'] },
      sort_order: 0,
      is_visible_default: true,
      source: 'custom',
    };
    render(
      <RecordListBody
        widget={widget}
        data={[{ id: 'i-1', invoice_number: 'INV-1', due_at: '2026-11-30T23:30:00-05:00' }]}
        entity="Invoice"
        currency="USD"
      />,
    );
    expect(screen.getByText(`Due at: ${formatDate('2026-11-30')}`)).toBeTruthy();
  });
});
