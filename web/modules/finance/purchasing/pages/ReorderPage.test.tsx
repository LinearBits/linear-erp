/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Suggestion, TransferGroup } from '../lib/reorder';
import ReorderPage from './ReorderPage';

const mocks = vi.hoisted(() => ({
  callErpFunction: vi.fn(),
  currency: 'USD' as string | undefined,
  reload: vi.fn(),
  error: null as string | null,
  loading: false,
  lastError: null as string | null,
  withCovered: false,
  suggestions: null as readonly Suggestion[] | null,
  transfers: [] as readonly TransferGroup[],
}));

const MUG: Suggestion = {
  key: '|p1|',
  productId: 'p1',
  variantId: '',
  warehouseId: '',
  name: 'Mug',
  variantName: '',
  sku: 'MUG-1',
  onHand: 2,
  threshold: 10,
  onOrder: 0,
  quantity: 18,
  unitCost: 3,
  listed: false,
  pack: null,
  supplierId: 's1',
};

/** Low, but open orders already bring enough of it. */
const CUP: Suggestion = {
  ...MUG,
  key: '|p2|',
  productId: 'p2',
  name: 'Cup',
  sku: 'CUP-1',
  onOrder: 30,
  quantity: 0,
};

vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: mocks.callErpFunction,
  listEntities: vi.fn(() => Promise.resolve({ items: [], total: 0 })),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: {
      count: 1,
      transfers: mocks.transfers,
      suggestions: mocks.suggestions ?? (mocks.withCovered ? [MUG, CUP] : [MUG]),
      vendors: new Map([
        ['s1', { id: 's1', name: 'Acme Supplies', status: 'active' }],
        ['s2', { id: 's2', name: 'Bean Co', status: 'suspended' }],
      ]),
      warehouses: new Map([
        ['main', 'Main'],
        ['north', 'North'],
      ]),
    },
    error: mocks.error,
    loading: mocks.loading,
    lastError: mocks.lastError,
    reload: mocks.reload,
    updatedAt: Date.now() - 60_000,
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCompany: () => ({ currency: mocks.currency }),
  useErpCurrency: () => mocks.currency,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));

function renderPage() {
  render(
    <MemoryRouter>
      <ReorderPage />
    </MemoryRouter>,
  );
}

function leaving(): boolean {
  const event = new Event('beforeunload', { cancelable: true });
  window.dispatchEvent(event);
  return event.defaultPrevented;
}

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.error = null;
  mocks.lastError = null;
  mocks.loading = false;
  mocks.currency = 'USD';
  mocks.withCovered = false;
  mocks.suggestions = null;
  mocks.transfers = [];
});

const drafts = (...orders: readonly Record<string, unknown>[]) =>
  mocks.callErpFunction.mockResolvedValueOnce({
    orders: orders.map((order) => ({ supplier_id: 's1', lines: 1, ...order })),
  });
const sent = (call = 0) => mocks.callErpFunction.mock.calls[call]?.[1] as Record<string, unknown>;

describe('ReorderPage', () => {
  it('searches supplier groups and allows selecting their uncovered items together', () => {
    mocks.suggestions = [
      MUG,
      CUP,
      { ...MUG, key: '|p3|', productId: 'p3', name: 'Saucer', sku: 'PS-12' },
      {
        ...MUG,
        key: 'north|p4|',
        productId: 'p4',
        name: 'Fork',
        warehouseId: 'north',
        sku: 'FK-1',
      },
    ];
    renderPage();
    const search = screen.getByRole('searchbox', { name: 'Find reorder groups' });
    fireEvent.change(search, { target: { value: 'ps-12' } });
    expect(screen.queryByRole('checkbox', { name: 'Order Fork' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear selection' }));
    expect(screen.getByRole('checkbox', { name: 'Order Mug' })).toHaveProperty('checked', false);
    fireEvent.click(screen.getByRole('button', { name: 'Select all' }));
    expect(screen.getByRole('checkbox', { name: 'Order Saucer' })).toHaveProperty('checked', true);
    expect(screen.getByRole('checkbox', { name: 'Order Cup' })).toHaveProperty('checked', false);
    fireEvent.change(search, { target: { value: 'north' } });
    expect(screen.getByRole('checkbox', { name: 'Order Fork' })).toHaveProperty('checked', true);
    expect(screen.queryByRole('checkbox', { name: 'Order Mug' })).toBeNull();
  });

  it('projects stock in units, including inbound stock and the selected packs', () => {
    mocks.suggestions = [
      { ...MUG, pack: { unit: 'Case', size: 12 }, onOrder: 3, quantity: 2, leadTimeDays: 4 },
    ];
    renderPage();
    expect(screen.getByText('4 days lead time')).toBeTruthy();
    expect(screen.getByText('29')).toBeTruthy();
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Mug' }), {
      target: { value: '1' },
    });
    expect(screen.getByText('17')).toBeTruthy();
    fireEvent.click(screen.getByRole('checkbox', { name: 'Order Mug' }));
    expect(screen.getByText('Still low')).toBeTruthy();
  });

  it('does not say the cost is zero when the supplier price is unknown', () => {
    mocks.suggestions = [{ ...MUG, unitCost: null }];
    renderPage();
    expect(screen.getByText('Some prices are unknown')).toBeTruthy();
    expect(screen.getByText(/Cost incomplete/)).toBeTruthy();
  });

  it.each(['loading', 'lastError'] as const)(
    'blocks drafting when the stock plan has %s',
    (condition) => {
      if (condition === 'loading') mocks.loading = true;
      else mocks.lastError = 'Refresh failed';
      renderPage();
      const draft = screen.getByRole('button', { name: 'Draft purchase order' });
      expect(draft).toHaveProperty('disabled', true);
      fireEvent.click(draft);
      expect(mocks.callErpFunction).not.toHaveBeenCalled();
    },
  );

  it('keeps the original request on retry and lists every split order', async () => {
    mocks.callErpFunction.mockRejectedValueOnce(new Error('Offline'));
    renderPage();
    const draft = screen.getByRole('button', { name: 'Draft purchase order' });
    fireEvent.click(draft);
    await screen.findByText('Offline');
    expect(screen.getByRole('spinbutton', { name: 'Quantity of Mug' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(screen.getByRole('button', { name: 'Refresh' })).toHaveProperty('disabled', true);
    drafts({ id: 'po-1', order_number: 'PO-1' }, { id: 'po-2', order_number: 'PO-2' });
    fireEvent.click(draft);
    await screen.findByText('Draft PO-2 created.');
    expect(sent(1)).toEqual(sent(0));
    expect(screen.getAllByRole('link', { name: 'Review and submit' })).toHaveLength(2);
  });

  it('lists what to order from each supplier and when it was worked out', () => {
    renderPage();
    expect(screen.getByRole('table', { name: 'Items to order from Acme Supplies' })).toBeTruthy();
    expect(screen.getByRole('spinbutton', { name: 'Quantity of Mug' })).toHaveProperty(
      'value',
      '18',
    );
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('marks what the company’s own reorder rule calls urgent', () => {
    mocks.suggestions = [
      { ...MUG, priority: 'urgent' },
      { ...CUP, onOrder: 0, priority: 'normal' },
    ];
    renderPage();
    expect(screen.getByRole('row', { name: /Mug.*Urgent/ })).toBeTruthy();
    expect(screen.queryByText('Normal')).toBeNull();
  });

  it('does not offer to tick an item open orders already cover, and says why', () => {
    mocks.withCovered = true;
    renderPage();
    const tick = screen.getByRole<HTMLInputElement>('checkbox', { name: 'Order Cup' });
    expect(tick.disabled).toBe(true);
    expect(tick.checked).toBe(false);
    expect(tick.title).toBe('Open orders already cover this item');
    expect(screen.getByText('covers the shortfall')).toBeTruthy();
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'Order Mug' }).disabled).toBe(
      false,
    );
  });

  it('waits for the company currency before ordering at catalog cost', () => {
    mocks.currency = undefined;
    renderPage();
    expect(screen.getByRole('button', { name: 'Draft purchase order' })).toHaveProperty(
      'disabled',
      true,
    );
  });

  it('requires a valid edited cost and accepts a deliberately free item', async () => {
    drafts({ id: 'po-free', order_number: 'PO-FREE' });
    renderPage();
    const price = screen.getByRole('spinbutton', { name: 'Cost of Mug' });
    const save = screen.getByRole('button', { name: 'Draft purchase order' });
    for (const value of ['-5', '']) {
      fireEvent.change(price, { target: { value } });
      expect(save).toHaveProperty('disabled', true);
      expect(screen.getByRole('alert').textContent).toContain('Enter a cost');
    }
    fireEvent.change(price, { target: { value: '0' } });
    fireEvent.click(save);
    await waitFor(() => expect(mocks.callErpFunction).toHaveBeenCalledTimes(1));
    expect(sent()).toMatchObject({ lines: [{ unit_price: 0 }] });
  });

  it('asks before the tab closes once a line is edited, not before', () => {
    renderPage();
    expect(leaving()).toBe(false);
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Mug' }), {
      target: { value: '24' },
    });
    expect(leaving()).toBe(true);
  });

  it('moves focus to the drafted order once its Draft button is gone', async () => {
    drafts({ id: 'po-9', order_number: 'PO-9' });
    renderPage();
    const draft = screen.getByRole('button', { name: 'Draft purchase order' });
    draft.focus();
    fireEvent.click(draft);
    await waitFor(() =>
      expect(screen.queryByRole('button', { name: 'Draft purchase order' })).toBeNull(),
    );
    expect(document.activeElement?.tagName).toBe('P');
    expect(document.activeElement?.textContent).toContain('Draft PO-9 created.');
    expect(screen.getByRole('link', { name: 'Review and submit' })).toBeTruthy();
    expect(leaving()).toBe(false);
  });

  it('shows a failed draft in its supplier group and keeps the lines', async () => {
    mocks.callErpFunction.mockRejectedValueOnce(new Error('Supplier is on hold'));
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Draft purchase order' }));
    await waitFor(() => expect(screen.getByRole('alert').textContent).toBe('Supplier is on hold'));
    const group = screen
      .getByRole('table', { name: 'Items to order from Acme Supplies' })
      .closest('section');
    expect(group?.contains(screen.getByRole('alert'))).toBe(true);
    expect(screen.getByRole('button', { name: 'Draft purchase order' })).toHaveProperty(
      'disabled',
      false,
    );
  });
  it('drops the edits already drafted into an order on refresh', async () => {
    drafts({ id: 'po-9', order_number: 'PO-9' });
    renderPage();
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Mug' }), {
      target: { value: '24' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Draft purchase order' }));
    await waitFor(() => expect(screen.getByText('Draft PO-9 created.')).toBeTruthy());
    expect(mocks.callErpFunction).toHaveBeenCalledTimes(1);
    expect(mocks.callErpFunction.mock.calls[0]?.[0]).toBe('draftReorderOrders');
    expect(sent()).toMatchObject({ lines: [{ supplier_id: 's1', quantity: 24 }] });
    await waitFor(() => expect(leaving()).toBe(false));
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(screen.getByRole('button', { name: 'Draft purchase order' })).toBeTruthy();
    expect(screen.getByRole('spinbutton', { name: 'Quantity of Mug' })).toHaveProperty(
      'value',
      '18',
    );
    await waitFor(() => expect(leaving()).toBe(false));
  });

  it('keeps the suggestions under a quiet notice when a refresh fails', () => {
    mocks.error = 'Server unavailable';
    renderPage();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.getByRole('status').textContent).toContain(
      'Could not load the latest stock levels. Server unavailable',
    );
    expect(screen.getByRole('table', { name: 'Items to order from Acme Supplies' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalledOnce();
  });

  it('drafts every order in one go and tries again under the same id', async () => {
    const north: Suggestion = {
      ...CUP,
      key: 'north|p2|',
      warehouseId: 'north',
      onOrder: 0,
      quantity: 2,
      unitCost: 25,
      pack: { unit: 'Case', size: 12 },
    };
    const blocked: Suggestion = { ...MUG, key: '|p3|', productId: 'p3', supplierId: 's2' };
    mocks.suggestions = [MUG, north, blocked];
    mocks.callErpFunction.mockRejectedValueOnce(new Error('The connection dropped'));
    renderPage();
    expect(screen.getByText('Case of 12')).toBeTruthy();
    expect(screen.getByText(/This supplier is suspended/)).toBeTruthy();
    const all = screen.getByRole('button', { name: 'Draft all 2 orders' });
    fireEvent.click(all);
    await waitFor(() =>
      expect(screen.getByRole('alert').textContent).toBe('The connection dropped'),
    );
    drafts(
      { id: 'po-1', order_number: 'PO-1' },
      { id: 'po-2', order_number: 'PO-2', warehouse_id: 'north' },
    );
    fireEvent.click(all);
    await waitFor(() => expect(screen.getByText('Draft PO-2 created.')).toBeTruthy());
    expect(screen.getByText('Draft PO-1 created.')).toBeTruthy();
    expect(sent(1)['request_id']).toBe(sent(0)['request_id']);
    expect(sent(1)).toMatchObject({
      lines: [
        { product_id: 'p1', quantity: 18 },
        { warehouse_id: 'north', unit_of_measure: 'Case', pack_quantity: 2, pack_price: 25 },
      ],
    });
    expect(screen.getByRole('table', { name: 'Items to order from Acme Supplies, for North' }));
  });

  it('says which supplier no order was drafted to', async () => {
    mocks.callErpFunction.mockResolvedValueOnce({
      orders: [],
      skipped: [{ supplier_id: 's1', items: 1, reason: 'the supplier is archived' }],
    });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Draft purchase order' }));
    await waitFor(() =>
      expect(screen.getByRole('alert').textContent).toBe('Not drafted: the supplier is archived.'),
    );
  });

  it('names the supplier left out when every order is drafted at once', async () => {
    mocks.suggestions = [
      MUG,
      { ...MUG, key: 'north|p2|', productId: 'p2', name: 'Cup', warehouseId: 'north' },
    ];
    mocks.callErpFunction.mockResolvedValueOnce({
      orders: [{ id: 'po-1', order_number: 'PO-1', supplier_id: 's1', lines: 1 }],
      skipped: [{ supplier_id: 's1', items: 1, reason: 'Cup is not purchasable' }],
    });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Draft all 2 orders' }));
    await waitFor(() =>
      expect(screen.getByRole('alert').textContent).toBe(
        'Not drafted: Acme Supplies (Cup is not purchasable).',
      ),
    );
    expect(screen.getByText('Draft PO-1 created.')).toBeTruthy();
  });

  it('offers to move stock before buying it', () => {
    mocks.suggestions = [];
    mocks.transfers = [
      {
        key: 'main|north',
        from: 'main',
        to: 'north',
        items: [
          {
            from_warehouse_id: 'main',
            to_warehouse_id: 'north',
            product_id: 'p1',
            name: 'Mug',
            on_hand: 0,
            threshold: 5,
            spare: 9,
            quantity: 6,
          },
        ],
      },
    ];
    renderPage();
    expect(screen.getByRole('table', { name: 'Items to move from Main to North' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Start this transfer' }).getAttribute('href')).toMatch(
      /new-transfer\?from=main&to=north&item=p1%7C%7C6$/,
    );
    expect(screen.queryByText('Nothing needs reordering')).toBeNull();
  });

  it('renders a dash for negative or non-finite line totals and shows unassigned supplier picker', () => {
    mocks.suggestions = [{ ...MUG, key: '|p-un|', productId: 'p-un', supplierId: '', unitCost: 5 }];
    renderPage();
    const table = screen.getByRole('table');
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Mug' }), {
      target: { value: '-3' },
    });
    expect(within(table).queryByText(/-\$15/)).toBeNull();
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity of Mug' }), {
      target: { value: '1e309' },
    });
    expect(within(table).queryByText('$0.00')).toBeNull();
    expect(screen.getByRole('combobox', { name: 'Supplier' })).toBeTruthy();
  });
});
