/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import PurchaseOrderPage from './PurchaseOrderPage';

type Row = Record<string, unknown>;

const api = vi.hoisted(() => ({
  getEntity: vi.fn(),
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
  createEntity: vi.fn(),
  updateEntity: vi.fn(),
  deleteEntity: vi.fn(),
  callErpFunction: vi.fn(async (_name: string): Promise<unknown> => ({ prices: [] })),
}));
const access = vi.hoisted(() => ({
  edit: true,
  budgets: true,
  modules: ['purchasing', 'receiving'],
}));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: { enabledModules: new Set(access.modules) } }),
  useErpCan: () => (permission: string | undefined) =>
    permission === 'budget:view'
      ? access.budgets
      : permission !== 'purchaseorder:edit' || access.edit,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    title: string;
    actions?: ReactNode;
    children: ReactNode;
  }) => (
    <main>
      <h1>{title}</h1>
      {actions}
      {children}
    </main>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    label: string;
    value: string;
    onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

const NAMES: Record<string, string> = {
  s1: 'Acme Supplies',
  p1: 'Copy paper',
  p2: 'Toner',
  v1: 'A4',
};

const paper = (id: string): Row => ({
  id,
  product_id: 'p1',
  product_variant_id: 'v1',
  description: 'Copy paper',
  quantity: 10,
  received_quantity: 2,
  unit_price: 10,
  discount_amount: 0,
  line_total: 100,
});
const toner = (id: string): Row => ({
  id,
  product_id: 'p2',
  description: 'Toner',
  quantity: 1,
  received_quantity: 0,
  unit_price: 40,
  discount_amount: 0,
  line_total: 40,
});

/** Serves one order and its lines; writes change the lines the next read returns. */
function serve(order: Row, lines: Row[], variants: Row[] = []) {
  api.getEntity.mockImplementation(async (entity: string, id: string) => {
    if (entity === 'PurchaseOrder' && id === order['id']) return order;
    throw new Error(`${entity} ${id} not served`);
  });
  api.listEntities.mockImplementation(
    async (entity: string, params: { page?: number; size?: number }) => {
      const rows =
        entity === 'PurchaseOrderItem' ? lines : entity === 'ProductVariant' ? variants : [];
      const page = params.page ?? 1;
      const size = params.size ?? 200;
      const items = rows.slice((page - 1) * size, page * size);
      return { items, total: rows.length, page, size, hasMore: page * size < rows.length };
    },
  );
  api.fetchEntitiesById.mockImplementation(async (_entity: string, ids: string[]) =>
    ids.map((id) => ({ id, name: NAMES[id] ?? id })),
  );
  api.updateEntity.mockImplementation(async (_entity: string, id: string, patch: Row) => {
    const at = lines.findIndex((line) => line['id'] === id);
    lines[at] = { ...lines[at], ...patch };
    return lines[at];
  });
  api.deleteEntity.mockImplementation(async (_entity: string, id: string) => {
    lines.splice(
      lines.findIndex((line) => line['id'] === id),
      1,
    );
  });
  api.createEntity.mockImplementation(async (_entity: string, values: Row) => {
    lines.push(values);
    return values;
  });
}

const order = (id: string, status: string, extra: Row = {}): Row => ({
  id,
  order_number: `PO-${id}`,
  supplier_id: 's1',
  status,
  currency: 'USD',
  issued_at: '2026-12-01',
  expected_at: '2026-12-15',
  payment_terms: 'net_30',
  subtotal: 140,
  discount_total: 0,
  tax_total: 14,
  total: 154,
  ...extra,
});

function renderPage(id: string) {
  render(
    <MemoryRouter initialEntries={[`/erp/purchasing/order?id=${id}`]}>
      <PurchaseOrderPage />
    </MemoryRouter>,
  );
}

beforeEach(() => {
  access.edit = true;
  access.budgets = true;
  access.modules = ['purchasing', 'receiving'];
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  resetErpResourcesForTests();
});

describe('PurchaseOrderPage', () => {
  it('searches order lines, limits the list to outstanding quantities and retains the order total', async () => {
    serve(order('review', 'submitted'), [paper('l1'), { ...toner('l2'), received_quantity: 1 }]);
    renderPage('review');
    const row = await screen.findByRole('row', { name: /Copy paper/ });
    expect(within(row).getByText('8')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Still to receive' }));
    expect(screen.queryByRole('row', { name: /Toner/ })).toBeNull();
    fireEvent.change(screen.getByLabelText('Find order lines'), { target: { value: 'toner' } });
    expect(screen.getByText('No order lines match these filters.')).toBeTruthy();
    expect(screen.getByText('$154.00')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Still to receive' }));
    expect(screen.getByRole('row', { name: /Toner/ })).toBeTruthy();
  });

  it('shows a submitted order with its lines and says why they are fixed', async () => {
    serve(order('view', 'submitted', { notes: 'Deliver to the back door' }), [paper('l1')]);
    renderPage('view');
    expect(await screen.findByRole('heading', { name: 'PO-view' })).toBeTruthy();
    expect((await screen.findByRole('link', { name: 'Acme Supplies' })).getAttribute('href')).toBe(
      '/erp/purchasing/suppliers/s1',
    );
    expect(screen.getByText('Waiting for approval')).toBeTruthy();
    expect(screen.getByText('Net 30')).toBeTruthy();
    expect(screen.getByText('Deliver to the back door')).toBeTruthy();
    expect(within(screen.getByLabelText('Totals')).getByText('$154.00')).toBeTruthy();
    const row = await screen.findByRole('row', { name: /Copy paper/ });
    await waitFor(() => expect(within(row).getByText('A4')).toBeTruthy());
    expect(within(row).getByText('$100.00')).toBeTruthy();
    expect(
      screen.getByText(
        'Lines are fixed once an order is submitted; have it rejected to rework it.',
      ),
    ).toBeTruthy();
    expect(screen.queryByRole('spinbutton')).toBeNull();
    expect(screen.queryByRole('form', { name: 'Add a line' })).toBeNull();
    expect(api.listEntities).toHaveBeenCalledWith(
      'PurchaseOrderItem',
      expect.objectContaining({ filter: { purchase_order_id: 'view' } }),
    );
  });

  it.each([true, false])(
    'says what the order did to its budget (may see them: %s)',
    async (may) => {
      access.budgets = may;
      const said = 'Budget "Stock": committed 80.00 + this document 154.00 = 234.00';
      serve(order(`over-${may}`, 'submitted', { raw_payload: { budget_warnings: [said] } }), []);
      renderPage(`over-${may}`);
      expect((await screen.findByText(said)).getAttribute('href')).toBe(
        may ? '/erp/budgeting' : null,
      );
    },
  );

  it.each(['approved', 'sent', 'partially_received'])(
    'leads from a %s order to receiving its goods',
    async (status) => {
      serve(order(status, status), [paper('l1')]);
      renderPage(status);
      const link = await screen.findByRole('link', { name: 'Receive goods' });
      expect(link.getAttribute('href')).toBe(`/erp/inventory/receive?order=${status}`);
    },
  );

  it.each(['draft', 'submitted', 'received'])(
    'offers no receiving on a %s order',
    async (status) => {
      serve(order(status, status), [paper('l1')]);
      renderPage(status);
      await screen.findByRole('heading', { name: `PO-${status}` });
      expect(screen.queryByRole('link', { name: 'Receive goods' })).toBeNull();
    },
  );

  it('offers no receiving where the receiving app is off', async () => {
    access.modules = ['purchasing'];
    serve(order('off', 'approved'), [paper('l1')]);
    renderPage('off');
    await screen.findByRole('heading', { name: 'PO-off' });
    expect(screen.queryByRole('link', { name: 'Receive goods' })).toBeNull();
  });

  it('reads every page of a long order', async () => {
    const lines = Array.from({ length: 201 }, (_, i) => toner(`long-${i}`));
    serve(order('long', 'approved'), lines);
    renderPage('long');
    await waitFor(() => expect(screen.getAllByRole('row')).toHaveLength(202));
    expect(api.listEntities).toHaveBeenCalledWith(
      'PurchaseOrderItem',
      expect.objectContaining({ page: 2 }),
    );
    expect(screen.getByText('Lines are fixed once an order is approved.')).toBeTruthy();
  });

  it('saves a changed line, then re-reads the order and its lines', async () => {
    serve(order('edit', 'draft'), [paper('e1'), toner('e2')]);
    renderPage('edit');
    const quantity = await screen.findByRole('spinbutton', { name: 'Quantity of Toner' });
    fireEvent.change(quantity, { target: { value: '3' } });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() =>
      expect(api.updateEntity).toHaveBeenCalledWith('PurchaseOrderItem', 'e2', {
        quantity: 3,
        unit_price: 40,
        discount_amount: 0,
      }),
    );
    await waitFor(() => expect(api.getEntity).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Save' })).toBeNull());
    expect(screen.getByRole('spinbutton', { name: 'Quantity of Toner' })).toHaveProperty(
      'value',
      '3',
    );
  });

  it("shows the server's reason when a change is refused", async () => {
    serve(order('refused', 'draft'), [toner('r1')]);
    api.updateEntity.mockRejectedValue(
      new Error('purchase order line discount must be between zero and the line amount'),
    );
    renderPage('refused');
    fireEvent.change(await screen.findByRole('spinbutton', { name: 'Discount on Toner' }), {
      target: { value: '50' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    expect((await screen.findByRole('alert')).textContent).toContain(
      'purchase order line discount must be between zero and the line amount',
    );
  });

  it('removes a line, but never the only one left', async () => {
    serve(order('remove', 'draft'), [paper('x1'), toner('x2')]);
    renderPage('remove');
    fireEvent.click(await screen.findByRole('button', { name: 'Remove Toner' }));
    expect(api.deleteEntity).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByRole('button', { name: 'Remove line' }));
    await waitFor(() => expect(api.deleteEntity).toHaveBeenCalledWith('PurchaseOrderItem', 'x2'));
    await waitFor(() => expect(screen.getAllByRole('row')).toHaveLength(2));
    expect(screen.queryByRole('button', { name: /^Remove/ })).toBeNull();
  });

  it('adds a line with its variant to a rejected order', async () => {
    serve(
      order('add', 'rejected', { rejection_reason: 'Too expensive' }),
      [toner('a1')],
      [{ id: 'v1', product_id: 'p1', name: 'A4' }],
    );
    renderPage('add');
    expect(await screen.findByText('Too expensive')).toBeTruthy();
    const form = await screen.findByRole('form', { name: 'Add a line' });
    fireEvent.change(within(form).getByRole('textbox', { name: 'Product' }), {
      target: { value: 'p1' },
    });
    fireEvent.change(await within(form).findByRole('combobox', { name: /variant/i }), {
      target: { value: 'v1' },
    });
    fireEvent.change(within(form).getByRole('spinbutton', { name: /quantity/i }), {
      target: { value: '3' },
    });
    fireEvent.change(within(form).getByRole('spinbutton', { name: /unit price/i }), {
      target: { value: '4' },
    });
    const add = within(form).getByRole('button', { name: 'Add line' });
    await waitFor(() => expect(add).toHaveProperty('disabled', false));
    fireEvent.submit(form);
    await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
    expect(api.createEntity.mock.calls[0]?.[0]).toBe('PurchaseOrderItem');
    expect(api.createEntity.mock.calls[0]?.[1]).toMatchObject({
      id: expect.any(String),
      purchase_order_id: 'add',
      product_id: 'p1',
      product_variant_id: 'v1',
      quantity: 3,
      unit_price: 4,
    });
    await waitFor(() => expect(screen.getAllByRole('row')).toHaveLength(3));
  });

  it('adds a line at the supplier’s price', async () => {
    serve(order('listed', 'draft'), [toner('l1')]);
    api.callErpFunction.mockImplementation(async (name: string) =>
      name === 'getItemUnits'
        ? { items: [] }
        : { prices: [{ unit_price: 7.25, currency: 'USD', min_quantity: 0 }] },
    );
    renderPage('listed');
    const form = await screen.findByRole('form', { name: 'Add a line' });
    fireEvent.change(within(form).getByRole('textbox', { name: 'Product' }), {
      target: { value: 'p1' },
    });
    await waitFor(() =>
      expect(within(form).getByRole('spinbutton', { name: /unit price/i })).toHaveProperty(
        'value',
        '7.25',
      ),
    );
    const add = within(form).getByRole('button', { name: 'Add line' });
    await waitFor(() => expect(add).toHaveProperty('disabled', false));
    fireEvent.submit(form);
    await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
    expect(api.createEntity.mock.calls[0]?.[1]).toMatchObject({
      product_id: 'p1',
      unit_price: 7.25,
    });
  });

  it('changes the warehouse of an order that is still being written', async () => {
    serve(order('place', 'draft', { warehouse_id: 'north' }), [paper('l1')]);
    renderPage('place');
    const warehouse = await screen.findByRole('textbox', { name: 'For warehouse' });
    expect(warehouse).toHaveProperty('value', 'north');
    fireEvent.change(warehouse, { target: { value: 'south' } });
    await waitFor(() =>
      expect(api.updateEntity).toHaveBeenCalledWith('PurchaseOrder', 'place', {
        warehouse_id: 'south',
      }),
    );
  });

  it('keeps a draft read-only for a role that may not edit orders', async () => {
    access.edit = false;
    serve(order('readonly', 'draft'), [paper('o1'), toner('o2')]);
    renderPage('readonly');
    expect(
      await screen.findByText('Your role can view this order but not change its lines.'),
    ).toBeTruthy();
    await screen.findByRole('row', { name: /Toner/ });
    expect(screen.queryByRole('spinbutton')).toBeNull();
    expect(screen.queryByRole('button', { name: /^Remove/ })).toBeNull();
    expect(screen.queryByRole('form', { name: 'Add a line' })).toBeNull();
  });

  it('resets manual price on variant change, blocks Infinity, and surfaces supplier price errors', async () => {
    serve(
      order('add-guards', 'draft'),
      [toner('l1')],
      [
        { id: 'v1', product_id: 'p1', name: 'Red', is_active: true },
        { id: 'v2', product_id: 'p1', name: 'Blue', is_active: true },
      ],
    );
    api.callErpFunction.mockImplementation(async (name: string) => {
      if (name === 'getItemUnits') return { items: [] };
      throw new Error('price service down');
    });
    renderPage('add-guards');
    const form = await screen.findByRole('form', { name: 'Add a line' });
    fireEvent.change(within(form).getByRole('textbox', { name: 'Product' }), {
      target: { value: 'p1' },
    });
    expect(await within(form).findByText('Could not load supplier prices.')).toBeTruthy();

    const variant = await within(form).findByRole('combobox', { name: /variant/i });
    fireEvent.change(variant, { target: { value: 'v1' } });
    const priceInput = within(form).getByRole('spinbutton', { name: /unit price/i });
    fireEvent.change(priceInput, { target: { value: '1e309' } });
    expect(within(form).getByRole('button', { name: 'Add line' })).toHaveProperty('disabled', true);

    fireEvent.change(priceInput, { target: { value: '25' } });
    fireEvent.change(variant, { target: { value: 'v2' } });
    expect(within(form).getByRole('spinbutton', { name: /unit price/i })).toHaveProperty(
      'value',
      '',
    );
  });

  it('closes the remove confirmation dialog when line deletion fails', async () => {
    serve(order('del-fail', 'draft'), [paper('l1'), toner('l2')]);
    api.deleteEntity.mockRejectedValueOnce(new Error('cannot delete line'));
    renderPage('del-fail');
    fireEvent.click(await screen.findByRole('button', { name: 'Remove Toner' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Remove line' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Remove line' })).toBeNull());
    expect((await screen.findByRole('alert')).textContent).toContain('cannot delete line');
  });

  it('clears unsaved line dirty state when the order reloads as non-editable', async () => {
    const draftOrder = order('becomes-locked', 'draft');
    let currentOrder = draftOrder;
    serve(draftOrder, [paper('l1'), toner('l2')]);
    api.getEntity.mockImplementation(async (entity: string, id: string) => {
      if (entity === 'PurchaseOrder' && id === 'becomes-locked') return currentOrder;
      throw new Error(`${entity} ${id}`);
    });
    api.updateEntity.mockRejectedValueOnce(new Error('already submitted'));
    renderPage('becomes-locked');
    const qty = await screen.findByRole('spinbutton', { name: 'Quantity of Copy paper' });
    fireEvent.change(qty, { target: { value: '12' } });
    const dirtyEv = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(dirtyEv);
    expect(dirtyEv.defaultPrevented).toBe(true);

    currentOrder = order('becomes-locked', 'submitted');
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Save' })).toBeNull());
    const cleanEv = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(cleanEv);
    expect(cleanEv.defaultPrevented).toBe(false);
  });
});
