/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import { addDays, dayShortLabel, localIsoDay } from '@erp/kit/days';
import ProcurementHubPage from './ProcurementHubPage';

const mocks = vi.hoisted(() => ({
  announce: vi.fn(),
  callErpFunction: vi.fn(),
  toast: vi.fn(),
  saveBlob: vi.fn(),
  outcomes: {} as Record<string, string>,
  previewError: null as string | null,
  partial: false,
  orders: [] as Record<string, unknown>[],
  metricsError: null as string | null,
  ordersError: null as string | null,
  denied: new Set<string>(),
  keys: [] as string[],
  quotations: [] as Record<string, unknown>[],
}));

const ORDERS = [
  {
    id: 'po-1',
    order_number: 'PO-1',
    supplier_id: 's1',
    status: 'draft',
    total: 40,
    currency: 'USD',
  },
  {
    id: 'po-2',
    order_number: 'PO-2',
    supplier_id: 's2',
    status: 'sent',
    total: 60,
    currency: 'USD',
  },
];

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce: mocks.announce,
  useToast: () => ({ push: mocks.toast }),
}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.callErpFunction,
  fetchEntitiesById: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: mocks.saveBlob }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const base = { error: null, loading: false, reload: vi.fn(), updatedAt: Date.now() - 120_000 };
    if (key === null) return { ...base, data: undefined, updatedAt: null };
    mocks.keys.push(key);
    if (key === 'entity:VendorQuotation:to-award') {
      return { ...base, data: { items: mocks.quotations, total: mocks.quotations.length } };
    }
    if (key === 'purchasing:metrics')
      return mocks.metricsError
        ? { ...base, data: undefined, error: mocks.metricsError }
        : { ...base, data: { total_count: 2 } };
    if (key.includes(':count:')) return { ...base, data: 1 };
    if (key.endsWith(':stage-counts')) return { ...base, data: { draft: 1, sent: 1 } };
    if (key.startsWith('entity:PurchaseOrder:'))
      return {
        ...base,
        data: { items: mocks.orders, total: mocks.orders.length + (mocks.partial ? 1 : 0) },
        error: key.endsWith(':board') ? mocks.ordersError : null,
      };
    if (key.startsWith('entity:Vendor:labels:'))
      return {
        ...base,
        data: new Map([
          ['s1', 'Acme Supplies'],
          ['s2', 'Zenith Parts'],
        ]),
      };
    if (key.startsWith('purchasing:approve-outcomes:'))
      return { ...base, data: { outcomes: mocks.outcomes }, lastError: mocks.previewError };
    return { ...base, data: { items: [], total: 0 } };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => (permission: string) => !mocks.denied.has(permission),
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));

function Where() {
  const location = useLocation();
  return <p data-testid="where">{`${location.pathname}${location.search}`}</p>;
}

const hub = (entry: string) => (
  <MemoryRouter initialEntries={[entry]}>
    <Routes>
      <Route path="/erp/purchasing" element={<ProcurementHubPage />} />
      <Route path="*" element={null} />
    </Routes>
    <Where />
  </MemoryRouter>
);

function renderHub(entry = '/erp/purchasing') {
  const view = render(hub(entry));
  return () => view.rerender(hub(entry));
}

const where = () => screen.getByTestId('where').textContent;

beforeEach(() => {
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
  mocks.orders = ORDERS;
  mocks.metricsError = null;
  mocks.ordersError = null;
  mocks.denied.clear();
  mocks.keys = [];
  mocks.quotations = [];
  mocks.outcomes = {};
  mocks.previewError = null;
  mocks.partial = false;
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('ProcurementHubPage', () => {
  it('keeps one purchase and reorder command alongside the other purchasing shortcuts', () => {
    renderHub();
    expect(screen.getByRole('link', { name: 'New purchase order' }).getAttribute('href')).toBe(
      '/erp/purchasing/new-order',
    );
    expect(screen.getByRole('link', { name: 'Reorder suggestions' }).getAttribute('href')).toBe(
      '/erp/purchasing/reorder',
    );
    expect(screen.getByRole('link', { name: 'New RFQ' }).getAttribute('href')).toBe(
      '/erp/purchasing/new-rfq',
    );
  });

  it('filters the board and list by stage and delivery and exports just the visible orders', async () => {
    const today = localIsoDay();
    mocks.orders = [
      ORDERS[0]!,
      { ...ORDERS[1], expected_at: today },
      { ...ORDERS[1], id: 'po-3', order_number: 'PO-3', expected_at: addDays(today, 6) },
      { ...ORDERS[1], id: 'po-4', order_number: 'PO-4', expected_at: addDays(today, 7) },
      { ...ORDERS[1], id: 'po-5', order_number: 'PO-5', expected_at: '' },
    ];
    renderHub();
    fireEvent.change(screen.getByRole('combobox', { name: 'Order stage' }), {
      target: { value: 'sent' },
    });
    const delivery = screen.getByRole('combobox', { name: 'Expected delivery' });
    fireEvent.change(delivery, { target: { value: 'week' } });
    expect(where()).toContain('stage=sent');
    expect(where()).toContain('delivery=week');
    expect(screen.queryByRole('link', { name: 'PO-1' })).toBeNull();
    expect(screen.getByRole('link', { name: 'PO-2' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'PO-3' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'PO-4' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    fireEvent.change(delivery, { target: { value: 'undated' } });
    fireEvent.click(screen.getByRole('button', { name: 'Download visible orders as CSV' }));
    const csv = await (mocks.saveBlob.mock.calls[0]?.[0] as Blob).text();
    expect(csv).toContain('PO-5');
    expect(csv).toContain('Zenith Parts');
    expect(csv).not.toContain('PO-2');
    expect(csv).not.toContain('PO-3');
  });

  it('excludes supplier columns from a restricted export and labels sample totals', async () => {
    mocks.denied.add('vendor:view');
    mocks.partial = true;
    renderHub();
    expect(screen.getByText(/Visible total/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Download visible orders as CSV' }));
    const csv = await (mocks.saveBlob.mock.calls[0]?.[0] as Blob).text();
    expect(csv).toContain('PO-1');
    expect(csv).not.toContain('Supplier');
    expect(csv).not.toContain('Acme Supplies');
  });

  it('offers approval only with a current outcome and blocks all moves on stale orders', () => {
    mocks.outcomes = { 'po-1': 'approve' };
    const rerender = renderHub();
    const select = () => screen.getByLabelText('Move to another stage');
    expect(within(select()).getByRole('option', { name: 'Approved' })).toBeTruthy();
    mocks.previewError = 'Approval check failed';
    rerender();
    expect(within(select()).queryByRole('option', { name: 'Approved' })).toBeNull();
    expect(screen.getByText(/Approval check failed/)).toBeTruthy();
    mocks.ordersError = 'Old orders';
    rerender();
    expect(screen.queryByLabelText('Move to another stage')).toBeNull();
    expect(screen.getByRole('button', { name: 'Download visible orders as CSV' })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('limits the flow, board and list to the records this buyer can open', () => {
    mocks.denied = new Set([
      'vendor:view',
      'purchaserequest:view',
      'rfq:view',
      'rfq:edit',
      'goodsreceipt:view',
    ]);
    mocks.quotations = [{ id: 'q1', rfq_id: 'r1', supplier_name: 'Textiles', total_amount: 40 }];
    renderHub();
    const flow = within(screen.getByRole('navigation', { name: 'Procurement flow' }));
    expect(flow.getAllByRole('link')).toHaveLength(3);
    expect(flow.queryByText('Requests waiting')).toBeNull();
    expect(flow.queryByText('Open RFQs')).toBeNull();
    expect(flow.queryByText('Received this month')).toBeNull();
    expect(screen.getByText('Textiles')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'All quotations' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Compare' })).toBeNull();
    expect(screen.queryByText('Top suppliers')).toBeNull();
    expect(screen.queryByRole('link', { name: 'Acme Supplies' })).toBeNull();
    expect(mocks.keys.some((key) => /^entity:(Vendor|RFQ):/.test(key))).toBe(false);
    expect(mocks.keys).not.toContain('entity:PurchaseOrder:recent');
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = screen.getByRole('table', { name: 'Open purchase orders' });
    expect(within(table).queryByRole('columnheader', { name: /Supplier/ })).toBeNull();
    expect(within(table).getByText('Total', { selector: 'tfoot th' }).getAttribute('colspan')).toBe(
      '3',
    );
    expect(screen.getByPlaceholderText('Order number')).toBeTruthy();
  });

  it('shows the open orders and when they were read', () => {
    renderHub();
    expect(screen.getByRole('heading', { name: 'Open orders' })).toBeTruthy();
    expect(screen.getByRole('group', { name: 'Open orders view' }).getAttribute('data-print')).toBe(
      'params',
    );
    expect(screen.getByRole('link', { name: 'PO-1' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'PO-2' })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Refresh' })).toBeTruthy();
  });

  it('keeps the search in the link and offers a way out when it hides every order', () => {
    renderHub('/erp/purchasing?q=zzz');
    expect(screen.getByRole('searchbox', { name: 'Find an open order' })).toHaveProperty(
      'value',
      'zzz',
    );
    expect(screen.getByText('No open orders match “zzz”')).toBeTruthy();
    expect(screen.getByText('Search by order number or supplier name.')).toBeTruthy();
    const printed = screen
      .getByRole('searchbox', { name: 'Find an open order' })
      .closest('[data-print-text]');
    expect(printed?.getAttribute('data-print-text')).toBe('Search: “zzz”');
    expect(printed?.closest('[data-print="params"]')).toBeTruthy();
    expect(screen.queryByText('Search: “zzz”')).toBeNull();
    expect(screen.queryByText('No open purchase orders')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('link', { name: 'PO-1' })).toBeTruthy();
    expect(where()).toBe('/erp/purchasing');
  });

  it('moves through the list with j and k and opens an order with Enter', () => {
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = screen.getByRole('table', { name: 'Open purchase orders' });
    expect(table.querySelector('tfoot')?.textContent).toContain('Total');
    act(() => {
      fireEvent.keyDown(document.body, { key: 'j' });
    });
    act(() => {
      fireEvent.keyDown(document.body, { key: 'j' });
    });
    expect(table.querySelector('tr[data-active="true"]')?.textContent).toContain('PO-2');
    act(() => {
      fireEvent.keyDown(document.body, { key: 'Enter' });
    });
    expect(where()).toBe('/erp/purchasing/order?id=po-2');
  });

  it('shows each order’s expected day without its year in the list', () => {
    mocks.orders = [{ ...ORDERS[1], expected_at: '2026-11-24T23:30:00Z' }, { ...ORDERS[0] }];
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = screen.getByRole('table', { name: 'Open purchase orders' });
    const day = within(table).getByText('PO-2').closest('tr')?.querySelector('time');
    expect(day?.getAttribute('dateTime')).toBe('2026-11-24');
    expect(day?.textContent).toBe(dayShortLabel('2026-11-24'));
    expect(within(table).getByText('PO-1').closest('tr')?.querySelector('time')).toBeNull();
  });

  it('sorts orders whose expected day it cannot show with the undated ones, last', () => {
    mocks.orders = [
      { ...ORDERS[1], id: 'po-3', order_number: 'PO-3', expected_at: '1/5/2026' },
      { ...ORDERS[0] },
      { ...ORDERS[1], expected_at: '2026-11-24' },
    ];
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = screen.getByRole('table', { name: 'Open purchase orders' });
    fireEvent.click(within(table).getByRole('button', { name: /Expected/ }));
    const order = Array.from(
      table.querySelectorAll('tbody tr'),
      (row) => /PO-\d/.exec(row.textContent ?? '')?.[0],
    );
    expect(order).toEqual(['PO-2', 'PO-3', 'PO-1']);
    expect(within(table).getByText('PO-3').closest('tr')?.textContent).not.toContain('late');
  });

  it('says how many orders the late-only switch leaves', () => {
    renderHub();
    const late = screen.getByRole('switch', { name: 'Late only' });
    fireEvent.click(late);
    expect(screen.getByText('Every open order is on time.')).toBeTruthy();
    expect(mocks.announce).toHaveBeenLastCalledWith('No late orders');
    fireEvent.click(late);
    expect(mocks.announce).toHaveBeenLastCalledWith('2 open orders shown');
    expect(screen.getByText('PO-1')).toBeTruthy();
  });

  it('says no late order matches when the search finds only orders on time', () => {
    renderHub('/erp/purchasing?q=PO-1');
    fireEvent.click(screen.getByRole('switch', { name: 'Late only' }));
    expect(screen.getByText('No late orders match “PO-1”')).toBeTruthy();
    expect(screen.queryByText('No open orders match “PO-1”')).toBeNull();
  });

  it('opens on the board, whatever view an earlier visit left', () => {
    renderHub();
    expect(
      screen.getByRole('button', { name: 'Board by stage' }).getAttribute('aria-pressed'),
    ).toBe('true');
    expect(screen.queryByRole('table', { name: 'Open purchase orders' })).toBeNull();
  });

  it('sorts the list by supplier name and by total', () => {
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    const table = screen.getByRole('table', { name: 'Open purchase orders' });
    const order = () =>
      Array.from(
        table.querySelectorAll('tbody tr'),
        (row) => /PO-\d/.exec(row.textContent ?? '')?.[0],
      );
    fireEvent.click(within(table).getByRole('button', { name: /Supplier/ }));
    expect(order()).toEqual(['PO-1', 'PO-2']);
    fireEvent.click(within(table).getByRole('button', { name: /Supplier/ }));
    expect(order()).toEqual(['PO-2', 'PO-1']);
    fireEvent.click(within(table).getByRole('button', { name: /Total/ }));
    expect(order()).toEqual(['PO-1', 'PO-2']);
  });

  it('keeps the stage figures and says so quietly when the spend figures fail', () => {
    mocks.metricsError = 'Timed out';
    renderHub();
    const notice = screen.getByText(/Could not load purchasing figures\./);
    expect(notice.closest('[role="status"]')).toBeTruthy();
    expect(notice.closest('[role="alert"]')).toBeNull();
    expect(mocks.announce).toHaveBeenCalledWith(
      'Could not load purchasing figures. Timed out',
      'polite',
      { merge: true },
    );
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('button', { name: 'Try again' })).toBeTruthy();
    const figures = screen.getByLabelText('Purchasing summary');
    expect(within(figures).getByText('Waiting for approval')).toBeTruthy();
    expect(within(figures).getByText('Goods to receive')).toBeTruthy();
  });

  it('keeps the open orders under a quiet notice when a refresh of them fails', () => {
    mocks.ordersError = 'Server unavailable';
    renderHub();
    const notice = screen.getByText(/Could not load the latest open orders\./);
    expect(notice.closest('[role="status"]')).toBeTruthy();
    expect(screen.queryByText('Could not load open orders.')).toBeNull();
    expect(screen.getByRole('link', { name: 'PO-1' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'PO-2' })).toBeTruthy();
  });

  it('says that an order goes past its budget once it is handed in', async () => {
    const over = 'Budget "Stock": committed 80.00 + this document 40.00 = 120.00';
    mocks.callErpFunction.mockResolvedValueOnce({
      message: 'Purchase order submitted',
      budget_warnings: [over],
    });
    renderHub();
    const card = screen.getByRole('link', { name: 'PO-1' }).closest('[data-board-column]');
    fireEvent.change(within(card as HTMLElement).getByLabelText('Move to another stage'), {
      target: { value: 'submitted' },
    });
    fireEvent.click(within(card as HTMLElement).getByRole('button', { name: 'Move' }));
    await waitFor(() =>
      expect(mocks.toast.mock.calls).toEqual([
        ['Purchase order submitted', 'success'],
        [over, 'warn'],
      ]),
    );
  });

  it('follows an emailed order to its new stage on the board', async () => {
    mocks.orders = [{ ...ORDERS[0], id: 'po-3', order_number: 'PO-3', status: 'approved' }];
    mocks.callErpFunction.mockResolvedValueOnce({ to: 'orders@acme.test' });
    const rerender = renderHub();
    const email = screen.getByRole('button', { name: 'Email supplier' });
    email.focus();
    fireEvent.click(email);
    await waitFor(() =>
      expect(mocks.callErpFunction).toHaveBeenCalledWith('emailPurchaseOrder', {
        purchase_order_id: 'po-3',
      }),
    );
    mocks.orders = [{ ...ORDERS[0], id: 'po-3', order_number: 'PO-3', status: 'sent' }];
    rerender();
    expect(screen.queryByRole('button', { name: 'Email supplier' })).toBeNull();
    expect(document.activeElement?.textContent).toBe('PO-3');
    expect(document.activeElement?.closest('[data-board-column="sent"]')).toBeTruthy();
  });
});
