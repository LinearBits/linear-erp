/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests, templateLibrary } from '@/lib/templates';
import NewPurchaseOrderPage from './NewPurchaseOrderPage';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  createEntity: vi.fn(),
  callErpFunction: vi.fn(async (): Promise<unknown> => ({ prices: [] })),
}));
const session = vi.hoisted(() => ({ can: (_permission: string) => false }));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpBootstrap: () => ({ data: undefined }),
  useErpCan: () => session.can,
  useErpCompany: () => null,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map() }));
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

afterEach(() => {
  cleanup();
  localStorage.clear();
  resetTemplateLibrariesForTests();
  session.can = () => false;
  vi.clearAllMocks();
});

it.each([false, true])(
  'waits for a delayed variant lookup before saving a product (variants = %s)',
  async (hasVariant) => {
    const product = hasVariant ? 'shirt' : 'paper';
    type VariantPage = { items: { id: string; name: string; product_id: string }[]; total: number };
    let resolve!: (page: VariantPage) => void;
    const pending = new Promise<VariantPage>((done) => {
      resolve = done;
    });
    api.getEntity.mockResolvedValue({ id: 'supplier', currency: 'USD' });
    api.listEntities.mockReturnValue(pending);
    api.createEntity.mockResolvedValue({ id: 'order', order_number: 'PO-1' });
    render(
      <MemoryRouter>
        <NewPurchaseOrderPage />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
      target: { value: 'supplier' },
    });
    fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
      target: { value: product },
    });
    fireEvent.change(screen.getByRole('spinbutton', { name: /unit price/i }), {
      target: { value: '3' },
    });
    const save = screen.getByRole('button', { name: 'Save draft purchase order' });
    await waitFor(() => expect(api.listEntities).toHaveBeenCalled());
    expect(save).toHaveProperty('disabled', true);
    fireEvent.submit(save.closest('form')!);
    expect(api.createEntity).not.toHaveBeenCalled();
    await act(async () =>
      resolve(
        hasVariant
          ? {
              items: [
                { id: 'small', name: 'Small', product_id: product },
                { id: 'large', name: 'Large', product_id: product },
              ],
              total: 2,
            }
          : { items: [], total: 0 },
      ),
    );
    if (hasVariant) {
      expect(save).toHaveProperty('disabled', true);
      fireEvent.change(screen.getByRole('combobox', { name: /variant/i }), {
        target: { value: 'small' },
      });
    }
    await waitFor(() => expect(save).toHaveProperty('disabled', false));
    fireEvent.submit(save.closest('form')!);
    await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
    expect(api.createEntity.mock.calls[0]?.[1]).toMatchObject({
      items: [
        {
          product_id: product,
          quantity: 1,
          unit_price: 3,
          ...(hasVariant ? { product_variant_id: 'small' } : {}),
        },
      ],
    });
  },
);

it('sends the delivery date, the supplier’s terms unless changed, and notes', async () => {
  api.getEntity.mockResolvedValue({
    id: 'net30-supplier',
    currency: 'USD',
    payment_terms: 'net_30',
  });
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  api.createEntity.mockResolvedValue({ id: 'order', order_number: 'PO-2' });
  render(
    <MemoryRouter>
      <NewPurchaseOrderPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'net30-supplier' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'paper' },
  });
  fireEvent.change(screen.getByRole('spinbutton', { name: /unit price/i }), {
    target: { value: '3' },
  });
  const terms = screen.getByRole('combobox', { name: 'Payment terms' });
  await waitFor(() => expect(terms).toHaveProperty('value', 'net_30'));
  fireEvent.change(screen.getByLabelText('Expected delivery'), { target: { value: '2026-12-20' } });
  fireEvent.change(screen.getByRole('textbox', { name: 'Notes for the supplier' }), {
    target: { value: 'Deliver to the back door' },
  });
  const save = screen.getByRole('button', { name: 'Save draft purchase order' });
  await waitFor(() => expect(save).toHaveProperty('disabled', false));
  fireEvent.submit(save.closest('form')!);
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
  expect(api.createEntity.mock.calls[0]?.[1]).toMatchObject({
    expected_at: '2026-12-20',
    payment_terms: 'net_30',
    notes: 'Deliver to the back door',
  });
});

it('tracks line subtotals, restores a removed product and clears all prices on supplier change', async () => {
  api.getEntity.mockResolvedValue({ id: 'acme', currency: 'USD' });
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  render(
    <MemoryRouter>
      <NewPurchaseOrderPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'acme' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), { target: { value: 'box' } });
  fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity' }), {
    target: { value: '4' },
  });
  fireEvent.change(screen.getByRole('spinbutton', { name: /Unit price/ }), {
    target: { value: '2.75' },
  });
  const subtotal = () => screen.getByText('Items subtotal').nextElementSibling?.textContent;
  await waitFor(() => expect(subtotal()).toContain('11'));
  fireEvent.click(screen.getByRole('button', { name: 'Add line' }));
  const product = screen.getAllByRole('textbox', { name: 'Product' })[1]!;
  expect(document.activeElement).toBe(product);
  expect(subtotal()).toBe('—');
  fireEvent.change(product, { target: { value: 'folder' } });
  fireEvent.change(screen.getAllByRole('spinbutton', { name: /Unit price/ })[1]!, {
    target: { value: '12' },
  });
  await waitFor(() => expect(subtotal()).toContain('23'));
  fireEvent.click(screen.getAllByRole('button', { name: 'Remove line' })[0]!);
  await waitFor(() => expect(subtotal()).toContain('12'));
  fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
  expect(screen.getByDisplayValue('box')).toBe(document.activeElement);
  await waitFor(() => expect(subtotal()).toContain('23'));
  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'different' },
  });
  expect(subtotal()).toBe('—');
  expect(
    screen
      .getAllByRole<HTMLInputElement>('spinbutton', { name: /Unit price/ })
      .every((input) => input.value === ''),
  ).toBe(true);
  expect(api.createEntity).not.toHaveBeenCalled();
});

it('fills in the supplier’s price for the quantity, and offers it again once another is typed', async () => {
  api.getEntity.mockResolvedValue({ id: 'mill', currency: 'EUR' });
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  api.createEntity.mockResolvedValue({ id: 'order', order_number: 'PO-3' });
  api.callErpFunction.mockImplementation((async (
    _name: string,
    args: { currency: string; items: { quantity: number }[] },
  ) => ({
    prices: args.items.map(({ quantity }) =>
      quantity >= 100
        ? { unit_price: 3.5, currency: args.currency, min_quantity: 100 }
        : { unit_price: 4.125, currency: args.currency, min_quantity: 0 },
    ),
  })) as never);
  render(
    <MemoryRouter>
      <NewPurchaseOrderPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'mill' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'flour' },
  });
  const price = () => screen.getByRole<HTMLInputElement>('spinbutton', { name: /Unit price/ });
  await waitFor(() => expect(price().value).toBe('4.125'));
  expect(api.callErpFunction).toHaveBeenLastCalledWith(
    'getSupplierPrices',
    { currency: 'EUR', items: [{ supplier_id: 'mill', product_id: 'flour', quantity: 1 }] },
    expect.anything(),
  );
  fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity' }), {
    target: { value: '100' },
  });
  const save = screen.getByRole('button', { name: 'Save draft purchase order' });
  expect(save).toHaveProperty('disabled', true);
  await waitFor(() => expect(price().value).toBe('3.5'));
  expect(screen.getByText('Supplier’s price for 100 or more')).toBeTruthy();

  fireEvent.change(price(), { target: { value: '9' } });
  expect(screen.getByText(/Supplier’s price is €3\.50 for 100 or more/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Use it' }));
  expect(price().value).toBe('3.5');
  await waitFor(() => expect(save).toHaveProperty('disabled', false));
  fireEvent.submit(save.closest('form')!);
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
  expect(api.createEntity.mock.calls[0]?.[1]).toMatchObject({
    currency: 'EUR',
    items: [{ product_id: 'flour', quantity: 100, unit_price: 3.5 }],
  });
  api.callErpFunction.mockImplementation(async () => ({ prices: [] }));
});

it('blocks a product with only inactive variants and identifies the affected row', async () => {
  api.getEntity.mockResolvedValue({ id: 'branch', currency: 'USD' });
  api.listEntities.mockResolvedValue({
    items: [{ id: 'old', product_id: 'inactive', is_active: false }],
    total: 1,
  });
  render(
    <MemoryRouter>
      <NewPurchaseOrderPage />
    </MemoryRouter>,
  );
  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'branch' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'inactive' },
  });
  fireEvent.change(screen.getByRole('spinbutton', { name: /Unit price/ }), {
    target: { value: '1' },
  });
  const issue = await screen.findByText('No active variants. Choose another product.');
  expect(issue.closest('[role=group]')?.getAttribute('aria-label')).toBe('Line 1');
  expect(screen.getByRole('button', { name: 'Save draft purchase order' })).toHaveProperty(
    'disabled',
    true,
  );
});

it('delivers to a warehouse picked by name, or to the address typed', async () => {
  session.can = (permission) => permission === 'warehouse:view';
  api.getEntity.mockResolvedValue({ id: 'acme', currency: 'USD' });
  api.listEntities.mockImplementation((entity: string) =>
    Promise.resolve(
      entity === 'Warehouse'
        ? {
            items: [
              { id: 'w1', name: 'North warehouse', address: '4 Dock Road', city: 'Giza' },
              { id: 'w2', name: 'No address yet' },
            ],
            total: 2,
          }
        : { items: [], total: 0 },
    ),
  );
  api.createEntity.mockResolvedValue({ id: 'order', order_number: 'PO-3' });
  render(
    <MemoryRouter>
      <NewPurchaseOrderPage />
    </MemoryRouter>,
  );
  fireEvent.click(await screen.findByRole('button', { name: 'North warehouse' }));
  const address = screen.getByRole('textbox', { name: /Delivery address/ });
  expect(address).toHaveProperty('value', 'North warehouse, 4 Dock Road, Giza');
  fireEvent.click(screen.getByRole('button', { name: 'No address yet' }));
  expect(address).toHaveProperty('value', '');
  fireEvent.click(screen.getByRole('button', { name: 'North warehouse' }));
  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'acme' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), { target: { value: 'box' } });
  fireEvent.change(screen.getByRole('spinbutton', { name: /unit price/i }), {
    target: { value: '3' },
  });
  const save = screen.getByRole('button', { name: 'Save draft purchase order' });
  await waitFor(() => expect(save).toHaveProperty('disabled', false));
  fireEvent.submit(save.closest('form')!);
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(1));
  // The server writes the warehouse's address; a typed one is sent as it is.
  expect(api.createEntity.mock.calls[0]?.[1]).toMatchObject({ warehouse_id: 'w1' });
  expect(api.createEntity.mock.calls[0]?.[1]).not.toHaveProperty('shipping_address');
  await waitFor(() => expect(save).toHaveProperty('disabled', false));
  fireEvent.change(address, { target: { value: 'Back gate' } });
  fireEvent.submit(save.closest('form')!);
  await waitFor(() => expect(api.createEntity).toHaveBeenCalledTimes(2));
  expect(api.createEntity.mock.calls[1]?.[1]).toMatchObject({
    warehouse_id: 'w1',
    shipping_address: { address: 'Back gate' },
  });
});

it('starts from a template, and keeps the order as one that follows the supplier’s prices', async () => {
  api.getEntity.mockResolvedValue({ id: 'supplier', currency: 'USD' });
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  api.createEntity.mockResolvedValue({ id: 'order', order_number: 'PO-1' });
  const open = () =>
    render(
      <MemoryRouter>
        <NewPurchaseOrderPage />
      </MemoryRouter>,
    );
  open();
  const notes = () => screen.getByRole<HTMLTextAreaElement>('textbox', { name: /^Notes/ });
  fireEvent.click(screen.getByRole('button', { name: 'Regular restock' }));
  expect(notes().value).toContain('one delivery');
  expect(screen.getByLabelText<HTMLInputElement>('Expected delivery').value).toMatch(/^\d{4}-/);

  fireEvent.change(screen.getByRole('textbox', { name: 'Supplier' }), {
    target: { value: 'supplier' },
  });
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'paper' },
  });
  fireEvent.change(screen.getByRole('spinbutton', { name: 'Quantity' }), {
    target: { value: '6' },
  });
  fireEvent.change(screen.getByRole('spinbutton', { name: /unit price/i }), {
    target: { value: '3' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Save as template (whole purchase order)' }));
  fireEvent.change(screen.getByRole('textbox', { name: /^Name/ }), { target: { value: 'Paper' } });
  fireEvent.click(screen.getByRole('button', { name: 'Save template' }));
  expect(api.createEntity).not.toHaveBeenCalled();
  expect(templateLibrary('erp', 'purchase-order').getState().items).toMatchObject([
    { title: 'Paper', payload: { lines: [{ product: 'paper', quantity: '6' }] } },
  ]);
  const saved = templateLibrary('erp', 'purchase-order').getState().items[0]?.payload;
  expect(saved).not.toHaveProperty('supplier');
  expect(JSON.stringify(saved)).not.toContain('price');

  cleanup();
  open();
  fireEvent.click(screen.getByRole('button', { name: 'Paper' }));
  expect(screen.getAllByRole('textbox', { name: 'Product' })).toHaveLength(1);
  expect(screen.getByRole<HTMLInputElement>('spinbutton', { name: 'Quantity' }).value).toBe('6');
  expect(screen.getByRole<HTMLInputElement>('spinbutton', { name: /unit price/i }).value).toBe('');
});

it('clears the typed prices when a template brings another supplier', () => {
  api.getEntity.mockResolvedValue({ id: 'mill', currency: 'USD' });
  api.listEntities.mockResolvedValue({ items: [], total: 0 });
  templateLibrary('erp', 'purchase-order').save({
    title: 'From the mill',
    payload: { supplier: 'mill', notes: 'Call first' },
  });
  templateLibrary('erp', 'purchase-order').save({ title: 'Notes', payload: { notes: 'Ring' } });
  render(
    <MemoryRouter>
      <NewPurchaseOrderPage />
    </MemoryRouter>,
  );
  const price = () =>
    screen.getByRole<HTMLInputElement>('spinbutton', { name: /unit price/i }).value;
  fireEvent.change(screen.getByRole('textbox', { name: 'Product' }), {
    target: { value: 'paper' },
  });
  fireEvent.change(screen.getByRole('spinbutton', { name: /unit price/i }), {
    target: { value: '3' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Notes' }));
  expect(price()).toBe('3');
  fireEvent.click(screen.getByRole('button', { name: 'From the mill' }));
  expect(screen.getByRole<HTMLInputElement>('textbox', { name: 'Supplier' }).value).toBe('mill');
  expect(price()).toBe('');
});
