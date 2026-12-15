/** @vitest-environment happy-dom */
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';
import NewPurchaseOrderPage from './NewPurchaseOrderPage';

const api = vi.hoisted(() => ({
  listEntities: vi.fn(),
  getEntity: vi.fn(),
  createEntity: vi.fn(),
}));
vi.mock('@erp-platform/api/client', () => api);
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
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

afterEach(() => {
  cleanup();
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
          ? { items: [{ id: 'small', name: 'Small', product_id: product }], total: 1 }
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
